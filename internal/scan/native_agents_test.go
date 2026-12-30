package scan

import (
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/klauspost/compress/zstd"
)

func TestNativeWorkBuddyEditionsAndSubagents(t *testing.T) {
	home := homeDir(t)
	const call = `{"id":"secret-a","type":"function_call","timestamp":1798430400000,"sessionId":"secret-session","providerData":{"requestModelId":"custom-local:deepseek-v4.1-flash","rawUsage":{"prompt_tokens":110,"completion_tokens":10,"prompt_cache_hit_tokens":70,"prompt_tokens_details":{"cached_tokens":70},"cache_creation_input_tokens":5,"completion_tokens_details":{"reasoning_tokens":7}},"usage":{"inputTokens":900,"outputTokens":100}}}`
	const sdk = `{"id":"secret-b","type":"message","role":"assistant","timestamp":"2026-12-29T15:10:04+08:00","sessionId":"secret-session","content":"secret-answer","providerData":{"model":"hy4","usage":{"inputTokens":110,"outputTokens":10,"inputTokensDetails":[{"cached_tokens":40},{"cached_tokens":20}],"outputTokensDetails":[{"reasoning_tokens":6}]}}}`
	fixture(t, home, ".workbuddy/projects/project/main.jsonl", call, strings.Replace(sdk, `"assistant"`, `"user"`, 1),
		strings.Replace(call, `"prompt_tokens":110`, `"prompt_tokens":30`, 1))
	fixture(t, home, ".workbuddy-ai/projects/project/main.jsonl", call)
	fixture(t, home, ".workbuddy-ai/projects/project/main/subagents/x.jsonl", sdk)
	fixture(t, home, ".workbuddy-ai/projects/project/main/other/x.jsonl", sdk)
	fixture(t, home, ".workbuddy/traces/project/other.jsonl", call)
	r := run(t, home, "workbuddy")
	if r.Files != 3 || r.Skipped != 1 || r.Duplicates != 1 || len(r.Events) != 2 || r.Events[0].Total() != 120 ||
		r.Events[0].Input != 35 || r.Events[0].Reasoning != 7 || r.Events[0].Model != "deepseek-v4.1-flash" ||
		r.Events[1].Model != "hy4" || r.Events[1].Input != 50 || r.Events[1].CacheRead != 60 || r.Events[1].Reasoning != 6 {
		t.Fatalf("WorkBuddy usage %+v", r)
	}
	assertPrivateUsage(t, r)
}

func TestNativeCodeBuddyDistinctSteps(t *testing.T) {
	home := homeDir(t)
	const step = `{"type":"message","role":"assistant","id":"secret-a","sessionId":"secret-session","timestamp":1798430400000,"providerData":{"stepSeq":1,"messageId":"secret-msg","model":"glm-5.3","rawUsage":{"prompt_tokens":60,"completion_tokens":5,"prompt_cache_hit_tokens":30}}}`
	const assistant = `{"type":"assistant","id":"secret-b","sessionId":"secret-session","timestamp":1798430401000,"message":{"role":"assistant","model":null,"usage":{"input_tokens":20,"output_tokens":10,"cache_creation_input_tokens":12,"cache_read_input_tokens":80,"total_tokens":122}},"providerData":{"model":"claude-sonnet-4-6"}}`
	fixture(t, home, ".codebuddy/projects/project/main.jsonl", step, strings.Replace(step, "secret-a", "secret-other", 1),
		strings.Replace(step, `"stepSeq":1`, `"stepSeq":2`, 1), assistant)
	r := run(t, home, "codebuddy")
	if r.Files != 1 || r.Skipped != 0 || r.Duplicates != 1 || len(r.Events) != 3 || r.Events[0].Total() != 65 ||
		r.Events[1].Total() != 65 || r.Events[2].Total() != 122 || r.Events[2].Model != "claude-sonnet-4-6" {
		t.Fatalf("CodeBuddy usage %+v", r)
	}
	assertPrivateUsage(t, r)
}

func TestNativePiMeasuredUsageOnly(t *testing.T) {
	home := homeDir(t)
	const base = ".pi/agent/sessions/--secret-project--/"
	const header = `{"type":"session","id":"secret-session","cwd":"secret-dir"}`
	const msg = `{"type":"message","id":"secret-entry","message":{"role":"assistant","responseId":"secret-response","timestamp":1798430400000,"model":"secret-model","responseModel":"deepseek-v4.1-flash","content":"secret-content","usage":{"input":100,"output":16,"reasoning":7,"cacheRead":300,"cacheWrite":4,"cacheWrite1h":4,"totalTokens":420}}}`
	const record = `{"type":"usage","id":"secret-other","timestamp":"2025-12-31T16:00:00Z","model":"glm-5.3","usage":{"input":0,"output":0,"cacheRead":20,"totalTokens":20}}`
	fixture(t, home, base+"2026_session.jsonl", header, msg,
		`{"type":"message","message":{"role":"user","usage":{"input":500,"output":100}}}`,
		`{"type":"compaction","tokensBefore":5000}`, record,
		`{"type":"usage","timestamp":"2026-12-31T16:00:00Z","usage":{"input":10,"output":5}}`,
		`{"type":"message","message":{"role":"assistant","timestamp":1798430400000,"usage":{"input":-1,"output":2}}}`,
		`{"type":"usage","timestamp":"2026-02-01T14:00:00Z","usage":{"input":500,"output":8,"totalTokens":50}}`)
	fixture(t, home, base+"2026_fork.jsonl", `{"type":"session","id":"secret-fork"}`, msg, record)
	fixture(t, home, base+"other/session.jsonl", msg)
	fixture(t, home, ".pi/agent/junk.jsonl", msg)
	r := run(t, home, "pi")
	if r.Files != 2 || r.Skipped != 2 || r.Duplicates != 2 || len(r.Events) != 2 || r.Events[0].Total() != 20 ||
		r.Events[1].Total() != 420 || r.Events[1].Reasoning != 7 || r.Events[1].Model != "deepseek-v4.1-flash" {
		t.Fatalf("Pi usage %+v", r)
	}
	assertPrivateUsage(t, r)
}

func TestNativeZCodeUsageAttempts(t *testing.T) {
	home := homeDir(t)
	p := makeLocalDB(t, home, ".zcode/cli/db", "db.sqlite", `CREATE TABLE model_usage(id,session_id,started_at,model_id,input_tokens,output_tokens,cache_creation_input_tokens,cache_read_input_tokens,reasoning_tokens,provider_total_tokens,computed_total_tokens,raw_usage_json);
	INSERT INTO model_usage VALUES
	('secret-a','secret-session',1798430400000,'glm-5.3',100,10,5,40,2,110,110,'secret-json'),
	('secret-b','secret-session',1798430401000,'glm-5.3',100,10,5,40,2,155,110,'secret-json'),
	('secret-c','secret-session',1798430402000,'glm-5.3',0,10,5,40,2,NULL,55,'secret-json'),
	('secret-d','secret-session',1798430403000,'glm-5.3',7,10,5,40,2,NULL,17,'secret-json');
	CREATE TABLE turn_usage(computed_total_tokens);INSERT INTO turn_usage VALUES(50000);`)
	before, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	r := run(t, home, "zcode")
	if r.Files != 1 || r.Skipped != 1 || len(r.Events) != 3 || r.Events[0].Total() != 110 || r.Events[0].Input != 55 ||
		r.Events[1].Total() != 155 || r.Events[2].Total() != 55 || r.Events[2].CacheWrite != 5 {
		t.Fatalf("ZCode usage %+v", r)
	}
	after, err := os.ReadFile(p)
	if err != nil || string(before) != string(after) {
		t.Fatal("ZCode database changed")
	}
	assertPrivateUsage(t, r)
}

func TestNativeZCodeRejectsViews(t *testing.T) {
	home := homeDir(t)
	makeLocalDB(t, home, ".zcode/cli/db", "db.sqlite", `CREATE VIEW model_usage AS SELECT 'secret' AS id, 'secret' AS session_id, 1798430400000 AS started_at, 'glm-5.3' AS model_id, 1 AS input_tokens, 2 AS output_tokens,0 AS cache_creation_input_tokens,0 AS cache_read_input_tokens,0 AS reasoning_tokens,3 AS provider_total_tokens, 3 AS computed_total_tokens;`)
	r := run(t, home, "zcode")
	if r.Skipped == 0 || len(r.Events) != 0 {
		t.Fatal("unexpected view read")
	}
}

const dshBase = ".dsh/sessions/--secret-project--/"

func dshMsg(seq, input int) string {
	return fmt.Sprintf(`{"type":"assistant/message","seq":%d,"time":1798430400000,"data":{"turn":1,"step":2,"message":{"source":{"model":"deepseek-v4.1-flash","provider":"secret-provider"},"content":"secret-text"},"usage":{"inputTokens":%d,"outputTokens":5,"cacheReadTokens":10,"cacheWriteTokens":2,"reasoningTokens":3}}}`, seq, input)
}

func TestNativeDSHGenerationsAndForks(t *testing.T) {
	home := homeDir(t)
	enc, err := zstd.NewWriter(nil, zstd.WithEncoderConcurrency(1))
	if err != nil {
		t.Fatal(err)
	}
	defer enc.Close()
	const header = `{"type":"session","id":"secret-session","version":4,"isSeeded":true}`
	body := strings.Join([]string{
		dshMsg(0, 4000), `{"type":"session/end-seed","seq":1,"data":{"inherited":true}}`,
		`{"type":"assistant/chunk","data":["secret-ignored"]}`, dshMsg(3, 8),
		`{"type":"compaction/summary","time":1798430401000,"seq":4,"data":{"model":"deepseek-v4.1-flash","usage":{"inputTokens":6,"outputTokens":8}}}`,
		`{"type":"assistant/message","time":1798430401000,"seq":5,"data":{"usage":{"outputTokens":3}}}`}, "\n")
	one := enc.EncodeAll([]byte(header+"\n"), nil)
	two := enc.EncodeAll([]byte(body+"\n"), nil)
	fixture(t, home, dshBase+"x/session.v4.jsonl.zstd", string(one)+string(two))
	fixture(t, home, dshBase+"x/session.v3.jsonl", `{"type":"session","id":"secret-session","version":3}`, dshMsg(5, 8000))
	fixture(t, home, dshBase+"x/session.v4.jsonl", header, `{"type":"session/end-seed","seq":1,"data":{"inherited":true}}`, dshMsg(5, 9000))
	fixture(t, home, dshBase+"y/session.jsonl", `{"type":"session","id":"secret-older","version":0,"seedLength":1}`, dshMsg(0, 5000), dshMsg(1, 18))
	fixture(t, home, dshBase+"z/session.v4.jsonl.zstd", "secret-corruption")
	fixture(t, home, dshBase+"other/session.v1.jsonl.bak", header, dshMsg(6, 6000))
	r := run(t, home, "dsh")
	var total int64
	for _, e := range r.Events {
		total += e.Total()
	}
	if r.Files != 3 || len(r.Events) != 3 || r.Skipped < 2 || total != 25+14+35 {
		t.Fatalf("DSH usage %+v", r)
	}
	assertPrivateUsage(t, r)
}

func TestNativeDSHSQLiteAndJSONLMigration(t *testing.T) {
	home := homeDir(t)
	makeLocalDB(t, home, ".dsh/sessions/.segments", "sessions.sqlite", `CREATE TABLE sessions(session_id,head_segment_id,inherited_count);
	INSERT INTO sessions VALUES('secret-db',1,2);
	CREATE TABLE llm_calls(segment_id,seq,time,model,input_tokens,output_tokens,cache_read_tokens,cache_write_tokens,reasoning_tokens);
	INSERT INTO llm_calls VALUES
	(1,1,1798430400000,'deepseek-v4.1-flash',9000,5,10,2,3),
	(1,2,1798430400000,'deepseek-v4.1-flash',8,5,10,2,3);`)
	fixture(t, home, dshBase+"x/session.v2.jsonl", `{"type":"session","id":"secret-db","version":2}`, dshMsg(1, 8000))
	fixture(t, home, dshBase+"y/session.v2.jsonl", `{"type":"session","id":"secret-new","version":2}`, dshMsg(1, 9))
	r := run(t, home, "dsh")
	if len(r.Events) != 2 || r.Events[0].Total()+r.Events[1].Total() != 51 || r.Skipped != 0 {
		t.Fatalf("DSH migrated sessions %+v", r)
	}
	assertPrivateUsage(t, r)
}
