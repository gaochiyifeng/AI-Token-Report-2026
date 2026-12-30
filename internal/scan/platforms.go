package scan

import (
	"strconv"
	"strings"
	"time"

	ai "ccapis.xyz/starletter/internal/annualimport"
)

// NightStats remains local. The uploaded daily bucket has a synthetic
// midnight timestamp which cannot be used as a real request time.
type NightStats struct {
	Requests int64
	Late     string
}

// These names must match a complete platform label. Never look for a
// substring inside a private API URL, project name or account alias.
func magpieChannel(providers ...string) string {
	for _, p := range providers {
		s := strings.ToLower(strings.TrimSpace(p))
		switch s {
		case "claude", "anthropic claude":
			return "anthropic"
		case "open ai", "chatgpt", "chatgpt / codex":
			return "openai"
		case "google gemini", "google-gemini":
			return "gemini"
		case "google antigravity", "anti-gravity":
			return "antigravity"
		case "xai", "x.ai", "xai grok", "grok build":
			return "grok"
		case "jev", "typesafe / jev", "typesafe/jev", "typesafe-jev":
			return "typesafe"
		case "moonshot", "moonshot ai", "moonshot-ai", "moonshotai", "kimi coding":
			return "kimi"
		case "glm", "zhipu glm", "z.ai", "zai", "zhipuai", "智谱", "智谱 glm":
			return "zhipu"
		case "deep seek", "深度求索":
			return "deepseek"
		case "mini max", "minimax coding plan":
			return "minimax"
		case "opencode", "opencode-go", "opencode go", "opencode-zen", "opencode zen":
			return "opencode_go"
		case "command code", "command-code", "commandcode":
			return "command_code"
		case "cline cli":
			return "cline"
		case "ollama cloud", "ollama-cloud", "ollamacloud":
			return "ollama_cloud"
		case "workbuddy-ai":
			return "workbuddy"
		}
		if s != "" && ai.ValidChannel(s) {
			return s
		}
	}
	return ""
}

// Each group is ordered. If an exporter supplies both native and
// compatibility columns, counts in the two columns are never added.
var usageColumns = map[string][]string{
	"time": {"timestamp", "created_at", "created", "start_time", "请求时间", "时间"},
	"input_tokens": {
		"prompt_tokens", "prompt_eval_count", "prompt_cache_miss_tokens", "prompttokencount", "prompt_token_count",
		"input tokens", "输入token", "输入tokens",
	},
	"output_tokens": {
		"completion_tokens", "eval_count", "candidatestokencount", "candidates_token_count",
		"output tokens", "输出token", "输出tokens",
	},
	"cache_read_tokens": {
		"cache_read_input_tokens", "cached_input_tokens", "cached_tokens", "prompt_cache_hit_tokens",
		"input_tokens_details.cached_tokens", "prompt_tokens_details.cached_tokens",
		"cachedcontenttokencount", "cached_content_token_count", "cache read tokens",
	},
	"cache_write_tokens":          {"cache_creation_input_tokens", "cache_creation_tokens", "cache_write_input_tokens", "cache creation tokens"},
	"cache_write_5m_tokens":       {"cache_creation.ephemeral_5m_input_tokens", "ephemeral_5m_input_tokens"},
	"cache_write_1h_tokens":       {"cache_creation.ephemeral_1h_input_tokens", "ephemeral_1h_input_tokens"},
	"reasoning_tokens":            {"reasoning_output_tokens", "output_tokens_details.reasoning_tokens", "completion_tokens_details.reasoning_tokens"},
	"thoughts_token_count":        {"thoughtstokencount"},
	"tool_use_prompt_token_count": {"tooluseprompttokencount"},
	"total_tokens":                {"totaltokencount", "total_token_count"},
	"agent":                       {"app", "client", "application", "app_type", "软件", "客户端"},
	"model":                       {"model_id", "model_name", "模型", "型号"},
	"served_model":                {"actual_model", "upstream_model"},
	"session":                     {"session_id", "native_session"},
	"duration_ms":                 {"latency_ms", "duration (ms)"},
}

// Resolve aliases once per file. Empty cells can fall back to the next
// matching column for mixed exports from multiple clients.
func usageColumnIndexes(fields map[string]int) map[string][]int {
	names := make(map[string][]int, len(fields))
	for name, index := range fields {
		names[name] = []int{index}
	}
	for key, aliases := range usageColumns {
		for _, alias := range aliases {
			if i, ok := fields[alias]; ok {
				names[key] = append(names[key], i)
			}
		}
	}
	return names
}

// Magpie and Anthropic report cache reads separately. In OpenAI and
// DeepSeek usage they are a subset of the prompt, including nested details.
func cacheIncluded(inputColumn, readColumn string) bool {
	switch inputColumn {
	case "prompt_cache_miss_tokens":
		return false
	case "prompt_tokens", "prompttokencount", "prompt_token_count":
		return true
	}
	switch readColumn {
	case "cached_input_tokens", "cached_tokens", "prompt_cache_hit_tokens",
		"input_tokens_details.cached_tokens", "prompt_tokens_details.cached_tokens",
		"cachedcontenttokencount", "cached_content_token_count":
		return true
	}
	return false
}

// An explicit instant is required. Date-only rollups and ambiguous local
// timestamps cannot establish the call time or its cross-client identity.
func usageTime(s string) (time.Time, error) {
	if len(s) == 10 || len(s) == 13 {
		if n, err := strconv.ParseInt(s, 10, 64); err == nil && n >= 0 {
			if len(s) == 13 {
				return time.UnixMilli(n), nil
			}
			return time.Unix(n, 0), nil
		}
	}
	return time.Parse(time.RFC3339Nano, s)
}
