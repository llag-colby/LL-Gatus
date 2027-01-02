package main

import (
	"context"
	"encoding/json"
	"sort"
	"sync"
	"time"
)

// --- One site ----------------------------------------------------------------

type gatewayDetail struct {
	Gateway struct {
		Name    string `json:"name"`
		Model   string `json:"model"`
		Version string `json:"version"`
	} `json:"gateway"`
	WANs []struct {
		ID        string `json:"id"`
		Up        bool   `json:"up"`
		Plugged   bool   `json:"plugged"`
		IP        string `json:"ip"`
		SpeedType string `json:"speedType"`
	} `json:"wans"`
}

// AccessPoint is one Wi-Fi radio.
type AccessPoint struct {
	Name    string `json:"name"`
	Model   string `json:"model"`
	Online  bool   `json:"online"`
	Ignored bool   `json:"ignored,omitempty"`
}

// Uplink is one port on a gateway.
type Uplink struct {
	Name    string `json:"name"`
	Up      bool   `json:"up"`
	Plugged bool   `json:"plugged"`
	IP      string `json:"ip,omitempty"`
	Speed   string `json:"speed,omitempty"`
}

// Series is one line on a chart.
type Series struct {
	Name   string  `json:"name"`
	Points []Point `json:"points"`
}

// SitePage is one site, whole.
type SitePage struct {
	Now      int64         `json:"now"`
	Site     Site          `json:"site"`
	Latency  []Series      `json:"latency"`
	Outages  []Outage      `json:"outages"`
	Phones   []Phone       `json:"phones"`
	Gateway  string        `json:"gateway,omitempty"`
	Uplinks  []Uplink      `json:"uplinks"`
	APs      []AccessPoint `json:"aps"`
	Switches []Device      `json:"switches"`
	Machines []Machine     `json:"machines"`
	Threats  []Threat      `json:"threats"`
	Issues   []Issue       `json:"issues"`
}

func (b *Builder) sitePage(ctx context.Context, slug string, st State) (SitePage, bool) {
	out := SitePage{Now: time.Now().UnixMilli(), Latency: []Series{}, Outages: []Outage{}, Phones: []Phone{},
		Uplinks: []Uplink{}, APs: []AccessPoint{}, Switches: []Device{}, Machines: []Machine{}, Threats: []Threat{}, Issues: []Issue{}}
	found := false
	for _, s := range st.Sites {
		if s.Slug == slug {
			out.Site, found = s, true
		}
	}
	if !found {
		return out, false
	}
	for _, i := range st.Issues {
		if i.Site == slug {
			out.Issues = append(out.Issues, i)
		}
	}

	// The charts are read on demand, all links at once.
	lines := make([]Series, len(out.Site.Links))
	var wg sync.WaitGroup
	for i, l := range out.Site.Links {
		wg.Add(1)
		go func() {
			defer wg.Done()
			points, err := b.eng.latency(ctx, l.Key, "24h")
			if err != nil {
				points = []Point{}
			}
			lines[i] = Series{Name: l.Label, Points: points}
			if l.ISP != "" {
				lines[i].Name = l.ISP
			}
		}()
	}
	wg.Wait()
	out.Latency = lines

	b.eng.mu.RLock()
	defer b.eng.mu.RUnlock()
	for _, l := range out.Site.Links {
		for _, o := range outagesOf(b.eng.events[l.Key]) {
			o.Key, o.Site, o.Name, o.Label = l.Key, slug, out.Site.Name, carrier(l)
			out.Outages = append(out.Outages, o)
		}
	}
	sort.Slice(out.Outages, func(i, j int) bool { return out.Outages[i].From > out.Outages[j].From })
	if len(out.Outages) > 20 {
		out.Outages = out.Outages[:20]
	}
	if out.Site.Phones != nil {
		out.Phones = append(out.Phones, b.eng.phones[out.Site.Phones.Key].Phones...)
		sort.SliceStable(out.Phones, func(i, j int) bool {
			x, y := out.Phones[i], out.Phones[j]
			if x.Excluded != y.Excluded {
				return !x.Excluded
			}
			if x.Online != y.Online {
				return !x.Online
			}
			return x.Ext < y.Ext
		})
	}
	if out.Site.Firewall != nil {
		var d gatewayDetail
		if json.Unmarshal(b.eng.unifi[out.Site.Firewall.Key].Detail, &d) == nil {
			out.Gateway = d.Gateway.Model
			if out.Gateway == "" {
				out.Gateway = d.Gateway.Name
			}
			for _, w := range d.WANs {
				out.Uplinks = append(out.Uplinks, Uplink{w.ID, w.Up, w.Plugged, w.IP, w.SpeedType})
			}
		}
	}
	if out.Site.Wifi != nil {
		var d struct {
			APs []struct {
				Name    string `json:"name"`
				Model   string `json:"model"`
				State   string `json:"state"`
				Ignored bool   `json:"ignored"`
			} `json:"aps"`
		}
		if json.Unmarshal(b.eng.unifi[out.Site.Wifi.Key].Detail, &d) == nil {
			for _, a := range d.APs {
				out.APs = append(out.APs, AccessPoint{a.Name, a.Model, a.State == "ONLINE", a.Ignored})
			}
			sort.SliceStable(out.APs, func(i, j int) bool { return !out.APs[i].Online && out.APs[j].Online })
		}
	}
	out.Switches = append(out.Switches, out.Site.devices...)
	f := b.s1.assigned(b.addresses(), b.fixed)
	for _, m := range f.list {
		if m.Site == slug {
			out.Machines = append(out.Machines, m)
		}
	}
	for _, t := range b.mergedThreats(f) {
		if t.Site == slug {
			out.Threats = append(out.Threats, t)
		}
	}
	return out, true
}

// --- The report ----------------------------------------------------------------

// LinkReport is one internet link over the window.
type LinkReport struct {
	Site    string  `json:"site"`
	Slug    string  `json:"slug"`
	Label   string  `json:"label"`
	ISP     string  `json:"isp"`
	Up      float64 `json:"up"` // -1 unknown
	Outages int     `json:"outages"`
	DownMs  int64   `json:"downMs"`
	Longest int64   `json:"longestMs"`
	Days    []Day   `json:"days"`
}

// CarrierReport adds up one carrier's links.
type CarrierReport struct {
	Name    string  `json:"name"`
	Links   int     `json:"links"`
	Up      float64 `json:"up"`
	Outages int     `json:"outages"`
	DownMs  int64   `json:"downMs"`
}

// Report is the page for managers.
type Report struct {
	Now      int64           `json:"now"`
	Days     int             `json:"days"`
	From     string          `json:"from"`
	To       string          `json:"to"`
	SitesUp  float64         `json:"sitesUp"` // at least one link working
	Links    []LinkReport    `json:"links"`
	Carriers []CarrierReport `json:"carriers"`
	Threats  int             `json:"threats"`
	Stopped  int             `json:"stopped"`
	Daily    []ThreatDay     `json:"daily"`
	Security SecurityNow     `json:"security"`
	Desk     *DeskProject    `json:"desk,omitempty"`
}

func (b *Builder) report(window int, st State, now time.Time) Report {
	local := now.In(b.cfg.Timezone)
	fromDate := local.AddDate(0, 0, -window+1)
	start := time.Date(fromDate.Year(), fromDate.Month(), fromDate.Day(), 0, 0, 0, 0, b.cfg.Timezone)
	out := Report{Now: now.UnixMilli(), Days: window, From: start.Format("2006-01-02"), To: local.Format("2006-01-02"),
		SitesUp: -1, Links: []LinkReport{}, Carriers: []CarrierReport{}, Security: st.Security}

	b.eng.mu.RLock()
	siteGood, siteSeen := 0.0, 0
	type sum struct {
		good          float64
		checks, links int
		outages       int
		down          int64
	}
	carriers := map[string]*sum{}
	for _, s := range st.Sites {
		if up := uptimeOf(s.days, window-1, local); up >= 0 {
			siteGood += up
			siteSeen++
		}
		for _, l := range s.Links {
			row := LinkReport{Site: s.Name, Slug: s.Slug, Label: l.Label, ISP: l.ISP, Up: uptimeOf(l.days, window-1, local), Days: []Day{}}
			for _, d := range l.days {
				if d.Date >= out.From {
					row.Days = append(row.Days, d)
				}
			}
			for _, o := range outagesOf(b.eng.events[l.Key]) {
				end := o.To
				if end == 0 {
					end = now.UnixMilli()
				}
				begin := max(o.From, start.UnixMilli())
				if end <= begin {
					continue
				}
				row.Outages++
				row.DownMs += end - begin
				row.Longest = max(row.Longest, end-begin)
			}
			out.Links = append(out.Links, row)
			name := carrierFamily(l.ISP)
			if name == "" {
				continue
			}
			c := carriers[name]
			if c == nil {
				c = &sum{}
				carriers[name] = c
			}
			c.links++
			c.outages += row.Outages
			c.down += row.DownMs
			for _, d := range row.Days {
				c.good += d.Up * float64(d.Checks)
				c.checks += d.Checks
			}
		}
	}
	b.eng.mu.RUnlock()
	if siteSeen > 0 {
		out.SitesUp = siteGood / float64(siteSeen)
	}
	for name, c := range carriers {
		up := -1.0
		if c.checks > 0 {
			up = c.good / float64(c.checks)
		}
		out.Carriers = append(out.Carriers, CarrierReport{name, c.links, up, c.outages, c.down})
	}
	sort.Slice(out.Carriers, func(i, j int) bool {
		if out.Carriers[i].Up != out.Carriers[j].Up {
			return out.Carriers[i].Up > out.Carriers[j].Up
		}
		return out.Carriers[i].Name < out.Carriers[j].Name
	})
	out.Daily = st.Security.Days
	if len(out.Daily) > window {
		out.Daily = out.Daily[len(out.Daily)-window:]
	}
	for _, d := range out.Daily {
		out.Threats += d.Stopped + d.Act
		out.Stopped += d.Stopped
	}
	desk := b.deskPage(now)
	if len(desk.Projects) > 0 {
		p := desk.Projects[0]
		p.Tickets = []Ticket{}
		out.Desk = &p
	}
	return out
}

// carrierFamily drops the kind of line, so "ATT Fiber" and "ATT" are one
// carrier and can be compared with the others.
func carrierFamily(isp string) string {
	for _, suffix := range []string{" Fiber", " Coax", " Cable", " DSL", " 5G", " LTE"} {
		if n := len(isp) - len(suffix); n > 0 && isp[n:] == suffix {
			return isp[:n]
		}
	}
	return isp
}
