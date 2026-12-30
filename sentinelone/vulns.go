package sentinelone

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/TwiN/logr"
)

// Vulnerabilities: the console's Application Risk data (known CVEs in
// software installed on agents), rolled up for the wall.
//
// /application-management/risks returns one row per CVE, per application,
// per endpoint. Its query parameters are NOT verified against this tenant and
// this API answers 400 to any parameter it does not know, so only `limit` and
// `cursor` are sent, the two every paged v2.1 list takes. Severity and the
// rest are worked out here from the rows. If the call fails (no licence, a
// token without the scope, a 400), the panel says unavailable and nothing else
// on the page is affected.
//
// It runs on its own loop, every vulnInterval: the data changes when agents
// rescan, not by the minute, and it is the largest read the poller makes.

const (
	vulnPath      = "/web/api/v2.1/application-management/risks"
	vulnInterval  = 30 * time.Minute
	vulnPageSize  = 500 // documented max is 1000; the threats list breaks at 1000
	vulnMaxPages  = 60  // 30,000 rows, enough for ~1,000 agents
	vulnTopN      = 8
	vulnTimeout   = 10 * time.Minute
	severityOther = "Other"
)

// SeverityOrder is the display order.
var SeverityOrder = []string{"Critical", "High", "Medium", "Low"}

// SeverityCount is one severity's distinct CVEs and the machines exposed.
type SeverityCount struct {
	Name     string `json:"name"`
	CVEs     int    `json:"cves"`
	Machines int    `json:"machines"`
}

// VulnApp is an application ranked by how many machines carry a critical or
// high CVE in it.
type VulnApp struct {
	Name     string `json:"name"`
	Critical int    `json:"critical"` // distinct critical CVEs
	High     int    `json:"high"`     // distinct high CVEs
	Machines int    `json:"machines"` // machines with a critical or high CVE in it
}

// VulnCVE is one CVE ranked by machines exposed.
type VulnCVE struct {
	ID       string `json:"id"`
	Severity string `json:"severity"`
	App      string `json:"app"`
	Machines int    `json:"machines"`
	Score    string `json:"score,omitempty"`
}

// Vulns is the panel's whole state.
type Vulns struct {
	Available bool            `json:"available"`
	Error     string          `json:"error,omitempty"`
	UpdatedAt string          `json:"updatedAt,omitempty"`
	CheckedAt string          `json:"checkedAt,omitempty"`
	Rows      int             `json:"rows"`                // exposure rows read
	Truncated bool            `json:"truncated,omitempty"` // stopped at vulnMaxPages
	CVEs      int             `json:"cves"`                // distinct open CVEs
	Machines  int             `json:"machines"`            // machines with any open CVE
	Severity  []SeverityCount `json:"severity"`
	TopApps   []VulnApp       `json:"topApps"`
	TopCVEs   []VulnCVE       `json:"topCves"`
}

// vulnRow is the part of a row this code reads. Every field is decoded
// leniently: the schema is known only from third-party table docs.
type vulnRow struct {
	CVE, Severity, App, Version, Endpoint, Score, Status, Mitigation string
}

func lenientString(raw json.RawMessage) string {
	if len(raw) == 0 || string(raw) == "null" {
		return ""
	}
	var s string
	if json.Unmarshal(raw, &s) == nil {
		return strings.TrimSpace(s)
	}
	var f float64
	if json.Unmarshal(raw, &f) == nil {
		return strconv.FormatFloat(f, 'f', -1, 64)
	}
	// An object such as {"value": "HIGH"} or {"name": "..."}: take the first
	// string inside it.
	var m map[string]json.RawMessage
	if json.Unmarshal(raw, &m) == nil {
		for _, k := range []string{"value", "name", "label", "severity"} {
			if v := lenientString(m[k]); v != "" {
				return v
			}
		}
	}
	return ""
}

func pick(m map[string]json.RawMessage, keys ...string) string {
	for _, k := range keys {
		if v := lenientString(m[k]); v != "" {
			return v
		}
	}
	return ""
}

func parseVulnRow(m map[string]json.RawMessage) vulnRow {
	return vulnRow{
		CVE:        strings.ToUpper(pick(m, "cveId", "cve_id", "cve")),
		Severity:   pick(m, "severity", "cveSeverity"),
		App:        pick(m, "applicationName", "application", "name"),
		Version:    pick(m, "applicationVersion", "version"),
		Endpoint:   pick(m, "endpointName", "endpointId", "agentId", "computerName"),
		Score:      pick(m, "nvdBaseScore", "baseScore", "riskScore"),
		Status:     strings.ToLower(pick(m, "status")),
		Mitigation: strings.ToLower(pick(m, "mitigationStatus")),
	}
}

// severityOf normalises the console's severity, falling back to the CVSS
// score when the severity is missing.
func severityOf(r vulnRow) string {
	switch strings.ToLower(r.Severity) {
	case "critical":
		return "Critical"
	case "high":
		return "High"
	case "medium", "moderate":
		return "Medium"
	case "low":
		return "Low"
	}
	if f, err := strconv.ParseFloat(r.Score, 64); err == nil && f > 0 {
		switch {
		case f >= 9:
			return "Critical"
		case f >= 7:
			return "High"
		case f >= 4:
			return "Medium"
		default:
			return "Low"
		}
	}
	return severityOther
}

// closed reports a row someone has already dealt with: patched, resolved, or
// marked. The exact values are not documented, so this matches on words.
func closed(r vulnRow) bool {
	for _, w := range []string{"resolved", "patched", "fixed", "closed", "false positive", "false_positive", "accepted"} {
		if strings.Contains(r.Status, w) {
			return true
		}
	}
	m := r.Mitigation
	return m != "" && strings.Contains(m, "mitigated") && !strings.Contains(m, "not")
}

// summariseVulns rolls exposure rows up for the panel.
func summariseVulns(rows []vulnRow) Vulns {
	type cveAgg struct {
		sev, app, score string
		machines        map[string]bool
	}
	type appAgg struct {
		crit, high map[string]bool
		machines   map[string]bool
	}
	cves := map[string]*cveAgg{}
	apps := map[string]*appAgg{}
	sevCVEs := map[string]map[string]bool{}
	sevMachines := map[string]map[string]bool{}
	allMachines := map[string]bool{}
	for _, r := range rows {
		if r.CVE == "" || closed(r) {
			continue
		}
		sev := severityOf(r)
		c := cves[r.CVE]
		if c == nil {
			c = &cveAgg{sev: sev, app: r.App, score: r.Score, machines: map[string]bool{}}
			cves[r.CVE] = c
		}
		if r.Endpoint != "" {
			c.machines[r.Endpoint] = true
			allMachines[r.Endpoint] = true
		}
		if sevCVEs[sev] == nil {
			sevCVEs[sev], sevMachines[sev] = map[string]bool{}, map[string]bool{}
		}
		sevCVEs[sev][r.CVE] = true
		if r.Endpoint != "" {
			sevMachines[sev][r.Endpoint] = true
		}
		if (sev == "Critical" || sev == "High") && r.App != "" {
			a := apps[r.App]
			if a == nil {
				a = &appAgg{crit: map[string]bool{}, high: map[string]bool{}, machines: map[string]bool{}}
				apps[r.App] = a
			}
			if sev == "Critical" {
				a.crit[r.CVE] = true
			} else {
				a.high[r.CVE] = true
			}
			if r.Endpoint != "" {
				a.machines[r.Endpoint] = true
			}
		}
	}
	v := Vulns{CVEs: len(cves), Machines: len(allMachines)}
	for _, s := range SeverityOrder {
		v.Severity = append(v.Severity, SeverityCount{Name: s, CVEs: len(sevCVEs[s]), Machines: len(sevMachines[s])})
	}
	for name, a := range apps {
		v.TopApps = append(v.TopApps, VulnApp{Name: name, Critical: len(a.crit), High: len(a.high), Machines: len(a.machines)})
	}
	sort.Slice(v.TopApps, func(i, j int) bool {
		x, y := v.TopApps[i], v.TopApps[j]
		if x.Machines != y.Machines {
			return x.Machines > y.Machines
		}
		if x.Critical != y.Critical {
			return x.Critical > y.Critical
		}
		return x.Name < y.Name
	})
	if len(v.TopApps) > vulnTopN {
		v.TopApps = v.TopApps[:vulnTopN]
	}
	rank := map[string]int{"Critical": 0, "High": 1, "Medium": 2, "Low": 3, severityOther: 4}
	for id, c := range cves {
		v.TopCVEs = append(v.TopCVEs, VulnCVE{ID: id, Severity: c.sev, App: c.app, Machines: len(c.machines), Score: c.score})
	}
	sort.Slice(v.TopCVEs, func(i, j int) bool {
		x, y := v.TopCVEs[i], v.TopCVEs[j]
		if rank[x.Severity] != rank[y.Severity] {
			return rank[x.Severity] < rank[y.Severity]
		}
		if x.Machines != y.Machines {
			return x.Machines > y.Machines
		}
		return x.ID < y.ID
	})
	if len(v.TopCVEs) > vulnTopN {
		v.TopCVEs = v.TopCVEs[:vulnTopN]
	}
	return v
}

// fetchVulnRows pages the risks list. It returns what it read, whether it
// stopped at the page cap, and the first error.
func (c *client) fetchVulnRows(ctx context.Context) ([]vulnRow, bool, error) {
	var rows []vulnRow
	cursor := ""
	for page := 0; page < vulnMaxPages; page++ {
		q := url.Values{"limit": {strconv.Itoa(vulnPageSize)}}
		if cursor != "" {
			q.Set("cursor", cursor)
		}
		var out struct {
			Data       []map[string]json.RawMessage `json:"data"`
			Pagination struct {
				NextCursor *string `json:"nextCursor"`
			} `json:"pagination"`
		}
		if err := c.get(ctx, vulnPath, q, &out); err != nil {
			return rows, false, err
		}
		for _, m := range out.Data {
			rows = append(rows, parseVulnRow(m))
		}
		if out.Pagination.NextCursor == nil || *out.Pagination.NextCursor == "" || len(out.Data) == 0 {
			return rows, false, nil
		}
		cursor = *out.Pagination.NextCursor
	}
	return rows, true, nil
}

// vulnTick is one run of the vulnerability loop.
func (p *poller) vulnTick(ctx context.Context) {
	ctx, cancel := context.WithTimeout(ctx, vulnTimeout)
	defer cancel()
	rows, truncated, err := p.cl.fetchVulnRows(ctx)
	now := p.now().UTC().Format(time.RFC3339)

	p.mu.Lock()
	defer p.mu.Unlock()
	if err != nil {
		// Keep the last good summary; say why it is not fresh.
		p.vulns.Error = vulnError(err)
		p.vulns.CheckedAt = now
		logr.Warnf("[s1.vulns] could not read application risks: %s", err.Error())
	} else {
		v := summariseVulns(rows)
		v.Available, v.Rows, v.Truncated = true, len(rows), truncated
		v.UpdatedAt, v.CheckedAt = now, now
		p.vulns = v
	}
	p.publish(p.buildLocked())
}

// vulnError turns the common refusals into a sentence.
func vulnError(err error) string {
	if he, ok := err.(*httpError); ok {
		switch he.Status {
		case 401, 403:
			return "The API token cannot read vulnerability data (needs Application Risk access)."
		case 404:
			return "This console has no vulnerability data (Application Risk is not enabled)."
		case 400:
			return fmt.Sprintf("The console refused the vulnerability query: %s", he.Body)
		}
	}
	return err.Error()
}
