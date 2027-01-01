package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestThreatState(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name, status, mitigation, verdict string
		failed                            bool
		want                              string
	}{
		{"stopped, waiting to be closed", "unresolved", "mitigated", "undefined", false, "contained"},
		{"still running", "unresolved", "not_mitigated", "undefined", false, "active"},
		{"clean-up failed", "unresolved", "not_mitigated", "undefined", true, "failed"},
		{"an early failure, mitigated since", "unresolved", "mitigated", "undefined", true, "contained"},
		{"someone is on it", "in_progress", "not_mitigated", "undefined", false, "working"},
		{"closed without mitigation", "resolved", "not_mitigated", "true_positive", false, "contained"},
		{"a false alarm", "unresolved", "not_mitigated", "false_positive", false, "benign"},
		{"marked harmless", "unresolved", "marked_as_benign", "undefined", false, "benign"},
	} {
		if got := threatState(tc.status, tc.mitigation, tc.verdict, tc.failed); got != tc.want {
			t.Errorf("%s: got %s, want %s", tc.name, got, tc.want)
		}
	}
}

func row(t *testing.T, s string) map[string]json.RawMessage {
	t.Helper()
	var m map[string]json.RawMessage
	if err := json.Unmarshal([]byte(s), &m); err != nil {
		t.Fatal(err)
	}
	return m
}

func TestReadRow(t *testing.T) {
	t.Parallel()
	r, ok := readRow(row(t, `{"cveId":"cve-2026-1","severity":"CRITICAL","applicationName":"Chrome","endpointName":"A-1","exploitCodeMaturity":"Functional"}`))
	if !ok || r.cve != "CVE-2026-1" || r.severity != "critical" || !r.exploit || r.machine != "A-1" {
		t.Errorf("got %+v %v", r, ok)
	}
	// Other names for the same fields, a number for a score, and no severity.
	r, ok = readRow(row(t, `{"cve":"CVE-2026-2","baseScore":7.8,"application":"Zoom","computerName":"A-2","severity":null}`))
	if !ok || r.severity != "high" || r.app != "Zoom" || r.machine != "A-2" {
		t.Errorf("got %+v %v", r, ok)
	}
	for _, s := range []string{`{"severity":"HIGH"}`, `{"cveId":"CVE-1","status":"Patched"}`, `{"cveId":"CVE-1","mitigationStatus":"resolved"}`} {
		if _, ok := readRow(row(t, s)); ok {
			t.Errorf("%s should be skipped", s)
		}
	}
	if _, ok := readRow(row(t, `{"cveId":"CVE-1","status":"Unresolved"}`)); !ok {
		t.Error("unresolved is not resolved")
	}
}

func TestVulnerabilitiesAddUp(t *testing.T) {
	t.Parallel()
	b := newVulnBuilder()
	add := func(cve, sev, app, machine string) {
		b.add(vulnRow{cve: cve, severity: sev, app: app, machine: machine})
	}
	add("C1", "critical", "Chrome", "A")
	add("C1", "critical", "Chrome", "B")
	add("C1", "critical", "Chrome", "B") // the same row twice
	add("C1", "critical", "Chrome", "D")
	add("C2", "critical", "Reader", "B")
	add("C2", "critical", "Reader", "C")
	add("H1", "high", "Zoom", "A")
	add("M1", "medium", "7-Zip", "E")
	v := b.finish(false)

	if v.CVEs != 4 || v.Machines != 5 {
		t.Errorf("%d CVEs on %d machines", v.CVEs, v.Machines)
	}
	if s := v.Severity[0]; s.Name != "critical" || s.CVEs != 2 || s.Machines != 4 {
		t.Errorf("critical is %+v", s)
	}
	var order []string
	for _, a := range v.Apps {
		order = append(order, fmt.Sprintf("%s:%d:%d", a.Name, a.Machines, a.Clears))
	}
	// Updating Chrome clears A and D. B still has Reader, so Reader clears B and C.
	if got := strings.Join(order, " "); got != "Chrome:3:2 Reader:2:4 Zoom:1:4 7-Zip:1:4" {
		t.Errorf("order is %s", got)
	}
}

// console is a stand-in for SentinelOne that is as strict as the real one.
func console(t *testing.T, allowed map[string]string, pages map[string][]string) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			t.Errorf("sent a %s", r.Method)
		}
		if r.Header.Get("Authorization") != "ApiToken secret" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		for k := range r.URL.Query() {
			if !strings.Contains(" "+allowed[r.URL.Path]+" ", " "+k+" ") {
				t.Errorf("%s was sent the unproven parameter %q", r.URL.Path, k)
				w.WriteHeader(http.StatusBadRequest)
				return
			}
		}
		list, ok := pages[r.URL.Path]
		if !ok {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		n, next := 0, "null"
		if r.URL.Query().Get("cursor") == "two" {
			n = 1
		}
		if n+1 < len(list) {
			next = `"two"`
		}
		fmt.Fprintf(w, `{"data":%s,"pagination":{"nextCursor":%s}}`, list[n], next)
	}))
}

func TestReadersFollowPagesAndSendOnlyProvenParameters(t *testing.T) {
	t.Parallel()
	const agents, threats, risks = "/web/api/v2.1/agents", "/web/api/v2.1/threats", "/web/api/v2.1/application-management/risks"
	srv := console(t,
		map[string]string{agents: "limit cursor", threats: "limit cursor sortBy sortOrder createdAt__gte", risks: "limit cursor"},
		map[string][]string{
			agents: {
				`[{"id":"1","computerName":"A-1","isActive":true,"isUpToDate":true,"userActionsNeeded":["reboot_needed"]}]`,
				`[{"id":"2","computerName":"A-2","lastActiveDate":"2026-12-01T00:00:00Z"},{"id":"3","computerName":"GONE","isDecommissioned":true}]`,
			},
			threats: {`[{"id":"9","threatInfo":{"threatName":"x.exe","incidentStatus":"unresolved","mitigationStatus":"not_mitigated","createdAt":"2026-12-14T00:00:00Z"},"agentRealtimeInfo":{"agentId":"1","agentComputerName":"A-1"}}]`},
			risks:   {`[{"cveId":"CVE-1","severity":"CRITICAL","applicationName":"Chrome","endpointName":"A-1"}]`, `[{"cveId":"CVE-2","severity":"HIGH","applicationName":"Zoom","endpointName":"A-2"}]`},
		})
	defer srv.Close()
	told := 0
	r := newS1Reader(Config{S1URL: srv.URL, S1Token: "secret"}, func() { told++ })
	ctx := context.Background()
	r.readMachines(ctx)
	r.readThreats(ctx)
	r.readVulns(ctx)
	if r.machineErr+r.threatErr+r.vulnErr != "" {
		t.Fatalf("errors: %q %q %q", r.machineErr, r.threatErr, r.vulnErr)
	}
	if len(r.machines) != 2 || !r.machines[0].Reboot || r.machines[1].LastSeen == 0 {
		t.Errorf("machines are %+v", r.machines)
	}
	if len(r.threats) != 1 || r.threats[0].State != "active" {
		t.Errorf("threats are %+v", r.threats)
	}
	if r.vulns == nil || r.vulns.CVEs != 2 {
		t.Errorf("vulnerabilities are %+v", r.vulns)
	}
	if told != 3 {
		t.Errorf("announced %d changes, want 3", told)
	}
}

// A refused vulnerability list must not take the rest of the page with it, and
// a bad read must not throw away the last good one.
func TestARefusedReadKeepsTheLastGoodOne(t *testing.T) {
	t.Parallel()
	srv := console(t, map[string]string{"/web/api/v2.1/agents": "limit"}, map[string][]string{})
	defer srv.Close()
	r := newS1Reader(Config{S1URL: srv.URL, S1Token: "secret"}, func() {})
	r.machines, r.machinesAt = []Machine{{Name: "A-1"}}, time.Now()
	r.readMachines(context.Background())
	if r.machineErr == "" || len(r.machines) != 1 {
		t.Fatalf("error %q, %d machines", r.machineErr, len(r.machines))
	}
	if strings.Contains(r.machineErr, "secret") {
		t.Fatal("the token is in the error")
	}
}
