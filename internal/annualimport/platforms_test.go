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
		"Grok":     {"grok-4.7", "grok-4.7-build-fast", "grok-4.20-0309-non-reasoning", "grok-4.20-multi-agent-0309", "grok-4.20-reasoning", "grok-build-0.1", "grok-composer-2.5-fast", "grok-code-fast-1", "grok-imagine-image-quality", "grok-imagine-video-1.5-preview"},
		"Jev":      {"jev-latest", "jev-1.13.0", "jev-1.16.0", "jev-preview"},
		"Kimi":     {"kimi-for-coding-highspeed", "kimi-k2-thinking", "kimi-k2.5", "kimi-k2.7-code-highspeed", "kimi-k3.1-pro-highspeed", "k3.1-pro", "moonshot-v1-128k"},
		"GLM":      {"glm-4.5-air", "glm-4.6v-flash", "glm-4.7-flashx", "glm-4-32b-0414-128k", "glm-5.3-flashx-legal"},
		"MiniMax":  {"minimax-m2.5", "minimax-m2.7-highspeed", "minimax-m3.1-flash", "minimax-m4-highspeed"},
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
		"glm-4-account", "private/llama3.2:3b", "llama3.2:private", "qwen3.5:397b@host", "https://host/grok-4.7", "jev-1.0.0.private"} {
		if SafeModel(model) != "unknown" || ModelFamily(model) != "" {
			t.Errorf("untrusted label %q", model)
		}
	}
	if SafeModel("custom-name") != "unknown" || ModelFamily("custom-name") != "自定义" {
		t.Fatal("automatic and manually confirmed aliases must remain separate")
	}
}
