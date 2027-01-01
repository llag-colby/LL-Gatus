package main

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

// The engine is the current dashboard. It runs every check, talks to Jira and
// SentinelOne, and receives the collectors. This service reads what it already
// knows and never writes to it: every request in this file is a GET.

// --- Wire types (only the fields used here) ---------------------------------

type engResult struct {
	Hostname  string        `json:"hostname"`
	Duration  time.Duration `json:"duration"`
	Errors    []string      `json:"errors"`
	Success   bool          `json:"success"`
	Timestamp time.Time     `json:"timestamp"`
}

type engEvent struct {
	Type      string    `json:"type"`
	Timestamp time.Time `json:"timestamp"`
}

type engEndpoint struct {
	Name    string      `json:"name"`
	Group   string      `json:"group"`
	Key     string      `json:"key"`
	Results []engResult `json:"results"`
	Events  []engEvent  `json:"events"`
}

// sideSnapshot is what the UniFi and SMB collectors push.
type sideSnapshot struct {
	UpdatedAt string             `json:"updatedAt"`
	Kind      string             `json:"kind"`
	Status    string             `json:"status"`
	Drive     string             `json:"drive"`
	Path      string             `json:"path"`
	Counts    map[string]float64 `json:"-"`
	RawCounts json.RawMessage    `json:"counts"`
	Detail    json.RawMessage    `json:"detail"`
}

type phoneInventory struct {
	UpdatedAt string  `json:"updatedAt"`
	Status    string  `json:"status"`
	Phones    []Phone `json:"phones"`
}

// Phone is one desk phone. Email and direct number are in the source data and
// are deliberately not carried: nothing here shows them.
type Phone struct {
	Ext      string `json:"ext"`
	Name     string `json:"name"`
	Model    string `json:"model,omitempty"`
	IP       string `json:"ip,omitempty"`
	Online   bool   `json:"online"`
	Excluded bool   `json:"excluded,omitempty"`
	SIP      string `json:"sipStatus,omitempty"`
}

type engS1 struct {
	Configured bool   `json:"configured"`
	OK         bool   `json:"ok"`
	Ready      bool   `json:"ready"`
	BaseURL    string `json:"baseUrl"`
	Console    string `json:"console"`
	Error      string `json:"error"`
	UpdatedAt  string `json:"updatedAt"`
	Threats    struct {
		Total       int `json:"total"`
		NotResolved int `json:"notResolved"`
		NewToday    int `json:"newToday"`
		NewThisWeek int `json:"newThisWeek"`
	} `json:"threats"`
	Queue struct {
		NeedsAction      int `json:"needsAction"`
		AwaitingClose    int `json:"awaitingClose"`
		InProgress       int `json:"inProgress"`
		FailedMitigation int `json:"failedMitigation"`
	} `json:"queue"`
	Agents struct {
		Total          int `json:"total"`
		Online         int `json:"online"`
		Offline        int `json:"offline"`
		Infected       int `json:"infected"`
		OutOfDate      int `json:"outOfDate"`
		ActiveLicenses int `json:"activeLicenses"`
		TotalLicenses  int `json:"totalLicenses"`
	} `json:"agents"`
	Trend []struct {
		Date    string `json:"date"`
		Created int    `json:"created"`
	} `json:"trend"`
	Open     []engThreat `json:"open"`
	Activity struct {
		Available bool       `json:"available"`
		Error     string     `json:"error"`
		Items     []Activity `json:"items"`
	} `json:"activity"`
}

type engThreat struct {
	ID                string   `json:"id"`
	Name              string   `json:"name"`
	Classification    string   `json:"classification"`
	Verdict           string   `json:"verdict"`
	Confidence        string   `json:"confidence"`
	Status            string   `json:"status"`
	Mitigation        string   `json:"mitigation"`
	Engines           []string `json:"engines"`
	Endpoint          string   `json:"endpoint"`
	OS                string   `json:"os"`
	AgentInfected     bool     `json:"agentInfected"`
	CreatedAt         string   `json:"createdAt"`
	IdentifiedAt      string   `json:"identifiedAt"`
	RebootRequired    bool     `json:"rebootRequired"`
	FailedActions     bool     `json:"failedActions"`
	FailedMitigations []string `json:"failedMitigations"`
	NeedsAction       bool     `json:"needsAction"`
	State             string   `json:"state"`
}

// Activity is one line of the SentinelOne console's own feed.
type Activity struct {
	ID        string `json:"id"`
	Kind      string `json:"kind"`
	Tone      string `json:"tone"`
	Primary   string `json:"primary"`
	CreatedAt string `json:"createdAt"`
	ThreatID  string `json:"threatId,omitempty"`
	Endpoint  string `json:"endpoint,omitempty"`
}

// Ticket is one open Jira issue.
type Ticket struct {
	Key            string `json:"key"`
	Summary        string `json:"summary"`
	Type           string `json:"type"`
	Status         string `json:"status"`
	Category       string `json:"category"`
	Priority       string `json:"priority"`
	Assignee       string `json:"assignee"`
	Created        string `json:"created"`
	Updated        string `json:"updated"`
	SLABreached    bool   `json:"slaBreached"`
	SLAName        string `json:"slaName,omitempty"`
	SLABreachEpoch int64  `json:"slaBreachEpoch,omitempty"`
	SLAActive      bool   `json:"slaActive"`
	SLAPaused      bool   `json:"slaPaused,omitempty"`
}

type engJira struct {
	Configured bool   `json:"configured"`
	OK         bool   `json:"ok"`
	Error      string `json:"error"`
	UpdatedAt  string `json:"updatedAt"`
	BaseURL    string `json:"baseUrl"`
	Projects   []struct {
		Key            string   `json:"key"`
		Name           string   `json:"name"`
		TotalOpen      int      `json:"totalOpen"`
		Unassigned     int      `json:"unassigned"`
		CreatedToday   int      `json:"createdToday"`
		ResolvedToday  int      `json:"resolvedToday"`
		CreatedLast7d  int      `json:"createdLast7d"`
		ResolvedLast7d int      `json:"resolvedLast7d"`
		SLABreached    int      `json:"slaBreached"`
		ByPriority     []count  `json:"byPriority"`
		ByStatus       []count  `json:"byStatus"`
		Trend          []dayOC  `json:"trend"`
		Issues         []Ticket `json:"issues"`
	} `json:"projects"`
}

type count struct {
	Name  string `json:"name"`
	Count int    `json:"count"`
}

type dayOC struct {
	Date     string `json:"date"`
	Created  int    `json:"created"`
	Resolved int    `json:"resolved"`
}

type deskBucket struct {
	Closed      int   `json:"closed"`
	Opened      int   `json:"opened"`
	FRTMedianMs int64 `json:"frtMedianMs"`
	ResMedianMs int64 `json:"resMedianMs"`
	SLAMet      int   `json:"slaMet"`
	SLABreach   int   `json:"slaBreach"`
}

type deskRow struct {
	Name   string     `json:"name"`
	Bucket deskBucket `json:"bucket"`
	SLAPct float64    `json:"slaPct"`
}

type deskPeriod struct {
	ID         string     `json:"id"`
	Label      string     `json:"label"`
	Bucket     deskBucket `json:"bucket"`
	SLAPct     float64    `json:"slaPct"`
	ByLocation []deskRow  `json:"byLocation"`
	ByTech     []deskRow  `json:"byTech"`
}

type engDaily struct {
	Configured bool   `json:"configured"`
	OK         bool   `json:"ok"`
	Error      string `json:"error"`
	Computing  bool   `json:"computing"`
	MonthDay   int    `json:"monthDay"`
	MonthDays  int    `json:"monthDays"`
	Projects   []struct {
		Key     string       `json:"key"`
		Periods []deskPeriod `json:"periods"`
		Targets struct {
			ClosedPerDay float64 `json:"closedPerDay"`
			ClosedMonth  float64 `json:"closedMonth"`
			FRTMs        int64   `json:"frtMs"`
			ResMs        int64   `json:"resMs"`
			SLAPct       float64 `json:"slaPct"`
		} `json:"targets"`
		Baseline deskBucket `json:"baseline"`
	} `json:"projects"`
}

// Day is one day of an endpoint's uptime. Checks is how many checks it is
// based on; Up is -1 when there were none.
type Day struct {
	Date   string  `json:"date"`
	Up     float64 `json:"up"`
	Checks int     `json:"checks"`
}

// --- The reader --------------------------------------------------------------

// Engine holds the latest copy of everything read from the current dashboard.
type Engine struct {
	base   string
	http   *http.Client
	stream *http.Client
	loc    *time.Location

	mu        sync.RWMutex
	reachedAt time.Time
	liveAt    time.Time
	lastError string
	version   string
	endpoints []engEndpoint
	paused    map[string]bool
	unifi     map[string]sideSnapshot
	smb       map[string]sideSnapshot
	phones    map[string]phoneInventory
	s1        engS1
	jira      engJira
	daily     engDaily
	days      map[string][]Day
	events    map[string][]engEvent

	dirty chan struct{}
}

func newEngine(base string, loc *time.Location) *Engine {
	return &Engine{
		base: base,
		http: &http.Client{Timeout: 20 * time.Second},
		// No overall timeout on a stream; a silent one is caught by the
		// read deadline in follow.
		stream: &http.Client{},
		loc:    loc,
		paused: map[string]bool{},
		unifi:  map[string]sideSnapshot{},
		smb:    map[string]sideSnapshot{},
		phones: map[string]phoneInventory{},
		days:   map[string][]Day{},
		events: map[string][]engEvent{},
		dirty:  make(chan struct{}, 1),
	}
}

// changed tells the state builder something new arrived, without blocking.
func (e *Engine) changed() {
	select {
	case e.dirty <- struct{}{}:
	default:
	}
}

func (e *Engine) get(ctx context.Context, path string, out any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, e.base+path, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Accept", "application/json")
	resp, err := e.http.Do(req)
	if err != nil {
		e.failed(err)
		return err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 64<<20))
	if err != nil {
		return err
	}
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("%s answered %d", path, resp.StatusCode)
	}
	if err := json.Unmarshal(body, out); err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}
	e.reached()
	return nil
}

func (e *Engine) reached() {
	e.mu.Lock()
	e.reachedAt, e.lastError = time.Now(), ""
	e.mu.Unlock()
}

func (e *Engine) failed(err error) {
	e.mu.Lock()
	first := e.lastError == ""
	e.lastError = shortError(err)
	e.mu.Unlock()
	if first {
		log.Printf("engine: %v", err)
		e.changed()
	}
}

func shortError(err error) string {
	var ue *url.Error
	if errors.As(err, &ue) {
		err = ue.Err
	}
	return err.Error()
}

// follow keeps one server-sent-event stream open, reconnecting forever.
//
// It reads the body whatever the status code says: the current dashboard sends
// /api/v1/live with a 404 status and a perfectly good event stream, because its
// static file handler marks the response before the route runs.
func (e *Engine) follow(ctx context.Context, path string, handle func([]byte)) {
	wait := time.Second
	for ctx.Err() == nil {
		started := time.Now()
		err := e.followOnce(ctx, path, handle)
		if ctx.Err() != nil {
			return
		}
		if err != nil && !errors.Is(err, errStreamQuiet) {
			e.failed(err)
		}
		if time.Since(started) > time.Minute {
			wait = time.Second
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(wait):
		}
		if wait < 15*time.Second {
			wait *= 2
		}
	}
}

var errStreamQuiet = errors.New("stream went quiet")

func (e *Engine) followOnce(parent context.Context, path string, handle func([]byte)) error {
	ctx, cancel := context.WithCancel(parent)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, e.base+path, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Accept", "text/event-stream")
	resp, err := e.stream.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if !strings.HasPrefix(resp.Header.Get("Content-Type"), "text/event-stream") {
		return fmt.Errorf("%s is not a stream (%d)", path, resp.StatusCode)
	}
	// Streams send a heartbeat every 20s. A minute of silence is a dead one.
	quiet := time.AfterFunc(time.Minute, cancel)
	defer quiet.Stop()
	reader := bufio.NewReaderSize(resp.Body, 256<<10)
	for {
		line, err := reader.ReadBytes('\n')
		if err != nil {
			if parent.Err() == nil && ctx.Err() != nil {
				return errStreamQuiet
			}
			return err
		}
		quiet.Reset(time.Minute)
		e.reached()
		if data, ok := strings.CutPrefix(string(line), "data: "); ok {
			handle([]byte(strings.TrimRight(data, "\n")))
		}
	}
}

// run starts every loop and returns at once.
func (e *Engine) run(ctx context.Context) {
	go e.follow(ctx, "/api/v1/live", func(b []byte) {
		var live struct {
			Endpoints []engEndpoint `json:"endpoints"`
		}
		if json.Unmarshal(b, &live) == nil && len(live.Endpoints) > 0 {
			e.setEndpoints(live.Endpoints)
			e.set(func() { e.liveAt = time.Now() })
		}
	})
	go e.follow(ctx, "/api/v1/s1/live", func(b []byte) { decodeLocked(e, b, func(s engS1) { e.s1 = s }) })
	go e.follow(ctx, "/api/v1/jira/live", func(b []byte) { decodeLocked(e, b, func(j engJira) { e.jira = j }) })

	// Polls. They cover what has no stream, and stand in for the streams when
	// those have gone quiet.
	go every(ctx, 30*time.Second, func() {
		if e.streaming() {
			return
		}
		var list []engEndpoint
		if e.get(ctx, "/api/v1/endpoints/statuses?page=1&pageSize=50", &list) == nil {
			e.setEndpoints(list)
		}
		var s engS1
		if e.get(ctx, "/api/v1/s1/metrics", &s) == nil {
			e.set(func() { e.s1 = s })
		}
		var j engJira
		if e.get(ctx, "/api/v1/jira/metrics", &j) == nil {
			e.set(func() { e.jira = j })
		}
	})
	go every(ctx, 20*time.Second, func() { e.readCollectors(ctx) })
	go every(ctx, 60*time.Second, func() {
		var d engDaily
		if e.get(ctx, "/api/v1/jira/daily", &d) == nil {
			e.set(func() { e.daily = d })
		}
		var v struct {
			Version string `json:"version"`
		}
		if e.get(ctx, "/api/v1/version", &v) == nil {
			e.set(func() { e.version = v.Version })
		}
	})
	go e.readHistoryForever(ctx)
}

func decodeLocked[T any](e *Engine, b []byte, apply func(T)) {
	var v T
	if err := json.Unmarshal(b, &v); err != nil {
		log.Printf("engine: unreadable live update: %v", err)
		return
	}
	e.set(func() { apply(v) })
}

func (e *Engine) set(apply func()) {
	e.mu.Lock()
	apply()
	e.mu.Unlock()
	e.changed()
}

// streaming reports whether the live stream delivered checks recently, which
// makes polling for the same thing pointless work for the current dashboard.
func (e *Engine) streaming() bool {
	e.mu.RLock()
	defer e.mu.RUnlock()
	return time.Since(e.liveAt) < 90*time.Second
}

func (e *Engine) setEndpoints(list []engEndpoint) {
	first := false
	e.set(func() {
		first = len(e.endpoints) == 0 && len(list) > 0
		e.endpoints = list
	})
	if first {
		// The phone lists are read per site, and only now are the sites known.
		go e.readCollectors(context.Background())
	}
}

// readCollectors reads what the collectors last pushed: gateways, access
// points, file shares and desk phones.
func (e *Engine) readCollectors(ctx context.Context) {
	sides := func(path string) (map[string]sideSnapshot, bool) {
		var m map[string]sideSnapshot
		if e.get(ctx, path, &m) != nil {
			return nil, false
		}
		for k, s := range m {
			s.Counts = numbers(s.RawCounts)
			m[k] = s
		}
		return m, true
	}
	if m, ok := sides("/api/v1/unifi"); ok {
		e.set(func() { e.unifi = m })
	}
	if m, ok := sides("/api/v1/smb"); ok {
		e.set(func() { e.smb = m })
	}
	var paused struct {
		Paused []string `json:"paused"`
	}
	if e.get(ctx, "/api/v1/monitoring", &paused) == nil {
		set := map[string]bool{}
		for _, k := range paused.Paused {
			set[k] = true
		}
		e.set(func() { e.paused = set })
	}
	for _, key := range e.keysWhere(func(ep engEndpoint) bool { return ep.Group == "Phones" }) {
		var inv phoneInventory
		if e.get(ctx, "/api/v1/phones/"+url.PathEscape(key), &inv) == nil {
			e.set(func() { e.phones[key] = inv })
		}
	}
}

// numbers keeps the numeric fields of a free-form counts object. A null stays
// absent: reading it as 0 would invent a measurement.
func numbers(raw json.RawMessage) map[string]float64 {
	var any map[string]any
	out := map[string]float64{}
	if json.Unmarshal(raw, &any) != nil {
		return out
	}
	for k, v := range any {
		if f, ok := v.(float64); ok {
			out[k] = f
		}
	}
	return out
}

func (e *Engine) keysWhere(match func(engEndpoint) bool) []string {
	e.mu.RLock()
	defer e.mu.RUnlock()
	var keys []string
	for _, ep := range e.endpoints {
		if match(ep) {
			keys = append(keys, ep.Key)
		}
	}
	return keys
}

// readHistoryForever refreshes 30 days of uptime and the up/down events for
// every check, a few at a time so the current dashboard never feels it.
func (e *Engine) readHistoryForever(ctx context.Context) {
	for ctx.Err() == nil {
		keys := e.keysWhere(func(engEndpoint) bool { return true })
		for _, key := range keys {
			e.readHistory(ctx, key)
			select {
			case <-ctx.Done():
				return
			case <-time.After(60 * time.Millisecond):
			}
		}
		wait := 5 * time.Minute
		if len(keys) == 0 {
			wait = 2 * time.Second
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(wait):
		}
	}
}

func (e *Engine) readHistory(ctx context.Context, key string) {
	var series struct {
		Timestamps []int64    `json:"timestamps"`
		Values     []*float64 `json:"values"`
		Executions []int      `json:"executions"`
	}
	path := "/api/v1/endpoints/" + url.PathEscape(key)
	if e.get(ctx, path+"/uptime-series?range=30d", &series) == nil {
		days := bucketDays(series.Timestamps, series.Values, series.Executions, e.loc)
		e.set(func() { e.days[key] = days })
	}
	var status engEndpoint
	if e.get(ctx, path+"/statuses?page=1&pageSize=1", &status) == nil {
		e.set(func() { e.events[key] = status.Events })
	}
}

// bucketDays folds hourly and daily uptime buckets into one value per local
// day, weighted by how many checks each bucket holds.
func bucketDays(ts []int64, values []*float64, execs []int, loc *time.Location) []Day {
	var days []Day
	index := map[string]int{}
	good := map[string]float64{}
	for i, t := range ts {
		if i >= len(values) || i >= len(execs) || values[i] == nil || execs[i] == 0 {
			continue
		}
		date := time.UnixMilli(t).In(loc).Format("2006-01-02")
		at, ok := index[date]
		if !ok {
			at = len(days)
			index[date] = at
			days = append(days, Day{Date: date})
		}
		days[at].Checks += execs[i]
		good[date] += *values[i] * float64(execs[i])
	}
	for i := range days {
		days[i].Up = good[days[i].Date] / float64(days[i].Checks)
	}
	return days
}

// Point is one sample of a line. A nil value is a failed check: a gap.
type Point struct {
	T int64    `json:"t"`
	V *float64 `json:"v"`
}

// latency reads one check's response times and thins them to about 300 points,
// keeping the slowest sample of each bucket so spikes survive.
func (e *Engine) latency(ctx context.Context, key, window string) ([]Point, error) {
	var raw struct {
		Timestamps []int64    `json:"timestamps"`
		Values     []*float64 `json:"values"`
	}
	if err := e.get(ctx, "/api/v1/endpoints/"+url.PathEscape(key)+"/response-times/"+window+"/history", &raw); err != nil {
		return nil, err
	}
	points := make([]Point, 0, len(raw.Timestamps))
	for i := range raw.Timestamps {
		if i < len(raw.Values) {
			points = append(points, Point{raw.Timestamps[i], raw.Values[i]})
		}
	}
	return thin(points, 300), nil
}

func thin(points []Point, limit int) []Point {
	if len(points) <= limit {
		return points
	}
	size := float64(len(points)) / float64(limit)
	out := make([]Point, 0, limit)
	for i := 0; i < limit; i++ {
		from, to := int(float64(i)*size), int(float64(i+1)*size)
		best := points[from]
		for _, p := range points[from:to] {
			if p.V == nil { // a gap always wins: it is an outage
				best = p
				break
			}
			if best.V != nil && *p.V > *best.V {
				best = p
			}
		}
		out = append(out, best)
	}
	return out
}

// every runs fn now and then on an interval until ctx ends.
func every(ctx context.Context, interval time.Duration, fn func()) {
	fn()
	t := time.NewTicker(interval)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			fn()
		}
	}
}
