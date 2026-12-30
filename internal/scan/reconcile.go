package scan

import (
	"crypto/sha256"
	"sort"
	"strings"
	"time"

	ai "ccapis.xyz/starletter/internal/annualimport"
)

// These keys are only for local matching, and are never serialized. Regular
// upload digests are deliberately scoped to each individual client.
type proof struct {
	session, request, response [32]byte
	duration                   int64
	requested                  string
}

func localID(s string) [32]byte {
	s = strings.TrimSpace(s)
	switch strings.ToLower(s) {
	case "", "-", "0", "unknown", "null", "none", "undefined", "n/a":
		return [32]byte{}
	}
	return sha256.Sum256([]byte(s))
}
func evidence(session, request, response string) proof {
	return proof{session: localID(session), request: localID(request), response: localID(response)}
}

type Overlap struct {
	Calls     int                  `json:"calls"`
	Tokens    int64                `json:"tokens"`
	BySource  map[string]ai.Bucket `json:"bySource"`
	Uncertain int                  `json:"uncertain"`
}

func (o *Overlap) add(source string, n int64) {
	if o.BySource == nil {
		o.BySource = make(map[string]ai.Bucket)
	}
	b := o.BySource[source]
	b.Requests++
	b.Tokens += n
	o.BySource[source] = b
	o.Calls++
	o.Tokens += n
}

type usageKey struct{ input, output, read, write int64 }

func counters(e ai.Event) usageKey { return usageKey{e.Input, e.Output, e.CacheRead, e.CacheWrite} }

type observation struct {
	client, agent, model string
	reason               int64
	at                   int64
	proof                proof
}

func (o observation) gateway() bool {
	switch o.client {
	case "magpie", "magpie_daily", "cockpit", "cockpit_session", "ccswitch", "antigravity_tools":
		return true
	}
	return false
}
func appName(s string) string {
	switch s {
	case "claude-desktop":
		return "claude"
	case "agy":
		return "antigravity"
	}
	return s
}
func matchStrength(a, b observation, k usageKey) int {
	if a.client == b.client {
		return 0
	}
	delta, duration := b.at-a.at, a.proof.duration
	if delta < 0 {
		delta, duration = -delta, b.proof.duration
	}
	// Gateways may timestamp the start and coding clients the end. Allow
	// at most one hour of runtime and five seconds of clock skew at the end.
	if duration > 0 && duration <= 3_600_000 {
		gap := max(delta-duration, duration-delta)
		if gap <= 5000 {
			delta = min(delta, gap)
		}
	}
	if delta > 900_000 {
		return 0
	}
	var empty [32]byte
	same := func(x, y [32]byte) bool { return x != empty && x == y }
	conflict := func(x, y [32]byte) bool { return x != empty && y != empty && x != y }
	if conflict(a.proof.response, b.proof.response) || conflict(a.proof.request, b.proof.request) {
		return 0
	}
	if a.reason != b.reason && a.reason != 0 && b.reason != 0 {
		return 0
	}
	if same(a.proof.response, b.proof.response) {
		return 4
	}
	if a.agent != "" && b.agent != "" && a.agent != "other" && b.agent != "other" && appName(a.agent) != appName(b.agent) {
		return 0
	}
	session := same(a.proof.session, b.proof.session)
	known := func(s string) bool { return s != "" && s != "unknown" }
	model := known(a.model) && mirrorModel(a.model) == mirrorModel(b.model)
	if !model && session {
		// A model switch requires a documented requested/served pair.
		model = (known(a.proof.requested) && mirrorModel(a.proof.requested) == mirrorModel(b.model)) ||
			(known(b.proof.requested) && mirrorModel(b.proof.requested) == mirrorModel(a.model))
	}
	if !model {
		return 0
	}
	if same(a.proof.request, b.proof.request) {
		return 3
	}
	if !a.gateway() && !b.gateway() {
		return 0
	}
	if session {
		return 2
	}
	// If IDs are absent or scoped to different proxies, require the full
	// token partition, an unambiguous nearby event and a compatible route.
	if k.input+k.read+k.write == 0 || k.output == 0 {
		return 0
	}
	if a.agent != "" && a.agent != "other" && appName(a.agent) == appName(b.agent) && delta <= 90000 && a.reason == b.reason && (k.read+k.write > 0 || k.input >= 256) {
		return 1
	}
	if delta <= 5000 && (k.read+k.write > 0 || k.input >= 1024) {
		return 1
	}
	return 0
}

type reverseChoice struct {
	score               int
	tied, uniqueForward bool
}

type reconciliation struct {
	choices map[int]reverseChoice
	rows    []observation
	events  []ai.Event
	keys    map[usageKey][]int
	drop    []bool
	overlap Overlap
}

func newReconciliation(r *Result) *reconciliation {
	m := &reconciliation{choices: make(map[int]reverseChoice), events: r.Events, rows: make([]observation, len(r.Events)), keys: make(map[usageKey][]int), drop: make([]bool, len(r.Events)), overlap: r.Overlap}
	for i, e := range r.Events {
		if e.Count != 0 {
			continue
		} // a daily rollup cannot prove an individual call
		t, err := time.Parse(time.RFC3339Nano, e.At)
		if err != nil {
			continue
		}
		row := observation{e.Client, e.Agent, e.Model, e.Reasoning, t.UnixMilli(), r.proofs[e.ID]}
		if !row.gateway() {
			row.agent = e.Client
		} else if row.client == "cockpit_session" {
			row.agent = "codex"
		}
		m.rows[i] = row
		k := counters(e)
		m.keys[k] = append(m.keys[k], i)
	}
	return m
}

// Keep the best single observation per source. In particular if Codex
// actually sent the same context twice and a proxy saw only one of them,
// only one local call can be paired with the proxy.
func (m *reconciliation) match(row observation, k usageKey, prefer map[string]bool) {
	if len(m.keys[k]) > 512 {
		m.overlap.Uncertain++
		return
	}
	type candidate struct {
		idx, score int
		tied       bool
	}
	found := map[string]candidate{}
	for _, i := range m.keys[k] {
		other := m.rows[i]
		if m.drop[i] || prefer[other.client] || row.client == other.client {
			continue
		}
		score := matchStrength(row, other, k)
		if score <= 0 {
			continue
		}
		prev := found[other.client]
		if score > prev.score {
			found[other.client] = candidate{i, score, false}
		} else if score == prev.score {
			prev.tied = true
			found[other.client] = prev
		}
	}
	// A row can also be the best candidate for multiple gateway records.
	// Defer removal until the whole source has been compared in both directions.
	for _, v := range found {
		if v.tied {
			m.overlap.Uncertain++
		}
	}
	for _, i := range m.keys[k] {
		other := m.rows[i]
		v, ok := found[other.client]
		if !ok || m.drop[i] {
			continue
		}
		score := matchStrength(row, other, k)
		if score <= 0 {
			continue
		}
		prev := m.choices[i]
		if score > prev.score {
			m.choices[i] = reverseChoice{score: score, uniqueForward: !v.tied && v.idx == i}
		} else if score == prev.score {
			prev.tied = true
			m.choices[i] = prev
		}
	}
}

func (m *reconciliation) resolveSource() {
	for i, v := range m.choices {
		if v.tied {
			m.overlap.Uncertain++
			continue
		}
		if !v.uniqueForward {
			continue
		}
		m.drop[i] = true
		m.overlap.add(m.rows[i].client, m.events[i].Total())
	}
	clear(m.choices)
}
func (m *reconciliation) finish(r *Result) {
	// Keep the Magpie observation (actual served model + channel), then
	// native clients, then other proxy mirrors. Never match two aggregates.
	priority := func(s string) int {
		switch s {
		case "magpie":
			return 0
		case "ccswitch":
			return 2
		case "cockpit":
			return 3
		case "cockpit_session":
			return 4
		case "antigravity_tools":
			return 5
		}
		return 1
	}
	m.resolveSource() // finish any pending CSV comparisons
	order := make([]int, 0, len(m.rows))
	for i, v := range m.rows {
		if v.client != "" && !m.drop[i] {
			order = append(order, i)
		}
	}
	sort.SliceStable(order, func(i, j int) bool {
		a, b := m.rows[order[i]].client, m.rows[order[j]].client
		if priority(a) != priority(b) {
			return priority(a) < priority(b)
		}
		return a < b
	})
	kept := map[string]bool{}
	var current string
	for _, i := range order {
		if current != m.rows[i].client {
			m.resolveSource()
			current = m.rows[i].client
		}
		if m.drop[i] {
			continue
		}
		v := m.rows[i]
		kept[v.client] = true
		k := counters(m.events[i])
		if len(m.keys[k]) > 1 {
			m.match(v, k, kept)
		}
	}
	m.resolveSource()
	filtered := r.Events[:0]
	for i, e := range r.Events {
		if !m.drop[i] {
			filtered = append(filtered, e)
		} else {
			delete(r.Hints, e.ID)
		}
	}
	clear(r.Events[len(filtered):])
	r.Events = filtered
	r.Overlap = m.overlap
	r.proofs = nil
	r.reconciled = true
}

func (r *Result) Reconcile() {
	if !r.reconciled {
		newReconciliation(r).finish(r)
	}
}
