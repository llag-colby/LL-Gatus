package main

import (
	"slices"
	"strings"
	"testing"
	"time"
)

var noon = time.Date(2026, 12, 15, 18, 0, 0, 0, time.UTC)

func testBuilder() *Builder {
	cfg := Config{Timezone: time.UTC, Hide: map[string]bool{"hypervisors": true}}
	return newBuilder(cfg, newEngine("http://engine.invalid", time.UTC), newS1Reader(cfg, func() {}))
}

// endpoint makes results one minute apart, the newest at noon. "+" is a good
// check, "-" a missed one, "!" a refusal with a reason, "~" good with a warning.
func endpoint(name, group, pattern string) engEndpoint {
	ep := engEndpoint{Name: name, Group: group, Key: strings.ToLower(group + "_" + name)}
	for i, c := range pattern {
		r := engResult{Hostname: "192.0.2.1", Success: c == '+' || c == '~', Duration: 20 * time.Millisecond,
			Timestamp: noon.Add(-time.Duration(len(pattern)-1-i) * time.Minute)}
		switch c {
		case '!':
			r.Errors = []string{"dial tcp: connection refused"}
		case '~':
			r.Errors = []string{"3 of 24 phones offline"}
		}
		ep.Results = append(ep.Results, r)
	}
	return ep
}

func TestCheckState(t *testing.T) {
	t.Parallel()
	b := testBuilder()
	for _, tc := range []struct{ name, pattern, state, reason string }{
		{"working", "++++", stateOK, ""},
		{"one missed ping", "+++-", stateWarn, "Missed one check"},
		{"two missed pings", "++--", stateDown, "No answer"},
		{"a refusal counts at once", "+++!", stateDown, "Connection refused"},
		{"a warning", "++~~", stateWarn, "3 of 24 phones offline"},
		{"nothing yet", "", stateNone, ""},
	} {
		c := b.checkOf(endpoint("Hoover", "WAN 1", tc.pattern), noon)
		if c.State != tc.state || c.Reason != tc.reason {
			t.Errorf("%s: got %s %q", tc.name, c.State, c.Reason)
		}
	}
	old := b.checkOf(endpoint("Hoover", "WAN 1", "++++"), noon.Add(time.Hour))
	if old.State != stateStale || old.Since != noon.UnixMilli() {
		t.Errorf("an hour-old result is %s since %d", old.State, old.Since)
	}
	blind := endpoint("Hoover", "SMB", "+")
	blind.Results[0].Success, blind.Results[0].Errors = false, []string{"no SMB reporting (collector offline)"}
	if c := b.checkOf(blind, noon); c.State != stateStale {
		t.Errorf("a silent collector reads as %s", c.State)
	}
	b.eng.paused["wan 1_hoover"] = true
	if c := b.checkOf(endpoint("Hoover", "WAN 1", "----"), noon); c.State != stateOff {
		t.Errorf("a paused check reads as %s", c.State)
	}
}

// The results only reach back 50 checks. The up and down record knows better.
func TestDownSinceReachesPastTheResults(t *testing.T) {
	t.Parallel()
	b := testBuilder()
	ep := endpoint("Hoover", "WAN 1", "-----")
	c := b.checkOf(ep, noon)
	if !c.SinceMin {
		t.Fatal("without a record, the start can only be a lower bound")
	}
	began := noon.Add(-5 * time.Hour)
	b.eng.events[ep.Key] = []engEvent{{Type: "HEALTHY", Timestamp: noon.Add(-99 * time.Hour)}, {Type: "UNHEALTHY", Timestamp: began}}
	if c = b.checkOf(ep, noon); c.SinceMin || c.Since != began.UnixMilli() {
		t.Fatalf("got %d, lower bound %v", c.Since, c.SinceMin)
	}
}

func TestSiteState(t *testing.T) {
	t.Parallel()
	link := func(s string) Check { return Check{State: s} }
	for _, tc := range []struct {
		name string
		site Site
		want string
	}{
		{"both links up", Site{Links: []Check{link(stateOK), link(stateOK)}}, stateOK},
		{"one of two down", Site{Links: []Check{link(stateOK), link(stateDown)}}, stateWarn},
		{"both down", Site{Links: []Check{link(stateDown), link(stateDown)}}, stateDown},
		{"only link down", Site{Links: []Check{link(stateDown)}}, stateDown},
		{"down with the other paused", Site{Links: []Check{link(stateDown), link(stateOff)}}, stateDown},
		{"phones down is not a site down", Site{Links: []Check{link(stateOK)}, Phones: &Check{State: stateDown}}, stateWarn},
	} {
		if got := siteState(tc.site); got != tc.want {
			t.Errorf("%s: got %s, want %s", tc.name, got, tc.want)
		}
	}
}

func TestUptimeAndStrip(t *testing.T) {
	t.Parallel()
	days := []Day{{"2026-10-01", 0, 1000}, {"2026-12-14", 1, 100}, {"2026-12-15", 0.5, 100}}
	if got := uptimeOf(days, 30, noon); got != 0.75 {
		t.Errorf("uptime is %v, a day from October should not count", got)
	}
	if got := uptimeOf(nil, 30, noon); got != -1 {
		t.Errorf("no data gives %v", got)
	}
	s := strip(days, noon)
	if len(s) != 30 || s[29] != 0.5 || s[28] != 1 || s[27] != -1 {
		t.Errorf("strip is %v", s)
	}
}

func TestBestDaysTakesTheBetterLink(t *testing.T) {
	t.Parallel()
	got := bestDays([]Check{{days: []Day{{"2026-12-14", 0.2, 10}}}, {days: []Day{{"2026-12-14", 1, 10}, {"2026-12-15", 0.9, 10}}}})
	if len(got) != 2 || got[0].Up != 1 || got[1].Up != 0.9 {
		t.Fatalf("got %+v", got)
	}
}

func TestBuildSortsChecksIntoSitesAndGroups(t *testing.T) {
	t.Parallel()
	b := testBuilder()
	b.eng.reachedAt = noon
	b.eng.endpoints = []engEndpoint{
		endpoint("Hoover", "WAN 1 (ATT Fiber)", "++--"),
		endpoint("Hoover", "WAN 2 (Comcast Coax)", "++++"),
		endpoint("Cullman", "WAN 1 (ATT Fiber)", "++--"),
		endpoint("K:", "SMB Shares", "++++"),
		endpoint("FL-HV01", "Hypervisors", "----"),
	}
	st := b.build(noon)
	if len(st.Sites) != 2 {
		t.Fatalf("got %d sites", len(st.Sites))
	}
	byName := map[string]Site{}
	for _, s := range st.Sites {
		byName[s.Name] = s
	}
	if s := byName["Hoover"]; s.State != stateWarn || len(s.Links) != 2 || s.Links[0].ISP != "ATT Fiber" {
		t.Errorf("Hoover is %+v", s)
	}
	if byName["Cullman"].State != stateDown {
		t.Errorf("Cullman is %s", byName["Cullman"].State)
	}
	for _, g := range st.Groups {
		if strings.EqualFold(g.Name, "hypervisors") {
			t.Error("the hidden group is showing")
		}
	}
	var titles []string
	for _, i := range st.Issues {
		titles = append(titles, i.Severity+" "+i.Title)
	}
	all := strings.Join(titles, "; ")
	if !strings.Contains(all, "crit Cullman is offline") || !strings.Contains(all, "warn Hoover is on one link") {
		t.Errorf("issues are %q", all)
	}
	if strings.Contains(all, "HV01") {
		t.Errorf("a hidden group raised an issue: %q", all)
	}
}

func TestOutagesOf(t *testing.T) {
	t.Parallel()
	ev := func(kind string, min int) engEvent {
		return engEvent{Type: kind, Timestamp: noon.Add(time.Duration(min) * time.Minute)}
	}
	got := outagesOf([]engEvent{
		ev("START", 0), ev("HEALTHY", 1),
		ev("UNHEALTHY", 10), ev("HEALTHY", 11), // one missed ping
		ev("UNHEALTHY", 20), ev("HEALTHY", 50),
		ev("UNHEALTHY", 60),
	})
	if len(got) != 2 || got[0].To-got[0].From != (30*time.Minute).Milliseconds() || got[1].To != 0 {
		t.Fatalf("got %+v", got)
	}
}

func TestRecentMergesRepeats(t *testing.T) {
	t.Parallel()
	b := testBuilder()
	ago := func(min int) string { return noon.Add(-time.Duration(min) * time.Minute).Format(time.RFC3339Nano) }
	b.eng.s1.Activity.Items = []Activity{
		{Kind: "detected", ThreatID: "1", Endpoint: "A-1", CreatedAt: ago(5)},
		{Kind: "detected", ThreatID: "2", Endpoint: "A-1", CreatedAt: ago(9)},
		{Kind: "detected", ThreatID: "3", Endpoint: "B-2", CreatedAt: ago(30)},
		{Kind: "mitigated", ThreatID: "3", Endpoint: "B-2", CreatedAt: ago(29)},
		{Kind: "detected", ThreatID: "4", Endpoint: "C-3", CreatedAt: ago(60 * 24 * 8)},
	}
	got := b.recent(State{}, noon)
	if len(got) != 2 {
		t.Fatalf("got %+v", got)
	}
	if got[0].Title != "Threat found on A-1" || got[0].Count != 2 {
		t.Errorf("first is %+v", got[0])
	}
	if got[1].Title != "Threat stopped on B-2" || got[1].Tone != "ok" {
		t.Errorf("second is %+v", got[1])
	}
}

func TestDesk(t *testing.T) {
	t.Parallel()
	in := func(d time.Duration) int64 { return noon.Add(d).UnixMilli() }
	for _, tc := range []struct {
		ticket Ticket
		want   bool
	}{
		{Ticket{SLABreachEpoch: in(time.Hour)}, true},
		{Ticket{SLABreachEpoch: in(3 * time.Hour)}, false},
		{Ticket{SLABreachEpoch: in(time.Hour), SLAPaused: true}, false},
		{Ticket{SLABreachEpoch: in(-time.Hour), SLABreached: true}, false},
		{Ticket{}, false},
	} {
		if got := dueSoon(tc.ticket, noon); got != tc.want {
			t.Errorf("%+v: got %v", tc.ticket, got)
		}
	}
	b := testBuilder()
	if d := b.desk(noon); d.Configured || d.Known || d.Urgent == nil {
		t.Errorf("without Jira: %+v", d)
	}
}

// A console that has never answered must not read as "no threats".
func TestSilenceIsNotAnAllClear(t *testing.T) {
	t.Parallel()
	b := testBuilder()
	b.s1.base, b.s1.token = "https://console.example", "x"
	b.s1.threatErr = "SentinelOne could not be reached."
	st := b.build(noon)
	if s := st.Security; !s.Configured || s.Known || s.OK || s.Error == "" {
		t.Errorf("never read: %+v", s)
	}
	found := false
	for _, i := range st.Issues {
		found = found || i.ID == "s1"
	}
	if !found {
		t.Errorf("nothing says SentinelOne is silent: %+v", st.Issues)
	}

	b.s1.threatErr, b.s1.threatsAt, b.s1.machinesAt = "", noon, noon
	b.s1.machines = []Machine{{ID: "1", Name: "A", Online: true, UpToDate: true}, {ID: "2", Name: "B"}}
	if s := b.build(noon).Security; !s.Known || !s.OK || s.Total != 2 || s.Online != 1 || s.Outdated != 1 {
		t.Errorf("read without the current dashboard's help: %+v", s)
	}
}

func TestReadErrors(t *testing.T) {
	t.Parallel()
	got := readErrors([][2]string{{"computers", "Down."}, {"threat history", ""}, {"vulnerabilities", "Down."}})
	if len(got) != 1 || got[0] != "Could not read computers and vulnerabilities. Down." {
		t.Errorf("got %q", got)
	}
}

func TestADeadServerIsOneIssue(t *testing.T) {
	t.Parallel()
	st := State{Groups: []Group{{Name: "Domain Controllers", Kind: "domain", Checks: []Check{
		{Key: "a", Label: "DC01", State: stateDown}, {Key: "b", Label: "DNS DC01", State: stateDown},
		{Key: "c", Label: "DC02", State: stateOK}, {Key: "d", Label: "DNS DC02", State: stateDown},
	}}}}
	titles := []string{}
	for _, i := range testBuilder().issues(st, noon) {
		titles = append(titles, i.Title)
	}
	if len(titles) != 2 || !slices.Contains(titles, "DC01 is down") || !slices.Contains(titles, "DNS DC02 is down") {
		t.Errorf("got %q", titles)
	}
}

func TestPartOf(t *testing.T) {
	t.Parallel()
	for group, want := range map[string]string{
		"WAN 1 (ATT Fiber)": partLink, "WAN 1": partLink, "Modem 1": partModem, "WAN 2 Modem": partModem,
		"Firewall": partFirewall, "Gateway": partFirewall, "Core Switch": partSwitch, "Switch 3": partSwitch, "MDF": partSwitch,
		"Wireless": partWifi, "Wi-Fi": partWifi, "AP Lobby": partWifi, "Phones": partPhones, "Controller": partOther, "Map server": partOther,
	} {
		if got := partOf(group); got != want {
			t.Errorf("%s is a %s, want %s", group, got, want)
		}
	}
}

func unifiSnap(detail string) sideSnapshot {
	return sideSnapshot{Counts: Counts{"wansUp": 1}, Detail: []byte(detail)}
}

func buildOne(t *testing.T, b *Builder) (Site, []Issue) {
	t.Helper()
	st := b.build(noon)
	if len(st.Sites) != 1 {
		t.Fatalf("got %d sites", len(st.Sites))
	}
	return st.Sites[0], st.Issues
}

// A store without UniFi: every part is a ping somebody added.
func TestPingedPartsFillTheBoxes(t *testing.T) {
	t.Parallel()
	b := testBuilder()
	b.eng.endpoints = []engEndpoint{
		endpoint("Hoover", "WAN 1 (ATT Fiber)", "++++"), endpoint("Hoover", "Modem 1", "++--"), endpoint("Hoover", "Gateway", "++++"),
		endpoint("Hoover", "Core Switch", "++++"), endpoint("Hoover", "Parts Switch", "++--"), endpoint("Hoover", "Controller", "++--"),
	}
	s, issues := buildOne(t, b)
	if s.State != stateWarn {
		t.Errorf("only losing the internet takes a site down, got %s", s.State)
	}
	if len(s.Modems) != 1 || s.Modems[0].State != stateDown || s.Firewall == nil || s.Firewall.Ms != 20 || s.Firewall.Host == "" {
		t.Errorf("modems %+v, firewall %+v", s.Modems, s.Firewall)
	}
	if w := s.Switches; w == nil || w.State != stateWarn || w.Reason != "Parts Switch is offline" || w.Counts["online"] != 1 || w.Since == 0 {
		t.Errorf("switches %+v", s.Switches)
	}
	var titles []string
	for _, i := range issues {
		titles = append(titles, i.Title)
	}
	for _, want := range []string{"Hoover Modem 1 is down", "Hoover has a switch to look at", "Hoover Controller is down"} {
		if !slices.Contains(titles, want) {
			t.Errorf("%q is missing from %q", want, titles)
		}
	}
}

func TestSwitchesFromUniFi(t *testing.T) {
	t.Parallel()
	b := testBuilder()
	b.ignore = map[string]bool{"old one": true}
	fw := endpoint("Hoover", "Firewall", "++++")
	b.eng.endpoints = []engEndpoint{endpoint("Hoover", "Gateway", "++++"), endpoint("Hoover", "WAN 1", "++++"), fw}
	b.eng.unifi[fw.Key] = unifiSnap(`{"devices":[{"name":"MDF","switch":true,"state":"ONLINE"},{"name":"Parts","switch":true,"state":"OFFLINE"},
		{"name":"Old one","switch":true,"state":"OFFLINE"},{"name":"AP","state":"OFFLINE"}]}`)
	s, _ := buildOne(t, b)
	if w := s.Switches; w == nil || w.State != stateWarn || w.Reason != "Parts is offline" || w.Counts["total"] != 2 {
		t.Fatalf("switches %+v", s.Switches)
	}
	// What UniFi says and the ping of its address are one box.
	if f := s.Firewall; f.Key != fw.Key || f.Counts["wansUp"] != 1 || f.Ms != 20 {
		t.Errorf("firewall %+v", f)
	}
	// An hour later nothing has been heard, so the switches are not known to work.
	if old := b.build(noon.Add(time.Hour)).Sites[0].Switches; old.State != stateStale {
		t.Errorf("old news reads as %s", old.State)
	}
	// Nor are they when the gateway they are seen through is down.
	b.eng.endpoints[2] = endpoint("Hoover", "Firewall", "----")
	s, issues := buildOne(t, b)
	if s.Switches.State != stateStale || s.Switches.Reason != reasonUnseen {
		t.Errorf("switches behind a dead gateway: %+v", s.Switches)
	}
	for _, i := range issues {
		if strings.Contains(i.Title, "switch") {
			t.Errorf("the dead gateway already says it: %+v", i)
		}
	}
}

func TestUptimeOfASiteThatIgnoresPings(t *testing.T) {
	t.Parallel()
	b := testBuilder()
	wan, fw := endpoint("Hoover", "WAN 1", "-----"), endpoint("Hoover", "Firewall", "++++")
	b.eng.endpoints = []engEndpoint{wan, fw}
	b.eng.unifi[fw.Key] = unifiSnap(`{"wans":[{"up":true,"ip":"192.0.2.1"}]}`)
	today := noon.In(b.cfg.Timezone).Format("2006-01-02")
	b.eng.days[wan.Key] = []Day{{Date: today, Up: 0, Checks: 100}}
	b.eng.days[fw.Key] = []Day{{Date: today, Up: 1, Checks: 100}}
	if s, _ := buildOne(t, b); s.Month != 1 || s.Links[0].Month != 0 {
		t.Errorf("site %v, link %v", s.Month, s.Links[0].Month)
	}
}

func TestAGatewayThatReportsIsNotOffline(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct{ name, pings, wans, want string }{
		{"pings dropped for a long time", "-----", `[{"up":true,"ip":"10.0.0.9"}]`, stateWarn},
		{"it only just went quiet", "+++--", `[{"up":true,"ip":"192.0.2.1"}]`, stateDown},
		{"the uplink is down", "-----", `[{"up":false,"ip":"192.0.2.1"}]`, stateDown},
	} {
		b := testBuilder()
		fw := endpoint("Hoover", "Firewall", "++++")
		b.eng.endpoints = []engEndpoint{endpoint("Hoover", "WAN 1", tc.pings), fw}
		b.eng.unifi[fw.Key] = unifiSnap(`{"wans":` + tc.wans + `}`)
		if s, _ := buildOne(t, b); s.State != tc.want || s.Links[0].State != tc.want {
			t.Errorf("%s: site %s, link %+v", tc.name, s.State, s.Links[0])
		}
	}
}
