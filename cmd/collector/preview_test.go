package main

import (
	"testing"

	ai "ccapis.xyz/starletter/internal/annualimport"
	"ccapis.xyz/starletter/internal/scan"
)

func TestPreviewDaySelectionAndMagpieWindow(t *testing.T) {
	a := &app{}
	p := a.preview(scan.Result{Events: []ai.Event{
		{Client: "magpie", Session: "a", At: "2026-12-27T07:46:44Z", Input: 1000},
		{Client: "magpie", Session: "a", At: "2026-12-27T15:59:59Z", Input: 3, CacheRead: 7},
		{Client: "ccswitch_daily", At: "2026-12-27T16:00:00Z", Count: 44, Input: 500},
		{Client: "magpie", Session: "a", At: "2026-12-27T16:00:00Z", Input: 3, CacheRead: 7},
		{Client: "magpie", Session: "a", At: "2026-12-28T07:46:44Z", Output: 12, Reasoning: 9},
		{Client: "codex", Session: "a", At: "2026-12-28T16:00:00Z", Input: 50},
	}})
	if p.Window == nil || *p.Window != (window{From: "2026-12-27 15:46:44", To: "2026-12-28 15:46:44", Requests: 3, Tokens: 32}) {
		t.Fatalf("incorrect rolling window %+v", p.Window)
	}
	if len(p.Sessions) != 4 || len(a.events) != 4 {
		t.Fatalf("wrong client-day grouping %+v", p.Sessions)
	}
	for _, s := range p.Sessions {
		if s.Client == "magpie" && s.From == "2026-12-28" {
			events := a.events[s.ID]
			if len(events) != 2 || events[0].Total()+events[1].Total() != 22 {
				t.Fatal("a single selected day would upload the wrong records")
			}
		}
		if s.Client == "ccswitch_daily" && (s.Models[0].Requests != 44 || s.Models[0].Records != 1) {
			t.Fatal("daily requests and stored records must remain distinct")
		}
	}
}
