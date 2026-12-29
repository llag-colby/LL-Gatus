package targets

import (
	"path/filepath"
	"testing"
	"time"
)

func TestRuntime_AddUpdateDeleteRetireRestore(t *testing.T) {
	path := filepath.Join(t.TempDir(), "endpoint_runtime.json")
	UseRuntimeFile(path)
	before := time.Now().Add(-time.Second)

	if RuntimeChangedSince(before) {
		t.Fatal("nothing changed yet")
	}
	a := AddedEndpoint{Key: "wan-3_ivory-tower", Name: "Ivory Tower", Group: "WAN 3", URL: "icmp://1.2.3.4"}
	if err := Add(a); err != nil {
		t.Fatal(err)
	}
	if err := Add(a); err != ErrAlreadyAdded {
		t.Fatalf("duplicate add: got %v", err)
	}
	if !IsAdded(a.Key) || !RuntimeChangedSince(before) {
		t.Fatal("add not recorded")
	}
	if err := UpdateAdded(a.Key, "icmp://5.6.7.8"); err != nil {
		t.Fatal(err)
	}
	if err := Retire(RemovedEndpoint{Key: "wan-1_hoover", Name: "Hoover", Group: "WAN 1", URL: "icmp://9.9.9.9"}); err != nil {
		t.Fatal(err)
	}

	// Everything survives a reload from disk.
	UseRuntimeFile(path)
	got := Added()
	if len(got) != 1 || got[0].URL != "icmp://5.6.7.8" || got[0].AddedAt == "" {
		t.Fatalf("added not persisted: %+v", got)
	}
	if !RemovedKeys()["wan-1_hoover"] || len(Removed()) != 1 {
		t.Fatalf("removed not persisted: %+v", Removed())
	}

	if err := DeleteAdded(a.Key); err != nil || IsAdded(a.Key) {
		t.Fatalf("delete: %v", err)
	}
	if err := DeleteAdded(a.Key); err != ErrNotAdded {
		t.Fatalf("second delete: got %v", err)
	}
	if err := Restore("wan-1_hoover"); err != nil || RemovedKeys()["wan-1_hoover"] {
		t.Fatalf("restore: %v", err)
	}
	if err := Restore("never-removed"); err != nil {
		t.Fatalf("restore of a live key should be a no-op: %v", err)
	}
}
