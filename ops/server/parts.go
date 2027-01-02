package main

import (
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"sort"
	"strings"
	"time"
)

// A site is a chain: modem, internet link, firewall, switches, Wi-Fi, phones.
// The name of a row says which link of the chain it is, so a ping called
// "Gateway" or "Core Switch", added from the current dashboard, lands in the
// right box without being told.
const (
	partLink     = "link"
	partModem    = "modem"
	partFirewall = "firewall"
	partSwitch   = "switch"
	partWifi     = "wifi"
	partPhones   = "phones"
	partOther    = "other"
)

var partWords = []struct {
	part  string
	words *regexp.Regexp
}{
	{partModem, regexp.MustCompile(`(?i)\b(modem|ont)\b`)}, // before WAN: "WAN 1 Modem"
	{partLink, wanGroup},
	{partFirewall, regexp.MustCompile(`(?i)\b(firewall|gateway|router)\b`)},
	{partSwitch, regexp.MustCompile(`(?i)\b(switch|core|mdf|idf)`)},
	{partWifi, regexp.MustCompile(`(?i)\b(wireless|wi-?fi|access points?|ap)\b`)},
	{partPhones, regexp.MustCompile(`(?i)\b(phones?|pbx|voip)\b`)},
}

func partOf(group string) string {
	for _, p := range partWords {
		if p.words.MatchString(group) {
			return p.part
		}
	}
	return partOther
}

var stateRank = map[string]int{stateNone: 0, stateOff: 0, stateOK: 1, stateStale: 2, stateWarn: 3, stateDown: 4}

// join makes one box of two checks on the same thing, such as what UniFi says
// about a firewall and a ping of its address. The worse one speaks.
func join(have *Check, c Check) *Check {
	if have == nil {
		return &c
	}
	out, other := *have, c
	if stateRank[other.State] > stateRank[out.State] {
		out.State, out.Reason, out.Since, out.SinceMin = other.State, other.Reason, other.Since, other.SinceMin
	}
	if out.Counts == nil {
		out.Counts = other.Counts
	}
	if out.Host == "" {
		// The pinged one has an address, a time and a history worth showing.
		out.Host, out.Ms, out.Spark, out.Month, out.Strip = other.Host, other.Ms, other.Spark, other.Month, other.Strip
	}
	return &out
}

// Device is one switch.
type Device struct {
	Name   string `json:"name"`
	Model  string `json:"model,omitempty"`
	Online bool   `json:"online"`
	// Pinged is set for one watched by a ping and not by UniFi.
	Pinged bool `json:"pinged,omitempty"`

	check *Check
}

// rosterSwitches reads the switches out of what UniFi reports for a site.
func rosterSwitches(detail json.RawMessage, ignore map[string]bool) []Device {
	var d struct {
		Devices []struct {
			Name   string `json:"name"`
			Model  string `json:"model"`
			State  string `json:"state"`
			Switch bool   `json:"switch"`
		} `json:"devices"`
	}
	if json.Unmarshal(detail, &d) != nil {
		return nil
	}
	var out []Device
	for _, x := range d.Devices {
		if x.Switch && !ignore[strings.ToLower(x.Name)] {
			out = append(out, Device{Name: x.Name, Model: x.Model, Online: x.State == "ONLINE"})
		}
	}
	return out
}

// switches turns a site's switches into one check, or nil when it has none.
func switches(slug string, list []Device, source *Check) *Check {
	if len(list) == 0 {
		return nil
	}
	sort.SliceStable(list, func(i, j int) bool { return !list[i].Online && list[j].Online })
	c := Check{Key: "switches_" + slug, Label: "Switches", State: stateOK, Ms: -1, Month: -1}
	var off []string
	pinged := 0
	for _, d := range list {
		if !d.Online {
			off = append(off, d.Name)
		}
		if d.check == nil {
			continue
		}
		pinged++
		if d.Online && stateRank[d.check.State] > stateRank[c.State] {
			c.State, c.Reason, c.Since = d.check.State, d.Name+": "+lowerFirst(d.check.Reason), d.check.Since
		}
		if !d.Online && (c.Since == 0 || d.check.Since < c.Since) {
			c.Since, c.SinceMin = d.check.Since, d.check.SinceMin
		}
	}
	if len(list) == 1 && list[0].check != nil {
		// One pinged switch is simply that check.
		one := *list[0].check
		one.Label = list[0].Name
		return &one
	}
	c.Counts = Counts{"total": float64(len(list)), "online": float64(len(list) - len(off)), "offline": float64(len(off))}
	switch {
	case len(off) == len(list):
		c.State, c.Reason = stateDown, "No switch is online"
	case len(off) == 1:
		c.State, c.Reason = stateWarn, off[0]+" is offline"
	case len(off) > 1:
		c.State, c.Reason = stateWarn, fmt.Sprintf("%d of %d offline: %s", len(off), len(list), strings.Join(off[:min(3, len(off))], ", "))
	}
	// UniFi going quiet makes its last list old, whatever that list says. So
	// does a gateway that is down: it is what the list comes through.
	if pinged < len(list) && source != nil && source.State == stateStale {
		c.State, c.Reason, c.Since, c.SinceMin = stateStale, source.Reason, source.Since, source.SinceMin
	} else if pinged < len(list) && source != nil && source.State == stateDown && partOf(source.Label) == partFirewall {
		c.State, c.Reason, c.Since, c.SinceMin = stateStale, reasonUnseen, source.Since, source.SinceMin
	}
	return &c
}

func lowerFirst(s string) string {
	if s == "" {
		return s
	}
	return strings.ToLower(s[:1]) + s[1:]
}

const reasonNoPing = "Online, but it does not answer pings"

// reasonUnseen is for what sits behind something that is down.
const reasonUnseen = "Cannot be seen while the gateway is down"

// noticeAfter is how long UniFi may take to notice that a gateway has gone.
// Until then a failed ping is believed over it.
const noticeAfter = 10 * time.Minute

// trustGateway corrects a link that only looks down: some carriers and
// firewalls drop pings. When the site's own gateway is still reporting over
// the internet and says that uplink works, the site is online.
func trustGateway(s *Site, detail json.RawMessage, now time.Time) {
	if s.Firewall == nil || (s.Firewall.State != stateOK && s.Firewall.State != stateWarn) {
		return
	}
	var d gatewayDetail
	if json.Unmarshal(detail, &d) != nil {
		return
	}
	for i := range s.Links {
		l := &s.Links[i]
		if l.State != stateDown || (!l.SinceMin && now.Sub(time.UnixMilli(l.Since)) < noticeAfter) {
			continue
		}
		for _, w := range d.WANs {
			// With one link there is no doubt which uplink it is, even behind
			// a carrier's box that gives the gateway a private address.
			if w.Up && (w.IP == l.Host || len(s.Links) == 1) {
				l.State, l.Reason = stateWarn, reasonNoPing
				break
			}
		}
	}
}

// parts is everything watched at a site except its links, nil ones left out.
func (s *Site) parts() []*Check {
	out := []*Check{s.Firewall, s.Switches, s.Wifi, s.Phones}
	for i := range s.Modems {
		out = append(out, &s.Modems[i])
	}
	for i := range s.Other {
		out = append(out, &s.Other[i])
	}
	return slices.DeleteFunc(out, func(c *Check) bool { return c == nil })
}
