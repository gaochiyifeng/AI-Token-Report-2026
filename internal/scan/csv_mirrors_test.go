package scan

import (
	"reflect"
	"strings"
	"testing"
	"time"

	ai "ccapis.xyz/starletter/internal/annualimport"
)

func TestCSVMirrorsBeforeDailyAggregation(t *testing.T) {
	data := `time,source,session,response_id,agent,model,input_tokens,output_tokens,cache_read_tokens,cache_write_tokens,reasoning_tokens
2026-12-21T00:11:43+08:00,log,secret-session,,codex,deepseek-v4.1-flash,320,17,6000,43,7
2026-12-21T00:01:43+08:00,log,secret-session,,codex,deepseek-v4.1-flash,321,17,6000,43,7
2026-12-20T23:59:30+08:00,,secret-session,secret-response,codex,deepseek-v4.1-flash-free,320,17,6000,43,7
`
	r, err := ReadUsageCSV(strings.NewReader(data), 2026, &Result{})
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Events) != 2 || r.CSV.Calls != 2 || r.CSV.LogCalls != 1 || r.CSV.LogTokens != 6381 ||
		r.Overlap.BySource["magpie_log"] != (ai.Bucket{Requests: 1, Tokens: 6380}) {
		t.Fatalf("unexpected totals: %+v %+v", r.CSV, r.Overlap)
	}
	for _, e := range r.Events {
		if e.Count != 1 || e.Reasoning != 7 || e.CacheRead != 6000 || e.CacheWrite != 43 || e.Output != 17 {
			t.Fatalf("incorrect token partition: %+v", e)
		}
	}
	assertPrivateUsage(t, r)
}

func TestCSVMirrorsOrderAndTiming(t *testing.T) {
	stamp := time.Date(2026, 12, 20, 23, 59, 30, 0, time.FixedZone("UTC+8", 8*3600))
	e := ai.Event{Input: 320, Output: 17, Reasoning: 7, CacheRead: 6000, CacheWrite: 43}
	for _, tt := range []struct {
		delay time.Duration
		match bool
	}{
		{-time.Nanosecond, false},
		{0, true},
		{733 * time.Second, true},
		{15 * time.Minute, true},
		{15*time.Minute + time.Nanosecond, false},
	} {
		for _, reversed := range []bool{true, false} {
			var p csvMirrors
			log := func() {
				p.observe(0, stamp.Add(tt.delay).UTC(), "codex", "deepseek-v4.1-flash", "session", "", true, e)
			}
			if reversed {
				log()
			}
			p.observe(1, stamp, "codex", "deepseek-v4.1-flash-free", "session", "response", false, e)
			if !reversed {
				log()
			}
			want := map[int]bool{}
			if tt.match {
				want[0] = true
			}
			if got := p.duplicates(); !reflect.DeepEqual(got, want) {
				t.Fatalf("delay %v, reversed %v: got %v", tt.delay, reversed, got)
			}
		}
	}
}

func TestCSVMirrorsKeepAmbiguousOrDistinctCalls(t *testing.T) {
	stamp := time.Date(2026, 12, 29, 12, 34, 56, 0, time.UTC)
	e := ai.Event{Input: 77, Output: 26, CacheRead: 8050, CacheWrite: 6, Reasoning: 9}
	for _, variant := range []string{
		"session", "agent", "model", "unknown", "missing", "same-source", "other", "sdk",
		"conflict", "reasoning", "split", "many-logs", "many-gateways", "extra-before",
	} {
		t.Run(variant, func(t *testing.T) {
			var p csvMirrors
			session, agent, model := "session", "codex", "gpt-6.3-astra"
			switch variant {
			case "unknown":
				model = "unknown"
			case "missing":
				session = " "
			case "other", "sdk":
				agent = variant
			}
			p.observe(0, stamp, agent, model, session, "upstream", false, e)
			log, other, response := true, e, ""
			switch variant {
			case "session":
				session = "other-session"
			case "agent":
				agent = "workbuddy"
			case "model":
				model = "deepseek-v4.1-flash"
			case "same-source":
				log = false
			case "reasoning":
				other.Reasoning++
			case "split":
				other.Input++
				other.CacheRead--
			case "conflict":
				response = "other-upstream"
			case "extra-before":
				p.observe(2, stamp, agent, model, session, "", false, e)
			}
			p.observe(1, stamp, agent, model, session, response, log, other)
			if variant == "many-logs" || variant == "many-gateways" {
				p.observe(2, stamp, agent, model, session, "", variant == "many-logs", e)
			}
			if got := p.duplicates(); len(got) != 0 {
				t.Fatalf("unsafe match: %v", got)
			}
		})
	}
}
