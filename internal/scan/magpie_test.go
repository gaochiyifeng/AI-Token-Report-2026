package scan

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	ai "ccapis.xyz/starletter/internal/annualimport"
)

const magpieLedger = ".config/magpie/usage.jsonl"

func TestMagpieUsageOnlyAndStableResponses(t *testing.T) {
	home := homeDir(t)
	const firstCall = `{"t":"2025-12-31T16:00:00Z","agent":"codex","host":"hidden-host","providerKeyId":"hidden-key","native_session":"hidden-native","session":"hidden-session","response_id":"hidden-a","req":"hidden-shared","served":"gpt-5.4","model":"hidden-route/gpt-5.3-codex","status":200,"in":19,"out":31,"cache_read":700,"cache_write":7,"reasoning":9}`
	fixture(t, home, magpieLedger, "\ufeff"+firstCall, firstCall,
		`{"t":"2026-12-28T13:06:01.345678+08:00","response_id":"hidden-b","req":"hidden-shared","model":"hidden-route/gpt-5.3-codex","status":499,"in":11,"out":20,"cache_read":500,"reasoning":14,"err":"hidden-error"}`,
		`{"t":"2026-12-31T16:00:00Z","response_id":"hidden-c","in":888}`,
		`{"t":"2026-12-28T10:00:00Z","status":200,"in":0,"out":0}`,
		`{"t":"2026-12-28T10:00:01Z","status":500,"usage_unknown":true,"in":999}`)
	fixture(t, home, ".config/magpie/backup.jsonl", firstCall)
	fixture(t, home, ".config/magpie/routing/usage.jsonl", firstCall)
	r := run(t, home, "magpie")
	if r.Files != 1 || len(r.Events) != 2 || r.Duplicates != 1 || r.Skipped != 1 {
		t.Fatalf("files %d, events %d, duplicates %d, skipped %d", r.Files, len(r.Events), r.Duplicates, r.Skipped)
	}
	a, b := r.Events[0], r.Events[1]
	if a.Client != "magpie" || a.Total() != 757 || a.Reasoning != 9 || a.Model != "gpt-5.4" ||
		a.Session != ai.Digest("session", "magpie", "hidden-native") || a.ID == "" || a.Request != "" ||
		b.Total() != 531 || b.Model != "gpt-5.3-codex" || b.At != "2026-12-28T05:06:01.345678Z" || b.ID == a.ID {
		t.Fatal("incorrect Magpie counters, identity or timezone conversion")
	}
	wire, err := json.Marshal(r)
	if err != nil || strings.Contains(string(wire), "hidden-") {
		t.Fatal("unexpected private data in result")
	}
}

func TestMagpieNoIDDoesNotCollapseCalls(t *testing.T) {
	home := homeDir(t)
	const call = `{"t":"2026-12-28T11:45:00Z","req":"reused","model":"private-model","in":10,"out":5}`
	fixture(t, home, magpieLedger, call, call)
	a, b := run(t, home, "magpie"), run(t, home, "magpie")
	if len(a.Events) != 2 || a.Duplicates != 0 || a.Events[0].ID == a.Events[1].ID ||
		a.Events[0].Model != "unknown" || !reflect.DeepEqual(a.Events, b.Events) {
		t.Fatal("unidentified gateway calls must remain distinct and stable")
	}
}

func TestMagpieMalformedAndOversizedLines(t *testing.T) {
	home := homeDir(t)
	fixture(t, home, magpieLedger, `{`, strings.Repeat("x", 1<<20+2),
		`{"t":"2026-12-28T01:00:00Z","out":3,"reasoning":4}`,
		`{"t":"2026-12-28T01:00:00Z","in":-8}`,
		`{"t":"bad","out":88}`,
		`{"t":"2026-12-28T01:00:00Z","cache_read":101,"response_id":"synthetic"}`)
	r := run(t, home, "magpie")
	if r.Skipped != 4 || len(r.Events) != 2 || r.Events[0].Total()+r.Events[1].Total() != 104 || r.Events[0].Reasoning+r.Events[1].Reasoning != 0 {
		t.Fatalf("unexpected skips or loss of trailing record: %d skips, %d events", r.Skipped, len(r.Events))
	}
}
