package scan

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	ai "ccapis.xyz/starletter/internal/annualimport"
)

func TestCSVSub2APIPlatforms(t *testing.T) {
	platforms := map[string]string{
		"Anthropic": "anthropic", "OpenAI": "openai", "Gemini": "gemini", "Antigravity": "antigravity",
		"xAI": "grok", "TypeSafe / Jev": "typesafe", "Moonshot": "kimi", "Zhipu GLM": "zhipu",
		"DeepSeek": "deepseek", "MiniMax": "minimax", "OpenCode": "opencode_go",
		"Command Code": "command_code", "Cline": "cline", "Ollama Cloud": "ollama_cloud",
	}
	var text strings.Builder
	text.WriteString("\ufeff\"timestamp\",platform,client,model_id,prompt_eval_count,eval_count\n")
	expected := map[string]bool{}
	for alias, id := range platforms {
		fmt.Fprintf(&text, "2026-02-06T23:59:00Z,%s,WorkBuddy-AI,private-route/DeepSeek-V4.1-Flash,300,13\n", alias)
		expected[id] = true
	}
	result, err := ReadUsageCSV(strings.NewReader(text.String()), 2026, nil)
	if err != nil || len(result.Events) != 14 || len(result.Night) != 0 || result.CSV.Calls != 14 {
		t.Fatalf("invalid platform groups: %v %+v", err, result)
	}
	for _, e := range result.Events {
		if !expected[e.Channel] || !ai.ValidChannel(e.Channel) || e.Agent != "workbuddy" ||
			e.Model != "deepseek-v4.1-flash" || e.Total() != 313 || e.Count != 1 {
			t.Fatalf("incorrect client, model or platform attribution: %+v", e)
		}
		delete(expected, e.Channel)
	}
	if len(expected) != 0 {
		t.Fatal("failed to include one or more platforms")
	}
	assertPrivateUsage(t, result)
}

func TestPublicModelAliasesFromCSV(t *testing.T) {
	const src = `timestamp,platform,client,model_id,input_tokens,output_tokens
2026-08-01T00:00:00Z,OpenAI,WorkBuddy,Tencent/Hy4-Flash,10,1
2026-08-01T00:01:00Z,MiniMax,WorkBuddy,private-route/HunYuan-TurboS,20,1
2026-08-01T00:02:00Z,OpenAI,Claude Code,MiniMaxAI/MiniMax-Text-01,30,1
2026-08-01T00:03:00Z,OpenAI,Grok Build,x-ai/Grok-2-Vision-1212,40,1
2026-08-01T00:04:00Z,Grok,WorkBuddy,custom-grok-4,50,1
2026-08-01T00:05:00Z,MiniMax,WorkBuddy,MiniMax-M3-private-tenant,60,1
2026-08-01T00:06:00Z,WorkBuddy,WorkBuddy,HunYuan-T1-private-user,70,1
`
	r, err := ReadUsageCSV(strings.NewReader(src), 2026, nil)
	if err != nil || r.CSV.Calls != 7 || r.CSV.Unknown != 3 {
		t.Fatalf("unexpected usage count: %v %+v", err, r.CSV)
	}
	byFamily := make(map[string]int64)
	for _, e := range r.Events {
		byFamily[ai.ModelFamily(e.Model)] += e.Total()
	}
	if len(byFamily) != 4 || byFamily["Hunyuan"] != 32 || byFamily["MiniMax"] != 31 ||
		byFamily["Grok"] != 41 || byFamily[""] != 183 {
		t.Fatalf("family must come from the public model, never the channel or calling app: %+v", byFamily)
	}
	body, _ := json.Marshal(r)
	if strings.Contains(string(body), "private-") || strings.Contains(string(body), "custom-grok") {
		t.Fatal("automatic imports must not publish private aliases")
	}
}

func TestCSVUsageColumns(t *testing.T) {
	for _, test := range []struct {
		title, columns, counts string
		write                  int64
	}{
		{"magpie", "input_tokens,output_tokens,cache_read_tokens,cache_write_tokens,reasoning_tokens", "100,20,50,9,8", 9},
		{"anthropic", "input_tokens,output_tokens,cache_read_input_tokens,cache_creation_input_tokens,reasoning_tokens", "100,20,50,9,8", 9},
		{"anthropic cache lifetime", "input_tokens,output_tokens,cache_read_input_tokens,cache_creation.ephemeral_5m_input_tokens,cache_creation.ephemeral_1h_input_tokens,reasoning_tokens", "100,20,50,6,3,8", 9},
		{"openai", "input_tokens,output_tokens,cached_input_tokens,reasoning_output_tokens", "150,20,50,8", 0},
		{"codex", "input_tokens,output_tokens,cached_input_tokens,cache_write_input_tokens,reasoning_output_tokens,total_tokens", "159,20,50,9,8,179", 9},
		{"ccswitch", "input_tokens,output_tokens,cache_read_tokens,cache_creation_tokens,reasoning_tokens,app_type,input_token_semantics", "159,20,50,9,8,codex,1", 9},
		{"gemini", "promptTokenCount,candidatesTokenCount,cachedContentTokenCount,thoughtsTokenCount,toolUsePromptTokenCount,totalTokenCount", "143,12,50,8,7,170", 0},
		{"chat", "prompt_tokens,completion_tokens,cached_tokens,reasoning_tokens", "150,20,50,8", 0},
		{"nested", "prompt_tokens,completion_tokens,prompt_tokens_details.cached_tokens,completion_tokens_details.reasoning_tokens", "150,20,50,8", 0},
		{"deepseek", "prompt_tokens,completion_tokens,prompt_cache_hit_tokens,prompt_cache_miss_tokens,reasoning_tokens", "150,20,50,100,8", 0},
		{"deepseek miss", "prompt_cache_miss_tokens,completion_tokens,prompt_cache_hit_tokens,reasoning_tokens", "100,20,50,8", 0},
		{"aliases", "input_tokens,prompt_tokens,output_tokens,completion_tokens,cache_read_tokens,cached_tokens,reasoning_tokens", "100,150,20,20,50,50,8", 0},
	} {
		t.Run(test.title, func(t *testing.T) {
			text := "created_at,channel,app,model_id," + test.columns + "\n2026-03-05T20:15:30Z,OpenCode Zen,Command Code,meta/llama3.2:3b," + test.counts + "\n"
			r, err := ReadUsageCSV(strings.NewReader(text), 2026, nil)
			if err != nil || len(r.Events) != 1 {
				t.Fatalf("failed to parse %v", err)
			}
			e := r.Events[0]
			if e.Channel != "opencode_go" || e.Agent != "command_code" || e.Model != "llama3.2:3b" ||
				e.Input != 100 || e.Output != 20 || e.CacheRead != 50 || e.CacheWrite != test.write ||
				e.Reasoning != 8 || e.Total() != 170+test.write || r.Night[e.ID] != (NightStats{1, "04:15"}) {
				t.Fatalf("usage accounting error: %+v %+v", e, r.Night)
			}
		})
	}
}

func TestSub2APIUsageExport(t *testing.T) {
	const src = `Time,API Key Name,Model,Reasoning Effort,Inbound Endpoint,IP Address,Type,Billing Mode,Input Tokens,Output Tokens,Cache Read Tokens,Cache Creation Tokens,Rate Multiplier,Billed Cost,Original Cost,First Token (ms),Duration (ms)
2026-08-01T00:00:00Z,private-key,claude-sonnet-4-5,high,private-url,private-address,stream,normal,160,75,10,5,1,0.001,0.001,25,6000
`
	r, err := ReadUsageCSV(strings.NewReader(src), 2026, nil)
	if err != nil || len(r.Events) != 1 || r.Events[0].Total() != 250 || len(r.Warnings) != 1 ||
		!strings.Contains(r.Warnings[0], "Sub2API") || r.Events[0].Model != "claude-sonnet-4-5" {
		t.Fatalf("bad site export %v %+v", err, r)
	}
	data, _ := json.Marshal(r)
	if strings.Contains(string(data), "private-") {
		t.Fatal("unrelated personal fields must not appear in the CSV result")
	}
}

func TestRejectInconsistentTotals(t *testing.T) {
	const src = `timestamp,model,input_tokens,output_tokens,cached_input_tokens,total_tokens
2026-08-01T00:00:00Z,gpt-5.3,160,75,10,245
2026-08-01T01:00:00Z,gpt-5.3,160,75,10,235
`
	r, err := ReadUsageCSV(strings.NewReader(src), 2026, nil)
	if err != nil || len(r.Events) != 1 || r.Events[0].Total() != 235 || r.CSV.Invalid != 1 {
		t.Fatalf("unexpected validation %v %+v", err, r)
	}
}

func TestCSVNightCountsAfterDedup(t *testing.T) {
	midnight := time.Date(2026, 1, 1, 0, 0, 0, 0, beijing)
	const header = "created_at,app,model_id,prompt_tokens,completion_tokens,cached_tokens,session_id,source,response_id\n"
	const format = "%v,Codex CLI,gpt-5.3-codex,1900,32,1500,secret-session,%s,%s\n"
	row := func(at any, source, response string) string { return fmt.Sprintf(format, at, source, response) }
	src := header +
		row(midnight.Unix(), "proxy", "secret-a") +
		row(midnight.UnixMilli(), "proxy", "secret-a") +
		row("2026-01-01T00:01:30+08:00", "log", "") +
		strings.ReplaceAll(row("2026-01-01T04:59:59+08:00", "", "secret-b"), "secret-session", "secret-2") +
		strings.ReplaceAll(row("2026-01-01T05:00:00+08:00", "", "secret-c"), "secret-session", "secret-3") +
		row("2026-01-01", "", "secret-d") +
		row(midnight.Add(-time.Second).Unix(), "", "secret-e") +
		strings.Replace(row(midnight.UnixMilli(), "", "secret-f"), ",1900,", ",100,", 1)
	r, err := ReadUsageCSV(strings.NewReader(src), 2026, nil)
	if err != nil || len(r.Events) != 1 || r.CSV.Calls != 3 || r.CSV.Repeated != 1 ||
		r.CSV.Invalid != 2 || r.CSV.Outside != 1 || r.Overlap.Calls != 1 {
		t.Fatalf("unbalanced usage: %v %+v", err, r.CSV)
	}
	e := r.Events[0]
	if e.At != "2025-12-31T16:00:00Z" || e.Total() != 5796 || e.Count != 3 || r.Night[e.ID] != (NightStats{2, "04:59"}) {
		t.Fatalf("wrong late-night count after dedup: %+v %+v", e, r.Night)
	}
	body, _ := json.Marshal(r)
	if strings.Contains(string(body), "04:59") || strings.Contains(string(body), "secret-") {
		t.Fatal("local-only time or raw ID serialized")
	}
}

func TestCSVPlatformCrossClientAccounting(t *testing.T) {
	const src = `time,client,model_id,prompt_tokens,completion_tokens,cached_input_tokens,reasoning_tokens,platform,response_id
2026-02-20T12:00:00Z,codex,gpt-5.3-codex,1900,32,1500,6,OpenAI,secret-response
`
	auto := Result{proofs: map[string]proof{}}
	for _, client := range []string{"codex", "ccswitch", "magpie"} {
		e := reconciliationCall(client, client)
		e.CacheWrite = 0
		auto.Events = append(auto.Events, e)
		auto.proofs[e.ID] = evidence("", "", "secret-response")
	}
	retry := reconciliationCall("codex", "retry")
	retry.CacheWrite = 0
	auto.Events = append(auto.Events, retry)
	auto.proofs[retry.ID] = evidence("", "", "secret-other-response")
	r, err := ReadUsageCSV(strings.NewReader(src), 2026, &auto)
	if err != nil || len(r.Events) != 1 || r.Events[0].Channel != "openai" ||
		len(auto.Events) != 1 || auto.Events[0] != retry || r.Overlap.Calls != 3 {
		t.Fatalf("incorrect mirror removal: %v %+v %+v", err, r, auto)
	}
	checkReconciliation(t, ai.Bucket{Requests: 5, Tokens: 9660}, append(auto.Events, r.Events...), r.Overlap)
}

func TestMagpiePrivateChannelsAndPublicPlatforms(t *testing.T) {
	home := homeDir(t)
	fixture(t, home, magpieLedger,
		`{"t":"2026-02-20T12:00:00Z","app":"Kimi CLI","platform":"TypeSafe / Jev","channel":"private-1","served_model":"JEV-LATEST","in":10,"out":11}`,
		`{"t":"2026-02-20T13:00:00Z","client":"private-app","provider":"https://secret-host/grok","channel":"private-Grok-123","model_id":"private-route","in":10,"out":11}`)
	r := run(t, home, "magpie")
	if len(r.Events) != 2 || r.Events[0].Agent != "kimi" || r.Events[0].Channel != "typesafe" || r.Events[0].Model != "jev-latest" ||
		r.Events[1].Agent != "other" || r.Events[1].Channel != "" || r.Events[1].Model != "unknown" ||
		r.Events[1].Total() != 21 || len(r.Hints) != 1 {
		t.Fatalf("unsafe or incorrect channel normalization %+v", r)
	}
	body, _ := json.Marshal(r)
	if strings.Contains(string(body), "private-") || strings.Contains(string(body), "secret-") {
		t.Fatal("private model or channel serialized")
	}
}
