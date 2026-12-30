package sentinelone

import (
	"context"
	"sync"
	"time"

	"github.com/TwiN/logr"
)

// Two poll tiers feed one snapshot.
//
// FAST (S1_FAST_SECONDS, default 15s). Every tick:
//
//	/private/threats/summary   1 request, the console's headline counts
//	/private/agents/summary    1 request, the fleet panel
//	/activities                1 request, incremental, usually an empty page
//
// and only when something suggests it is needed:
//
//	/threats first page        when the summary moved, the feed showed a new
//	                           event, or the head is older than queueMaxAge
//	2 countOnly requests       new today / new this week, when the summary's
//	                           total moved or the local date rolled over
//
// The first page of the open queue is ~11 KB per threat, so it is NOT read on
// every tick: a quiet estate costs 3 tiny requests per tick and one queue page
// a minute, and a busy one re-reads the queue within one tick of the change.
//
// SLOW (S1_POLL_SECONDS, default 300s). Every run:
//
//	/sites                     1 request, licences and the single-site fact
//	2 countOnly requests       new today / this week (re-anchors the fast tier)
//	12 countOnly requests      estate-wide facets
//	/threats, all pages        the full queue, ceil(open/100) requests
//
// plus the trend's past days (S1_TREND_DAYS-1 countOnly requests) at most
// hourly, because yesterday's count does not change. Today's bar is the fast
// tier's new-today count, which is the same query.
//
// Each tier writes only its own fields under p.mu, then publishes a snapshot
// built from everything held. A failed request keeps the previous good value
// of whatever it was refreshing, so one slow or failed call never blanks a
// panel; the tier's error says what is stale.

const (
	// queueMaxAge bounds how stale the queue head may get on a quiet estate:
	// a verdict change does not move the summary, so it is caught by this.
	queueMaxAge = 60 * time.Second
	// trendMaxAge: past days' counts are re-read this often.
	trendMaxAge = time.Hour
	// NewWindow is how long a newly seen threat stays flagged.
	NewWindow = 10 * time.Minute
	// requestTimeout bounds one tier run. Individual requests can take 24s.
	tierTimeout = 3 * time.Minute
)

type poller struct {
	cfg     config
	cl      *client
	now     func() time.Time
	publish func(Snapshot)

	mu sync.Mutex

	// fast tier
	counts       ThreatCounts
	haveCounts   bool
	agents       AgentCounts
	newToday     int
	newThisWeek  int
	newCountsDay string // local date the two counts above were taken on
	head         []Threat
	headAt       time.Time // when the head read STARTED
	headComplete bool      // the head page was the whole queue
	activity     activityState
	fast         TierStatus

	// slow tier
	full       []Threat
	fullAt     time.Time
	fullTrunc  bool
	singleSite bool
	licActive  int
	licTotal   int
	facets     map[string][]NameCount
	trendPast  map[string]int // YYYY-MM-DD -> created, days before today
	trendAt    time.Time
	slow       TierStatus

	// new-threat tracking. A zero time marks a threat that was already open
	// when the baseline was taken, and is therefore not news.
	firstSeen map[string]time.Time
	baselined bool

	// vulnerability loop (vulns.go)
	vulns Vulns
}

func newPoller(cfg config) *poller {
	return &poller{
		cfg:       cfg,
		cl:        newClient(cfg),
		now:       time.Now,
		publish:   setSnapshot,
		facets:    map[string][]NameCount{},
		trendPast: map[string]int{},
		firstSeen: map[string]time.Time{},
		fast:      TierStatus{IntervalSeconds: int(cfg.fastInterval / time.Second)},
		slow:      TierStatus{IntervalSeconds: int(cfg.slowInterval / time.Second)},
	}
}

// StartPoller launches both poll tiers. Safe to call unconditionally.
func StartPoller() {
	cfg := loadConfig()
	if !cfg.configured() {
		logr.Info("[s1.StartPoller] SentinelOne is not configured (set S1_BASE_URL, S1_API_TOKEN); the /s1 page will show a not-configured state")
		setSnapshot(Snapshot{Configured: false, Status: "unknown"})
		return
	}
	logr.Infof("[s1.StartPoller] Polling %s: fast tier every %s, slow tier every %s", cfg.baseURL, cfg.fastInterval, cfg.slowInterval)
	p := newPoller(cfg)
	// Configured but not yet read, so the page says "connecting" rather than
	// "not configured" for the first few seconds.
	p.mu.Lock()
	p.publish(p.buildLocked())
	p.mu.Unlock()
	go loop("fast", cfg.fastInterval, p.fastTick)
	go loop("slow", cfg.slowInterval, p.slowTick)
	go loop("vulns", vulnInterval, p.vulnTick)
}

// loop runs fn now and then on every tick. A tick that arrives while fn is
// still running is dropped by the ticker, so a tier never overlaps itself.
func loop(name string, every time.Duration, fn func(context.Context)) {
	run := func() {
		defer func() {
			if r := recover(); r != nil {
				logr.Errorf("[s1.%s] recovered from panic: %v", name, r)
			}
		}()
		ctx, cancel := context.WithTimeout(context.Background(), tierTimeout)
		defer cancel()
		fn(ctx)
	}
	run()
	ticker := time.NewTicker(every)
	defer ticker.Stop()
	for range ticker.C {
		run()
	}
}

// errs collects the first error from concurrent calls.
type errs struct {
	mu    sync.Mutex
	first error
}

func (e *errs) note(err error) {
	if err == nil {
		return
	}
	e.mu.Lock()
	if e.first == nil {
		e.first = err
	}
	e.mu.Unlock()
}

func (e *errs) err() error {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.first
}

// parallel runs fns concurrently with at most n in flight and waits.
func parallel(n int, fns ...func()) {
	sem := make(chan struct{}, n)
	var wg sync.WaitGroup
	for _, fn := range fns {
		wg.Add(1)
		go func(fn func()) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			defer func() {
				if r := recover(); r != nil {
					logr.Errorf("[s1.parallel] recovered from panic: %v", r)
				}
			}()
			fn()
		}(fn)
	}
	wg.Wait()
}

func localDay(t time.Time) string { return t.Local().Format("2006-01-02") }

// fingerprint is the part of the summary whose movement means the queue
// probably changed.
func fingerprint(c ThreatCounts) [7]int {
	return [7]int{c.Total, c.NotResolved, c.InProgress, c.Resolved, c.NotMitigated,
		c.MaliciousNotResolved, c.SuspiciousNotResolved}
}

// fastTick is one run of the fast tier.
func (p *poller) fastTick(ctx context.Context) {
	start := p.now()
	reqsBefore := p.cl.reqs.Load()
	var e errs

	p.mu.Lock()
	prevCounts, hadCounts := p.counts, p.haveCounts
	actDue := p.activity.due(start)
	since := p.activity.since()
	headAt := p.headAt
	countsDay := p.newCountsDay
	p.mu.Unlock()

	// Round 1: the three cheap reads, concurrently.
	var (
		counts    ThreatCounts
		countsErr error
		agents    AgentCounts
		agentsErr error
		acts      []Activity
		actErr    error
	)
	round1 := []func(){
		func() { counts, countsErr = p.cl.threatSummary(ctx); e.note(countsErr) },
		func() { agents, agentsErr = p.cl.agentSummary(ctx); e.note(agentsErr) },
	}
	if actDue {
		// Deliberately not noted in e: the feed failing is not a tier failure.
		round1 = append(round1, func() { acts, actErr = p.cl.fetchActivities(ctx, since) })
	}
	parallel(3, round1...)

	// Round 2: the queue head and the two new-threat counts, only if needed.
	today := localDay(start)
	summaryMoved := countsErr == nil && (!hadCounts || fingerprint(counts) != fingerprint(prevCounts))
	totalMoved := countsErr == nil && (!hadCounts || counts.Total != prevCounts.Total)
	freshEvents := actDue && actErr == nil && len(acts) > 0
	needQueue := headAt.IsZero() || summaryMoved || freshEvents || start.Sub(headAt) >= queueMaxAge
	needCounts := totalMoved || countsDay != today

	var (
		head         []Threat
		headComplete bool
		headErr      error
		headStart    time.Time
		nToday       = -1
		nWeek        = -1
	)
	var round2 []func()
	if needQueue {
		round2 = append(round2, func() {
			headStart = p.now()
			head, _, headComplete, headErr = p.cl.openPage(ctx, pageSize, "")
			e.note(headErr)
		})
	}
	if needCounts {
		round2 = append(round2,
			func() {
				n, err := p.cl.countCreated(ctx, startOfLocalDay(0), time.Time{})
				e.note(err)
				if err == nil {
					nToday = n
				}
			},
			func() {
				n, err := p.cl.countCreated(ctx, startOfLocalDay(6), time.Time{})
				e.note(err)
				if err == nil {
					nWeek = n
				}
			})
	}
	parallel(3, round2...)

	end := p.now()
	p.mu.Lock()
	defer p.mu.Unlock()
	if countsErr == nil {
		p.counts, p.haveCounts = counts, true
	}
	if agentsErr == nil {
		p.agents = agents
	}
	if needQueue && headErr == nil {
		p.head, p.headAt, p.headComplete = head, headStart, headComplete
	}
	if nToday >= 0 && nWeek >= 0 {
		p.newToday, p.newThisWeek, p.newCountsDay = nToday, nWeek, today
	}
	if actDue {
		p.activity.apply(end, acts, actErr, since != "", p.cfg.fastInterval)
	}
	p.fast = finishTier(p.fast, start, end, e.err(), int(p.cl.reqs.Load()-reqsBefore))
	if err := e.err(); err != nil {
		logr.Warnf("[s1.fast] refresh had errors: %s", err.Error())
	}
	p.publish(p.buildLocked())
}

// slowTick is one run of the slow tier.
func (p *poller) slowTick(ctx context.Context) {
	start := p.now()
	reqsBefore := p.cl.reqs.Load()
	var e errs

	p.mu.Lock()
	trendStale := p.trendAt.IsZero() || start.Sub(p.trendAt) >= trendMaxAge
	for _, d := range p.pastDays(start) {
		if _, ok := p.trendPast[d.Format("2006-01-02")]; !ok {
			trendStale = true
		}
	}
	p.mu.Unlock()

	var (
		mu         sync.Mutex
		siteOK     bool
		single     bool
		active     int
		total      int
		nToday     = -1
		nWeek      = -1
		facets     = map[string][]NameCount{}
		trendPast  = map[string]int{}
		trendOK    = true
		full       []Threat
		fullTrunc  bool
		fullOK     bool
		fullStart  time.Time
		dayOfCount = localDay(start)
	)

	fns := []func(){
		func() {
			s, a, t, err := p.cl.siteInfo(ctx)
			e.note(err)
			if err == nil {
				mu.Lock()
				siteOK, single, active, total = true, s, a, t
				mu.Unlock()
			}
		},
		func() {
			n, err := p.cl.countCreated(ctx, startOfLocalDay(0), time.Time{})
			e.note(err)
			if err == nil {
				mu.Lock()
				nToday = n
				mu.Unlock()
			}
		},
		func() {
			n, err := p.cl.countCreated(ctx, startOfLocalDay(6), time.Time{})
			e.note(err)
			if err == nil {
				mu.Lock()
				nWeek = n
				mu.Unlock()
			}
		},
		func() {
			mu.Lock()
			fullStart = p.now()
			mu.Unlock()
			rows, trunc, err := p.cl.openThreats(ctx, p.cfg.maxOpen)
			e.note(err)
			if err == nil {
				mu.Lock()
				full, fullTrunc, fullOK = rows, trunc, true
				mu.Unlock()
			}
		},
	}
	// Estate-wide facets, one tiny request per value. A facet whose counts did
	// not all succeed keeps its previous rows rather than showing zeros.
	facet := func(key, param string, values []string) func() {
		return func() {
			rows := make([]NameCount, 0, len(values))
			for _, v := range values {
				n, err := p.cl.count(ctx, map[string][]string{param: {v}})
				if err != nil {
					e.note(err)
					return
				}
				rows = append(rows, NameCount{Name: prettyEnum(v), Count: n})
			}
			sortTally(rows)
			mu.Lock()
			facets[key] = rows
			mu.Unlock()
		}
	}
	fns = append(fns,
		facet("verdict", "analystVerdicts", verdictValues),
		facet("confidence", "confidenceLevels", confidenceValues),
		facet("classification", "classifications", classificationValues),
		facet("mitigation", "mitigationStatuses", mitigationValues),
	)
	if trendStale {
		fns = append(fns, func() {
			for _, day := range p.pastDays(start) {
				n, err := p.cl.countCreated(ctx, day, day.AddDate(0, 0, 1))
				if err != nil {
					e.note(err)
					mu.Lock()
					trendOK = false
					mu.Unlock()
					return
				}
				mu.Lock()
				trendPast[day.Format("2006-01-02")] = n
				mu.Unlock()
			}
		})
	}
	parallel(6, fns...)

	end := p.now()
	p.mu.Lock()
	defer p.mu.Unlock()
	if siteOK {
		p.singleSite, p.licActive, p.licTotal = single, active, total
	}
	if nToday >= 0 && nWeek >= 0 {
		p.newToday, p.newThisWeek, p.newCountsDay = nToday, nWeek, dayOfCount
	}
	for k, rows := range facets {
		p.facets[k] = rows
	}
	if trendStale && trendOK {
		p.trendPast, p.trendAt = trendPast, end
	}
	if fullOK {
		p.full, p.fullAt, p.fullTrunc = full, fullStart, fullTrunc
	}
	p.slow = finishTier(p.slow, start, end, e.err(), int(p.cl.reqs.Load()-reqsBefore))
	if err := e.err(); err != nil {
		logr.Warnf("[s1.slow] refresh had errors: %s", err.Error())
	}
	p.publish(p.buildLocked())
}

func finishTier(t TierStatus, start, end time.Time, err error, reqs int) TierStatus {
	t.UpdatedAt = end.UTC().Format(time.RFC3339)
	t.DurationMs = end.Sub(start).Milliseconds()
	t.Requests = reqs
	t.OK = err == nil
	t.Error = ""
	if err != nil {
		t.Error = err.Error()
	}
	return t
}

// pastDays returns local midnights for the trend's days before today, oldest
// first.
func (p *poller) pastDays(now time.Time) []time.Time {
	n := p.cfg.trendDays - 1
	out := make([]time.Time, 0, n)
	local := now.Local()
	today := time.Date(local.Year(), local.Month(), local.Day(), 0, 0, 0, 0, local.Location())
	for i := n; i >= 1; i-- {
		out = append(out, today.AddDate(0, 0, -i))
	}
	return out
}

// mergeQueue combines the fast tier's head page with the slow tier's full
// queue. Both are newest first.
//
//   - Whichever read started later wins outright if it is complete on its own.
//   - A newer, partial head replaces the top of the full queue: full rows newer
//     than the head's oldest row but missing from the head have been resolved
//     since, and are dropped; older rows are kept from the full read.
//
// complete reports whether the result is the whole queue as of some read,
// which is what the new-threat baseline needs.
func mergeQueue(head []Threat, headAt time.Time, headComplete bool,
	full []Threat, fullAt time.Time, fullTrunc bool) (out []Threat, truncated, complete bool) {
	switch {
	case headAt.IsZero() && fullAt.IsZero():
		return nil, false, false
	case fullAt.IsZero():
		return head, !headComplete, headComplete
	case headAt.IsZero() || !fullAt.Before(headAt):
		return full, fullTrunc, true
	case headComplete:
		return head, false, true
	}
	inHead := make(map[string]bool, len(head))
	var oldest time.Time
	for _, t := range head {
		inHead[t.ID] = true
		if ts := activityTime(t.CreatedAt); !ts.IsZero() && (oldest.IsZero() || ts.Before(oldest)) {
			oldest = ts
		}
	}
	out = make([]Threat, 0, len(full)+len(head))
	out = append(out, head...)
	for _, t := range full {
		if inHead[t.ID] {
			continue
		}
		ts := activityTime(t.CreatedAt)
		if !oldest.IsZero() && !ts.IsZero() && ts.After(oldest) {
			continue // newer than the head's tail yet absent from it: resolved since
		}
		out = append(out, t)
	}
	return out, fullTrunc, true
}

// markNew stamps FirstSeenAt/New on a copy of the queue and maintains the
// first-seen ledger. The first complete queue is the baseline: nothing in it
// is flagged, because a server restart is not a wave of new threats.
func (p *poller) markNew(open []Threat, complete bool, now time.Time) []Threat {
	out := make([]Threat, len(open))
	copy(out, open)
	present := make(map[string]bool, len(out))
	for i := range out {
		id := out[i].ID
		present[id] = true
		seen, known := p.firstSeen[id]
		if !known {
			if p.baselined {
				seen = now
			}
			p.firstSeen[id] = seen
		}
		if !seen.IsZero() {
			out[i].FirstSeenAt = seen.UTC().Format(time.RFC3339)
			out[i].New = now.Sub(seen) < NewWindow
		}
	}
	// Only forget ids when we know we hold the whole queue; otherwise a row
	// beyond the held page would come back later looking new.
	if complete {
		for id := range p.firstSeen {
			if !present[id] {
				delete(p.firstSeen, id)
			}
		}
		p.baselined = true
	}
	return out
}

// buildLocked assembles the snapshot from everything held. Caller holds p.mu.
func (p *poller) buildLocked() Snapshot {
	now := p.now()
	snap := Snapshot{
		Configured:       true,
		BaseURL:          p.cfg.baseURL,
		Console:          consoleName(p.cfg.baseURL),
		NewWindowSeconds: int(NewWindow / time.Second),
		Tiers:            Tiers{Fast: p.fast, Slow: p.slow},
		Vulns:            p.vulns,
	}
	ranFast, ranSlow := p.fast.UpdatedAt != "", p.slow.UpdatedAt != ""
	snap.Ready = ranFast || ranSlow
	snap.UpdatedAt = p.fast.UpdatedAt
	if p.slow.UpdatedAt > snap.UpdatedAt {
		snap.UpdatedAt = p.slow.UpdatedAt
	}

	snap.Threats = p.counts
	snap.Threats.NewToday = p.newToday
	snap.Threats.NewThisWeek = p.newThisWeek
	snap.Agents = p.agents
	snap.Agents.ActiveLicenses = p.licActive
	snap.Agents.TotalLicenses = p.licTotal
	snap.SingleSite = p.singleSite

	snap.Trend = make([]TrendPoint, 0, p.cfg.trendDays)
	if len(p.trendPast) > 0 {
		for _, d := range p.pastDays(now) {
			key := d.Format("2006-01-02")
			snap.Trend = append(snap.Trend, TrendPoint{Date: key, Created: p.trendPast[key]})
		}
		snap.Trend = append(snap.Trend, TrendPoint{Date: localDay(now), Created: p.newToday})
	}

	open, truncated, complete := mergeQueue(p.head, p.headAt, p.headComplete, p.full, p.fullAt, p.fullTrunc)
	open = p.markNew(open, complete, now)
	snap.Open = open
	snap.OpenTruncated = truncated
	snap.AllVerdict = p.facets["verdict"]
	snap.AllConfidence = p.facets["confidence"]
	snap.AllClassification = p.facets["classification"]
	snap.AllMitigation = p.facets["mitigation"]
	snap.Threats.NeedsAction = applyOpenBreakdowns(&snap, open)
	snap.Queue = splitQueue(open, truncated, p.counts.NotResolved)

	snap.Activity = p.activity.feed
	snap.Activity.Items = append([]Activity(nil), p.activity.feed.Items...)
	if snap.Activity.Items == nil {
		snap.Activity.Items = []Activity{}
	}
	if !snap.Activity.Available && snap.Activity.Error == "" {
		snap.Activity.Error = "not read yet"
	}

	switch {
	case !snap.Ready:
		snap.OK, snap.Status = false, "unknown"
	case ranFast && !p.fast.OK:
		// The live numbers could not be read. Everything held is kept and
		// shown as last-good; the error says why.
		snap.OK, snap.Status, snap.Error = false, "down", p.fast.Error
	case !ranFast && !p.slow.OK:
		snap.OK, snap.Status, snap.Error = false, "down", p.slow.Error
	default:
		snap.OK = true
		snap.Status = healthOf(snap)
	}
	return snap
}
