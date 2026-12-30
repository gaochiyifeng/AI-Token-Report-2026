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
