package config

import (
	"path/filepath"
	"testing"

	"github.com/TwiN/gatus/v5/targets"
)

const runtimeBaseYAML = `
endpoints:
  - name: Hoover
    group: WAN 1 (ATT Fiber)
    url: "icmp://1.1.1.1"
    conditions: ["[CONNECTED] == true"]
  - name: Hoover
    group: WAN 2 (Comcast)
    url: "icmp://2.2.2.2"
    conditions: ["[CONNECTED] == true"]
`

func TestApplyRuntimeEndpoints(t *testing.T) {
	targets.UseRuntimeFile(filepath.Join(t.TempDir(), "rt.json"))
	t.Cleanup(func() { targets.UseRuntimeFile(filepath.Join(t.TempDir(), "unused.json")) })

	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	must(targets.Retire(targets.RemovedEndpoint{Key: "wan-2-(comcast)_hoover"}))
	must(targets.Add(targets.AddedEndpoint{Key: "wan-3_hoover", Name: "Hoover", Group: "WAN 3", URL: "icmp://3.3.3.3"}))
	// Collides with a config.yaml row: must be skipped, not fail the load.
	must(targets.Add(targets.AddedEndpoint{Key: "dup", Name: "Hoover", Group: "WAN 1 (ATT Fiber)", URL: "icmp://4.4.4.4"}))
	// Invalid on its own (no host): must be skipped, not fail the load.
	must(targets.Add(targets.AddedEndpoint{Key: "bad", Name: "Hoover", Group: "Bad", URL: "icmp://"}))

	cfg, err := parseAndValidateConfigBytes([]byte(runtimeBaseYAML))
	if err != nil {
		t.Fatalf("a dashboard change must never make the config invalid: %v", err)
	}
	keys := map[string]string{}
	for _, ep := range cfg.Endpoints {
		keys[ep.Key()] = ep.URL
	}
	if _, ok := keys["wan-2-(comcast)_hoover"]; ok {
		t.Error("retired endpoint still present")
	}
	if keys["wan-3_hoover"] != "icmp://3.3.3.3" {
		t.Errorf("added endpoint missing: %v", keys)
	}
	if keys["wan-1-(att-fiber)_hoover"] != "icmp://1.1.1.1" {
		t.Errorf("colliding add replaced the config row: %v", keys)
	}
	if len(cfg.Endpoints) != 2 {
		t.Errorf("want 2 endpoints (WAN 1 + WAN 3), got %d: %v", len(cfg.Endpoints), keys)
	}
}
