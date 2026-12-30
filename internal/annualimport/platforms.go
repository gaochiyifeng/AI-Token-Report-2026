package annualimport

import (
	"regexp"
	"strings"
)

// ValidChannel accepts the public Sub2API platform IDs and public connector
// names seen in gateway exports. Private proxy labels stay on the machine.
func ValidChannel(channel string) bool {
	switch channel {
	case "", "anthropic", "openai", "gemini", "antigravity", "grok", "typesafe",
		"kimi", "zhipu", "deepseek", "minimax", "opencode_go", "command_code",
		"cline", "ollama_cloud", "ollama", "workbuddy", "codex", "zcode":
		return true
	}
	return false
}

// Restrict public suffixes and Ollama tags too. Never accept an arbitrary
// deployment ID just because it starts with a known model family.
const modelVersion = `[0-9]{1,2}(\.[0-9]{1,2}){0,2}`
const modelSize = `[0-9]{1,4}(\.[0-9]{1,2})?b`
const ollamaTag = `(:(latest|cloud|` + modelSize + `)(-cloud)?)?`

var platformModel = regexp.MustCompile(`^(` +
	`grok(-(` + modelVersion + `|[0-9]{4}|build|code|composer|fast|imagine|image|video|quality|mini|multi|agent|non|reasoning|beta|latest|preview)){1,7}` +
	`|grok(-vision-beta|-2-vision(-(1212|latest))?|-imagine-image-(pro|v2)|-imagine-video-1\.5-lite)?` +
	`|hy3(-preview)?|hy4-(preview|flash)|hy4\.1-flash` +
	`|hunyuan(-(lite|standard(-256k)?|pro|code|large(-vision)?|vision|role|translation|functioncall|turbo(s)?(-vision)?|t1(-vision)?|turbos-longtext-128k|2\.0-(thinking|instruct)|3(-preview)?|4(-flash|-preview)?|4\.1-flash)(-latest)?)?` +
	`|hunyuan-(t1-20250403|t1-vision-20250916|turbos-longtext-128k-20250325)` +
	`|jev-(` + modelVersion + `|latest|preview)` +
	`|kimi-for-coding(-highspeed)?` +
	`|(kimi-)?k[23](\.[0-9]{1,2})?(-(pro|instruct|thinking|turbo|preview|code|highspeed|[0-9]{4})){0,4}` +
	`|moonshot-v1-(8|32|128)k` +
	`|glm-` + modelVersion + `v?(-(airx?|flashx?|plus|legal|thinking|vision|` + modelSize + `|[0-9]{4}|128k)){0,4}` +
	`|minimax-m` + modelVersion + `(-(highspeed|lightning|flash|preview|pro))?` +
	`|minimax-(text-01|vl-01|m1-(40k|80k)|h3-(max|image(-highspeed)?))` +
	`|qwen[1-9](\.[0-9]{1,2})?(-(coder|next|vl|omni|a?[0-9]{1,4}b|instruct|thinking|turbo|max|plus|flash|[0-9]{4})){0,5}` + ollamaTag +
	`|deepseek-(v|r)` + modelVersion + `(-(flash|pro|vision|exp|distill|llama|qwen|` + modelSize + `|[0-9]{4})){0,5}(:[0-9]{4}|` + ollamaTag + `)` +
	`|mimo-v` + modelVersion + `(-(pro|flash|omni))?` +
	`|muse-spark-` + modelVersion + `(-contributor)?` +
	`|gemma-?` + modelVersion + `(-` + modelSize + `)?` + ollamaTag +
	`|llama-?` + modelVersion + `(-(` + modelSize + `|vision|instruct|chat|text)){0,3}` + ollamaTag +
	`|mistral(-(small|medium|large|nemo|saba|` + modelVersion + `|[0-9]{4})){0,3}` + ollamaTag +
	`|gpt-oss(-[0-9]{1,3}b(-(low|medium|high))?)?` + ollamaTag +
	`|gemini-` + modelVersion + `-(pro|flash)-preview-customtools` +
	`)$`)

// ModelFamily is shared by the local report and the website. Channels and
// calling applications cannot establish which model actually served a call.
func ModelFamily(model string) string {
	if userModel.MatchString(model) {
		return "自定义"
	}
	if SafeModel(model) == "unknown" {
		return ""
	}
	prefix, _, _ := strings.Cut(model, "-")
	switch prefix {
	case "gpt", "codex", "o1", "o2", "o3", "o4", "o5", "o6", "o7", "o8", "o9":
		return "GPT"
	case "claude":
		return "Claude"
	case "gemini":
		return "Gemini"
	case "deepseek":
		return "DeepSeek"
	case "glm":
		return "GLM"
	case "kimi", "moonshot":
		return "Kimi"
	case "minimax":
		return "MiniMax"
	case "mimo":
		return "MiMo"
	case "ernie":
		return "ERNIE"
	case "hy3", "hy4", "hy4.1", "hunyuan":
		return "Hunyuan"
	case "grok":
		return "Grok"
	case "jev":
		return "Jev"
	case "muse":
		return "Muse"
	}
	switch {
	case strings.HasPrefix(prefix, "qwen"):
		return "Qwen"
	case strings.HasPrefix(prefix, "k2"), strings.HasPrefix(prefix, "k3"):
		return "Kimi"
	case strings.HasPrefix(prefix, "llama"):
		return "Llama"
	case strings.HasPrefix(prefix, "gemma"):
		return "Gemma"
	case strings.HasPrefix(prefix, "mistral"):
		return "Mistral"
	}
	return ""
}
