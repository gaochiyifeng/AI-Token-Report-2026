package main

import (
	ai "ccapis.xyz/starletter/internal/annualimport"
	"ccapis.xyz/starletter/internal/scan"
	"encoding/json"
	"strings"
	"testing"
)

func TestLocalReportSelection(t *testing.T) {
	a := &app{events: map[string][]ai.Event{
		"private-session": {{ID: "private-id", Request: "private-request", Client: "magpie_daily", Model: "gpt-5.4", At: "2026-01-01T16:00:00Z", Count: 123, Input: 300, Output: 20, Reasoning: 10, CacheRead: 400, CacheWrite: 5},
			{Client: "ccswitch_daily", Model: "gpt-5.4", At: "2026-01-02T16:00:00Z", Count: 24, Input: 500},
			{Client: "codex", Model: "gpt-5.3-codex", At: "2026-01-01T20:30:00Z", Input: 100},
			{Client: "codex", Model: "gpt-5.3-codex", At: "2026-01-01T21:00:00Z", Input: 10}},
		"user-choice":     {{Client: "cline", Model: "unknown", At: "2026-01-01T14:00:00Z", Input: 1000}},
		"private-skipped": {{Client: "kimi", Model: "kimi-k2", At: "2026-01-01T14:00:00Z", Input: 30000}},
	}, night: map[string]scan.NightStats{"private-id": {Late: "03:30", Requests: 12}}, aliases: map[string]string{"one": "custom-foo"}, sessionAlias: map[string]string{"user-choice": "one"}}
	r := a.report([]string{"private-session", "user-choice"})
	b, _ := json.Marshal(r)
	if r == nil || strings.Contains(string(b), "private-") || strings.Contains(string(b), "kimi") || strings.Contains(string(b), "user-choice") || strings.Contains(string(b), "custom-") {
		t.Fatal("private details reached the player")
	}
	if got := r["firstUse"].(*ai.FirstUse); *got != (ai.FirstUse{Date: "2026-01-01", Time: "22:00:00", Model: "foo", Tokens: 1000}) {
		t.Fatalf("first event ignored the confirmed model or selected sessions: %+v", got)
	}
	totals := r["totals"].(map[string]any)
	if totals["tokens"] != int64(2335) || totals["requests"] != int64(150) || totals["nightRequests"] != int64(13) || totals["nightDays"] != 1 || r["days"] != 3 {
		t.Fatalf("wrong totals %s", b)
	}
	f := r["families"].([]*reportGroup)
	if len(f) != 2 || f[0].Name != "GPT" || f[0].Late != "04:30" || f[0].NightDays != 1 || f[0].PeakTokens != 835 || f[0].Last != "2026-01-03" || f[0].Models[0].Tokens != 1225 || f[1].Models[0].Name != "foo" {
		t.Fatalf("wrong grouping %s", b)
	}
	for _, invalid := range [][]string{nil, {"stale"}, {"private-session", "private-session"}} {
		if a.report(invalid) != nil {
			t.Fatal("stale selection accepted")
		}
	}
}

func TestLocalFirstUse(t *testing.T) {
	const day = "2026-01-01"
	a := &app{events: map[string][]ai.Event{
		"first":   {{Client: "codex", At: "2025-12-31T16:00:00.01Z", Model: "gpt-5", Input: 4, CacheRead: 2, CacheWrite: 1, Output: 3, Reasoning: 1}},
		"tie":     {{Client: "kimi", At: "2026-01-01T00:00:00.01+08:00", Model: "kimi-k2", Input: 5}},
		"earlier": {{Client: "cline", At: "2025-12-31T16:00:00Z", Model: "unknown", Input: 7}},
		"later":   {{Client: "codex", At: "2025-12-31T16:00:00.02Z", Model: "gpt-5", Input: 20}},
		"bucket":  {{Client: "magpie_daily", At: "2025-12-31T16:00:00Z", Model: "gpt-5", Count: 1, Input: 90}},
		"archive": {{Client: "ccswitch_daily", At: "2026-01-01T16:00:00Z", Model: "gpt-5", Count: 9, Input: 60}},
		"turn":    {{Client: "grok", At: "2026-01-01T12:10:01Z", Model: "grok-4", Count: 2, Input: 80}},
		"zero":    {{Client: "codex", At: "2025-12-31T16:00:00Z", Model: "gpt-5"}},
	}}
	exact := ai.FirstUse{Date: day, Time: "00:00:00", Model: "gpt-5", Tokens: 10}
	dateOnly := ai.FirstUse{Date: day}
	for _, tc := range []struct {
		selected []string
		want     ai.FirstUse
	}{
		{[]string{"later", "first", "zero"}, exact},
		{[]string{"first", "tie"}, dateOnly},
		{[]string{"first", "tie", "earlier"}, ai.FirstUse{Date: day, Time: "00:00:00", Tokens: 7}},
		{[]string{"bucket", "first"}, dateOnly},
		{[]string{"first", "bucket"}, dateOnly},
		{[]string{"turn", "earlier"}, dateOnly},
		{[]string{"archive"}, ai.FirstUse{Date: "2026-01-02"}},
		{[]string{"archive", "first"}, exact},
		{[]string{"first", "archive"}, exact},
	} {
		got := a.report(tc.selected)["firstUse"].(*ai.FirstUse)
		if *got != tc.want {
			t.Errorf("%v: got %+v, want %+v", tc.selected, got, tc.want)
		}
		if tc.want.Time == "" {
			raw, err := json.Marshal(got)
			if err != nil || string(raw) != `{"date":"`+tc.want.Date+`"}` {
				t.Error("date-only first use carried extra fields")
			}
		}
	}
}
