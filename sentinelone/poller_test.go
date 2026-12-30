package sentinelone

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

// --- fake SentinelOne ------------------------------------------------------

type fakeThreat struct {
	id, created, status, mitigation, verdict, confidence, endpoint string
	failed, infected, reboot                                       bool
}

func (f fakeThreat) raw() map[string]any {
	m := map[string]any{
		"id": f.id,
		"threatInfo": map[string]any{
			"threatName":       "evil-" + f.id + ".exe",
			"incidentStatus":   f.status,
			"mitigationStatus": f.mitigation,
			"analystVerdict":   f.verdict,
			"confidenceLevel":  f.confidence,
			"createdAt":        f.created,
			"rebootRequired":   f.reboot,
		},
		"agentRealtimeInfo": map[string]any{
			"agentComputerName": f.endpoint,
			"agentInfected":     f.infected,
		},
	}
	if f.failed {
		m["mitigationStatus"] = []map[string]any{{"action": "quarantine", "status": "failed"}}
	}
	return m
}

type fakeS1 struct {
	mu      sync.Mutex
	summary map[string]int
	agents  map[string]int
	open    []fakeThreat
	count   int // returned for every countOnly query

	activities          []map[string]any
	activityStatus      int  // non-zero: answer activities with this status
	activityRejectSince bool // 400 any activities call carrying createdAt__gt
	summaryStatus       int
	sitesStatus         int
	vulnRows            []map[string]any
	vulnStatus          int

	hits    map[string]int
	queries []string
}

var allowedParams = map[string]map[string]bool{
	"/web/api/v2.1/threats": set("limit", "sortBy", "sortOrder", "incidentStatuses", "cursor", "countOnly",
		"createdAt__gte", "createdAt__lt", "analystVerdicts", "confidenceLevels", "classifications",
		"mitigationStatuses", "ids"),
	"/web/api/v2.1/activities": set("limit", "sortBy", "sortOrder", "createdAt__gt"),
	"/web/api/v2.1/sites":      set("limit"),
	vulnPath:                   set("limit", "cursor"),
}

func set(keys ...string) map[string]bool {
	m := map[string]bool{}
	for _, k := range keys {
		m[k] = true
	}
	return m
}

func newFake() *fakeS1 {
	return &fakeS1{
		summary: map[string]int{"total": 500, "notResolved": 4, "resolved": 496, "inProgress": 1},
		agents:  map[string]int{"total": 956, "online": 900, "infected": 0},
		count:   7,
		hits:    map[string]int{},
	}
}

func (f *fakeS1) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.hits[r.URL.Path]++
	f.queries = append(f.queries, r.URL.Path+"?"+r.URL.RawQuery)
	if r.Header.Get("Authorization") != "ApiToken test-token" {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	q := r.URL.Query()
	if allowed, ok := allowedParams[r.URL.Path]; ok {
		for k := range q {
			if !allowed[k] {
				http.Error(w, `{"errors":[{"title":"unknown field `+k+`"}]}`, http.StatusBadRequest)
				return
			}
		}
	}
	write := func(v any) { _ = json.NewEncoder(w).Encode(v) }
	switch r.URL.Path {
	case "/web/api/v2.1/private/threats/summary":
		if f.summaryStatus != 0 {
			http.Error(w, "boom", f.summaryStatus)
			return
		}
		write(map[string]any{"data": f.summary})
	case "/web/api/v2.1/private/agents/summary":
		write(map[string]any{"data": f.agents})
	case "/web/api/v2.1/sites":
		if f.sitesStatus != 0 {
			http.Error(w, "nope", f.sitesStatus)
			return
		}
		write(map[string]any{"data": map[string]any{
			"sites":    []map[string]any{{"name": "Main", "activeLicenses": 956, "totalLicenses": 1000, "registrationToken": "REG-SECRET-DO-NOT-LEAK"}},
			"allSites": map[string]any{"activeLicenses": 0, "totalLicenses": 1000},
		}})
	case "/web/api/v2.1/threats":
		if q.Get("countOnly") == "true" {
			write(map[string]any{"pagination": map[string]any{"totalItems": f.count}})
			return
		}
		rows := append([]fakeThreat(nil), f.open...)
		sort.Slice(rows, func(i, j int) bool { return rows[i].created > rows[j].created })
		if ids := q.Get("ids"); ids != "" {
			var data []map[string]any
			for _, t := range rows {
				if t.id == ids {
					data = append(data, t.raw())
				}
			}
			write(map[string]any{"data": data})
			return
		}
		limit, _ := strconv.Atoi(q.Get("limit"))
		offset, _ := strconv.Atoi(q.Get("cursor"))
		end := offset + limit
		if end > len(rows) {
			end = len(rows)
		}
		data := []map[string]any{}
		for _, t := range rows[offset:end] {
			data = append(data, t.raw())
		}
		next := ""
		if end < len(rows) {
			next = strconv.Itoa(end)
		}
		write(map[string]any{"data": data, "pagination": map[string]any{"nextCursor": next}})
	case vulnPath:
		if f.vulnStatus != 0 {
			http.Error(w, `{"errors":[{"title":"nope"}]}`, f.vulnStatus)
			return
		}
		limit, _ := strconv.Atoi(q.Get("limit"))
		offset, _ := strconv.Atoi(q.Get("cursor"))
		end := offset + limit
		if end > len(f.vulnRows) {
			end = len(f.vulnRows)
		}
		var next any
		if end < len(f.vulnRows) {
			next = strconv.Itoa(end)
		}
		write(map[string]any{"data": f.vulnRows[offset:end], "pagination": map[string]any{"nextCursor": next}})
	case "/web/api/v2.1/activities":
		if f.activityStatus != 0 {
			http.Error(w, `{"errors":[{"title":"nope"}]}`, f.activityStatus)
			return
		}
		since := q.Get("createdAt__gt")
		if since != "" && f.activityRejectSince {
			http.Error(w, `{"errors":[{"title":"bad createdAt__gt"}]}`, http.StatusBadRequest)
			return
		}
		data := []map[string]any{}
		sinceT, _ := time.Parse(time.RFC3339Nano, since)
		for _, a := range f.activities {
			at, _ := time.Parse(time.RFC3339Nano, a["createdAt"].(string))
			if since == "" || at.After(sinceT) {
				data = append(data, a)
			}
		}
		write(map[string]any{"data": data})
	default:
		http.NotFound(w, r)
	}
}

func (f *fakeS1) take() (map[string]int, []string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	h, q := f.hits, f.queries
	f.hits, f.queries = map[string]int{}, nil
	return h, q
}

func (f *fakeS1) with(fn func(*fakeS1)) {
	f.mu.Lock()
	defer f.mu.Unlock()
	fn(f)
}

type harness struct {
	t     *testing.T
	fake  *fakeS1
	p     *poller
	mu    sync.Mutex
	clock time.Time
	last  Snapshot
}

func newHarness(t *testing.T) *harness {
	t.Helper()
	h := &harness{t: t, fake: newFake(), clock: time.Date(2026, 12, 29, 15, 0, 0, 0, time.UTC)}
	srv := httptest.NewServer(h.fake)
	t.Cleanup(srv.Close)
	p := newPoller(config{
		baseURL: srv.URL, token: "test-token",
		fastInterval: 15 * time.Second, slowInterval: 300 * time.Second,
		trendDays: 14, maxOpen: 1000,
	})
	p.now = func() time.Time { h.mu.Lock(); defer h.mu.Unlock(); return h.clock }
	p.publish = func(s Snapshot) { h.last = s }
	h.p = p
	return h
}

func (h *harness) advance(d time.Duration) {
	h.mu.Lock()
	h.clock = h.clock.Add(d)
	h.mu.Unlock()
}

func (h *harness) fast() Snapshot { h.p.fastTick(context.Background()); return h.last }
func (h *harness) slow() Snapshot { h.p.slowTick(context.Background()); return h.last }

func stdQueue() []fakeThreat {
	return []fakeThreat{
		// unmitigated, no verdict: needs a person
		{id: "t1", created: "2026-12-29T14:00:00.000000Z", status: "unresolved", mitigation: "not_mitigated", verdict: "undefined", confidence: "malicious", endpoint: "LLTU-PC1", infected: true},
		// contained, never closed
		{id: "t2", created: "2026-12-28T10:00:00.000000Z", status: "unresolved", mitigation: "mitigated", verdict: "true_positive", confidence: "malicious", endpoint: "LLRR-PC2"},
		// written off, never closed
		{id: "t3", created: "2026-12-20T10:00:00.000000Z", status: "unresolved", mitigation: "marked_as_benign", verdict: "false_positive", confidence: "suspicious", endpoint: "PARTS-1"},
		// picked up, quarantine failed
		{id: "t4", created: "2026-12-10T10:00:00.000000Z", status: "in_progress", mitigation: "mitigated", verdict: "suspicious", confidence: "suspicious", endpoint: "IT-9", failed: true, reboot: true},
	}
}

// --- tests -----------------------------------------------------------------

func TestFastTickSplitsTheQueueHonestly(t *testing.T) {
	h := newHarness(t)
	h.fake.with(func(f *fakeS1) { f.open = stdQueue() })
	s := h.fast()

	if !s.Ready || !s.OK {
		t.Fatalf("want ready+ok, got ready=%v ok=%v err=%q", s.Ready, s.OK, s.Error)
	}
	q := s.Queue
	want := QueueSplit{Held: 4, ConsoleUnresolved: 4, NotMitigated: 1, InProgress: 1, AwaitingClose: 2,
		Mitigated: 1, WrittenOff: 1, NeedsAction: 1, FailedMitigation: 1, RebootRequired: 1,
		InfectedEndpoints: []string{"LLTU-PC1"}}
	gotJSON, _ := json.Marshal(q)
	wantJSON, _ := json.Marshal(want)
	if string(gotJSON) != string(wantJSON) {
		t.Fatalf("queue split\n got %s\nwant %s", gotJSON, wantJSON)
	}
	states := map[string]string{}
	for _, th := range s.Open {
		states[th.ID] = th.State
	}
	if states["t1"] != StateNotMitigated || states["t2"] != StateMitigated ||
		states["t3"] != StateWrittenOff || states["t4"] != StateInProgress {
		t.Fatalf("states: %v", states)
	}
	if s.Threats.NeedsAction != 1 {
		t.Fatalf("needsAction = %d", s.Threats.NeedsAction)
	}
	if s.Status != "degraded" {
		t.Fatalf("status = %s, want degraded (one needs action)", s.Status)
	}
	if s.Threats.NewToday != 7 || s.Threats.NewThisWeek != 7 {
		t.Fatalf("new counts not read on first tick: %+v", s.Threats)
	}
}

func TestHealthIgnoresContainedButUnclosedThreats(t *testing.T) {
	h := newHarness(t)
	h.fake.with(func(f *fakeS1) {
		f.open = stdQueue()[1:3] // only mitigated + written off
		f.summary["maliciousNotResolved"] = 50
	})
	s := h.fast()
	if s.Status != "healthy" {
		t.Fatalf("status = %s; contained-but-unclosed threats must not grade the page down", s.Status)
	}
}

func TestFastTierRequestBudget(t *testing.T) {
	h := newHarness(t)
	h.fake.with(func(f *fakeS1) { f.open = stdQueue() })

	h.fast()
	hits, _ := h.fake.take()
	// summary, agents, activities, queue page, new today, new this week
	if total(hits) != 6 {
		t.Fatalf("first tick made %d requests: %v", total(hits), hits)
	}

	// Nothing changed: three tiny requests and no queue page.
	h.advance(15 * time.Second)
	h.fast()
	hits, _ = h.fake.take()
	if total(hits) != 3 || hits["/web/api/v2.1/threats"] != 0 {
		t.Fatalf("quiet tick made %d requests: %v", total(hits), hits)
	}
	if h.last.Tiers.Fast.Requests != 3 {
		t.Fatalf("tier reports %d requests", h.last.Tiers.Fast.Requests)
	}

	// The head ages out after queueMaxAge even when quiet.
	h.advance(queueMaxAge)
	h.fast()
	hits, _ = h.fake.take()
	if hits["/web/api/v2.1/threats"] != 1 || total(hits) != 4 {
		t.Fatalf("aged tick: %v", hits)
	}

	// A new threat moves the summary total: queue and both counts re-read.
	h.fake.with(func(f *fakeS1) {
		f.summary["total"]++
		f.summary["notResolved"]++
	})
	h.advance(15 * time.Second)
	h.fast()
	hits, _ = h.fake.take()
	if hits["/web/api/v2.1/threats"] != 3 || total(hits) != 6 {
		t.Fatalf("changed tick: %v", hits)
	}
}

func total(m map[string]int) int {
	n := 0
	for _, v := range m {
		n += v
	}
	return n
}

func TestNewThreatsAreFlaggedAndExpire(t *testing.T) {
	h := newHarness(t)
	h.fake.with(func(f *fakeS1) { f.open = stdQueue() })
	s := h.fast()
	for _, th := range s.Open {
		if th.New || th.FirstSeenAt != "" {
			t.Fatalf("baseline threat %s flagged new", th.ID)
		}
	}

	h.fake.with(func(f *fakeS1) {
		f.open = append(f.open, fakeThreat{id: "t9", created: "2026-12-29T14:59:00.000000Z",
			status: "unresolved", mitigation: "not_mitigated", verdict: "undefined", endpoint: "LLTU-PC7"})
		f.summary["total"]++
		f.summary["notResolved"]++
	})
	h.advance(15 * time.Second)
	s = h.fast()
	if s.Open[0].ID != "t9" || !s.Open[0].New || s.Open[0].FirstSeenAt == "" {
		t.Fatalf("new threat not flagged: %+v", s.Open[0])
	}
	if s.Queue.New != 1 {
		t.Fatalf("queue.new = %d", s.Queue.New)
	}
	for _, th := range s.Open[1:] {
		if th.New {
			t.Fatalf("old threat %s flagged new", th.ID)
		}
	}

	h.advance(NewWindow + time.Second)
	s = h.fast()
	if s.Open[0].New {
		t.Fatal("new flag did not expire")
	}
	if s.Open[0].FirstSeenAt == "" {
		t.Fatal("first-seen time should persist after the flag expires")
	}
}

func TestFastFailureKeepsLastGoodData(t *testing.T) {
	h := newHarness(t)
	h.fake.with(func(f *fakeS1) { f.open = stdQueue() })
	h.fast()
	h.fake.with(func(f *fakeS1) { f.summaryStatus = http.StatusInternalServerError })
	h.advance(15 * time.Second)
	s := h.fast()
	if s.OK || s.Status != "down" || !strings.Contains(s.Error, "500") {
		t.Fatalf("want down with 500 error, got ok=%v status=%s err=%q", s.OK, s.Status, s.Error)
	}
	if s.Threats.NotResolved != 4 || len(s.Open) != 4 {
		t.Fatalf("last good data was dropped: %+v open=%d", s.Threats, len(s.Open))
	}
}

func TestUnauthorizedIsExplicit(t *testing.T) {
	h := newHarness(t)
	h.p.cl.cfg.token = "wrong"
	s := h.fast()
	if s.OK || !strings.Contains(s.Error, "401 unauthorized") || !strings.Contains(s.Error, "S1_BASE_URL") {
		t.Fatalf("401 not explained: %q", s.Error)
	}
}

func act(id, at, primary string, extra map[string]any) map[string]any {
	m := map[string]any{"id": id, "createdAt": at, "primaryDescription": primary, "activityType": 18}
	for k, v := range extra {
		m[k] = v
	}
	return m
}

func TestActivityFeedIsIncremental(t *testing.T) {
	h := newHarness(t)
	h.fake.with(func(f *fakeS1) {
		f.activities = []map[string]any{
			act("a1", "2026-12-29T14:00:00.100000Z", "Threat detected on LLTU-PC1", map[string]any{"threatId": "t1", "data": map[string]any{"computerName": "LLTU-PC1", "nested": map[string]any{"x": 1}}}),
			act("a2", "2026-12-29T14:05:00.200000Z", "Agent LLRR-PC2 quarantined threat", map[string]any{"threatId": "t2"}),
		}
	})
	s := h.fast()
	if !s.Activity.Available || len(s.Activity.Items) != 2 || s.Activity.Items[0].ID != "a2" {
		t.Fatalf("feed: %+v", s.Activity)
	}
	if s.Activity.Items[1].Endpoint != "LLTU-PC1" || s.Activity.Items[1].Kind != "detected" || s.Activity.Items[0].Kind != "mitigated" {
		t.Fatalf("classification/endpoint: %+v", s.Activity.Items)
	}

	h.fake.take()
	h.fake.with(func(f *fakeS1) {
		f.activities = append(f.activities, act("a3", "2026-12-29T14:10:00Z", "Agent IT-9 went offline", map[string]any{"agentId": 42}))
	})
	h.advance(15 * time.Second)
	s = h.fast()
	_, queries := h.fake.take()
	var actQuery string
	for _, q := range queries {
		if strings.HasPrefix(q, "/web/api/v2.1/activities") {
			actQuery = q
		}
	}
	u, _ := url.Parse(actQuery)
	if got := u.Query().Get("createdAt__gt"); got != "2026-12-29T14:05:00.200000Z" {
		t.Fatalf("incremental cursor = %q (query %s)", got, actQuery)
	}
	if len(s.Activity.Items) != 3 || s.Activity.Items[0].ID != "a3" || s.Activity.Items[0].AgentID != "42" {
		t.Fatalf("merged feed: %+v", s.Activity.Items)
	}
	if s.Activity.Items[0].Kind != "agent" || s.Activity.Items[0].Tone != "warn" {
		t.Fatalf("offline agent classified as %s/%s", s.Activity.Items[0].Kind, s.Activity.Items[0].Tone)
	}
	// A new event is a reason to re-read the queue on the same tick.
	if !strings.Contains(strings.Join(queries, "\n"), "incidentStatuses=") {
		t.Fatal("fresh activity did not trigger a queue read")
	}
}

func TestActivityFailureNeverFailsTheSnapshot(t *testing.T) {
	h := newHarness(t)
	h.fake.with(func(f *fakeS1) {
		f.open = stdQueue()
		f.activityStatus = http.StatusNotFound
	})
	s := h.fast()
	if !s.OK {
		t.Fatalf("snapshot failed because of the feed: %q", s.Error)
	}
	if s.Activity.Available || !strings.Contains(s.Activity.Error, "404") || s.Activity.RetryAt == "" {
		t.Fatalf("feed state: %+v", s.Activity)
	}
	if s.Activity.Items == nil {
		t.Fatal("items must be an empty list, not null")
	}

	// Inside the backoff window the feed is not asked again.
	h.fake.take()
	h.advance(5 * time.Second)
	h.fast()
	hits, _ := h.fake.take()
	if hits["/web/api/v2.1/activities"] != 0 {
		t.Fatal("feed retried inside its backoff")
	}
	// Recovery clears the error.
	h.fake.with(func(f *fakeS1) { f.activityStatus = 0 })
	h.advance(30 * time.Second)
	s = h.fast()
	if !s.Activity.Available || s.Activity.Error != "" {
		t.Fatalf("feed did not recover: %+v", s.Activity)
	}
}

func TestActivityDropsIncrementalModeOn400(t *testing.T) {
	h := newHarness(t)
	h.fake.with(func(f *fakeS1) {
		f.activities = []map[string]any{act("a1", "2026-12-29T14:00:00Z", "x", nil)}
		f.activityRejectSince = true
	})
	h.fast() // full read works
	h.advance(15 * time.Second)
	h.fast() // incremental refused
	h.advance(15 * time.Second)
	h.fake.take()
	s := h.fast()
	_, queries := h.fake.take()
	for _, q := range queries {
		if strings.Contains(q, "createdAt__gt") {
			t.Fatalf("still incremental after a 400: %s", q)
		}
	}
	if !s.Activity.Available || len(s.Activity.Items) != 1 {
		t.Fatalf("feed after fallback: %+v", s.Activity)
	}
}

func TestActivityDecodeIsLenient(t *testing.T) {
	var page struct {
		Data []rawActivity `json:"data"`
	}
	body := `{"data":[{"id":1234567890123,"activityType":"27","primaryDescription":null,
		"createdAt":"2026-12-29T14:00:00Z","threatId":null,"agentId":"55","data":{"computerName":7}}]}`
	if err := json.Unmarshal([]byte(body), &page); err != nil {
		t.Fatal(err)
	}
	a := page.Data[0].toActivity()
	if a.ID != "1234567890123" || a.Type != 27 || a.AgentID != "55" || a.Endpoint != "7" || a.ThreatID != "" {
		t.Fatalf("lenient decode: %+v", a)
	}
}

func TestClassifyActivity(t *testing.T) {
	cases := []struct {
		a          Activity
		kind, tone string
	}{
		{Activity{Primary: "Mitigation failed: quarantine on HOST", ThreatID: "1"}, "failed", "crit"},
		{Activity{Primary: "Threat was marked as resolved by jo", ThreatID: "1"}, "closed", "muted"},
		{Activity{Primary: "Threat status changed to Unresolved", ThreatID: "1"}, "threat", "warn"},
		{Activity{Primary: "The agent successfully quarantined the threat", ThreatID: "1"}, "mitigated", "ok"},
		{Activity{Primary: "Analyst verdict changed to false positive", ThreatID: "1"}, "verdict", "info"},
		{Activity{Primary: "Malicious threat detected", ThreatID: "1"}, "detected", "crit"},
		{Activity{Primary: "Agent HOST disconnected", AgentID: "9"}, "agent", "warn"},
		{Activity{Primary: "Agent HOST upgraded", AgentID: "9"}, "agent", "info"},
		{Activity{Primary: "User logged in"}, "console", "muted"},
	}
	for _, c := range cases {
		k, tn := classifyActivity(c.a)
		if k != c.kind || tn != c.tone {
			t.Errorf("%q: got %s/%s want %s/%s", c.a.Primary, k, tn, c.kind, c.tone)
		}
	}
}

func TestSlowTickFacetsLicencesTrendAndNoSecrets(t *testing.T) {
	h := newHarness(t)
	h.fake.with(func(f *fakeS1) { f.open = stdQueue() })
	s := h.slow()
	if s.Tiers.Slow.Error != "" {
		t.Fatalf("slow tier error: %s", s.Tiers.Slow.Error)
	}
	if s.Agents.ActiveLicenses != 956 || s.Agents.TotalLicenses != 1000 || !s.SingleSite {
		t.Fatalf("licences: %+v single=%v", s.Agents, s.SingleSite)
	}
	if len(s.AllVerdict) != 4 || len(s.AllMitigation) != 3 || len(s.AllConfidence) != 2 || len(s.AllClassification) != 3 {
		t.Fatal("facets missing")
	}
	if len(s.Trend) != 14 || s.Trend[13].Created != 7 {
		t.Fatalf("trend: %+v", s.Trend)
	}
	if len(s.Open) != 4 {
		t.Fatalf("full queue: %d rows", len(s.Open))
	}
	hits, _ := h.fake.take()
	// sites 1, two new counts, 12 facets, 13 past days, 1 queue page
	if total(hits) != 29 {
		t.Fatalf("first slow run made %d requests: %v", total(hits), hits)
	}

	// Within the hour the past days are not re-counted.
	h.advance(5 * time.Minute)
	h.slow()
	hits, _ = h.fake.take()
	if total(hits) != 16 {
		t.Fatalf("second slow run made %d requests: %v", total(hits), hits)
	}

	raw, _ := json.Marshal(h.last)
	if strings.Contains(string(raw), "REG-SECRET") || strings.Contains(strings.ToLower(string(raw)), "registrationtoken") {
		t.Fatal("registration token leaked into the snapshot")
	}
}

func TestSlowFailureDoesNotFailTheLivePage(t *testing.T) {
	h := newHarness(t)
	h.fake.with(func(f *fakeS1) { f.open = stdQueue() })
	h.fast()
	h.fake.with(func(f *fakeS1) { f.sitesStatus = http.StatusBadRequest })
	s := h.slow()
	if !s.OK || s.Status == "down" {
		t.Fatalf("slow-tier failure took the page down: ok=%v status=%s", s.OK, s.Status)
	}
	if s.Tiers.Slow.OK || !strings.Contains(s.Tiers.Slow.Error, "400") {
		t.Fatalf("slow tier error not reported: %+v", s.Tiers.Slow)
	}
}

func TestMergeQueue(t *testing.T) {
	t0 := time.Date(2026, 12, 29, 12, 0, 0, 0, time.UTC)
	th := func(id, created string) Threat { return Threat{ID: id, CreatedAt: created} }
	full := []Threat{th("c", "2026-12-29T11:00:00Z"), th("b", "2026-12-28T11:00:00Z"), th("a", "2026-12-27T11:00:00Z")}

	ids := func(ts []Threat) string {
		var out []string
		for _, t := range ts {
			out = append(out, t.ID)
		}
		return strings.Join(out, ",")
	}

	if out, _, complete := mergeQueue(nil, time.Time{}, false, nil, time.Time{}, false); out != nil || complete {
		t.Fatal("empty merge")
	}
	// head only, partial
	if out, trunc, complete := mergeQueue(full[:1], t0, false, nil, time.Time{}, false); ids(out) != "c" || !trunc || complete {
		t.Fatalf("head-only partial: %s %v %v", ids(out), trunc, complete)
	}
	// full newer than head wins
	if out, _, _ := mergeQueue([]Threat{th("x", "2026-12-29T11:30:00Z")}, t0, true, full, t0.Add(time.Second), false); ids(out) != "c,b,a" {
		t.Fatalf("newer full: %s", ids(out))
	}
	// newer complete head wins
	if out, _, _ := mergeQueue([]Threat{th("d", "2026-12-29T11:50:00Z")}, t0.Add(time.Second), true, full, t0, false); ids(out) != "d" {
		t.Fatalf("newer complete head: %s", ids(out))
	}
	// newer partial head: c resolved since (newer than head tail, not in head) is dropped; a kept
	head := []Threat{th("d", "2026-12-29T11:50:00Z"), th("b", "2026-12-28T11:00:00Z")}
	out, trunc, complete := mergeQueue(head, t0.Add(time.Second), false, full, t0, true)
	if ids(out) != "d,b,a" || !trunc || !complete {
		t.Fatalf("partial head merge: %s %v %v", ids(out), trunc, complete)
	}
}

func TestFetchThreatUsesIdsFilter(t *testing.T) {
	h := newHarness(t)
	h.fake.with(func(f *fakeS1) { f.open = stdQueue() })
	t.Setenv("S1_BASE_URL", h.p.cfg.baseURL)
	t.Setenv("S1_API_TOKEN", "test-token")
	d := FetchThreat(context.Background(), "t2")
	if !d.OK || d.Threat.ID != "t2" || d.Threat.State != StateMitigated {
		t.Fatalf("detail: %+v", d)
	}
}
