package annualimport

import "testing"

func TestPublicPlatforms(t *testing.T) {
	for _, id := range []string{
		"anthropic", "openai", "gemini", "antigravity", "grok", "typesafe", "kimi", "zhipu", "deepseek",
		"minimax", "opencode_go", "command_code", "cline", "ollama_cloud", "ollama", "workbuddy", "codex", "zcode", "",
	} {
		if !ValidChannel(id) {
			t.Errorf("invalid public platform %q", id)
		}
	}
	for _, id := range []string{"Grok", "workbuddy-1", "https://host", "xai", "ollama-cloud", "account"} {
		if ValidChannel(id) {
			t.Errorf("untrusted platform %q", id)
		}
	}
	for _, name := range []string{"cline", "kimi", "grok"} {
		if !ValidClient(name) || !ValidAgent(name) || (Event{Client: name}).CallingAgent() != name {
			t.Errorf("native client missing %q", name)
		}
	}
}

func TestPlatformModels(t *testing.T) {
	for family, models := range map[string][]string{
		"Grok": {"grok", "grok-vision-beta", "grok-2-vision-1212", "grok-2-vision-latest", "grok-4.7", "grok-4.7-build-fast",
			"grok-4.20-0309-non-reasoning", "grok-4.20-multi-agent-0309", "grok-4.20-reasoning", "grok-build-0.1",
			"grok-composer-2.5-fast", "grok-code-fast-1", "grok-imagine-image-quality", "grok-imagine-image-pro",
			"grok-imagine-image-v2", "grok-imagine-video-1.5-preview", "grok-imagine-video-1.5-lite"},
		"Hunyuan": {"hunyuan", "hy3", "hy3-preview", "hy4", "hy4-preview", "hy4-flash", "hy4-flash-free", "hy4.1-flash",
			"hunyuan-4-flash", "hunyuan-2.0-instruct", "hunyuan-2.0-thinking", "hunyuan-t1", "hunyuan-t1-latest",
			"hunyuan-t1-vision-20250916", "hunyuan-turbos", "hunyuan-turbo-vision", "hunyuan-turbos-longtext-128k-20250325",
			"hunyuan-lite", "hunyuan-pro", "hunyuan-standard-256k", "hunyuan-code", "hunyuan-role-latest"},
		"Jev":  {"jev-latest", "jev-1.13.0", "jev-1.16.0", "jev-preview"},
		"Kimi": {"kimi-for-coding-highspeed", "kimi-k2-thinking", "kimi-k2.5", "kimi-k2.7-code-highspeed", "kimi-k3.1-pro-highspeed", "k3.1-pro", "moonshot-v1-128k"},
		"GLM":  {"glm-4.5-air", "glm-4.6v-flash", "glm-4.7-flashx", "glm-4-32b-0414-128k", "glm-5.3-flashx-legal"},
		"MiniMax": {"minimax-text-01", "minimax-vl-01", "minimax-m1-40k", "minimax-m1-80k", "minimax-m2.5",
			"minimax-m2.7-highspeed", "minimax-m3-pro", "minimax-m3.1-flash", "minimax-m4-highspeed", "minimax-h3-image-highspeed"},
		"Qwen":     {"qwen2.5-coder-14b-instruct", "qwen3-235b-a22b", "qwen3.5:397b", "qwen3.6-plus", "qwen3.8-max", "qwen3-coder-plus"},
		"DeepSeek": {"deepseek-r1-0528", "deepseek-r1-distill-llama-70b", "deepseek-v3-0324", "deepseek-v4-flash-vision-exp", "deepseek-v4-pro:0813", "deepseek-v4.1-flash", "deepseek-r1:70b"},
		"MiMo":     {"mimo-v2.5-pro"},
		"Muse":     {"muse-spark-1.2-contributor"},
		"Gemma":    {"gemma4:31b"},
		"Mistral":  {"mistral-large-3:675b"},
		"GPT":      {"gpt-oss-120b-medium", "gpt-oss:120b-cloud"},
		"Llama":    {"llama-3.2-11b-vision-instruct", "llama3.2:3b"},
		"Gemini":   {"gemini-3.1-pro-preview-customtools"},
	} {
		for _, model := range models {
			if SafeModel(model) != model || !ValidUploadModel(model) || ModelFamily(model) != family {
				t.Errorf("expected %s under %s, got %q", model, family, ModelFamily(model))
			}
		}
	}
	for _, model := range []string{"unknown", "openai", "deepseek-private", "grok-account-type-api-key", "grok-4.7-myhost", "claude-fable-5-3",
		"hy", "hy3-tenant", "hy4.1-private", "hy4-flash-account", "hunyuan-code-user", "hunyuan-t1-12345678",
		"tencent", "m3", "m4-highspeed", "minimax-m3-pro-internal", "minimax-text-01@host", "grok-2-vision-1234", "grok-imagine-image-pro-key",
		"glm-4-account", "private/llama3.2:3b", "llama3.2:private", "qwen3.5:397b@host", "https://host/grok-4.7", "jev-1.0.0.private"} {
		if SafeModel(model) != "unknown" || ModelFamily(model) != "" {
			t.Errorf("untrusted label %q", model)
		}
	}
	if SafeModel("custom-name") != "unknown" || ModelFamily("custom-name") != "自定义" {
		t.Fatal("automatic and manually confirmed aliases must remain separate")
	}
}
