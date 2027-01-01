package main

import (
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"
)

const awayAfter = 7 * 24 * time.Hour

// fleet is the machine list with everything known about each one attached.
type fleet struct {
	list   []Machine
	byID   map[string]int
	byName map[string]int
	deep   bool
}

func (f *fleet) find(id, name string) *Machine {
	if i, ok := f.byID[id]; ok && id != "" {
		return &f.list[i]
	}
	if i, ok := f.byName[strings.ToLower(name)]; ok {
		return &f.list[i]
	}
	return nil
}

// fleetMemo keeps the last fleet, which several page requests share with the
// state builder. A fleet is never changed once it is handed out.
var fleetMemo struct {
	sync.Mutex
	key   string
	fleet *fleet
}

// assigned returns the machines with site, vulnerabilities and recent threats
// filled in. It is rebuilt only when one of its inputs changed.
func (r *S1Reader) assigned(known []siteAddress, fixed map[string]string) *fleet {
	fleetMemo.Lock()
	defer fleetMemo.Unlock()
	r.mu.RLock()
	defer r.mu.RUnlock()
	key := fmt.Sprint(r.machinesAt.UnixNano(), r.threatsAt.UnixNano(), r.vulnsAt.UnixNano(), known)
	if fleetMemo.fleet != nil && fleetMemo.key == key {
		return fleetMemo.fleet
	}
	f := &fleet{list: append([]Machine(nil), r.machines...), byID: map[string]int{}, byName: map[string]int{}, deep: !r.machinesAt.IsZero()}
	assignSites(f.list, known, fixed)
	for i := range f.list {
		m := &f.list[i]
		f.byID[m.ID], f.byName[strings.ToLower(m.Name)] = i, i
		if r.vulns != nil {
			sev := r.vulns.perMachine[m.Name]
			m.Critical, m.High = len(sev["critical"]), len(sev["high"])
		}
	}
	for _, t := range r.threats {
		if t.State == "benign" {
			continue
		}
		if m := f.find(t.MachineID, t.Machine); m != nil {
			m.Recent++
		}
	}
	fleetMemo.key, fleetMemo.fleet = key, f
	return f
}

// openThreat converts a row of the live queue.
func openThreat(t engThreat, f *fleet) Threat {
	failed := t.FailedActions
	for _, a := range t.FailedMitigations {
		if strings.HasSuffix(a, "/failed") {
			failed = true
		}
	}
	out := Threat{
		ID: t.ID, Name: t.Name, Kind: t.Classification, Engines: t.Engines,
		Machine: t.Endpoint, At: millis(t.CreatedAt), Open: true,
		Reboot: t.RebootRequired, Infected: t.AgentInfected,
		State: threatState(t.Status, t.Mitigation, t.Verdict, failed),
	}
	if m := f.find("", t.Endpoint); m != nil {
		out.Site, out.MachineID = m.Site, m.ID
	}
	return out
}

func needsPerson(state string) bool {
	return state == "failed" || state == "active" || state == "working"
}

// mergedThreats is 30 days of detections with the live queue laid over it:
// the queue is seconds old, the history minutes.
// The caller holds the engine's lock.
func (b *Builder) mergedThreats(f *fleet) []Threat {
	live := map[string]Threat{}
	order := []string{}
	for _, t := range b.eng.s1.Open {
		row := openThreat(t, f)
		live[row.ID] = row
		order = append(order, row.ID)
	}
	b.s1.mu.RLock()
	history := b.s1.threats
	haveHistory := !b.s1.threatsAt.IsZero()
	b.s1.mu.RUnlock()
	out := make([]Threat, 0, len(history)+len(live))
	seen := map[string]bool{}
	for _, t := range history {
		seen[t.ID] = true
		if m := f.find(t.MachineID, t.Machine); m != nil {
			t.Site = m.Site
		}
		if l, ok := live[t.ID]; ok {
			t = l
		} else if t.Open && haveHistory && b.eng.s1.OK {
			// No longer in the live queue: someone closed it since.
			t.Open = false
			if needsPerson(t.State) {
				t.State = "contained"
			}
		}
		out = append(out, t)
	}
	for _, id := range order {
		if !seen[id] {
			out = append(out, live[id])
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].At > out[j].At })
	return out
}

var actRank = map[string]int{"failed": 0, "active": 1, "working": 2}

func actMachines(threats []Threat, f *fleet) []ActMachine {
	by := map[string]*ActMachine{}
	for _, t := range threats {
		if !t.Open || !needsPerson(t.State) {
			continue
		}
		name := t.Machine
		if name == "" {
			name = "Unknown machine"
		}
		m := by[name]
		if m == nil {
			m = &ActMachine{Name: name, Site: t.Site, State: t.State}
			if known := f.find(t.MachineID, name); known != nil {
				m.User = known.User
			}
			by[name] = m
		}
		if actRank[t.State] < actRank[m.State] {
			m.State = t.State
		}
		m.Infected = m.Infected || t.Infected
		m.Newest = max(m.Newest, t.At)
		m.Threats = append(m.Threats, t)
	}
	out := make([]ActMachine, 0, len(by))
	for _, m := range by {
		out = append(out, *m)
	}
	sort.Slice(out, func(i, j int) bool {
		x, y := out[i], out[j]
		if actRank[x.State] != actRank[y.State] {
			return actRank[x.State] < actRank[y.State]
		}
		if x.Newest != y.Newest {
			return x.Newest > y.Newest
		}
		return x.Name < y.Name
	})
	return out
}

func (b *Builder) security(now time.Time, f *fleet) SecurityNow {
	e := b.eng.s1
	s := SecurityNow{
		Configured: e.Configured || b.s1.configured(), OK: e.OK, Error: e.Error, Console: e.BaseURL,
		Deep: f.deep, NewToday: e.Threats.NewToday, Away: -1, Critical: -1,
		Total: e.Agents.Total, Online: e.Agents.Online, Infected: e.Agents.Infected, Outdated: e.Agents.OutOfDate,
		LicUsed: e.Agents.ActiveLicenses, LicTotal: e.Agents.TotalLicenses,
		Act: []ActMachine{}, Days: []ThreatDay{}, PatchApps: []PatchApp{},
	}
	b.s1.mu.RLock()
	s.Known = e.Agents.Total > 0 || !b.s1.threatsAt.IsZero()
	if !e.Configured {
		// The current dashboard has no SentinelOne; this service reads it alone.
		s.Error = firstOf(b.s1.threatErr, b.s1.machineErr)
		s.OK = s.Known && s.Error == ""
	}
	b.s1.mu.RUnlock()
	if s.Total == 0 {
		for _, m := range f.list {
			s.Total++
			s.Online += one(m.Online)
			s.Infected += one(m.Infected)
			s.Outdated += one(!m.UpToDate)
		}
	}
	threats := b.mergedThreats(f)
	s.Act = actMachines(threats, f)
	from := now.Add(-historyDays * 24 * time.Hour).UnixMilli()
	for _, t := range threats {
		if t.Open && !needsPerson(t.State) {
			s.ToClose++
		}
		if t.At >= from {
			s.Found++
			if !needsPerson(t.State) {
				s.Stopped++
			}
		}
	}
	s.Days = threatDays(threats, now.In(b.cfg.Timezone))
	if f.deep {
		s.Away = 0
		for _, m := range f.list {
			if away(m, now) {
				s.Away++
			}
		}
	}
	b.s1.mu.RLock()
	if v := b.s1.vulns; v != nil {
		for _, c := range v.Severity {
			if c.Name == "critical" {
				s.Critical, s.CriticalM = c.CVEs, c.Machines
			}
		}
		for i, a := range v.Apps {
			if i == 8 {
				break
			}
			s.PatchApps = append(s.PatchApps, PatchApp{a.Name, a.Critical, a.High, a.Machines, a.Exploit})
		}
	}
	b.s1.mu.RUnlock()
	return s
}

func one(yes bool) int {
	if yes {
		return 1
	}
	return 0
}

func firstOf(all ...string) string {
	for _, s := range all {
		if s != "" {
			return s
		}
	}
	return ""
}

func away(m Machine, now time.Time) bool {
	return !m.Online && m.LastSeen > 0 && now.Sub(time.UnixMilli(m.LastSeen)) > awayAfter
}

// threatDays buckets detections per local day, oldest first, with no gaps.
func threatDays(threats []Threat, now time.Time) []ThreatDay {
	days := make([]ThreatDay, historyDays)
	index := map[string]int{}
	for i := range days {
		date := now.AddDate(0, 0, i-historyDays+1).Format("2006-01-02")
		days[i].Date = date
		index[date] = i
	}
	for _, t := range threats {
		i, ok := index[time.UnixMilli(t.At).In(now.Location()).Format("2006-01-02")]
		if !ok {
			continue
		}
		if needsPerson(t.State) {
			days[i].Act++
		} else {
			days[i].Stopped++
		}
	}
	return days
}

// tallySites adds the computer numbers to each site.
func tallySites(sites []Site, f *fleet, act []ActMachine, now time.Time) {
	if !f.deep {
		return
	}
	tally := map[string]*SiteMachines{}
	for _, m := range f.list {
		if m.Site == "" {
			continue
		}
		t := tally[m.Site]
		if t == nil {
			t = &SiteMachines{}
			tally[m.Site] = t
		}
		t.add(m, now)
	}
	for _, a := range act {
		if t := tally[a.Site]; t != nil {
			t.Act++
		}
	}
	for i := range sites {
		sites[i].Machines = tally[sites[i].Slug]
	}
}

func (t *SiteMachines) add(m Machine, now time.Time) {
	t.Total++
	t.Threats += m.Recent
	if m.Online {
		t.Online++
	}
	if !m.UpToDate {
		t.Outdated++
	}
	if away(m, now) {
		t.Away++
	}
	if m.Critical > 0 {
		t.Critical++
	}
}

// --- The full security page --------------------------------------------------

// SiteRisk is one site's line in "by site". An empty slug is the machines that
// could not be matched to any site.
type SiteRisk struct {
	Slug string `json:"slug"`
	Name string `json:"name"`
	SiteMachines
}

// Security is everything the security pages need except the machine list.
type Security struct {
	Now        int64       `json:"now"`
	Summary    SecurityNow `json:"summary"`
	Threats    []Threat    `json:"threats"`
	BySite     []SiteRisk  `json:"bySite"`
	Repeat     []Machine   `json:"repeat"`
	Kinds      []count     `json:"kinds"`
	Activity   []Activity  `json:"activity"`
	ActivityOK bool        `json:"activityOk"`
	Vulns      *VulnIndex  `json:"vulns"`
	VulnBusy   bool        `json:"vulnBusy"`
	Errors     []string    `json:"errors"`
	// The ages of each source, so a page can say what is old.
	MachinesAt int64 `json:"machinesAt"`
	ThreatsAt  int64 `json:"threatsAt"`
	VulnsAt    int64 `json:"vulnsAt"`
}

func (b *Builder) securityPage(now time.Time) Security {
	b.eng.mu.RLock()
	defer b.eng.mu.RUnlock()
	f := b.s1.assigned(b.addresses(), b.fixed)
	out := Security{
		Now: now.UnixMilli(), Summary: b.security(now, f), Threats: b.mergedThreats(f),
		BySite: []SiteRisk{}, Repeat: []Machine{}, Kinds: []count{},
		Activity: b.eng.s1.Activity.Items, ActivityOK: b.eng.s1.Activity.Available, Errors: []string{},
	}
	if out.Activity == nil {
		out.Activity = []Activity{}
	}
	names := map[string]string{}
	for _, ep := range b.eng.endpoints {
		names[slugify(ep.Name)] = ep.Name
	}
	risk := map[string]*SiteRisk{}
	for _, m := range f.list {
		r := risk[m.Site]
		if r == nil {
			name := names[m.Site]
			if m.Site == "" {
				name = "Not matched to a site"
			}
			r = &SiteRisk{Slug: m.Site, Name: name}
			risk[m.Site] = r
		}
		r.add(m, now)
		if m.Recent > 1 {
			out.Repeat = append(out.Repeat, m)
		}
	}
	for _, a := range out.Summary.Act {
		if r := risk[a.Site]; r != nil {
			r.Act++
		}
	}
	for _, r := range risk {
		out.BySite = append(out.BySite, *r)
	}
	sort.Slice(out.BySite, func(i, j int) bool {
		x, y := out.BySite[i], out.BySite[j]
		if (x.Slug == "") != (y.Slug == "") {
			return y.Slug == ""
		}
		return x.Name < y.Name
	})
	sort.Slice(out.Repeat, func(i, j int) bool {
		if out.Repeat[i].Recent != out.Repeat[j].Recent {
			return out.Repeat[i].Recent > out.Repeat[j].Recent
		}
		return out.Repeat[i].Name < out.Repeat[j].Name
	})
	if len(out.Repeat) > 10 {
		out.Repeat = out.Repeat[:10]
	}
	kinds := map[string]int{}
	for _, t := range out.Threats {
		if t.Kind != "" {
			kinds[t.Kind]++
		}
	}
	for name, n := range kinds {
		out.Kinds = append(out.Kinds, count{name, n})
	}
	sort.Slice(out.Kinds, func(i, j int) bool {
		if out.Kinds[i].Count != out.Kinds[j].Count {
			return out.Kinds[i].Count > out.Kinds[j].Count
		}
		return out.Kinds[i].Name < out.Kinds[j].Name
	})

	b.s1.mu.RLock()
	defer b.s1.mu.RUnlock()
	out.Vulns, out.VulnBusy = b.s1.vulns, b.s1.vulnBusy
	out.MachinesAt, out.ThreatsAt, out.VulnsAt = at(b.s1.machinesAt), at(b.s1.threatsAt), at(b.s1.vulnsAt)
	out.Errors = readErrors([][2]string{{"computers", b.s1.machineErr}, {"threat history", b.s1.threatErr}, {"vulnerabilities", b.s1.vulnErr}})
	return out
}

func at(t time.Time) int64 {
	if t.IsZero() {
		return 0
	}
	return t.UnixMilli()
}

// machineList is every machine, for the table.
func (b *Builder) machineList() []Machine {
	b.eng.mu.RLock()
	defer b.eng.mu.RUnlock()
	if list := b.s1.assigned(b.addresses(), b.fixed).list; list != nil {
		return list
	}
	return []Machine{} // before the first read: empty, never null
}

// MachineVuln is one application to update on one machine.
type MachineVuln struct {
	App   string `json:"app"`
	Count int    `json:"count"`
}

// machineVulns lists what to patch on one machine.
func (r *S1Reader) machineVulns(name string) []MachineVuln {
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := []MachineVuln{}
	if r.vulns == nil {
		return out
	}
	for app, n := range r.vulns.machineApps[name] {
		out = append(out, MachineVuln{app, n})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Count != out[j].Count {
			return out[i].Count > out[j].Count
		}
		return out[i].App < out[j].App
	})
	return out
}

// exposed lists the machines carrying one application's or one CVE's problem.
func (r *S1Reader) exposed(app, cve string) []string {
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := []string{}
	if r.vulns == nil {
		return out
	}
	var on map[string]bool
	for i := range r.vulns.Apps {
		if app != "" && r.vulns.Apps[i].Name == app {
			on = r.vulns.Apps[i].on
		}
	}
	for i := range r.vulns.List {
		if cve != "" && r.vulns.List[i].ID == cve {
			on = r.vulns.List[i].on
		}
	}
	for name := range on {
		out = append(out, name)
	}
	sort.Strings(out)
	return out
}

// readErrors says each problem once, with everything it holds back. One outage
// stops all three lists, and three copies of it would only hide the page.
func readErrors(pairs [][2]string) []string {
	out := []string{}
	what := map[string][]string{}
	order := []string{}
	for _, p := range pairs {
		if p[1] == "" {
			continue
		}
		if what[p[1]] == nil {
			order = append(order, p[1])
		}
		what[p[1]] = append(what[p[1]], p[0])
	}
	for _, text := range order {
		out = append(out, "Could not read "+strings.Join(what[text], " and ")+". "+text)
	}
	return out
}
