package scan

import (
	"strings"
	"testing"

	ai "ccapis.xyz/starletter/internal/annualimport"
)

func TestKimiWireJournalVariants(t *testing.T) {
	home := homeDir(t)
	const old = `{"timestamp":1771588800.125,"message":{"type":"StatusUpdate","payload":{"context_tokens":98000,"message_id":"secret-id","token_usage":{"input_other":10,"output":2,"input_cache_read":90,"input_cache_creation":3}}}}`
	const child = `{"timestamp":1771588800.75,"message":{"type":"SubagentEvent","payload":{"event":{"type":"StatusUpdate","payload":{"message_id":"secret-child","token_usage":{"input_other":12,"output":3}}}}}}`
	const newCall = `{"type":"usage.record","time":1771588801000,"model":"kimi-for-coding","usage":{"inputOther":10,"output":5,"inputCacheRead":100,"inputCacheCreation":9}}`
	fixture(t, home, ".kimi/sessions/secret-work/secret-session/wire.jsonl",
		`{"type":"metadata"}`, old, old, child,
		`{"timestamp":1771588800,"message":{"type":"StatusUpdate","payload":{"context_tokens":90000}}}`)
	fixture(t, home, ".kimi/sessions/secret-work/secret-session/subagents/child/wire.jsonl", child)
	fixture(t, home, ".kimi-code/sessions/work/secret-session/agents/main/wire.jsonl", newCall, newCall,
		`{"type":"context.append_loop_event","event":{"type":"step.end","usage":{"inputOther":10,"output":5}}}`,
		`{"type":"usage.record","time":1771588802000,"model":"secret-model","usage":{"inputOther":120,"output":15,"source":"estimated"}}`)
	fixture(t, home, ".kimi-code/sessions/work/secret-fork/agents/main/wire.jsonl", newCall, newCall)
	fixture(t, home, ".kimi-code/sessions/work/secret-session/agents/secret-sub/wire.jsonl", newCall)
	r := run(t, home, "kimi")
	if r.Files != 4 || len(r.Events) != 5 || r.Duplicates != 3 || r.Skipped != 1 ||
		r.Events[0].At != "2026-02-20T12:00:00.125Z" || r.Events[0].Model != "unknown" ||
		r.Events[0].Total() != 105 || r.Events[1].Total() != 15 || r.Events[2].Model != "kimi-for-coding" ||
		reconciliationTotals(r.Events) != (ai.Bucket{Requests: 5, Tokens: 492}) {
		t.Fatalf("Kimi wire records: %+v", r)
	}
	assertPrivateUsage(t, r)
}

func TestClineSDKAndLegacy(t *testing.T) {
	home := homeDir(t)
	const legacy = `[
		{"ts":1771588800000,"type":"say","say":"api_req_started","modelInfo":{"modelId":"claude-opus-4-6"},"text":"{\"request\":\"secret\"}"},
		{"ts":1771588801000,"type":"say","say":"text","text":"secret"},
		{"ts":1771588802000,"type":"say","say":"api_req_finished","text":"{\"tokensIn\":13,\"tokensOut\":17,\"cacheReads\":40,\"cacheWrites\":2}"},
		{"ts":1771588803000,"type":"say","say":"api_req_started","text":"{\"tokensIn\":7,\"tokensOut\":8}"},
		{"ts":1771588804000,"type":"say","say":"deleted_api_reqs","text":"{\"tokensIn\":900,\"tokensOut\":12}"}
	]`
	const sdk = `[
		{"ts":1771588805000,"role":"user","content":"secret","metrics":{"inputTokens":100,"outputTokens":2}},
		{"ts":1771588805000,"role":"assistant","metadata":{"displayOnly":true},"metrics":{"inputTokens":100,"outputTokens":2}},
		{"ts":1771588805000,"role":"assistant","modelInfo":{"id":"glm-5.3"},"metrics":{"inputTokens":300,"outputTokens":18,"cacheReadTokens":80,"cacheWriteTokens":12}}
	]`
	fixture(t, home, "AppData/Roaming/Code/User/globalStorage/saoudrizwan.claude-dev/tasks/secret-a/ui_messages.json", legacy)
	fixture(t, home, ".cline/data/tasks/secret-a/ui_messages.json", legacy)
	fixture(t, home, ".cline/data/sessions/secret-b/secret-b.messages.json", `{"origin":{"mode":"user"},"messages":`+sdk+`,"system_prompt":"secret"}`)
	fixture(t, home, ".cline/data/sessions/secret-c/secret-c.messages.json", `{"messages":`+sdk+`,"origin":{"mode":"import"}}`)
	fixture(t, home, ".cline/data/sessions/secret-d/secret-d.messages.json", `{"messages":`+sdk)
	fixture(t, home, ".cline/data/sessions/secret-e/secret-e.messages.json", `[{"ts":1771588805000,"role":"assistant","metrics":{"inputTokens":3,"outputTokens":14,"cacheReadTokens":4}}]`)
	r := run(t, home, "cline")
	if r.Files != 6 || len(r.Events) != 3 || r.Duplicates != 2 || r.Skipped != 2 ||
		r.Events[0].At != at || r.Events[0].Model != "claude-opus-4-6" || r.Events[0].Total() != 72 ||
		r.Events[1].Total() != 15 || r.Events[2].Input != 208 || r.Events[2].Total() != 318 {
		t.Fatalf("Cline SDK and legacy: %+v", r)
	}
	assertPrivateUsage(t, r)
}

func TestGrokTurnDeltasAndForks(t *testing.T) {
	home := homeDir(t)
	const turns = `{"sessionId":"secret-session","session":{"inputTokens":9800,"outputTokens":200,"modelCalls":42},"turns":[
		{"turnNumber":1,"endedAt":"2025-12-31T15:59:59Z","inputTokens":10,"outputTokens":2,"modelCalls":1},
		{"turnNumber":2,"endedAt":"2025-12-31T16:00:00Z","inputTokens":100,"outputTokens":12,"totalTokens":112,"modelCalls":3,
		 "modelUsage":{"grok-4-fast":{"inputTokens":25,"outputTokens":4,"cachedReadTokens":20,"reasoningTokens":3,"modelCalls":1},
		 "grok-code-fast-1":{"inputTokens":75,"outputTokens":8,"cacheCreationTokens":5,"modelCalls":2}}},
		{"turnNumber":3,"endedAt":"2026-02-20T12:00:00Z","primaryModelId":"grok-4-fast","inputTokens":10,"outputTokens":2,"modelCalls":1},
		{"turnNumber":4,"endedAt":"2026-02-20T12:01:00Z","inputTokens":10,"outputTokens":2,"modelCalls":5,
		 "modelUsage":{"grok-4-fast":{"inputTokens":10,"outputTokens":2,"modelCalls":2}}},
		{"turnNumber":5,"endedAt":"2026-02-20T12:02:00Z","inputTokens":10,"outputTokens":2,"modelCalls":1,"cachedReadTokens":13}
	]}`
	fixture(t, home, ".grok/sessions/secret-work/secret-session/usage.json", turns)
	fixture(t, home, ".grok/sessions/secret-work/secret-fork/usage.json", turns)
	fixture(t, home, ".grok/sessions/secret-work/secret-total/usage.json", `{"session":{"modelCalls":42,"totalTokens":10000}}`)
	r := run(t, home, "grok")
	if len(r.Events) != 3 || r.Duplicates != 3 || r.Skipped != 5 ||
		reconciliationTotals(r.Events) != (ai.Bucket{Requests: 4, Tokens: 124}) {
		t.Fatalf("Grok deltas: %+v", r)
	}
	for _, e := range r.Events {
		if e.Total() == 29 && (e.Input != 5 || e.Reasoning != 3 || e.Count != 0) ||
			e.Total() == 83 && (e.Input != 70 || e.CacheWrite != 5 || e.Count != 2) {
			t.Fatalf("incorrect partition: %+v", e)
		}
	}
	assertPrivateUsage(t, r)
}

func TestNewJournalsCSVReconciliation(t *testing.T) {
	home := homeDir(t)
	fixture(t, home, ".kimi-code/sessions/work/secret-kimi/agents/main/wire.jsonl",
		`{"type":"usage.record","time":1771588800000,"model":"kimi-for-coding","usage":{"inputOther":25,"output":15,"inputCacheRead":300}}`)
	fixture(t, home, ".cline/data/sessions/secret-cline/a.messages.json",
		`[{"ts":1771588800000,"role":"assistant","modelInfo":{"id":"glm-5.3"},"metrics":{"inputTokens":350,"outputTokens":18,"cacheReadTokens":80}}]`)
	fixture(t, home, ".grok/sessions/work/secret-grok/usage.json", `{"turns":[
		{"turnNumber":1,"endedAt":"2026-02-20T12:00:00Z","primaryModelId":"grok-4-fast","inputTokens":475,"outputTokens":22,"modelCalls":1},
		{"turnNumber":2,"endedAt":"2026-02-20T12:00:00Z","primaryModelId":"grok-4-fast","inputTokens":475,"outputTokens":22,"modelCalls":2}
	]}`)
	r := run(t, home, "grok", "cline", "kimi")
	csv, err := ReadUsageCSV(strings.NewReader(`time,session,agent,model,input_tokens,output_tokens,cache_read_tokens
2026-02-20T12:00:00Z,secret-kimi,kimi,kimi-for-coding,25,15,300
2026-02-20T12:00:00Z,secret-cline,cline,glm-5.3,270,18,80
2026-02-20T12:00:00Z,secret-grok,grok,grok-4-fast,475,22,0
`), 2026, &r)
	if err != nil || len(r.Events) != 1 || r.Events[0].Count != 2 || csv.Overlap.Calls != 3 || csv.Overlap.Tokens != 1205 {
		t.Fatalf("CSV matching: %v %+v %+v", err, r, csv)
	}
	assertPrivateUsage(t, csv)
	assertPrivateUsage(t, r)
}
