package sentinelone

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"
)

// The console activity feed: GET /web/api/v2.1/activities, newest first.
//
// UNVERIFIED AGAINST THIS TENANT. Every other endpoint in this package was
// measured against the live console; this one was written from the API's
// documented shape (id, activityType, primaryDescription, secondaryDescription,
// createdAt, threatId, agentId, data.computerName) and only the parameters
// limit, sortBy, sortOrder and createdAt__gt, because unknown parameters 400 on
// this API. So it is built to fail small:
//
//   - a failure here never fails the snapshot or the fast tier; the feed panel
//     says it is unavailable and quotes the error
//   - fields are decoded leniently (a string where a number was expected, or
//     the reverse, does not reject the whole page)
//   - repeated failures back off, up to activityMaxBackoff, so a feed the
//     token cannot read costs a request every few minutes, not every tick
//   - if the incremental form (createdAt__gt) is refused with a 400 but the
//     plain form worked, incremental mode is dropped for the process lifetime
//
// Nothing from `data` is kept except computerName: the payload is a free-form
// bag and has no business being copied wholesale into a broadcast snapshot.

const (
	activityPath       = "/web/api/v2.1/activities"
	activityPageSize   = 50
	activityKeep       = 100
	activityMaxBackoff = 5 * time.Minute
)

// Activity is one console event, classified for display.
type Activity struct {
	ID        string `json:"id"`
	Type      int    `json:"type,omitempty"`
	Kind      string `json:"kind"` // detected | mitigated | failed | closed | verdict | threat | agent | console
	Tone      string `json:"tone"` // crit | warn | ok | info | muted
	Primary   string `json:"primary"`
	Secondary string `json:"secondary,omitempty"`
	CreatedAt string `json:"createdAt,omitempty"`
	ThreatID  string `json:"threatId,omitempty"`
	AgentID   string `json:"agentId,omitempty"`
	Endpoint  string `json:"endpoint,omitempty"`
}

// ActivityFeed is the feed panel's whole state.
type ActivityFeed struct {
	// Available is true when the last attempt succeeded.
	Available bool `json:"available"`
	// Error is why the feed is unavailable. Items may still hold the last good
	// events when it is set.
	Error string `json:"error,omitempty"`
	// UpdatedAt is the last successful read; CheckedAt the last attempt.
	UpdatedAt string `json:"updatedAt,omitempty"`
	CheckedAt string `json:"checkedAt,omitempty"`
	// RetryAt is set while backing off after a failure.
	RetryAt string     `json:"retryAt,omitempty"`
	Items   []Activity `json:"items"`
}

type rawActivity struct {
	ID                   json.RawMessage            `json:"id"`
	ActivityType         json.RawMessage            `json:"activityType"`
	PrimaryDescription   json.RawMessage            `json:"primaryDescription"`
	SecondaryDescription json.RawMessage            `json:"secondaryDescription"`
	CreatedAt            json.RawMessage            `json:"createdAt"`
	ThreatID             json.RawMessage            `json:"threatId"`
	AgentID              json.RawMessage            `json:"agentId"`
	Data                 map[string]json.RawMessage `json:"data"`
}

// looseString accepts a JSON string, number or null.
func looseString(raw json.RawMessage) string {
	if len(raw) == 0 || string(raw) == "null" {
		return ""
	}
	var s string
	if err := json.Unmarshal(raw, &s); err == nil {
		return s
	}
	var n json.Number
	if err := json.Unmarshal(raw, &n); err == nil {
		return n.String()
	}
	return ""
}

func looseInt(raw json.RawMessage) int {
	n, err := strconv.Atoi(looseString(raw))
	if err != nil {
		return 0
	}
	return n
}

func (r rawActivity) toActivity() Activity {
	a := Activity{
		ID:        looseString(r.ID),
		Type:      looseInt(r.ActivityType),
		Primary:   strings.TrimSpace(looseString(r.PrimaryDescription)),
		Secondary: strings.TrimSpace(looseString(r.SecondaryDescription)),
		CreatedAt: looseString(r.CreatedAt),
		ThreatID:  looseString(r.ThreatID),
		AgentID:   looseString(r.AgentID),
	}
	if r.Data != nil {
		a.Endpoint = looseString(r.Data["computerName"])
	}
	a.Kind, a.Tone = classifyActivity(a)
	return a
}

// classifyActivity buckets an event by its wording. activityType codes are
// numerous and not documented in a form worth hard-coding, and a code table
// that is wrong is worse than a keyword match that is approximate, so this
// reads the description the console itself shows. Order matters: "mitigation
// failed" must be caught before "mitigation".
func classifyActivity(a Activity) (kind, tone string) {
	text := strings.ToLower(a.Primary + " " + a.Secondary)
	has := func(words ...string) bool {
		for _, w := range words {
			if strings.Contains(text, w) {
				return true
			}
		}
		return false
	}
	remediation := has("mitigat", "quarantin", "kill", "remediat", "rollback", "rolled back")
	switch {
	case remediation && has("fail", "unable", "could not"):
		return "failed", "crit"
	case a.ThreatID != "" && has("resolved") && !has("unresolved"):
		return "closed", "muted"
	case remediation:
		return "mitigated", "ok"
	case a.ThreatID != "" && has("verdict", "false positive", "benign"):
		return "verdict", "info"
	case has("detected", "malicious", "suspicious", "new threat"):
		return "detected", "crit"
	case a.ThreatID != "":
		return "threat", "warn"
	case has("offline", "disconnected", "uninstall", "decommission", "tamper"):
		return "agent", "warn"
	case a.AgentID != "":
		return "agent", "info"
	default:
		return "console", "muted"
	}
}

// fetchActivities reads the newest events. since, when non-empty, limits the
// read to events created after it, so a quiet tick returns an empty page.
func (c *client) fetchActivities(ctx context.Context, since string) ([]Activity, error) {
	q := url.Values{}
	q.Set("limit", strconv.Itoa(activityPageSize))
	q.Set("sortBy", "createdAt")
	q.Set("sortOrder", "desc")
	if since != "" {
		q.Set("createdAt__gt", since)
	}
	var page struct {
		Data []rawActivity `json:"data"`
	}
	if err := c.get(ctx, activityPath, q, &page); err != nil {
		return nil, err
	}
	out := make([]Activity, 0, len(page.Data))
	for _, r := range page.Data {
		out = append(out, r.toActivity())
	}
	return out, nil
}

// activityTime parses an event time; S1 uses RFC3339 with fractional seconds.
func activityTime(s string) time.Time {
	t, err := time.Parse(time.RFC3339Nano, s)
	if err != nil {
		return time.Time{}
	}
	return t
}

// mergeActivities folds fresh events into the held ones: deduplicated by id,
// newest first, capped at activityKeep.
func mergeActivities(fresh, held []Activity) []Activity {
	seen := map[string]bool{}
	out := make([]Activity, 0, len(fresh)+len(held))
	for _, list := range [][]Activity{fresh, held} {
		for _, a := range list {
			key := a.ID
			if key == "" {
				key = a.CreatedAt + "|" + a.Primary
			}
			if seen[key] {
				continue
			}
			seen[key] = true
			out = append(out, a)
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		ti, tj := activityTime(out[i].CreatedAt), activityTime(out[j].CreatedAt)
		if !ti.Equal(tj) {
			return ti.After(tj)
		}
		return out[i].CreatedAt > out[j].CreatedAt
	})
	if len(out) > activityKeep {
		out = out[:activityKeep]
	}
	return out
}

// activityState is the poller's private feed bookkeeping.
type activityState struct {
	feed          ActivityFeed
	fails         int
	retryAt       time.Time
	noIncremental bool
}

// due reports whether the feed should be read on this tick.
func (s *activityState) due(now time.Time) bool {
	return s.retryAt.IsZero() || !now.Before(s.retryAt)
}

// since returns the createdAt__gt value for the next read, or "" for a full
// read: on the first read, after incremental mode was refused, or when the
// newest held time cannot be parsed.
func (s *activityState) since() string {
	if s.noIncremental || len(s.feed.Items) == 0 {
		return ""
	}
	t := activityTime(s.feed.Items[0].CreatedAt)
	if t.IsZero() {
		return ""
	}
	return s1Time(t)
}

// apply records one attempt's outcome. usedSince says whether the attempt was
// incremental; base is the fast interval the backoff grows from.
func (s *activityState) apply(now time.Time, fresh []Activity, err error, usedSince bool, base time.Duration) {
	stamp := now.UTC().Format(time.RFC3339)
	s.feed.CheckedAt = stamp
	if err == nil {
		s.feed.Available = true
		s.feed.Error = ""
		s.feed.RetryAt = ""
		s.feed.UpdatedAt = stamp
		s.feed.Items = mergeActivities(fresh, s.feed.Items)
		s.fails = 0
		s.retryAt = time.Time{}
		return
	}
	// The plain form worked before and only the incremental form is refused:
	// drop the filter and try again on the very next tick, no backoff.
	if usedSince && statusOf(err) == http.StatusBadRequest && !s.noIncremental {
		s.noIncremental = true
		s.feed.Error = "incremental read refused, retrying without it: " + err.Error()
		return
	}
	s.feed.Available = false
	s.feed.Error = err.Error()
	s.fails++
	wait := base
	for i := 1; i < s.fails && wait < activityMaxBackoff; i++ {
		wait *= 2
	}
	if wait > activityMaxBackoff {
		wait = activityMaxBackoff
	}
	s.retryAt = now.Add(wait)
	s.feed.RetryAt = s.retryAt.UTC().Format(time.RFC3339)
}
