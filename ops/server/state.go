package main

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"net/netip"
	"slices"
	"sort"
	"strings"
	"time"
)

// How a check reads. Anything but ok has a reason beside it on screen.
const (
	stateOK    = "ok"
	stateWarn  = "warn"
	stateDown  = "down"
	stateStale = "stale" // nothing has been reported for a while
	stateOff   = "off"   // monitoring is paused on purpose
	stateNone  = "none"  // no result yet
)

// staleAfter is how old the newest result may be before a check stops
// counting as healthy. Every check runs at least every ten minutes. Without
// this, a check that died months ago keeps its last green result forever.
const staleAfter = 25 * time.Minute

// Check is one monitored thing, ready to draw.
type Check struct {
	Key    string `json:"key"`
	Label  string `json:"label"`
	ISP    string `json:"isp,omitempty"`
	Host   string `json:"host,omitempty"`
	State  string `json:"state"`
	Reason string `json:"reason,omitempty"`
	// Ms is the newest response time; -1 when the newest check failed.
	Ms    int   `json:"ms"`
	Spark []int `json:"spark,omitempty"`
	At    int64 `json:"at,omitempty"`
	// Since is when the current trouble began. SinceMin means it began before
	// the oldest result held, so it is a minimum.
	Since    int64   `json:"since,omitempty"`
	SinceMin bool    `json:"sinceMin,omitempty"`
	Month    float64 `json:"month"` // 30 day uptime, -1 when unknown
	// Strip is uptime for each of the last 30 days, today last; -1 when
	// there were no checks that day.
	Strip  []float64 `json:"strip,omitempty"`
	Counts Counts    `json:"counts,omitempty"`

	days []Day
}

// Counts are a collector's own numbers (phones, access points, free space).
type Counts map[string]float64

// SiteMachines is a site's computers in one line.
type SiteMachines struct {
	Total    int `json:"total"`
	Online   int `json:"online"`
	Outdated int `json:"outdated"`
	Away     int `json:"away"` // not seen for a week
	Act      int `json:"act"`  // with a threat nobody has stopped
	Threats  int `json:"threats"`
	Critical int `json:"critical"` // with a critical vulnerability
}

// Site is one location and everything known about it.
type Site struct {
	Slug     string        `json:"slug"`
	Name     string        `json:"name"`
	State    string        `json:"state"`
	Links    []Check       `json:"links"`
	Modems   []Check       `json:"modems,omitempty"`
	Phones   *Check        `json:"phones,omitempty"`
	Firewall *Check        `json:"firewall,omitempty"`
	Switches *Check        `json:"switches,omitempty"`
	Wifi     *Check        `json:"wifi,omitempty"`
	Other    []Check       `json:"other,omitempty"`
	Machines *SiteMachines `json:"machines,omitempty"`
	// Month and Strip are the share of time at least one link worked.
	Month float64   `json:"month"`
	Strip []float64 `json:"strip,omitempty"`

	days    []Day
	devices []Device
}

// Group is a set of checks that is not a location: servers, apps, shares.
type Group struct {
	Name   string  `json:"name"`
	Kind   string  `json:"kind"` // domain | shares | apps | other
	State  string  `json:"state"`
	Checks []Check `json:"checks"`
}

// Issue is one thing that needs a person.
type Issue struct {
	ID       string `json:"id"`
	Severity string `json:"severity"` // crit | warn
	Area     string `json:"area"`     // network | phones | wifi | servers | apps | shares | security | desk | monitoring
	Title    string `json:"title"`
	Detail   string `json:"detail"`
	Site     string `json:"site,omitempty"`
	Since    int64  `json:"since,omitempty"`
	SinceMin bool   `json:"sinceMin,omitempty"`
	To       string `json:"to"`
}

// Event is one line of what happened lately.
type Event struct {
	At    int64  `json:"at"`
	Tone  string `json:"tone"` // err | warn | ok | info
	Area  string `json:"area"`
	Title string `json:"title"`
	To    string `json:"to,omitempty"`
	// Count is how many of the same this line stands for.
	Count int `json:"count"`
}

// ActMachine is a computer with at least one threat that needs a person.
type ActMachine struct {
	Name     string   `json:"name"`
	Site     string   `json:"site,omitempty"`
	User     string   `json:"user,omitempty"`
	State    string   `json:"state"` // failed | active | working
	Infected bool     `json:"infected,omitempty"`
	Newest   int64    `json:"newest"`
	Threats  []Threat `json:"threats"`
}

// SecurityNow is the security story in one screen's worth of numbers.
type SecurityNow struct {
	Configured bool   `json:"configured"`
	OK         bool   `json:"ok"`
	Error      string `json:"error,omitempty"`
	Console    string `json:"console,omitempty"`
	// Known is false until the threats have been read once. Every number below
	// is then a zero that means nothing, and "no threats" would be a guess.
	Known bool `json:"known"`
	// Deep is true when this service reads SentinelOne itself, which is what
	// the machine list, history and vulnerabilities need.
	Deep bool `json:"deep"`

	Act       []ActMachine `json:"act"`
	ToClose   int          `json:"toClose"` // contained or benign, never closed
	Found     int          `json:"found"`   // threats in the last 30 days
	Stopped   int          `json:"stopped"` // of those, contained or benign
	NewToday  int          `json:"newToday"`
	Total     int          `json:"total"`
	Online    int          `json:"online"`
	Infected  int          `json:"infected"`
	Outdated  int          `json:"outdated"`
	Away      int          `json:"away"` // not seen for a week; -1 unknown
	LicUsed   int          `json:"licUsed"`
	LicTotal  int          `json:"licTotal"`
	Critical  int          `json:"critical"` // critical CVEs; -1 unknown
	CriticalM int          `json:"criticalMachines"`
	Days      []ThreatDay  `json:"days"`
	PatchApps []PatchApp   `json:"patch"`
}

// ThreatDay is one day of detections.
type ThreatDay struct {
	Date    string `json:"date"`
	Stopped int    `json:"stopped"`
	Act     int    `json:"act"`
}

// PatchApp is one line of "patch this first".
type PatchApp struct {
	Name     string `json:"name"`
	Critical int    `json:"critical"`
	High     int    `json:"high"`
	Machines int    `json:"machines"`
	Exploit  bool   `json:"exploit,omitempty"`
}

// DeskNow is the service desk in one line.
type DeskNow struct {
	Configured  bool     `json:"configured"`
	OK          bool     `json:"ok"`
	Error       string   `json:"error,omitempty"`
	Known       bool     `json:"known"` // false until Jira has been read once
	BaseURL     string   `json:"baseUrl,omitempty"`
	Project     string   `json:"project,omitempty"`
	Open        int      `json:"open"`
	Unassigned  int      `json:"unassigned"`
	Breached    int      `json:"breached"`
	DueSoon     int      `json:"dueSoon"` // clock runs out within two hours
	OpenedToday int      `json:"openedToday"`
	ClosedToday int      `json:"closedToday"`
	ClosedMonth int      `json:"closedMonth"`
	TargetDay   float64  `json:"targetDay"`
	TargetMonth float64  `json:"targetMonth"`
	SLAPct      float64  `json:"slaPct"` // month to date, -1 unknown
	Urgent      []Ticket `json:"urgent"`
}

// EngineNow says whether the numbers can be trusted right now.
type EngineNow struct {
	OK      bool   `json:"ok"`
	Error   string `json:"error,omitempty"`
	SeenAt  int64  `json:"seenAt,omitempty"`
	Version string `json:"version,omitempty"`
	URL     string `json:"url,omitempty"`
}

// State is the live picture pushed to every screen.
type State struct {
	Now      int64       `json:"now"`
	Version  string      `json:"version"`
	Engine   EngineNow   `json:"engine"`
	Sites    []Site      `json:"sites"`
	Groups   []Group     `json:"groups"`
	Issues   []Issue     `json:"issues"`
	Events   []Event     `json:"events"`
	Security SecurityNow `json:"security"`
	Desk     DeskNow     `json:"desk"`
}

// Builder turns everything read into a State.
type Builder struct {
	cfg   Config
	eng   *Engine
	s1    *S1Reader
	fixed map[string]string
	// ignore is switches that are gone for good but still listed by UniFi.
	ignore map[string]bool

	// last is each check's state at the previous build, to notice changes.
	last map[string]string
}

func newBuilder(cfg Config, eng *Engine, s1 *S1Reader) *Builder {
	fixed, ignore := readSitesFile(cfg.SitesFile)
	return &Builder{cfg: cfg, eng: eng, s1: s1, fixed: fixed, ignore: ignore, last: map[string]string{}}
}

// checkOf reads one check. now is passed in so tests can hold time still.
func (b *Builder) checkOf(ep engEndpoint, now time.Time) Check {
	c := Check{Key: ep.Key, Label: ep.Group, Ms: -1, Month: -1, State: stateNone}
	local := now.In(b.cfg.Timezone)
	c.days = b.eng.days[ep.Key]
	c.Month, c.Strip = uptimeOf(c.days, 30, local), strip(c.days, local)
	if b.eng.paused[ep.Key] {
		c.State = stateOff
		return c
	}
	n := len(ep.Results)
	if n == 0 {
		return c
	}
	latest := ep.Results[n-1]
	c.Host, c.At = latest.Hostname, latest.Timestamp.UnixMilli()
	from := max(0, n-40)
	for _, r := range ep.Results[from:] {
		if r.Success {
			c.Spark = append(c.Spark, int(r.Duration.Milliseconds()))
		} else {
			c.Spark = append(c.Spark, -1)
		}
	}
	reason := strings.Join(latest.Errors, "; ")
	if latest.Success {
		c.Ms = int(latest.Duration.Milliseconds())
	}
	switch {
	case now.Sub(latest.Timestamp) > staleAfter:
		c.State, c.Since = stateStale, c.At
		c.Reason = "Stopped reporting"
	case notReporting(reason):
		c.State, c.Reason = stateStale, tidyReason(reason)
		c.Since, c.SinceMin = tailStart(ep.Results, func(r engResult) bool { return notReporting(strings.Join(r.Errors, "; ")) })
	case !latest.Success:
		c.Reason = tidyReason(reason)
		c.Since, c.SinceMin = tailStart(ep.Results, func(r engResult) bool { return !r.Success })
		c.State = stateDown
		if from := downSince(b.eng.events[ep.Key]); c.SinceMin && from > 0 {
			c.Since, c.SinceMin = from, false
		}
		// One missed ping is not an outage. The next check, a minute later,
		// settles it. A refusal with a reason is not a missed ping.
		if c.Reason == "No answer" && n > 1 && ep.Results[n-2].Success && now.Sub(latest.Timestamp) < 3*time.Minute {
			c.State, c.Reason = stateWarn, reasonMissedOne
		}
	case reason != "":
		c.State, c.Reason = stateWarn, tidyReason(reason)
		c.Since, c.SinceMin = tailStart(ep.Results, func(r engResult) bool { return r.Success && len(r.Errors) > 0 })
	default:
		c.State = stateOK
	}
	return c
}

// reasonMissedOne is a box turning yellow for a minute, not yet an issue.
const reasonMissedOne = "Missed one check"

// notReporting matches the collectors' own words for "I could not look", which
// is a different thing from "I looked and it is down".
func notReporting(reason string) bool {
	return strings.Contains(strings.ToLower(reason), "reporting (") ||
		strings.Contains(strings.ToLower(reason), "no unifi reporting") ||
		strings.Contains(strings.ToLower(reason), "no smb reporting") ||
		strings.Contains(strings.ToLower(reason), "no phone reporting") ||
		strings.Contains(strings.ToLower(reason), "heartbeat: no update")
}

// tailStart is when the current run of matching results began.
func tailStart(results []engResult, match func(engResult) bool) (int64, bool) {
	i := len(results) - 1
	for i >= 0 && match(results[i]) {
		i--
	}
	if i == len(results)-1 {
		return 0, false
	}
	return results[i+1].Timestamp.UnixMilli(), i < 0
}

// downSince is when the outage under way began, from the up and down record,
// which reaches further back than the last 50 results. 0 when there is none.
func downSince(events []engEvent) int64 {
	all := outagesOf(events)
	if n := len(all); n > 0 && all[n-1].To == 0 {
		return all[n-1].From
	}
	return 0
}

// tidyReason makes a low-level error readable.
func tidyReason(s string) string {
	low := strings.ToLower(s)
	switch {
	case s == "":
		return "No answer"
	case strings.Contains(low, "i/o timeout"), strings.Contains(low, "deadline exceeded"):
		return "No answer"
	case strings.Contains(low, "connection refused"):
		return "Connection refused"
	case strings.Contains(low, "no such host"):
		return "Name does not resolve"
	case strings.Contains(low, "certificate"):
		return "Certificate problem"
	}
	if r := []rune(s); len(r) > 0 {
		return strings.ToUpper(string(r[0])) + string(r[1:])
	}
	return s
}

// uptimeOf is the share of good checks over the last n days, or -1.
func uptimeOf(days []Day, n int, now time.Time) float64 {
	from := now.AddDate(0, 0, -n).Format("2006-01-02")
	good, total := 0.0, 0
	for _, d := range days {
		if d.Date >= from {
			good += d.Up * float64(d.Checks)
			total += d.Checks
		}
	}
	if total == 0 {
		return -1
	}
	return good / float64(total)
}

// strip lays days out as the last 30, today last, for drawing.
func strip(days []Day, now time.Time) []float64 {
	if len(days) == 0 {
		return nil
	}
	up := map[string]float64{}
	for _, d := range days {
		up[d.Date] = d.Up
	}
	out := make([]float64, 30)
	for i := range out {
		v, ok := up[now.AddDate(0, 0, i-29).Format("2006-01-02")]
		if !ok {
			v = -1
		}
		out[i] = math.Round(v*10000) / 10000
	}
	return out
}

func worst(states ...string) string {
	out := stateNone
	for _, s := range states {
		if stateRank[s] > stateRank[out] {
			out = s
		}
	}
	return out
}

// collected is the rows that a collector reports, and not a ping.
var collected = map[string]bool{"Phones": true, "Firewall": true, "Wireless": true}

func (b *Builder) build(now time.Time) State {
	e := b.eng
	e.mu.RLock()
	defer e.mu.RUnlock()

	st := State{Now: now.UnixMilli(), Version: b.cfg.Version, Sites: []Site{}, Groups: []Group{}, Issues: []Issue{}, Events: []Event{}}
	st.Engine = EngineNow{
		OK: e.lastError == "" && !e.reachedAt.IsZero(), Error: e.lastError,
		Version: e.version, URL: b.cfg.EnginePublicURL,
	}
	if !e.reachedAt.IsZero() {
		st.Engine.SeenAt = e.reachedAt.UnixMilli()
	}

	siteNames := map[string]bool{}
	for _, ep := range e.endpoints {
		if _, _, ok := splitWAN(ep.Group); ok {
			siteNames[ep.Name] = true
		}
	}
	sites := map[string]*Site{}
	groups := map[string]*Group{}
	// What a collector reports goes first, so a ping of the same thing adds to
	// it and not the other way around.
	ordered := slices.Clone(e.endpoints)
	sort.SliceStable(ordered, func(i, j int) bool { return collected[ordered[i].Group] && !collected[ordered[j].Group] })
	for _, ep := range ordered {
		if b.cfg.Hide[strings.ToLower(ep.Name)] {
			continue
		}
		c := b.checkOf(ep, now)
		if !siteNames[ep.Name] {
			g := groups[ep.Name]
			if g == nil {
				g = &Group{Name: ep.Name, Kind: groupKind(ep.Name)}
				groups[ep.Name] = g
			}
			if snap, ok := e.smb[ep.Key]; ok {
				c.Counts, c.Host = snap.Counts, snap.Path
				c.Counts = withBytes(c.Counts, snap.Detail)
			}
			g.Checks = append(g.Checks, c)
			continue
		}
		s := sites[ep.Name]
		if s == nil {
			s = &Site{Slug: slugify(ep.Name), Name: ep.Name, Month: -1, Links: []Check{}}
			sites[ep.Name] = s
		}
		snap, reported := e.unifi[ep.Key]
		if _, isPhones := e.phones[ep.Key]; isPhones || reported || collected[ep.Group] {
			// A collector's answer. Its time is how long the collector took,
			// which says nothing about the site.
			c.Counts, c.Spark, c.Host, c.Ms = snap.Counts, nil, "", -1
		}
		switch partOf(ep.Group) {
		case partModem:
			s.Modems = append(s.Modems, c)
		case partLink:
			c.Label, c.ISP, _ = splitWAN(ep.Group)
			s.Links = append(s.Links, c)
		case partPhones:
			if c.Counts == nil {
				c.Counts = phoneCounts(e.phones[ep.Key].Phones)
			}
			s.Phones = join(s.Phones, c)
		case partFirewall:
			s.Firewall = join(s.Firewall, c)
		case partWifi:
			s.Wifi = join(s.Wifi, c)
		case partSwitch:
			s.devices = append(s.devices, Device{Name: ep.Group, Online: c.State != stateDown, Pinged: true, check: &c})
		default:
			s.Other = append(s.Other, c)
		}
	}
	for _, s := range sites {
		sort.Slice(s.Links, func(i, j int) bool { return s.Links[i].Label < s.Links[j].Label })
		sort.Slice(s.Modems, func(i, j int) bool { return s.Modems[i].Label < s.Modems[j].Label })
		for _, source := range []*Check{s.Firewall, s.Wifi} {
			// Both rows of a site list the same switches, so one is enough.
			if source == nil {
				continue
			}
			if found := rosterSwitches(e.unifi[source.Key].Detail, b.ignore); len(found) > 0 {
				s.devices = append(s.devices, found...)
				s.Switches = source
				break
			}
		}
		s.Switches = switches(s.Slug, s.devices, s.Switches)
		if s.Firewall != nil {
			trustGateway(s, e.unifi[s.Firewall.Key].Detail, now)
		}
		s.State = siteState(*s)
		local := now.In(b.cfg.Timezone)
		proof := s.Links
		if s.Firewall != nil && slices.ContainsFunc(s.Links, func(l Check) bool { return l.Reason == reasonNoPing }) {
			// Its pings say nothing, but a gateway that reported was online.
			proof = append(slices.Clone(proof), *s.Firewall)
		}
		s.days = bestDays(proof)
		s.Month, s.Strip = uptimeOf(s.days, 30, local), strip(s.days, local)
		st.Sites = append(st.Sites, *s)
	}
	sort.Slice(st.Sites, func(i, j int) bool { return st.Sites[i].Name < st.Sites[j].Name })
	for _, g := range groups {
		sort.Slice(g.Checks, func(i, j int) bool { return g.Checks[i].Label < g.Checks[j].Label })
		states := make([]string, len(g.Checks))
		for i, c := range g.Checks {
			states[i] = c.State
		}
		g.State = worst(states...)
		st.Groups = append(st.Groups, *g)
	}
	kindOrder := map[string]int{"domain": 0, "shares": 1, "apps": 2, "other": 3}
	sort.Slice(st.Groups, func(i, j int) bool {
		x, y := st.Groups[i], st.Groups[j]
		if kindOrder[x.Kind] != kindOrder[y.Kind] {
			return kindOrder[x.Kind] < kindOrder[y.Kind]
		}
		return x.Name < y.Name
	})

	machines := b.s1.assigned(b.addresses(), b.fixed)
	st.Security = b.security(now, machines)
	tallySites(st.Sites, machines, st.Security.Act, now)
	st.Desk = b.desk(now)
	st.Issues = b.issues(st, now)
	st.Events = b.recent(st, now)
	b.noticeChanges(st)
	return st
}

// noticeChanges refreshes the up/down record of any check whose state just
// changed, so "recent" shows an outage now and not at the next sweep.
func (b *Builder) noticeChanges(st State) {
	see := func(c Check) {
		prev, known := b.last[c.Key]
		b.last[c.Key] = c.State
		if known && prev != c.State {
			go b.eng.readHistory(context.Background(), c.Key)
		}
	}
	for _, s := range st.Sites {
		for _, c := range s.Links {
			see(c)
		}
		for _, c := range s.Modems {
			see(c)
		}
	}
	for _, g := range st.Groups {
		for _, c := range g.Checks {
			see(c)
		}
	}
}

// addresses is every public address known to belong to a site: the pinged
// ones, and the ones a gateway reports for its own uplinks.
// The caller holds the engine's lock.
func (b *Builder) addresses() []siteAddress {
	var out []siteAddress
	add := func(site, ip string) {
		if a, err := netip.ParseAddr(ip); err == nil && a.IsGlobalUnicast() && !a.IsPrivate() {
			out = append(out, siteAddress{slugify(site), a})
		}
	}
	for _, ep := range b.eng.endpoints {
		if _, _, ok := splitWAN(ep.Group); ok && len(ep.Results) > 0 {
			add(ep.Name, ep.Results[len(ep.Results)-1].Hostname)
		}
		if snap, ok := b.eng.unifi[ep.Key]; ok && ep.Group == "Firewall" {
			var d gatewayDetail
			if json.Unmarshal(snap.Detail, &d) == nil {
				for _, w := range d.WANs {
					add(ep.Name, w.IP)
				}
			}
		}
	}
	return out
}

func groupKind(name string) string {
	low := strings.ToLower(name)
	switch {
	case strings.Contains(low, "domain controller"):
		return "domain"
	case strings.Contains(low, "share"):
		return "shares"
	case strings.Contains(low, "app"):
		return "apps"
	}
	return "other"
}

func withBytes(c Counts, detail json.RawMessage) Counts {
	var d struct {
		Total float64 `json:"totalBytes"`
		Free  float64 `json:"availBytes"`
	}
	if json.Unmarshal(detail, &d) != nil || d.Total <= 0 {
		return c
	}
	out := Counts{}
	for k, v := range c {
		out[k] = v
	}
	out["totalBytes"], out["freeBytes"] = d.Total, d.Free
	return out
}

func phoneCounts(phones []Phone) Counts {
	if len(phones) == 0 {
		return nil
	}
	total, online := 0.0, 0.0
	for _, p := range phones {
		if p.Excluded {
			continue
		}
		total++
		if p.Online {
			online++
		}
	}
	return Counts{"total": total, "online": online, "offline": total - online}
}

// siteState: a site is down when nothing connects it, and needs a look when
// any part of it does.
func siteState(s Site) string {
	up, watched := 0, 0
	states := []string{}
	for _, l := range s.Links {
		if l.State == stateOff || l.State == stateNone {
			continue
		}
		watched++
		if l.State != stateDown {
			up++
		}
		if l.State == stateDown {
			states = append(states, stateWarn)
		} else {
			states = append(states, l.State)
		}
	}
	if watched > 0 && up == 0 {
		return stateDown
	}
	for _, c := range s.parts() {
		// Only having no internet takes a whole site down.
		if c.State == stateDown {
			states = append(states, stateWarn)
		} else {
			states = append(states, c.State)
		}
	}
	return worst(states...)
}

// bestDays takes each day's better link: a site with two is connected while
// either works.
func bestDays(links []Check) []Day {
	byDate := map[string]Day{}
	for _, l := range links {
		for _, d := range l.days {
			if have, ok := byDate[d.Date]; !ok || d.Up > have.Up {
				byDate[d.Date] = d
			}
		}
	}
	out := make([]Day, 0, len(byDate))
	for _, d := range byDate {
		out = append(out, d)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Date < out[j].Date })
	return out
}

func plural(n int, one, many string) string {
	if n == 1 {
		return "1 " + one
	}
	return fmt.Sprintf("%d %s", n, many)
}
