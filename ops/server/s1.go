package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

// SentinelOne, read directly for the three things the current dashboard does
// not keep: every machine, 30 days of threats including closed ones, and the
// full list of known vulnerabilities. The live queue still comes from the
// current dashboard, so nothing is polled twice.
//
// Only query parameters already proven against this console are sent, because
// it answers 400 to any it does not know. All of this is read-only.

const (
	s1PageSize      = 100
	s1VulnPageSize  = 500
	s1MachinesEvery = 10 * time.Minute
	s1ThreatsEvery  = 5 * time.Minute
	s1VulnsEvery    = time.Hour
	s1MaxPages      = 400
	historyDays     = 30
)

// Machine is one computer with a SentinelOne agent.
type Machine struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	Site       string `json:"site,omitempty"` // site slug, filled in by the matcher
	User       string `json:"user,omitempty"`
	OS         string `json:"os,omitempty"`
	OSType     string `json:"osType,omitempty"`
	Type       string `json:"type,omitempty"`
	Model      string `json:"model,omitempty"`
	Serial     string `json:"serial,omitempty"`
	Version    string `json:"version,omitempty"`
	Online     bool   `json:"online"`
	UpToDate   bool   `json:"upToDate"`
	Infected   bool   `json:"infected"`
	Threats    int    `json:"threats,omitempty"`
	LastSeen   int64  `json:"lastSeen,omitempty"`
	ScannedAt  int64  `json:"scannedAt,omitempty"`
	Reboot     bool   `json:"reboot,omitempty"`
	Firewall   *bool  `json:"firewall,omitempty"`
	Isolated   bool   `json:"isolated,omitempty"`
	LocalIP    string `json:"localIp,omitempty"`
	ExternalIP string `json:"externalIp,omitempty"`
	// Critical and High are distinct known vulnerabilities in its software.
	Critical int `json:"critical,omitempty"`
	High     int `json:"high,omitempty"`
	// Recent is how many threats it had in the last 30 days.
	Recent int `json:"recent,omitempty"`
}

// Threat is one detection, open or closed.
type Threat struct {
	ID        string   `json:"id"`
	Name      string   `json:"name"`
	Kind      string   `json:"kind,omitempty"`
	Engines   []string `json:"engines,omitempty"`
	Machine   string   `json:"machine"`
	MachineID string   `json:"machineId,omitempty"`
	Site      string   `json:"site,omitempty"`
	At        int64    `json:"at"`
	Open      bool     `json:"open"`
	// State is one of: failed, active, working, contained, benign.
	State    string `json:"state"`
	Reboot   bool   `json:"reboot,omitempty"`
	Infected bool   `json:"infected,omitempty"`
}

// S1Reader polls the console.
type S1Reader struct {
	base, token string
	http        *http.Client
	notify      func()

	mu         sync.RWMutex
	machines   []Machine
	machinesAt time.Time
	machineErr string
	threats    []Threat
	threatsAt  time.Time
	threatErr  string
	vulns      *VulnIndex
	vulnsAt    time.Time
	vulnErr    string
	vulnBusy   bool
}

func newS1Reader(cfg Config, notify func()) *S1Reader {
	return &S1Reader{
		base: cfg.S1URL, token: cfg.S1Token, notify: notify,
		// The console has been measured at anywhere from 0.2s to 24s for the
		// same query. A short timeout would report slowness as an outage.
		http: &http.Client{Timeout: 90 * time.Second},
	}
}

func (r *S1Reader) configured() bool { return r.base != "" && r.token != "" }

func (r *S1Reader) run(ctx context.Context) {
	if !r.configured() {
		log.Print("s1: S1_BASE_URL or S1_API_TOKEN is not set; machines, threat history and vulnerabilities are off")
		return
	}
	go every(ctx, s1MachinesEvery, func() { r.readMachines(ctx) })
	go every(ctx, s1ThreatsEvery, func() { r.readThreats(ctx) })
	go every(ctx, s1VulnsEvery, func() { r.readVulns(ctx) })
}

type s1Error struct {
	status int
	path   string
}

func (e *s1Error) Error() string {
	switch e.status {
	case 401:
		return "SentinelOne refused the API token."
	case 403:
		return "The SentinelOne API token is not allowed to."
	case 404:
		return "This SentinelOne console does not offer it."
	}
	return fmt.Sprintf("SentinelOne answered %d to %s.", e.status, e.path)
}

func (r *S1Reader) get(ctx context.Context, path string, q url.Values, out any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, r.base+path+"?"+q.Encode(), nil)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "ApiToken "+r.token)
	req.Header.Set("Accept", "application/json")
	resp, err := r.http.Do(req)
	if err != nil {
		log.Printf("s1: %s: %s", path, shortError(err))
		return errors.New("SentinelOne could not be reached.")
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 48<<20))
	if err != nil {
		return fmt.Errorf("SentinelOne cut the answer short: %w", err)
	}
	if resp.StatusCode != http.StatusOK {
		return &s1Error{resp.StatusCode, path}
	}
	return json.Unmarshal(body, out)
}

// pages walks a cursor-paged list. It reports whether it stopped at the cap.
func (r *S1Reader) pages(ctx context.Context, path string, q url.Values, each func(json.RawMessage) error) (bool, error) {
	for page := 0; page < s1MaxPages; page++ {
		var out struct {
			Data       json.RawMessage `json:"data"`
			Pagination struct {
				NextCursor *string `json:"nextCursor"`
			} `json:"pagination"`
		}
		if err := r.get(ctx, path, q, &out); err != nil {
			return false, err
		}
		if err := each(out.Data); err != nil {
			return false, err
		}
		if out.Pagination.NextCursor == nil || *out.Pagination.NextCursor == "" {
			return false, nil
		}
		q.Set("cursor", *out.Pagination.NextCursor)
	}
	return true, nil
}

// --- Machines ---------------------------------------------------------------

type rawAgent struct {
	ID                   string   `json:"id"`
	ComputerName         string   `json:"computerName"`
	LastLoggedInUserName string   `json:"lastLoggedInUserName"`
	OSName               string   `json:"osName"`
	OSType               string   `json:"osType"`
	MachineType          string   `json:"machineType"`
	ModelName            string   `json:"modelName"`
	SerialNumber         string   `json:"serialNumber"`
	AgentVersion         string   `json:"agentVersion"`
	IsActive             bool     `json:"isActive"`
	IsUpToDate           bool     `json:"isUpToDate"`
	IsDecommissioned     bool     `json:"isDecommissioned"`
	IsUninstalled        bool     `json:"isUninstalled"`
	Infected             bool     `json:"infected"`
	ActiveThreats        int      `json:"activeThreats"`
	LastActiveDate       string   `json:"lastActiveDate"`
	ScanFinishedAt       string   `json:"scanFinishedAt"`
	UserActionsNeeded    []string `json:"userActionsNeeded"`
	FirewallEnabled      *bool    `json:"firewallEnabled"`
	NetworkStatus        string   `json:"networkStatus"`
	LastIPToMgmt         string   `json:"lastIpToMgmt"`
	ExternalIP           string   `json:"externalIp"`
}

func (a rawAgent) machine() Machine {
	m := Machine{
		ID: a.ID, Name: a.ComputerName, User: a.LastLoggedInUserName,
		OS: a.OSName, OSType: a.OSType, Type: a.MachineType,
		Model: a.ModelName, Serial: a.SerialNumber, Version: a.AgentVersion,
		Online: a.IsActive, UpToDate: a.IsUpToDate, Infected: a.Infected,
		Threats: a.ActiveThreats, LastSeen: millis(a.LastActiveDate),
		ScannedAt: millis(a.ScanFinishedAt), Firewall: a.FirewallEnabled,
		Isolated: a.NetworkStatus == "disconnected" || a.NetworkStatus == "disconnecting",
		LocalIP:  a.LastIPToMgmt, ExternalIP: a.ExternalIP,
	}
	for _, need := range a.UserActionsNeeded {
		if strings.Contains(need, "reboot") {
			m.Reboot = true
		}
	}
	return m
}

func (r *S1Reader) readMachines(ctx context.Context) {
	var list []Machine
	_, err := r.pages(ctx, "/web/api/v2.1/agents", url.Values{"limit": {strconv.Itoa(s1PageSize)}},
		func(data json.RawMessage) error {
			var agents []rawAgent
			if err := json.Unmarshal(data, &agents); err != nil {
				return err
			}
			for _, a := range agents {
				if !a.IsDecommissioned && !a.IsUninstalled {
					list = append(list, a.machine())
				}
			}
			return nil
		})
	r.mu.Lock()
	if err != nil {
		r.machineErr = err.Error()
		log.Printf("s1: machines: %v", err)
	} else {
		r.machines, r.machinesAt, r.machineErr = list, time.Now(), ""
	}
	r.mu.Unlock()
	r.notify()
}

// --- Threat history ---------------------------------------------------------

type rawThreat struct {
	ID   string `json:"id"`
	Info struct {
		ThreatName       string   `json:"threatName"`
		Classification   string   `json:"classification"`
		AnalystVerdict   string   `json:"analystVerdict"`
		IncidentStatus   string   `json:"incidentStatus"`
		MitigationStatus string   `json:"mitigationStatus"`
		Engines          []string `json:"engines"`
		CreatedAt        string   `json:"createdAt"`
		IdentifiedAt     string   `json:"identifiedAt"`
		RebootRequired   bool     `json:"rebootRequired"`
	} `json:"threatInfo"`
	Actions []struct {
		Action string `json:"action"`
		Status string `json:"status"`
	} `json:"mitigationStatus"`
	Agent struct {
		ID       string `json:"agentId"`
		Name     string `json:"agentComputerName"`
		Infected bool   `json:"agentInfected"`
	} `json:"agentRealtimeInfo"`
}

func (r rawThreat) threat() Threat {
	failed := false
	for _, a := range r.Actions {
		if a.Status == "failed" {
			failed = true
		}
	}
	t := Threat{
		ID: r.ID, Name: r.Info.ThreatName, Kind: r.Info.Classification,
		Engines: r.Info.Engines, Machine: r.Agent.Name, MachineID: r.Agent.ID,
		At: millis(r.Info.CreatedAt), Open: r.Info.IncidentStatus != "resolved",
		Reboot: r.Info.RebootRequired, Infected: r.Agent.Infected,
	}
	t.State = threatState(r.Info.IncidentStatus, r.Info.MitigationStatus, r.Info.AnalystVerdict, failed)
	return t
}

// threatState puts a threat in exactly one of five buckets, the same way the
// current dashboard does, plus "failed" for a clean-up that did not work.
func threatState(status, mitigation, verdict string, failed bool) string {
	benign := mitigation == "marked_as_benign" || verdict == "false_positive"
	switch {
	case benign:
		return "benign"
	case status == "resolved":
		return "contained"
	case failed && mitigation != "mitigated":
		return "failed"
	case status == "in_progress":
		return "working"
	case mitigation != "mitigated":
		return "active"
	}
	return "contained"
}

func (r *S1Reader) readThreats(ctx context.Context) {
	from := time.Now().UTC().AddDate(0, 0, -historyDays)
	q := url.Values{
		"limit":          {strconv.Itoa(s1PageSize)},
		"sortBy":         {"createdAt"},
		"sortOrder":      {"desc"},
		"createdAt__gte": {from.Format("2006-01-02T15:04:05.000000Z")},
	}
	var list []Threat
	_, err := r.pages(ctx, "/web/api/v2.1/threats", q, func(data json.RawMessage) error {
		var raw []rawThreat
		if err := json.Unmarshal(data, &raw); err != nil {
			return err
		}
		for _, t := range raw {
			list = append(list, t.threat())
		}
		return nil
	})
	r.mu.Lock()
	if err != nil {
		r.threatErr = err.Error()
		log.Printf("s1: threat history: %v", err)
	} else {
		r.threats, r.threatsAt, r.threatErr = list, time.Now(), ""
	}
	r.mu.Unlock()
	r.notify()
}

// --- Vulnerabilities ----------------------------------------------------------

// The row fields are decoded leniently: this API is documented only through
// third-party connectors, and a renamed field should cost a column, not the
// page.

// VulnApp is one application and what is wrong with it.
type VulnApp struct {
	Name     string `json:"name"`
	Vendor   string `json:"vendor,omitempty"`
	Critical int    `json:"critical"`
	High     int    `json:"high"`
	Medium   int    `json:"medium"`
	Low      int    `json:"low"`
	Exploit  bool   `json:"exploit,omitempty"`
	Machines int    `json:"machines"`
	// Clears is how many computers have no critical vulnerability left once
	// this application and every one above it in the list is updated.
	Clears int      `json:"clears"`
	CVEs   []string `json:"cves"`

	on map[string]bool
}

// VulnCVE is one known vulnerability.
type VulnCVE struct {
	ID        string `json:"id"`
	Severity  string `json:"severity"`
	Score     string `json:"score,omitempty"`
	App       string `json:"app"`
	Machines  int    `json:"machines"`
	Exploit   bool   `json:"exploit,omitempty"`
	Published int64  `json:"published,omitempty"`

	on map[string]bool
}

// SevCount is one severity's totals.
type SevCount struct {
	Name     string `json:"name"`
	CVEs     int    `json:"cves"`
	Machines int    `json:"machines"`
}

// VulnIndex is the whole rollup.
type VulnIndex struct {
	CVEs      int        `json:"cves"`
	Machines  int        `json:"machines"`
	Truncated bool       `json:"truncated,omitempty"`
	Severity  []SevCount `json:"severity"`
	Apps      []VulnApp  `json:"apps"`
	List      []VulnCVE  `json:"list"`

	// perMachine is machine name -> severity -> distinct CVEs.
	perMachine map[string]map[string]map[string]bool
	// machineApps is machine name -> application -> distinct critical or high CVEs.
	machineApps map[string]map[string]int
}

var severities = []string{"critical", "high", "medium", "low"}

type vulnRow struct {
	cve, severity, score, app, vendor, machine string
	published                                  int64
	exploit                                    bool
}

func loose(m map[string]json.RawMessage, keys ...string) string {
	for _, k := range keys {
		raw := m[k]
		if len(raw) == 0 || string(raw) == "null" {
			continue
		}
		var s string
		if json.Unmarshal(raw, &s) == nil {
			if s = strings.TrimSpace(s); s != "" {
				return s
			}
			continue
		}
		var f float64
		if json.Unmarshal(raw, &f) == nil {
			return strconv.FormatFloat(f, 'f', -1, 64)
		}
	}
	return ""
}

// readRow returns false for a row with no CVE, or one someone already dealt with.
func readRow(m map[string]json.RawMessage) (vulnRow, bool) {
	row := vulnRow{
		cve:       strings.ToUpper(loose(m, "cveId", "cve")),
		severity:  strings.ToLower(loose(m, "severity")),
		score:     loose(m, "nvdBaseScore", "baseScore", "riskScore"),
		app:       loose(m, "applicationName", "application", "name"),
		vendor:    loose(m, "applicationVendor", "vendor"),
		machine:   loose(m, "endpointName", "computerName", "endpointId"),
		published: millis(loose(m, "publishedDate", "publishedAt")),
	}
	maturity := strings.ToLower(loose(m, "exploitCodeMaturity"))
	row.exploit = maturity == "high" || strings.HasPrefix(maturity, "functional") || strings.HasPrefix(maturity, "proof")
	status := strings.ToLower(loose(m, "status") + " " + loose(m, "mitigationStatus"))
	for _, done := range []string{"resolved", "patched", "fixed", "false positive", "false_positive", "accepted"} {
		if strings.Contains(status, done) && !strings.Contains(status, "unresolved") {
			return row, false
		}
	}
	if row.severity == "" || row.severity == "none" {
		row.severity = severityFromScore(row.score)
	}
	return row, row.cve != ""
}

func severityFromScore(score string) string {
	f, err := strconv.ParseFloat(score, 64)
	switch {
	case err != nil || f <= 0:
		return ""
	case f >= 9:
		return "critical"
	case f >= 7:
		return "high"
	case f >= 4:
		return "medium"
	}
	return "low"
}

type vulnBuilder struct {
	apps    map[string]*VulnApp
	appCVE  map[string]map[string]string // app -> cve -> severity
	cves    map[string]*VulnCVE
	sevOn   map[string]map[string]bool
	all     map[string]bool
	machine map[string]map[string]map[string]bool
	appsOn  map[string]map[string]map[string]bool // machine -> app -> cve
}

func newVulnBuilder() *vulnBuilder {
	return &vulnBuilder{
		apps: map[string]*VulnApp{}, appCVE: map[string]map[string]string{},
		cves: map[string]*VulnCVE{}, sevOn: map[string]map[string]bool{},
		all: map[string]bool{}, machine: map[string]map[string]map[string]bool{},
		appsOn: map[string]map[string]map[string]bool{},
	}
}

func (b *vulnBuilder) add(row vulnRow) {
	c := b.cves[row.cve]
	if c == nil {
		c = &VulnCVE{ID: row.cve, Severity: row.severity, Score: row.score, App: row.app, Published: row.published, on: map[string]bool{}}
		b.cves[row.cve] = c
	}
	c.Exploit = c.Exploit || row.exploit
	a := b.apps[row.app]
	if a == nil {
		a = &VulnApp{Name: row.app, Vendor: row.vendor, on: map[string]bool{}}
		b.apps[row.app] = a
		b.appCVE[row.app] = map[string]string{}
	}
	a.Exploit = a.Exploit || row.exploit
	b.appCVE[row.app][row.cve] = c.Severity
	if row.machine == "" {
		return
	}
	c.on[row.machine], a.on[row.machine], b.all[row.machine] = true, true, true
	if b.sevOn[c.Severity] == nil {
		b.sevOn[c.Severity] = map[string]bool{}
	}
	b.sevOn[c.Severity][row.machine] = true
	m := b.machine[row.machine]
	if m == nil {
		m = map[string]map[string]bool{}
		b.machine[row.machine] = m
	}
	if m[c.Severity] == nil {
		m[c.Severity] = map[string]bool{}
	}
	m[c.Severity][row.cve] = true
	if c.Severity == "critical" || c.Severity == "high" {
		if b.appsOn[row.machine] == nil {
			b.appsOn[row.machine] = map[string]map[string]bool{}
		}
		if b.appsOn[row.machine][row.app] == nil {
			b.appsOn[row.machine][row.app] = map[string]bool{}
		}
		b.appsOn[row.machine][row.app][row.cve] = true
	}
}

func sevRank(s string) int {
	for i, name := range severities {
		if s == name {
			return i
		}
	}
	return len(severities)
}

func (b *vulnBuilder) finish(truncated bool) *VulnIndex {
	v := &VulnIndex{CVEs: len(b.cves), Machines: len(b.all), Truncated: truncated,
		perMachine: b.machine, machineApps: map[string]map[string]int{}}
	perSev := map[string]int{}
	for _, c := range b.cves {
		c.Machines = len(c.on)
		perSev[c.Severity]++
		v.List = append(v.List, *c)
	}
	for _, s := range severities {
		v.Severity = append(v.Severity, SevCount{Name: s, CVEs: perSev[s], Machines: len(b.sevOn[s])})
	}
	sort.Slice(v.List, func(i, j int) bool {
		x, y := v.List[i], v.List[j]
		if a, b := sevRank(x.Severity), sevRank(y.Severity); a != b {
			return a < b
		}
		if x.Machines != y.Machines {
			return x.Machines > y.Machines
		}
		return x.ID > y.ID
	})
	for name, a := range b.apps {
		a.Machines = len(a.on)
		for cve, sev := range b.appCVE[name] {
			a.CVEs = append(a.CVEs, cve)
			switch sev {
			case "critical":
				a.Critical++
			case "high":
				a.High++
			case "medium":
				a.Medium++
			default:
				a.Low++
			}
		}
		sort.Slice(a.CVEs, func(i, j int) bool {
			x, y := b.cves[a.CVEs[i]], b.cves[a.CVEs[j]]
			if p, q := sevRank(x.Severity), sevRank(y.Severity); p != q {
				return p < q
			}
			return x.ID > y.ID
		})
		v.Apps = append(v.Apps, *a)
	}
	// What to patch first: the machines one update makes safe, critical before
	// high, widest first.
	sort.Slice(v.Apps, func(i, j int) bool {
		x, y := v.Apps[i], v.Apps[j]
		if (x.Critical > 0) != (y.Critical > 0) {
			return x.Critical > 0
		}
		if (x.High > 0) != (y.High > 0) {
			return x.High > 0
		}
		if x.Machines != y.Machines {
			return x.Machines > y.Machines
		}
		return x.Name < y.Name
	})
	b.countCleared(v.Apps)
	for machine, apps := range b.appsOn {
		v.machineApps[machine] = map[string]int{}
		for app, cves := range apps {
			v.machineApps[machine][app] = len(cves)
		}
	}
	return v
}

// countCleared walks the list in order, "updating" one application at a time.
func (b *vulnBuilder) countCleared(apps []VulnApp) {
	left := map[string]int{} // machine -> applications with a critical problem
	critical := map[string][]string{}
	for machine, on := range b.appsOn {
		for app, cves := range on {
			for cve := range cves {
				if b.cves[cve].Severity == "critical" {
					left[machine]++
					critical[app] = append(critical[app], machine)
					break
				}
			}
		}
	}
	cleared := 0
	for i := range apps {
		for _, machine := range critical[apps[i].Name] {
			if left[machine]--; left[machine] == 0 {
				cleared++
			}
		}
		apps[i].Clears = cleared
	}
}

func (r *S1Reader) readVulns(ctx context.Context) {
	r.mu.Lock()
	r.vulnBusy = true
	r.mu.Unlock()
	b := newVulnBuilder()
	truncated, err := r.pages(ctx, "/web/api/v2.1/application-management/risks",
		url.Values{"limit": {strconv.Itoa(s1VulnPageSize)}}, func(data json.RawMessage) error {
			var rows []map[string]json.RawMessage
			if err := json.Unmarshal(data, &rows); err != nil {
				return err
			}
			for _, m := range rows {
				if row, ok := readRow(m); ok {
					b.add(row)
				}
			}
			return nil
		})
	r.mu.Lock()
	r.vulnBusy = false
	if err != nil {
		r.vulnErr = err.Error()
		log.Printf("s1: vulnerabilities: %v", err)
	} else {
		r.vulns, r.vulnsAt, r.vulnErr = b.finish(truncated), time.Now(), ""
	}
	r.mu.Unlock()
	r.notify()
}

// millis parses an RFC 3339 time, returning 0 for anything else.
func millis(s string) int64 {
	if s == "" {
		return 0
	}
	t, err := time.Parse(time.RFC3339Nano, s)
	if err != nil {
		return 0
	}
	return t.UnixMilli()
}
