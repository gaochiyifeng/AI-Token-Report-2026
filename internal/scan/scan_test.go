package scan

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"strings"
	"testing"

	ai "ccapis.xyz/starletter/internal/annualimport"
)

// Tests never read the real home directory.
func homeDir(t *testing.T) string {
	t.Helper()
	home, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return home
}

func fixture(t *testing.T, home, name string, lines ...string) {
	t.Helper()
	path := filepath.Join(home, filepath.FromSlash(name))
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(strings.Join(lines, "\n")), 0600); err != nil {
		t.Fatal(err)
	}
}

func run(t *testing.T, home string, clients ...string) Result {
	t.Helper()
	r, err := Run(home, 2026, clients)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

const (
	meta      = `{"type":"session_meta","payload":{"id":"secret-session"}}`
	turn      = `{"type":"turn_context","payload":{"model":"gpt-5.3-codex","turn_id":"secret-turn"}}`
	compacted = `{"type":"compacted","payload":{"message":"secret-prompt"}}`
	at        = "2026-02-20T12:00:00Z"
)

func counts(input, output, cached, reasoning int) string {
	return fmt.Sprintf(`{"input_tokens":%d,"output_tokens":%d,"cached_input_tokens":%d,"reasoning_output_tokens":%d,"total_tokens":%d}`,
		input, output, cached, reasoning, input+output)
}

func codex(ts, total, last, req string) string {
	return fmt.Sprintf(`{"type":"event_msg","timestamp":%q,"payload":{"type":"token_count","request_id":%q,"info":{"total_token_usage":%s,"last_token_usage":%s}}}`,
		ts, req, total, last)
}

func claude(ts, request, message string, output int) string {
	return fmt.Sprintf(`{"type":"assistant","timestamp":%q,"requestId":%q,"sessionId":"secret-session","uuid":"secret-uuid","message":{"id":%q,"model":"claude-opus-4-6","content":[{"text":"secret-prompt"}],"usage":{"input_tokens":15,"output_tokens":%d,"cache_read_input_tokens":55,"cache_creation_input_tokens":21,"cache_creation":{"ephemeral_5m_input_tokens":21}}}}`,
		ts, request, message, output)
}

func TestCodexIncrementsAndYearBoundary(t *testing.T) {
	home := homeDir(t)
	a := counts(100, 30, 80, 10)
	b := counts(115, 33, 84, 11)
	d := counts(11, 4, 7, 2)
	fixture(t, home, ".codex/sessions/2025/12/31/a.jsonl",
		meta, turn,
		codex("2025-12-31T15:59:59.999Z", a, a, ""),
		codex("2026-01-01T00:00:00+08:00", b, "null", ""),
		codex(at, b, counts(15, 3, 4, 1), ""),
		compacted,
		codex(at, b, counts(15, 3, 4, 1), ""),
		codex(at, d, d, "secret-request"),
		codex("2026-12-31T15:59:59.999999999Z", "null", a, ""),
		codex("2026-12-31T16:00:00Z", "null", a, ""))
	r := run(t, home, "codex")
	if r.Files != 1 || r.Duplicates != 2 || r.Skipped != 0 || len(r.Events) != 3 {
		t.Fatalf("unexpected counters: %+v", r)
	}
	x, y, z := r.Events[0], r.Events[1], r.Events[2]
	if x.At != "2025-12-31T16:00:00Z" || x.Input != 11 || x.CacheRead != 4 || x.Output != 3 ||
		x.Reasoning != 1 || x.Total() != 18 || x.Model != "gpt-5.3-codex" || x.Request != "" {
		t.Fatalf("wrong boundary delta: %+v", x)
	}
	if y.Session != ai.Digest("session", "codex", "secret-session") || y.Request != ai.Digest("request", "codex", "secret-request") ||
		y.Input != 4 || y.Output != 4 || y.Reasoning != 2 || y.Total() != 15 || z.Total() != 130 {
		t.Fatalf("wrong normalized totals: %+v", r.Events)
	}
}

func TestCodexMissingBaselineResetAndGap(t *testing.T) {
	home := homeDir(t)
	a, b := counts(100, 10, 50, 8), counts(130, 14, 70, 10)
	fixture(t, home, ".codex/sessions/x.jsonl", meta, turn,
		codex(at, a, "null", ""), // missing baseline
		codex(at, b, "null", "a"),
		codex(at, a, "null", ""), // reset
		compacted,
		codex(at, b, "null", ""), // ambiguous after compaction
		codex(at, counts(0, 0, 0, 0), "null", ""),
		codex(at, a, "null", "b"),
		codex(at, "null", counts(23, 9, 30, 5), ""), // corrupt subset
		codex(at, "null", counts(30, 9, 22, 11), ""))
	r := run(t, home, "codex")
	if r.Skipped != 5 || len(r.Warnings) == 0 || len(r.Events) != 2 || r.Events[0].Total()+r.Events[1].Total() != 144 {
		t.Fatalf("unexpected result: %+v", r)
	}
}

func TestArchiveAndClientSelection(t *testing.T) {
	home := homeDir(t)
	a := counts(100, 30, 80, 10)
	for _, path := range []string{".codex/sessions/a.jsonl", ".codex/archived_sessions/moved.jsonl"} {
		fixture(t, home, path, meta, turn, codex(at, a, a, ""), codex("2026-02-20T12:00:00.001Z", "null", a, "req"))
	}
	fixture(t, home, ".codex/other.jsonl", codex(at, a, a, "outside"))
	fixture(t, home, ".codex/sessions/ignore.txt", codex(at, a, a, "ignored"))
	fixture(t, home, ".claude/projects/prj/b.jsonl", claude(at, "req", "message", 80))
	r := run(t, home, "codex", "codex")
	if r.Files != 2 || len(r.Events) != 2 || r.Duplicates != 2 || r.Events[0].At != at {
		t.Fatalf("unexpected result: %+v", r)
	}
	if !reflect.DeepEqual(r, run(t, home, "codex")) {
		t.Fatal("repeat scan should be stable")
	}
	all := run(t, home, "claude", "codex")
	if all.Files != 3 || len(all.Events) != 3 {
		t.Fatalf("cross-client deduplication: %+v", all)
	}
}

func TestClaudeMessageAndRequestDedup(t *testing.T) {
	home := homeDir(t)
	fixture(t, home, ".claude/projects/project/a.jsonl",
		claude(at, "", "m1", 1), claude(at, "r1", "m1", 22), claude(at, "r1", "m2", 3),
		`{"type":"user","message":{"content":"secret-prompt"}}`)
	fixture(t, home, ".claude/projects/project/a/subagents/agent-abc.jsonl",
		claude(at, "r1", "m1", 22),
		strings.Replace(claude("2026-02-20T12:01:00Z", "r2", "m3", 8), `"cache_creation_input_tokens":21,`, "", 1))
	r := run(t, home, "claude")
	if r.Files != 2 || len(r.Events) != 2 || r.Duplicates != 3 || r.Skipped != 0 {
		t.Fatalf("unexpected result: %+v", r)
	}
	x, y := r.Events[0], r.Events[1]
	if x.Input != 15 || x.Output != 22 || x.CacheRead != 55 || x.CacheWrite != 21 || x.Total() != 113 ||
		x.Request != ai.Digest("request", "claude", "r1") || x.Model != "claude-opus-4-6" || y.Total() != 99 {
		t.Fatalf("wrong Claude totals: %+v", r.Events)
	}
}

func TestMalformedAndLongLinesAndPrivacy(t *testing.T) {
	home := homeDir(t)
	fixture(t, home, ".claude/projects/secret-folder/secret-name.jsonl",
		`{"secret-truncated"`, strings.Repeat("x", maxLine+1),
		claude(at, "invalid", "msg", -1),
		claude(at, "invalid", "msg", 100_000_000),
		claude("bad-time", "invalid", "msg", 8),
		strings.NewReplacer("secret-prompt", strings.Repeat("x", 100_000), "claude-opus-4-6", "secret-model").Replace(claude(at, "secret-request", "secret-message", 10)))
	r := run(t, home, "claude")
	if r.Skipped != 5 || len(r.Events) != 1 || r.Events[0].Model != "unknown" || len(r.Warnings) < 2 {
		t.Fatalf("unexpected result: %+v", r)
	}
	hex := regexp.MustCompile(`^[0-9a-f]{64}$`)
	x := r.Events[0]
	if !hex.MatchString(x.ID) || !hex.MatchString(x.Session) || !hex.MatchString(x.Request) {
		t.Fatalf("unhashed identifiers: %+v", x)
	}
	buf, err := json.Marshal(r)
	if err != nil || strings.Contains(string(buf), "secret") || strings.Contains(string(buf), home) {
		t.Fatal("raw private fields in serialized result")
	}
}

func TestRejectUnsafePaths(t *testing.T) {
	for _, home := range []string{"", ".", `\\server\share`, `//server/share`, `\\?\UNC\server\share`} {
		if _, err := Run(home, 2026, []string{"codex"}); err == nil || (home != "" && strings.Contains(err.Error(), home)) {
			t.Fatalf("unexpected path handling for %q", home)
		}
	}
	home := homeDir(t)
	for _, clients := range [][]string{nil, {"unexpected"}} {
		if _, err := Run(home, 2026, clients); err == nil {
			t.Fatalf("expected error for %v", clients)
		}
	}
	r := run(t, home, "codex")
	if r.Files != 0 || r.Events == nil || len(r.Warnings) == 0 {
		t.Fatalf("missing directory: %+v", r)
	}
}

func TestSkipSymlinks(t *testing.T) {
	home, outside := homeDir(t), homeDir(t)
	fixture(t, outside, "secret.jsonl", claude(at, "outside", "outside", 20))
	fixture(t, home, ".claude/projects/prj/inside.jsonl", claude(at, "inside", "inside", 20))
	prj := filepath.Join(home, ".claude", "projects", "prj")
	if err := os.Symlink(outside, filepath.Join(prj, "link")); err != nil {
		t.Skipf("symlink creation unavailable: %v", err)
	}
	if err := os.Symlink(filepath.Join(outside, "secret.jsonl"), filepath.Join(prj, "link.jsonl")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(home, ".codex")); err != nil {
		t.Fatal(err)
	}
	r := run(t, home, "codex", "claude")
	if r.Files != 1 || r.Skipped != 3 || len(r.Events) != 1 || r.Events[0].Request != ai.Digest("request", "claude", "inside") {
		t.Fatalf("link traversal: %+v", r)
	}
}
