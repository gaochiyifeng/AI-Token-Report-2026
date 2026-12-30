package scan

import (
	"fmt"
	"strings"
	"testing"

	ai "ccapis.xyz/starletter/internal/annualimport"
)

func antigravityPath(product, session string) string {
	return fmt.Sprintf(".gemini/%s/brain/%s/.system_generated/logs/", product, session)
}

const plannerRow = `{"type":"PLANNER_RESPONSE","step_index":0,"created_at":"2026-06-01T08:00:00.000Z","model":"gemini-4-neon-xhigh","input_tokens":17,"cache_read_tokens":1000,"output_tokens":42,"thinking":"secret-text","tool_calls":[{"args":{"Path":"secret-path"}}]}`

func TestAntigravityTranscriptAndStepIdentity(t *testing.T) {
	home := homeDir(t)
	base := antigravityPath("antigravity", "secret-session")
	fixture(t, home, base+"transcript.jsonl", "\ufeff"+plannerRow, strings.Replace(plannerRow, `"step_index":0`, `"step_index":1`, 1))
	fixture(t, home, base+"transcript_full.jsonl", plannerRow)
	fixture(t, home, base+"logs.jsonl", plannerRow)
	fixture(t, home, ".gemini/antigravity/conversations/secret-session.db", plannerRow)
	fixture(t, home, antigravityPath("antigravity-backup", "secret-session")+"transcript.jsonl", plannerRow)
	fixture(t, home, antigravityPath("antigravity-ide", "secret-session")+"transcript.jsonl", plannerRow)
	fixture(t, home, antigravityPath("antigravity-cli", "secret-session-other")+"transcript.jsonl", plannerRow)
	r := run(t, home, "antigravity")
	if r.Files != 3 || len(r.Events) != 3 || r.Duplicates != 1 || r.Skipped != 0 {
		t.Fatalf("wrong step identity: %+v", r)
	}
	for _, e := range r.Events {
		if e.Client != "antigravity" || e.Total() != 1059 || e.Input != 17 || e.CacheRead != 1000 ||
			e.Output != 42 || e.Request != "" || e.Model != "gemini-4-neon-xhigh" ||
			(e.Session != ai.Digest("session", e.Client, "secret-session") && e.Session != ai.Digest("session", e.Client, "secret-session-other")) {
			t.Fatalf("unexpected normalization: %+v", e)
		}
	}
	assertPrivateUsage(t, r)
}

func TestAntigravityMissingCountersAndInvalidLines(t *testing.T) {
	home := homeDir(t)
	fixture(t, home, antigravityPath("antigravity-ide", "secret-session")+"transcript.jsonl",
		`{"type":"PLANNER_RESPONSE","step_index":10,"created_at":"2026-04-01T17:00:00Z","thinking":"secret"}`,
		strings.Replace(plannerRow, "PLANNER_RESPONSE", "USER_INPUT", 1))
	r := run(t, home, "antigravity")
	if r.Files != 1 || len(r.Events) != 0 || len(r.Warnings) != 1 || !strings.Contains(r.Warnings[0], "Antigravity") {
		t.Fatalf("no-usage transcript: %+v", r)
	}
	fixture(t, home, antigravityPath("antigravity-cli", "secret-extra")+"transcript.jsonl",
		strings.Replace(plannerRow, `"step_index":0`, `"step_index":-1`, 1),
		strings.Replace(plannerRow, `"input_tokens":17`, `"input_tokens":-1`, 1),
		strings.Replace(plannerRow, `"output_tokens":42`, `"output_tokens":null`, 1),
		`{"secret"`, strings.Repeat("x", maxLine+1),
		strings.Replace(plannerRow, "gemini-4-neon-xhigh", "secret-private-model", 1))
	r = run(t, home, "antigravity")
	if r.Skipped != 5 || len(r.Events) != 1 || r.Events[0].Model != "unknown" {
		t.Fatalf("invalid counter handling: %+v", r)
	}
	assertPrivateUsage(t, r)
}
