package main

import (
	"sort"
	"time"
)

const dueSoonWindow = 2 * time.Hour

// dueSoon reports a ticket whose running clock ends within two hours.
func dueSoon(t Ticket, now time.Time) bool {
	if t.SLABreached || t.SLAPaused || t.SLABreachEpoch == 0 {
		return false
	}
	left := time.UnixMilli(t.SLABreachEpoch).Sub(now)
	return left > 0 && left <= dueSoonWindow
}

func (b *Builder) desk(now time.Time) DeskNow {
	j := b.eng.jira
	d := DeskNow{Configured: j.Configured, OK: j.OK, Error: j.Error, BaseURL: j.BaseURL, SLAPct: -1, Urgent: []Ticket{}}
	if len(j.Projects) == 0 {
		return d
	}
	d.Known = true
	p := j.Projects[0] // the service desk; the rest are project boards
	d.Project, d.Open, d.Unassigned = p.Key, p.TotalOpen, p.Unassigned
	d.OpenedToday, d.ClosedToday = p.CreatedToday, p.ResolvedToday
	for _, t := range p.Issues {
		switch {
		case t.SLABreached:
			d.Breached++
		case dueSoon(t, now):
			d.DueSoon++
		default:
			continue
		}
		d.Urgent = append(d.Urgent, t)
	}
	if p.SLABreached > d.Breached {
		d.Breached = p.SLABreached
	}
	// Running out soonest first, then the ones already over, newest first:
	// the first group can still be saved.
	sort.SliceStable(d.Urgent, func(i, j int) bool {
		x, y := d.Urgent[i], d.Urgent[j]
		if x.SLABreached != y.SLABreached {
			return !x.SLABreached
		}
		if x.SLABreached {
			return x.SLABreachEpoch > y.SLABreachEpoch
		}
		return x.SLABreachEpoch < y.SLABreachEpoch
	})
	if len(d.Urgent) > 12 {
		d.Urgent = d.Urgent[:12]
	}
	for _, dp := range b.eng.daily.Projects {
		if dp.Key != p.Key {
			continue
		}
		d.TargetDay, d.TargetMonth = dp.Targets.ClosedPerDay, dp.Targets.ClosedMonth
		for _, per := range dp.Periods {
			if per.ID == "mtd" {
				d.ClosedMonth = per.Bucket.Closed
				if per.Bucket.SLAMet+per.Bucket.SLABreach > 0 {
					d.SLAPct = per.SLAPct
				}
			}
		}
	}
	return d
}

// DeskProject is one Jira project, whole.
type DeskProject struct {
	Key        string       `json:"key"`
	Name       string       `json:"name"`
	Open       int          `json:"open"`
	Unassigned int          `json:"unassigned"`
	Opened7    int          `json:"opened7"`
	Closed7    int          `json:"closed7"`
	ByPriority []count      `json:"byPriority"`
	ByStatus   []count      `json:"byStatus"`
	Trend      []dayOC      `json:"trend"`
	Tickets    []Ticket     `json:"tickets"`
	Periods    []deskPeriod `json:"periods"`
	Baseline   *deskBucket  `json:"baseline,omitempty"`
	TargetDay  float64      `json:"targetDay"`
	TargetMon  float64      `json:"targetMonth"`
	TargetFRT  int64        `json:"targetFrtMs"`
	TargetRes  int64        `json:"targetResMs"`
	TargetSLA  float64      `json:"targetSla"`
}

// Desk is the service desk page.
type Desk struct {
	Now       int64         `json:"now"`
	Summary   DeskNow       `json:"summary"`
	Projects  []DeskProject `json:"projects"`
	MonthDay  int           `json:"monthDay"`
	MonthDays int           `json:"monthDays"`
}

func (b *Builder) deskPage(now time.Time) Desk {
	b.eng.mu.RLock()
	defer b.eng.mu.RUnlock()
	out := Desk{Now: now.UnixMilli(), Summary: b.desk(now), Projects: []DeskProject{},
		MonthDay: b.eng.daily.MonthDay, MonthDays: b.eng.daily.MonthDays}
	for _, p := range b.eng.jira.Projects {
		row := DeskProject{
			Key: p.Key, Name: p.Name, Open: p.TotalOpen, Unassigned: p.Unassigned,
			Opened7: p.CreatedLast7d, Closed7: p.ResolvedLast7d,
			ByPriority: p.ByPriority, ByStatus: p.ByStatus, Trend: p.Trend, Tickets: p.Issues,
			Periods: []deskPeriod{},
		}
		if row.Tickets == nil {
			row.Tickets = []Ticket{}
		}
		for _, dp := range b.eng.daily.Projects {
			if dp.Key == p.Key {
				base := dp.Baseline
				row.Periods, row.Baseline = dp.Periods, &base
				row.TargetDay, row.TargetMon = dp.Targets.ClosedPerDay, dp.Targets.ClosedMonth
				row.TargetFRT, row.TargetRes, row.TargetSLA = dp.Targets.FRTMs, dp.Targets.ResMs, dp.Targets.SLAPct
			}
		}
		out.Projects = append(out.Projects, row)
	}
	return out
}
