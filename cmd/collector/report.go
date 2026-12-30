package main

import (
	ai "ccapis.xyz/starletter/internal/annualimport"
	"sort"
	"strings"
	"time"
)

// Both upload and local playback use the same selection and user-confirmed names.
func (a *app) selected(ids []string, add func(ai.Event)) bool {
	if len(ids) == 0 || len(ids) > len(a.events) {
		return false
	}
	seen := make(map[string]bool, len(ids))
	for _, id := range ids {
		if len(a.events[id]) == 0 || seen[id] {
			return false
		}
		seen[id] = true
		for _, e := range a.events[id] {
			if alias := a.sessionAlias[id]; alias != "" && e.Model == "unknown" {
				e.Model = a.aliases[alias]
			}
			add(e)
		}
	}
	return true
}

type reportDay struct {
	ai.Bucket
	Date  string `json:"date"`
	Night int64  `json:"nightRequests"`
	Late  string `json:"late"`
}
type reportGroup struct {
	ai.Bucket
	Name       string         `json:"name"`
	Days       int            `json:"days"`
	NightDays  int            `json:"nightDays"`
	Late       string         `json:"late"`
	LateDate   string         `json:"lateDate"`
	First      string         `json:"firstDate"`
	Last       string         `json:"lastDate"`
	Peak       string         `json:"peakDate"`
	PeakTokens int64          `json:"peakTokens"`
	Models     []*reportGroup `json:"models,omitempty"`
	days       map[string]int64
	nights     map[string]bool
}

func group(index map[string]*reportGroup, name string) *reportGroup {
	g := index[name]
	if g == nil {
		g = &reportGroup{Name: name, days: make(map[string]int64), nights: make(map[string]bool)}
		index[name] = g
	}
	return g
}
func (g *reportGroup) add(e ai.Event, date, late string) {
	g.Tokens += e.Total()
	g.Requests += e.Requests()
	if g.First == "" || date < g.First {
		g.First = date
	}
	g.Last = max(g.Last, date)
	g.days[date] += e.Total()
	g.Days = len(g.days)
	if g.days[date] > g.PeakTokens || (g.days[date] == g.PeakTokens && date < g.Peak) {
		g.Peak = date
		g.PeakTokens = g.days[date]
	}
	if late != "" {
		g.nights[date] = true
		g.NightDays = len(g.nights)
		if late > g.Late || (late == g.Late && date < g.LateDate) {
			g.Late = late
			g.LateDate = date
		}
	}
}
func ranked(groups map[string]*reportGroup) []*reportGroup {
	out := make([]*reportGroup, 0, len(groups))
	for _, g := range groups {
		out = append(out, g)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Tokens == out[j].Tokens {
			return out[i].Name < out[j].Name
		}
		return out[i].Tokens > out[j].Tokens
	})
	return out
}

// No device, path, session, request ID, account or raw record enters the player.
func (a *app) report(ids []string) map[string]any {
	zone := time.FixedZone("UTC+8", 8*3600)
	days := map[string]*reportDay{}
	families := map[string]*reportGroup{}
	models := map[string]map[string]*reportGroup{}
	var cache, tokens, requests, night int64
	var first ai.FirstUseTracker
	valid := true
	ok := a.selected(ids, func(e ai.Event) {
		t, err := time.Parse(time.RFC3339Nano, e.At)
		t = t.In(zone)
		if err != nil || t.Year() != year {
			valid = false
			return
		}
		date := t.Format(time.DateOnly)
		first.Add(e, t, date)
		d := days[date]
		if d == nil {
			d = &reportDay{Date: date}
			days[date] = d
		}
		var late string
		var n int64
		switch e.Client {
		case "ccswitch_daily": // no time of day in these records
		case "magpie_daily":
			info := a.night[e.ID]
			late = info.Late
			n = info.Requests
		default:
			if t.Hour() < 5 && e.Count <= 1 {
				late = t.Format("15:04")
				n = e.Requests()
			}
		}
		d.Tokens += e.Total()
		d.Requests += e.Requests()
		d.Night += n
		d.Late = max(d.Late, late)
		cache += e.CacheRead
		tokens += e.Total()
		requests += e.Requests()
		night += n
		family, model := ai.ModelFamily(e.Model), strings.TrimPrefix(e.Model, "custom-")
		if family == "" {
			family, model = "未公开型号", "未公开型号"
		}
		if models[family] == nil {
			models[family] = map[string]*reportGroup{}
		}
		group(families, family).add(e, date, late)
		group(models[family], model).add(e, date, late)
	})
	if !valid || !ok || len(days) == 0 || tokens <= 0 {
		return nil
	}
	for k, g := range families {
		g.Models = ranked(models[k])
	}
	var dates []string
	var daily []*reportDay
	nightDays := 0
	for date := range days {
		dates = append(dates, date)
	}
	sort.Strings(dates)
	for _, date := range dates {
		daily = append(daily, days[date])
		if days[date].Night > 0 {
			nightDays++
		}
	}
	return map[string]any{"scope": "personal", "start": dates[0], "detailStart": dates[0], "end": dates[len(dates)-1], "days": len(days), "users": 1,
		"activeDates": dates, "updatedAt": time.Now().In(zone).Format(time.RFC3339), "daily": daily, "families": ranked(families), "firstUse": first.Result(),
		"totals": map[string]any{"tokens": tokens, "requests": requests, "cache": cache, "nightDays": nightDays, "nightRequests": night}}
}
