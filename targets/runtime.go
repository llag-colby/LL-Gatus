package targets

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/TwiN/logr"
)

// Runtime adds and removes: ping checks created or retired from the dashboard.
//
// Same reasoning as the overrides above: config.yaml is baked into the image and
// update.sh wipes the working tree, so the only durable place for an operator's
// change is /data. Unlike an override, adding or removing a check changes the
// SET of endpoints, which the watchdog only learns at startup. So the config
// loader applies these (see config.applyRuntimeEndpoints) and main's reload loop
// treats a change here exactly like an edit to config.yaml: stop, reload, start.
//
// An added check is always an ICMP ping. That is the feature ("the IPs I ping")
// and it keeps this from becoming a way to make the NET_RAW container issue
// arbitrary HTTP requests.

// AddedEndpoint is one dashboard-created ping check.
type AddedEndpoint struct {
	Key     string `json:"key"`
	Name    string `json:"name"`
	Group   string `json:"group"`
	URL     string `json:"url"`
	AddedAt string `json:"addedAt"`
}

// RemovedEndpoint is a config.yaml check retired from the dashboard. Name, group
// and URL are remembered so the UI can list it and offer it back.
type RemovedEndpoint struct {
	Key       string `json:"key"`
	Name      string `json:"name"`
	Group     string `json:"group"`
	URL       string `json:"url"`
	RemovedAt string `json:"removedAt"`
}

type runtimeFile struct {
	Version int               `json:"version"`
	Added   []AddedEndpoint   `json:"added"`
	Removed []RemovedEndpoint `json:"removed"`
}

const maxRuntimeEntries = 500

var (
	ErrAlreadyAdded   = errors.New("a dashboard check with that card and row already exists")
	ErrNotAdded       = errors.New("no dashboard-added check with that key")
	ErrTooManyRuntime = errors.New("too many dashboard-added or removed checks")
)

var (
	rtMu        sync.RWMutex
	rtAdded     []AddedEndpoint
	rtRemoved   []RemovedEndpoint
	rtLoaded    bool
	rtChangedAt time.Time
	// A var so tests can point it at a temp dir.
	runtimePath = "/data/endpoint_runtime.json"
)

func ensureRuntimeLoaded() {
	rtMu.Lock()
	defer rtMu.Unlock()
	if rtLoaded {
		return
	}
	rtLoaded = true
	b, err := os.ReadFile(runtimePath)
	if err != nil {
		return
	}
	var f runtimeFile
	if err := json.Unmarshal(b, &f); err != nil {
		// Same policy as the overrides file: keep the bad copy for a human and
		// carry on with config.yaml alone rather than refusing to boot.
		logr.Errorf("[targets.ensureRuntimeLoaded] %s is not valid JSON, ignoring it and keeping a copy at %s.corrupt: %s", runtimePath, runtimePath, err.Error())
		_ = os.WriteFile(runtimePath+".corrupt", b, 0o644)
		return
	}
	for _, a := range f.Added {
		if a.Key != "" && a.URL != "" && len(rtAdded) < maxRuntimeEntries {
			rtAdded = append(rtAdded, a)
		}
	}
	for _, r := range f.Removed {
		if r.Key != "" && len(rtRemoved) < maxRuntimeEntries {
			rtRemoved = append(rtRemoved, r)
		}
	}
}

// persistRuntime writes atomically and marks the change. Caller holds rtMu.
func persistRuntime() error {
	f := runtimeFile{Version: 1, Added: rtAdded, Removed: rtRemoved}
	if f.Added == nil {
		f.Added = []AddedEndpoint{}
	}
	if f.Removed == nil {
		f.Removed = []RemovedEndpoint{}
	}
	b, err := json.MarshalIndent(f, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(runtimePath), 0o755); err != nil {
		return err
	}
	tmp := runtimePath + ".tmp"
	if err := os.WriteFile(tmp, b, 0o644); err != nil {
		return err
	}
	if err := os.Rename(tmp, runtimePath); err != nil {
		return err
	}
	rtChangedAt = time.Now()
	return nil
}

func nowStamp() string { return time.Now().UTC().Format(time.RFC3339) }

// Added returns a copy of every dashboard-added check, oldest first.
func Added() []AddedEndpoint {
	ensureRuntimeLoaded()
	rtMu.RLock()
	defer rtMu.RUnlock()
	return append([]AddedEndpoint{}, rtAdded...)
}

// Removed returns a copy of every retired config check, sorted by name and row.
func Removed() []RemovedEndpoint {
	ensureRuntimeLoaded()
	rtMu.RLock()
	defer rtMu.RUnlock()
	out := append([]RemovedEndpoint{}, rtRemoved...)
	sort.Slice(out, func(i, j int) bool {
		return strings.ToLower(out[i].Name+out[i].Group) < strings.ToLower(out[j].Name+out[j].Group)
	})
	return out
}

// RemovedKeys returns the set of retired config keys.
func RemovedKeys() map[string]bool {
	ensureRuntimeLoaded()
	rtMu.RLock()
	defer rtMu.RUnlock()
	out := make(map[string]bool, len(rtRemoved))
	for _, r := range rtRemoved {
		out[r.Key] = true
	}
	return out
}

// IsAdded reports whether a key belongs to a dashboard-added check.
func IsAdded(key string) bool {
	ensureRuntimeLoaded()
	rtMu.RLock()
	defer rtMu.RUnlock()
	for _, a := range rtAdded {
		if a.Key == key {
			return true
		}
	}
	return false
}

// Add records a new dashboard check. The caller has already checked the key
// against config.yaml and built a valid URL.
func Add(a AddedEndpoint) error {
	ensureRuntimeLoaded()
	rtMu.Lock()
	defer rtMu.Unlock()
	for _, existing := range rtAdded {
		if existing.Key == a.Key {
			return ErrAlreadyAdded
		}
	}
	if len(rtAdded) >= maxRuntimeEntries {
		return ErrTooManyRuntime
	}
	a.AddedAt = nowStamp()
	previous := rtAdded
	rtAdded = append(append([]AddedEndpoint{}, rtAdded...), a)
	if err := persistRuntime(); err != nil {
		rtAdded = previous
		return err
	}
	return nil
}

// UpdateAdded re-points a dashboard check's stored URL, so the change survives
// the next reload without leaning on an override.
func UpdateAdded(key, url string) error {
	ensureRuntimeLoaded()
	rtMu.Lock()
	defer rtMu.Unlock()
	for i := range rtAdded {
		if rtAdded[i].Key == key {
			previous := rtAdded[i].URL
			rtAdded[i].URL = url
			if err := persistRuntime(); err != nil {
				rtAdded[i].URL = previous
				return err
			}
			return nil
		}
	}
	return ErrNotAdded
}

// DeleteAdded drops a dashboard check entirely.
func DeleteAdded(key string) error {
	ensureRuntimeLoaded()
	rtMu.Lock()
	defer rtMu.Unlock()
	for i := range rtAdded {
		if rtAdded[i].Key == key {
			previous := rtAdded
			rtAdded = append(append([]AddedEndpoint{}, rtAdded[:i]...), rtAdded[i+1:]...)
			if err := persistRuntime(); err != nil {
				rtAdded = previous
				return err
			}
			return nil
		}
	}
	return ErrNotAdded
}

// Retire hides a config.yaml check. Retiring one that is already retired is not
// an error.
func Retire(r RemovedEndpoint) error {
	ensureRuntimeLoaded()
	rtMu.Lock()
	defer rtMu.Unlock()
	for _, existing := range rtRemoved {
		if existing.Key == r.Key {
			return nil
		}
	}
	if len(rtRemoved) >= maxRuntimeEntries {
		return ErrTooManyRuntime
	}
	r.RemovedAt = nowStamp()
	previous := rtRemoved
	rtRemoved = append(append([]RemovedEndpoint{}, rtRemoved...), r)
	if err := persistRuntime(); err != nil {
		rtRemoved = previous
		return err
	}
	return nil
}

// Restore brings a retired config check back. Restoring one that is not retired
// is not an error.
func Restore(key string) error {
	ensureRuntimeLoaded()
	rtMu.Lock()
	defer rtMu.Unlock()
	for i := range rtRemoved {
		if rtRemoved[i].Key == key {
			previous := rtRemoved
			rtRemoved = append(append([]RemovedEndpoint{}, rtRemoved[:i]...), rtRemoved[i+1:]...)
			if err := persistRuntime(); err != nil {
				rtRemoved = previous
				return err
			}
			return nil
		}
	}
	return nil
}

// RuntimeChangedSince reports whether an add, remove or restore was persisted
// after t. main's reload loop uses it to pick the change up without a restart.
func RuntimeChangedSince(t time.Time) bool {
	rtMu.RLock()
	defer rtMu.RUnlock()
	return !rtChangedAt.IsZero() && rtChangedAt.After(t)
}

// UseRuntimeFile points the add/remove store at another file and forgets what
// was loaded. For tests in this and other packages; production uses /data.
func UseRuntimeFile(path string) {
	rtMu.Lock()
	defer rtMu.Unlock()
	runtimePath = path
	rtAdded, rtRemoved = nil, nil
	rtLoaded = false
	rtChangedAt = time.Time{}
}
