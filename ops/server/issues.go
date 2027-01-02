package main

import (
	"fmt"
	"sort"
	"strings"
	"time"
)

// issues is the "needs attention" list: everything wrong right now, across the
// network, security and the desk, worst first. Each line says what and where,
// and goes to the page that shows it.
func (b *Builder) issues(st State, now time.Time) []Issue {
	out := []Issue{}
	add := func(i Issue) { out = append(out, i) }
	stale := []string{}
	var staleSince int64
	note := func(c Check, name string) bool {
		if c.State != stateStale {
			return false
		}
		stale = append(stale, name)
		if staleSince == 0 || (c.Since > 0 && c.Since < staleSince) {
			staleSince = c.Since
		}
		return true
	}

	for _, s := range st.Sites {
		to := "/sites/" + s.Slug
		var down, working []Check
		for _, l := range s.Links {
			switch l.State {
			case stateDown:
				down = append(down, l)
			case stateStale:
				note(l, s.Name+" "+l.Label)
			case stateOK, stateWarn:
				working = append(working, l)
			}
		}
		if s.State == stateDown {
			// It went dark when its last link did.
			newest := down[0]
			for _, l := range down {
				if l.Since > newest.Since {
					newest = l
				}
			}
			detail := "The internet link is down"
			if len(down) > 1 {
				detail = "Both internet links are down"
			}
			if len(down) > 2 {
				detail = "Every internet link is down"
			}
			add(Issue{ID: "site:" + s.Slug, Severity: "crit", Area: "network", Title: s.Name + " is offline",
				Detail: detail, Site: s.Slug, Since: newest.Since, SinceMin: newest.SinceMin, To: to})
			// Its phones and gateway are down because it is. Listing them
			// again would bury the one line that matters.
			continue
		}
		for _, l := range down {
			detail := fmt.Sprintf("%s is down", carrier(l))
			if len(working) > 0 {
				detail += ", running on " + carrier(working[0])
			}
			add(Issue{ID: "link:" + l.Key, Severity: "warn", Area: "network", Title: s.Name + " is on one link",
				Detail: detail, Site: s.Slug, Since: l.Since, SinceMin: l.SinceMin, To: to})
		}
		part := func(c *Check, area, what, downTitle, warnTitle string) {
			if c == nil || c.Reason == reasonMissedOne || c.Reason == reasonUnseen || note(*c, s.Name+" "+what) {
				return
			}
			switch c.State {
			case stateDown:
				add(Issue{ID: area + ":" + c.Key, Severity: "crit", Area: area, Title: s.Name + " " + downTitle,
					Detail: c.Reason, Site: s.Slug, Since: c.Since, SinceMin: c.SinceMin, To: to})
			case stateWarn:
				add(Issue{ID: area + ":" + c.Key, Severity: "warn", Area: area, Title: s.Name + " " + warnTitle,
					Detail: c.Reason, Site: s.Slug, Since: c.Since, SinceMin: c.SinceMin, To: to})
			}
		}
		for _, l := range s.Links {
			if l.Reason == reasonNoPing {
				add(Issue{ID: "ping:" + l.Key, Severity: "warn", Area: "network", Title: s.Name + " does not answer pings",
					Detail: carrier(l) + " works. Let its firewall answer pings", Site: s.Slug, Since: l.Since, SinceMin: l.SinceMin, To: to})
			}
		}
		for _, m := range s.Modems {
			part(&m, "network", m.Label, m.Label+" is down", m.Label+" needs a look")
		}
		part(s.Phones, "phones", "phones", "phones are down", "has phones offline")
		part(s.Firewall, "network", "firewall", "firewall is down", "firewall needs a look")
		part(s.Switches, "network", "switches", "switches are down", "has a switch to look at")
		for _, c := range s.Other {
			part(&c, "network", c.Label, c.Label+" is down", c.Label+" needs a look")
		}
		part(s.Wifi, "wifi", "Wi-Fi", "Wi-Fi is down", "has Wi-Fi trouble")
	}

	areas := map[string]string{"domain": "servers", "shares": "shares", "apps": "apps", "other": "servers"}
	for _, g := range st.Groups {
		dead := map[string]bool{}
		for _, c := range g.Checks {
			dead[c.Label] = c.State == stateDown
		}
		for _, c := range g.Checks {
			name := c.Label
			if server, isDNS := strings.CutPrefix(name, "DNS "); isDNS && dead[server] {
				continue // the server being down already says it
			}
			if g.Kind == "shares" {
				name = c.Label + " share"
			}
			if note(c, name) || (c.State != stateDown && c.State != stateWarn) {
				continue
			}
			title, sev := name+" is down", "crit"
			if c.State == stateWarn {
				title, sev = name+" needs a look", "warn"
			}
			add(Issue{ID: "check:" + c.Key, Severity: sev, Area: areas[g.Kind], Title: title,
				Detail: c.Reason, Since: c.Since, SinceMin: c.SinceMin, To: "/servers"})
		}
	}

	for _, m := range st.Security.Act {
		title := m.Name + ": threat not stopped"
		switch m.State {
		case "failed":
			title = "Clean-up failed on " + m.Name
		case "working":
			title = m.Name + " is being worked on"
		}
		sev := "crit"
		if m.State == "working" {
			sev = "warn"
		}
		add(Issue{ID: "threat:" + m.Name, Severity: sev, Area: "security", Title: title,
			Detail: threatNames(m.Threats), Site: m.Site, Since: m.Newest, To: "/security?machine=" + m.Name})
	}
	if s := st.Security; s.LicTotal > 0 && s.LicUsed > s.LicTotal {
		add(Issue{ID: "licences", Severity: "warn", Area: "security", Title: "SentinelOne is over its licences",
			Detail: fmt.Sprintf("%d in use, %d paid for", s.LicUsed, s.LicTotal), To: "/security/computers"})
	}
	if s := st.Security; s.Configured && !s.OK && s.Error != "" {
		detail := "Security numbers are from the last good read"
		if !s.Known {
			detail = "There are no security numbers until it does"
		}
		add(Issue{ID: "s1", Severity: "warn", Area: "monitoring", Title: "SentinelOne is not answering", Detail: detail, To: "/security"})
	}
	if d := st.Desk; d.Configured && !d.OK && d.Error != "" {
		detail := "Ticket numbers are from the last good read"
		if !d.Known {
			detail = "There are no ticket numbers until it does"
		}
		add(Issue{ID: "jira", Severity: "warn", Area: "monitoring", Title: "Jira is not answering", Detail: detail, To: "/desk"})
	}
	if d := st.Desk; d.Breached > 0 {
		add(Issue{ID: "sla", Severity: "warn", Area: "desk", Title: plural(d.Breached, "ticket is past its SLA", "tickets are past their SLA"),
			Detail: dueText(d.DueSoon), To: "/desk"})
	} else if d.DueSoon > 0 {
		add(Issue{ID: "sla", Severity: "warn", Area: "desk", Title: dueText(d.DueSoon), Detail: "The SLA clock is running", To: "/desk"})
	}
	if len(stale) > 0 {
		sort.Strings(stale)
		title := stale[0] + " stopped reporting"
		if len(stale) > 1 {
			title = fmt.Sprintf("%d checks stopped reporting", len(stale))
		}
		detail := "Its last result is too old to trust"
		if len(stale) > 1 {
			detail = list(stale, 3)
		}
		add(Issue{ID: "stale", Severity: "warn", Area: "monitoring", Title: title, Detail: detail, Since: staleSince, To: "/sites"})
	}

	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Severity != out[j].Severity {
			return out[i].Severity == "crit"
		}
		return out[i].Since > out[j].Since
	})
	return out
}

func carrier(l Check) string {
	if l.ISP != "" {
		return l.ISP
	}
	return l.Label
}

func dueText(n int) string {
	if n == 0 {
		return "No others run out in the next two hours"
	}
	return plural(n, "ticket runs out within two hours", "tickets run out within two hours")
}

func threatNames(threats []Threat) string {
	seen := map[string]bool{}
	names := []string{}
	for _, t := range threats {
		n := threatLabel(t)
		if !seen[n] {
			seen[n] = true
			names = append(names, n)
		}
	}
	return list(names, 2)
}

// threatLabel replaces a name that is only a file hash, which tells a reader
// nothing, with what kind of thing it is.
func threatLabel(t Threat) string {
	n := strings.TrimSpace(t.Name)
	bare := strings.TrimSuffix(n, ".exe")
	hex := len(bare) >= 32
	for _, r := range bare {
		if !strings.ContainsRune("0123456789abcdefABCDEF", r) {
			hex = false
			break
		}
	}
	if n == "" || hex {
		if t.Kind != "" && !strings.EqualFold(t.Kind, "general") {
			return "Unnamed " + strings.ToLower(t.Kind)
		}
		return "Unnamed file"
	}
	return n
}

func list(names []string, show int) string {
	if len(names) <= show {
		return strings.Join(names, ", ")
	}
	return fmt.Sprintf("%s and %d more", strings.Join(names[:show], ", "), len(names)-show)
}

// Outage is one stretch of a check being down. To is 0 while it lasts.
type Outage struct {
	Key   string `json:"key"`
	Site  string `json:"site"`
	Name  string `json:"name"`
	Label string `json:"label"`
	From  int64  `json:"from"`
	To    int64  `json:"to"`
}

// minOutage drops single missed pings, which are noise and not outages.
const minOutage = 90 * time.Second

func outagesOf(events []engEvent) []Outage {
	out := []Outage{}
	var from time.Time
	for _, ev := range events {
		switch ev.Type {
		case "UNHEALTHY":
			if from.IsZero() {
				from = ev.Timestamp
			}
		case "HEALTHY":
			if !from.IsZero() && ev.Timestamp.Sub(from) >= minOutage {
				out = append(out, Outage{From: from.UnixMilli(), To: ev.Timestamp.UnixMilli()})
			}
			from = time.Time{}
		}
	}
	if !from.IsZero() {
		out = append(out, Outage{From: from.UnixMilli()})
	}
	return out
}

// recent is the last seven days in one list: links that dropped and came back,
// and what SentinelOne did.
func (b *Builder) recent(st State, now time.Time) []Event {
	from := now.AddDate(0, 0, -7).UnixMilli()
	out := []Event{}
	add := func(at int64, tone, area, title, to string) {
		if at >= from && at <= now.UnixMilli()+60_000 {
			out = append(out, Event{At: at, Tone: tone, Area: area, Title: title, To: to})
		}
	}
	span := func(key, area, what, to string) {
		for _, o := range outagesOf(b.eng.events[key]) {
			// One line per outage: while it lasts, when it began; after, how
			// long it was.
			if o.To == 0 {
				add(o.From, "err", area, what+" went down", to)
			} else {
				add(o.To, "ok", area, what+" is back after "+ago(time.Duration(o.To-o.From)*time.Millisecond), to)
			}
		}
	}
	for _, s := range st.Sites {
		for _, l := range s.Links {
			span(l.Key, "network", s.Name+" "+carrier(l), "/sites/"+s.Slug)
		}
	}
	for _, g := range st.Groups {
		for _, c := range g.Checks {
			span(c.Key, "servers", c.Label, "/servers")
		}
	}
	stopped := map[string]bool{}
	for _, a := range b.eng.s1.Activity.Items {
		if a.Kind == "mitigated" {
			stopped[a.ThreatID] = true
		}
	}
	tones := map[string]string{"detected": "err", "failed": "err", "mitigated": "ok"}
	for _, a := range b.eng.s1.Activity.Items {
		tone, ok := tones[a.Kind]
		if !ok || (a.Kind == "detected" && stopped[a.ThreatID]) {
			continue // found and stopped is one event, told by "stopped"
		}
		title := "Threat stopped"
		if a.Kind == "detected" {
			title = "Threat found"
		} else if a.Kind == "failed" {
			title = "Threat clean-up failed"
		}
		if a.Endpoint != "" {
			title += " on " + a.Endpoint
		}
		to := "/security"
		if a.Endpoint != "" {
			to += "?machine=" + a.Endpoint
		}
		add(millis(a.CreatedAt), tone, "security", title, to)
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].At > out[j].At })
	// Several threats on one computer within the hour are one line.
	merged := out[:0]
	for _, e := range out {
		if n := len(merged); n > 0 && merged[n-1].Title == e.Title && merged[n-1].At-e.At < time.Hour.Milliseconds() {
			merged[n-1].Count++
			continue
		}
		e.Count = 1
		merged = append(merged, e)
	}
	if len(merged) > 40 {
		merged = merged[:40]
	}
	return merged
}

// ago is a duration in its largest sensible unit.
func ago(d time.Duration) string {
	switch {
	case d < time.Minute:
		return "under a minute"
	case d < time.Hour:
		return fmt.Sprintf("%d min", int(d.Minutes()))
	case d < 48*time.Hour:
		h, m := int(d.Hours()), int(d.Minutes())%60
		if h >= 10 || m == 0 {
			return fmt.Sprintf("%d h", h)
		}
		return fmt.Sprintf("%d h %d min", h, m)
	}
	return fmt.Sprintf("%d days", int(d.Hours()/24))
}
