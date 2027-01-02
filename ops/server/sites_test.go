package main

import (
	"net/netip"
	"os"
	"path/filepath"
	"testing"
)

func known(pairs ...string) []siteAddress {
	var out []siteAddress
	for i := 0; i < len(pairs); i += 2 {
		out = append(out, siteAddress{slug: pairs[i], addr: netip.MustParseAddr(pairs[i+1])})
	}
	return out
}

func TestSiteByAddress(t *testing.T) {
	t.Parallel()
	list := known("hoover", "198.51.100.10", "cullman", "203.0.113.20", "florence", "192.0.2.1", "tuscumbia", "192.0.2.4")
	for _, tc := range []struct{ name, ip, want string }{
		{"the address itself", "198.51.100.10", "hoover"},
		{"next in the same small block", "203.0.113.21", "cullman"},
		{"same /24 but a different block", "203.0.113.200", ""},
		{"closest of two neighbours", "192.0.2.5", "tuscumbia"},
		{"somewhere else", "8.8.8.8", ""},
		{"not an address", "unknown", ""},
		{"empty", "", ""},
	} {
		if got := siteByAddress(tc.ip, list); got != tc.want {
			t.Errorf("%s: got %q, want %q", tc.name, got, tc.want)
		}
	}
	// Two sites equally close is not an answer.
	if got := siteByAddress("192.0.2.17", known("a", "192.0.2.1", "b", "192.0.2.2")); got != "" {
		t.Errorf("a tie gave %q", got)
	}
}

func TestAssignSitesLearnsNamePrefixes(t *testing.T) {
	t.Parallel()
	list := known("hoover", "198.51.100.10", "cullman", "203.0.113.20")
	machines := []Machine{
		{Name: "LLHO-WKS1", ExternalIP: "198.51.100.10"},
		{Name: "LLHO-WKS2", ExternalIP: "198.51.100.10"},
		{Name: "LLHO-WKS3", ExternalIP: "198.51.100.11"},
		{Name: "llho-lap4", ExternalIP: "8.8.8.8"}, // at home
		{Name: "LLCU-WKS1", ExternalIP: "203.0.113.20"},
		{Name: "LLCU-LAP2", ExternalIP: "8.8.8.8"}, // one example is not enough
		{Name: "7-ODD", ExternalIP: "8.8.8.8"},
	}
	assignSites(machines, list, map[string]string{"LLCU": ""})
	for i, want := range []string{"hoover", "hoover", "hoover", "hoover", "cullman", "", ""} {
		if machines[i].Site != want {
			t.Errorf("%s: got %q, want %q", machines[i].Name, machines[i].Site, want)
		}
	}
}

func TestSitesFileWins(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "sites.json")
	if err := os.WriteFile(path, []byte(`{"machines":{"llho":"Muscle Shoals"}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	machines := []Machine{{Name: "LLHO-WKS1", ExternalIP: "198.51.100.10"}}
	fixed, _ := readSitesFile(path)
	assignSites(machines, known("hoover", "198.51.100.10"), fixed)
	if machines[0].Site != "muscle-shoals" {
		t.Fatalf("got %q", machines[0].Site)
	}
	if err := os.WriteFile(path, []byte(`{broken`), 0o600); err != nil {
		t.Fatal(err)
	}
	if got, _ := readSitesFile(path); len(got) != 0 {
		t.Fatalf("a broken file gave %v", got)
	}
}

func TestSplitWAN(t *testing.T) {
	t.Parallel()
	for group, want := range map[string][2]string{
		"WAN 1 (ATT Fiber)":     {"WAN 1", "ATT Fiber"},
		"WAN 2 (Spectrum Coax)": {"WAN 2", "Spectrum Coax"},
		"WAN 1":                 {"WAN 1", ""},
	} {
		label, isp, ok := splitWAN(group)
		if !ok || label != want[0] || isp != want[1] {
			t.Errorf("%q: got %q %q %v", group, label, isp, ok)
		}
	}
	if _, _, ok := splitWAN("Phones"); ok {
		t.Error("Phones is not a WAN")
	}
}
