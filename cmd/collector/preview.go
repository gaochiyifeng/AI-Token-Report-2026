package main

import (
	"sort"
	"time"

	ai "ccapis.xyz/starletter/internal/annualimport"
	"ccapis.xyz/starletter/internal/scan"
)

type breakdown struct {
	Model      string `json:"model"`
	Input      int64  `json:"input"`
	Output     int64  `json:"output"`
	CacheRead  int64  `json:"cacheRead"`
	CacheWrite int64  `json:"cacheWrite"`
	Reasoning  int64  `json:"reasoning"`
	Requests   int    `json:"requests"`
	Records    int    `json:"records"`
}

type summary struct {
	Agent   string          `json:"agent,omitempty"`
	Channel string          `json:"channel,omitempty"`
	Hint    *scan.ModelHint `json:"hint,omitempty"`
	ID      string          `json:"id"`
	Client  string          `json:"client"`
	From    string          `json:"from"`
	To      string          `json:"to"`
	Models  []breakdown     `json:"models"`
}

type snapshot struct {
	Overlap    scan.Overlap   `json:"overlap"`
	CSV        *scan.CSVStats `json:"csv,omitempty"`
	Files      int            `json:"files"`
	Skipped    int            `json:"skipped"`
	Duplicates int            `json:"duplicates"`
	Warnings   []string       `json:"warnings"`
	Sessions   []summary      `json:"sessions"`
	Window     *window        `json:"window,omitempty"`
}

type window struct {
	From     string `json:"from"`
	To       string `json:"to"`
	Requests int    `json:"requests"`
	Tokens   int64  `json:"tokens"`
}

func (a *app) preview(result scan.Result) snapshot {
	p := snapshot{Files: result.Files, Skipped: result.Skipped, Duplicates: result.Duplicates, Warnings: result.Warnings, Sessions: []summary{}}
	p.CSV = result.CSV
	p.Overlap = result.Overlap
	a.aliases = map[string]string{}
	a.sessionAlias = map[string]string{}
	zone := time.FixedZone("UTC+8", 8*3600)
	// Run returns events in chronological order. Keep this diagnostic local.
	var latest time.Time
	for i := len(result.Events) - 1; i >= 0; i-- {
		if result.Events[i].Client == "magpie" {
			latest, _ = time.Parse(time.RFC3339Nano, result.Events[i].At)
			break
		}
	}
	start := latest.Add(-24 * time.Hour)
	if !latest.IsZero() && start.In(zone).Year() == year {
		p.Window = &window{From: start.In(zone).Format(time.DateTime), To: latest.In(zone).Format(time.DateTime)}
	}
	index := make(map[string]int)
	a.events = make(map[string][]ai.Event)
	for _, e := range result.Events {
		t, _ := time.Parse(time.RFC3339Nano, e.At)
		if p.Window != nil && e.Client == "magpie" && t.After(start) {
			p.Window.Requests++
			p.Window.Tokens += e.Total()
		}
		d := t.In(zone).Format(time.DateOnly)
		// A selection covers exactly one Beijing day, even when a long
		// conversation spans midnight. Filtering therefore also limits upload.
		hint := result.Hints[e.ID]
		key := e.Client + ":" + d + ":" + e.Session + ":" + e.Agent + ":" + e.Channel + ":" + hint.Key
		if e.Client == "magpie_daily" {
			key += ":" + e.Model
		} else if e.Session == "" {
			// Unrelated sessions must be independently excludable.
			key += ":" + e.ID
		}
		i, ok := index[key]
		if !ok {
			id := random(6)
			for a.events[id] != nil {
				id = random(6)
			}
			i = len(p.Sessions)
			index[key] = i
			s := summary{ID: id, Client: e.Client, From: d, To: d, Agent: e.CallingAgent(), Channel: e.Channel}
			if hint.Key != "" && e.Model == "unknown" {
				s.Hint = &hint
				a.sessionAlias[id] = hint.Key
				a.aliases[hint.Key] = "unknown"
			}
			p.Sessions = append(p.Sessions, s)
		}
		s := &p.Sessions[i]
		s.From, s.To = min(s.From, d), max(s.To, d)
		var m *breakdown
		for j := range s.Models {
			if s.Models[j].Model == e.Model {
				m = &s.Models[j]
				break
			}
		}
		if m == nil {
			s.Models = append(s.Models, breakdown{Model: e.Model})
			m = &s.Models[len(s.Models)-1]
		}
		m.Input += e.Input
		m.Output += e.Output
		m.CacheRead += e.CacheRead
		m.CacheWrite += e.CacheWrite
		m.Reasoning += e.Reasoning
		m.Requests += int(e.Requests())
		m.Records++
		a.events[s.ID] = append(a.events[s.ID], e)
	}
	sort.SliceStable(p.Sessions, func(i, j int) bool { return p.Sessions[i].To > p.Sessions[j].To })
	return p
}
