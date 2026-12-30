package scan

import (
	"database/sql"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func makeLocalDB(t *testing.T, home, dir, filename, query string) string {
	t.Helper()
	if err := os.MkdirAll(filepath.Join(home, dir), 0700); err != nil {
		t.Fatal(err)
	}
	name := filepath.Join(home, dir, filename)
	db, err := sql.Open("sqlite3", name)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(query); err != nil {
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	return name
}
func TestLocalMirrors(t *testing.T) {
	home := homeDir(t)
	path := makeLocalDB(t, home, ".antigravity_cockpit", "codex_local_access_logs.sqlite", `CREATE TABLE request_logs(request_id,timestamp,model_id,input_tokens,output_tokens,cached_tokens,reasoning_tokens,total_tokens,email);
 INSERT INTO request_logs VALUES('private-r1',1798430400000,'gpt-5',100,20,90,5,120,'private-email'),('private-r2',1798430400000,'gpt-5',100,20,90,5,120,'private-email'),('private-r2',1798430400000,'gpt-5',100,20,90,5,120,'private-email');`)
	makeLocalDB(t, home, ".antigravity_cockpit", "codex_session_usage.sqlite", `CREATE TABLE session_usage_events(request_id,timestamp,model,input_tokens,output_tokens,cached_input_tokens); INSERT INTO session_usage_events VALUES('private-r1',1798430400,'gpt-5',100,20,90);`)
	makeLocalDB(t, home, ".antigravity_tools", "token_stats.db", `CREATE TABLE token_usage(id,timestamp,model,input_tokens,output_tokens,total_tokens);INSERT INTO token_usage VALUES(1,1798430400,'gemini-2.5-pro',20,30,50);`)
	before, _ := os.ReadFile(path)
	r := run(t, home, "cockpit")
	if len(r.Events) != 2 || r.Duplicates != 1 || r.Events[0].Total() != 120 || r.Events[0].Input != 10 {
		t.Fatalf("wrong inclusive counters: %+v", r)
	}
	r = run(t, home, "cockpit", "cockpit_session", "antigravity_tools")
	if len(r.Events) != 4 || r.Files != 3 {
		t.Fatalf("independent views missing: %+v", r)
	}
	b, _ := json.Marshal(r)
	if strings.Contains(string(b), "private-") {
		t.Fatal("leaked raw identifier")
	}
	after, _ := os.ReadFile(path)
	if string(before) != string(after) {
		t.Fatal("database changed")
	}
}
func TestCCSwitchArchiveAndSourceSemantics(t *testing.T) {
	home := homeDir(t)
	makeLocalDB(t, home, ".cc-switch", "cc-switch.db", `CREATE TABLE proxy_request_logs(request_id,created_at,model,input_tokens,output_tokens,cache_read_tokens,cache_creation_tokens,app_type,input_token_semantics);
 INSERT INTO proxy_request_logs VALUES('a',1798430400,'gpt-5',100,10,50,5,'codex',0),('b',1798430401,'gemini-2.5-pro',100,10,50,5,'gemini',1),('c',1798430402,'gpt-5',100,10,50,5,'codex',2),('d',1798430403,'claude',100,10,50,5,'claude',1),('e',1798430404,'gpt-5',2,10,50,5,'codex',0);
 CREATE TABLE usage_daily_rollups(date,app_type,model,input_tokens,output_tokens,cache_read_tokens,cache_creation_tokens,request_count,input_token_semantics);
 INSERT INTO usage_daily_rollups VALUES('2026-12-28','codex','gpt-5',100000000,100,500000000,0,10000,2),('2026-12-28','codex','gpt-5',50000000,50,300000000,0,15000,2);`)
	r := run(t, home, "ccswitch")
	if len(r.Events) != 5 {
		t.Fatalf("detail %+v", r)
	}
	for i, n := range []int64{115, 110, 165, 165, 67} {
		if r.Events[i].Total() != n {
			t.Fatalf("source %d %+v", i, r.Events[i])
		}
	}
	r = run(t, home, "ccswitch_daily")
	if len(r.Events) != 1 || r.Events[0].Total() != 950000150 || r.Events[0].Requests() != 25000 || r.Events[0].Request != "" || r.Events[0].At != "2026-12-27T16:00:00Z" {
		t.Fatalf("daily %+v", r)
	}
}
func TestDistinctIdenticalCalls(t *testing.T) {
	home := homeDir(t)
	a := counts(100, 10, 80, 2)
	b := counts(200, 20, 160, 4)
	fixture(t, home, ".codex/sessions/a.jsonl", meta, turn, codex(at, a, a, ""), codex(at, b, a, ""), codex(at, b, a, ""))
	fixture(t, home, ".codex/sessions/b.jsonl", meta, turn, codex(at, a, a, "r1"), codex(at, a, a, "r2"), codex(at, a, a, "r2"))
	fixture(t, home, ".claude/projects/x.jsonl", claude(at, "c1", "m1", 10), claude(at, "c2", "m1", 10), claude(at, "c2", "m1", 10))
	r := run(t, home, "claude", "codex")
	if len(r.Events) != 6 || r.Duplicates != 3 {
		t.Fatalf("independent equal usage dropped: %+v", r)
	}
}
