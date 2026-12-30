package scan

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	ai "ccapis.xyz/starletter/internal/annualimport"
)

const geminiPath = ".gemini/tmp/secret-project/chats/"

func geminiEvent(id, timestamp, counters string) string {
	return fmt.Sprintf(`{"type":"gemini","model":"gemini-2.5-pro","timestamp":%q,"id":%q,"content":"secret-body","tokens":%s}`,
		timestamp, id, counters)
}

func TestGeminiSessionSnapshotsAndSubagents(t *testing.T) {
	home := homeDir(t)
	const counters = `{"input":110,"cached":70,"output":9,"thoughts":8,"tool":5,"total":132}`
	msg := geminiEvent("secret-message", at, counters)
	batch := `{"sessionId":"secret-session","messages":[` + msg + `]}`
	fixture(t, home, geminiPath+"session-original.json", "\ufeff{\n"+batch[1:])
	fixture(t, home, geminiPath+"session-append.jsonl", `{"sessionId":"secret-session"}`,
		geminiEvent("secret-message", at, "null"), msg, `{"$set":`+batch+`}`,
		`{"type":"user","tokens":`+counters+`}`, `{"$patch":{"id":"secret-message","content":"secret-text"}}`)
	fixture(t, home, geminiPath+"secret-parent/agent.jsonl",
		`{"sessionId":"secret-sub"}`, `{"$set":{"messages":[`+geminiEvent("secret-other", "2026-07-01T15:30:00Z", `{"input":10,"output":2}`)+`]}}`)
	for _, ignored := range []string{".gemini/logs.jsonl", ".gemini/tmp/project/logs.json", geminiPath + "config.json",
		geminiPath + "test.jsonl", geminiPath + "nested/folder/session-ignored.jsonl"} {
		fixture(t, home, ignored, msg)
	}
	r := run(t, home, "gemini")
	if r.Files != 3 || r.Duplicates != 2 || r.Skipped != 0 || len(r.Events) != 2 || len(r.Warnings) > 0 {
		t.Fatalf("unexpected counters: %+v", r)
	}
	a, b := r.Events[0], r.Events[1]
	if a.Client != "gemini" || a.Model != "gemini-2.5-pro" || a.Input != 45 || a.Output != 17 ||
		a.CacheRead != 70 || a.Reasoning != 8 || a.Total() != 132 || b.Total() != 12 ||
		a.Session != ai.Digest("session", "gemini", "secret-session") || b.Session != ai.Digest("session", "gemini", "secret-sub") {
		t.Fatalf("incorrect usage normalization: %+v", r)
	}
	assertPrivateUsage(t, r)
}

func assertPrivateUsage(t *testing.T, r Result) {
	t.Helper()
	buf, err := json.Marshal(r)
	if err != nil || strings.Contains(string(buf), "secret") {
		t.Fatal("raw identifiers, private fields or filenames reached preview")
	}
}

func TestGeminiNoUsageHistory(t *testing.T) {
	home := homeDir(t)
	fixture(t, home, geminiPath+"session-no-usage.jsonl",
		`{"sessionId":"secret-only","kind":"main"}`,
		`{"$set":{"messages":[{"id":"secret-message","timestamp":"2026-01-01T17:00:00Z","type":"user","content":"secret"}]}}`)
	r := run(t, home, "gemini")
	if len(r.Events) != 0 || r.Files != 1 || r.Skipped != 0 || len(r.Warnings) != 1 || !strings.Contains(r.Warnings[0], "Gemini CLI") {
		t.Fatalf("missing-measurement notice: %+v", r)
	}
	assertPrivateUsage(t, r)
}

func TestGeminiInvalidAndBoundary(t *testing.T) {
	home := homeDir(t)
	fixture(t, home, geminiPath+"session-test.jsonl",
		`{"sessionId":"secret-session"}`,
		geminiEvent("a", at, `{"input":2,"cached":3,"output":1}`),
		geminiEvent("b", at, `{"input":2,"output":1,"total":42}`),
		geminiEvent("c", at, `{"input":2,"output":1,"thoughts":-2}`),
		geminiEvent("d", at, `{"total":12}`),
		`{"secret":`,
		geminiEvent("e", "2025-12-31T16:00:00Z", `{"input":2,"output":5}`),
		geminiEvent("f", "2026-12-31T16:00:00Z", `{"input":33,"output":5}`))
	r := run(t, home, "gemini")
	if r.Skipped != 5 || len(r.Events) != 1 || r.Events[0].Total() != 7 {
		t.Fatalf("invalid counter handling: %+v", r)
	}
	assertPrivateUsage(t, r)
}
