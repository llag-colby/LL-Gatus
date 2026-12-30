package sentinelone

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"testing"
)

func vrow(cve, sev, app, endpoint string) map[string]any {
	return map[string]any{"cveId": cve, "severity": sev, "applicationName": app, "endpointName": endpoint, "status": "Detected"}
}

func TestVulnTickPagesAndSummarises(t *testing.T) {
	h := newHarness(t)
	var rows []map[string]any
	// 600 rows forces a second page at vulnPageSize=500.
	for i := 0; i < 600; i++ {
		rows = append(rows, vrow("CVE-2026-0001", "CRITICAL", "Google Chrome", fmt.Sprintf("PC%03d", i)))
	}
	rows = append(rows,
		vrow("cve-2026-0002", "High", "7-Zip", "PC001"),
		vrow("CVE-2026-0002", "HIGH", "7-Zip", "PC002"),
		vrow("CVE-2026-0003", "", "Zoom", "PC003"), // severity from the score below
		map[string]any{"cveId": "CVE-2026-0009", "severity": "CRITICAL", "applicationName": "Old", "endpointName": "PC9", "status": "Resolved"},
	)
	rows[len(rows)-2]["nvdBaseScore"] = 5.4 // a number, not a string
	h.fake.with(func(f *fakeS1) { f.vulnRows = rows })

	h.p.vulnTick(context.Background())
	v := h.last.Vulns
	if !v.Available || v.Error != "" {
		t.Fatalf("want available, got %+v", v)
	}
	if v.Rows != len(rows) || v.CVEs != 3 {
		t.Fatalf("rows=%d cves=%d (resolved row must not count)", v.Rows, v.CVEs)
	}
	sev := map[string]SeverityCount{}
	for _, s := range v.Severity {
		sev[s.Name] = s
	}
	if sev["Critical"].CVEs != 1 || sev["Critical"].Machines != 600 || sev["High"].CVEs != 1 || sev["High"].Machines != 2 || sev["Medium"].CVEs != 1 {
		t.Fatalf("severity: %+v", v.Severity)
	}
	if len(v.TopApps) == 0 || v.TopApps[0].Name != "Google Chrome" || v.TopApps[0].Machines != 600 {
		t.Fatalf("top apps: %+v", v.TopApps)
	}
	if v.TopCVEs[0].ID != "CVE-2026-0001" || v.TopCVEs[1].ID != "CVE-2026-0002" {
		t.Fatalf("top cves: %+v", v.TopCVEs)
	}
	b, _ := json.Marshal(h.last)
	if !json.Valid(b) {
		t.Fatal("snapshot not valid JSON")
	}
}

func TestVulnFailureIsContained(t *testing.T) {
	h := newHarness(t)
	h.fake.with(func(f *fakeS1) { f.open = stdQueue(); f.vulnStatus = http.StatusForbidden })
	h.fast()
	h.p.vulnTick(context.Background())
	s := h.last
	if !s.OK {
		t.Fatalf("a vulnerability failure must not fail the page: %q", s.Error)
	}
	if s.Vulns.Available || s.Vulns.Error == "" {
		t.Fatalf("want unavailable with a reason, got %+v", s.Vulns)
	}

	// A later failure keeps the last good numbers.
	h.fake.with(func(f *fakeS1) { f.vulnStatus = 0; f.vulnRows = []map[string]any{vrow("CVE-1", "LOW", "A", "PC1")} })
	h.p.vulnTick(context.Background())
	h.fake.with(func(f *fakeS1) { f.vulnStatus = http.StatusBadGateway })
	h.p.vulnTick(context.Background())
	if v := h.last.Vulns; !v.Available || v.CVEs != 1 || v.Error == "" {
		t.Fatalf("want last good kept with an error, got %+v", v)
	}
}
