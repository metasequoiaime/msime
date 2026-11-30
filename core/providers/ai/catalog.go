package ai

import (
	"fmt"
	"strings"

	"msime/core/base/serde"
	"msime/core/base/sjson"
	"msime/core/base/text"
	"msime/core/providers/credentials"
)

// ProviderPreset 是 AI 设置页公开的服务商预设。
type ProviderPreset struct {
	ID            string   `json:"id"`
	Title         string   `json:"title"`
	Endpoint      string   `json:"endpoint"`
	Model         string   `json:"model"`
	Models        []string `json:"models"`
	Documentation string   `json:"documentation"`
	DesktopOnly   bool     `json:"desktop_only"`
	UsesToken     bool     `json:"uses_token"`
}

// AiProviderFields 是服务商切换时页面提交的当前 AI 设置。
type AiProviderFields struct {
	_         serde.Serde       `serde:"AiProviderFields,deny_unknown_fields"`
	Enabled   bool              `json:"enabled" serde:"enabled"`
	Provider  string            `json:"provider" serde:"provider"`
	Endpoint  string            `json:"endpoint" serde:"endpoint"`
	Model     string            `json:"model" serde:"model"`
	Endpoints map[string]string `json:"endpoints" serde:"endpoints,default"`
	Models    map[string]string `json:"models" serde:"models,default"`
}

// ProviderUpdate 计算服务商切换补丁，不访问网络和凭据。
func ProviderUpdate(provider string, current AiProviderFields) (AiProviderFields, bool) {
	next, ok := providerPresetByID(provider)
	if !ok || !text.IsBoundedText(current.Provider, 64) || !text.IsBoundedText(current.Endpoint, 4096) || !text.IsBoundedText(current.Model, 256) {
		return AiProviderFields{}, false
	}
	endpoints := cloneStringMap(current.Endpoints)
	models := cloneStringMap(current.Models)
	previous, hasPrevious := providerPresetByID(current.Provider)
	var previousEndpoint, previousModel string
	if hasPrevious {
		previousEndpoint, previousModel = previous.Endpoint, previous.Model
	}
	storeProviderSlot(endpoints, current.Provider, current.Endpoint, previousEndpoint, hasPrevious)
	storeProviderSlot(models, current.Provider, current.Model, previousModel, hasPrevious)
	endpoint := endpoints[provider]
	if endpoint == "" {
		endpoint = next.Endpoint
	}
	model := models[provider]
	if model == "" {
		model = next.Model
	}
	problem, err := credentials.AIEndpointCheck(endpoint)
	enabled := current.Enabled && err == nil && problem.Problem == nil
	return AiProviderFields{Enabled: enabled, Provider: next.ID, Endpoint: endpoint, Model: model, Endpoints: endpoints, Models: models}, true
}

func providerPresetByID(id string) (ProviderPreset, bool) {
	for _, preset := range providerPresets {
		if preset.ID == id {
			return preset, true
		}
	}
	return ProviderPreset{}, false
}

func cloneStringMap(value map[string]string) map[string]string {
	if value == nil {
		return map[string]string{}
	}
	out := make(map[string]string, len(value))
	for key, item := range value {
		out[key] = item
	}
	return out
}

func storeProviderSlot(slots map[string]string, provider, value, fallback string, hasFallback bool) {
	value = strings.TrimSpace(value)
	if provider != "" && value != "" && (!hasFallback || value != fallback) {
		slots[provider] = value
		return
	}
	delete(slots, provider)
}

var providerPresets = []ProviderPreset{
	{ID: "everyapi", Title: "EveryAPI", Endpoint: "https://api.everyapi.ai/v1/chat/completions", Model: "deepseek-v4-flash", Models: []string{"deepseek-v4-flash", "deepseek-v4-pro", "claude-sonnet-5", "glm-5.3-flash"}, Documentation: "https://everyapi.ai/models", UsesToken: true},
	{ID: "openai", Title: "OpenAI", Endpoint: "https://api.openai.com/v1/chat/completions", Model: "gpt-4.1-mini", Models: []string{"gpt-4.1-mini"}, Documentation: "https://developers.openai.com/api/docs/models/gpt-4.1-mini", UsesToken: true},
	{ID: "anthropic", Title: "Anthropic · Claude", Endpoint: "https://api.anthropic.com/v1/chat/completions", Model: "claude-sonnet-4-6", Models: []string{"claude-sonnet-4-6", "claude-opus-5"}, Documentation: "https://platform.claude.com/docs/en/cli-sdks-libraries/libraries/openai-sdk", UsesToken: true},
	{ID: "gemini", Title: "Google · Gemini", Endpoint: "https://generativelanguage.googleapis.com/v1beta/openai/chat/completions", Model: "gemini-3.8-flash", Models: []string{"gemini-3.8-flash", "gemini-2.5-flash"}, Documentation: "https://ai.google.dev/gemini-api/docs/openai", UsesToken: true},
	{ID: "deepseek", Title: "DeepSeek", Endpoint: "https://api.deepseek.com/chat/completions", Model: "deepseek-v4-flash", Models: []string{"deepseek-v4-flash", "deepseek-v4-pro"}, Documentation: "https://api-docs.deepseek.com/", UsesToken: true},
	{ID: "qwen", Title: "通义千问 · 阿里云百炼", Endpoint: "https://dashscope.aliyuncs.com/compatible-mode/v1/chat/completions", Model: "qwen-plus", Models: []string{"qwen-plus"}, Documentation: "https://help.aliyun.com/zh/model-studio/compatibility-of-openai-with-dashscope", UsesToken: true},
	{ID: "kimi", Title: "Kimi · 月之暗面", Endpoint: "https://api.moonshot.cn/v1/chat/completions", Model: "kimi-k2.6", Models: []string{"kimi-k2.6", "kimi-k2.5"}, Documentation: "https://platform.kimi.com/docs/api/chat", UsesToken: true},
	{ID: "zhipu", Title: "智谱 · GLM", Endpoint: "https://open.bigmodel.cn/api/paas/v4/chat/completions", Model: "glm-4.7", Models: []string{"glm-4.7", "glm-4.7-flashx"}, Documentation: "https://docs.bigmodel.cn/cn/guide/models/text/glm-4.7", UsesToken: true},
	{ID: "minimax", Title: "MiniMax", Endpoint: "https://api.minimax.cn/v1/chat/completions", Model: "MiniMax-M3.1-Flash", Models: []string{"MiniMax-M3.1-Flash", "MiniMax-M3"}, Documentation: "https://platform.minimax.cn/docs/api-reference/text-chat-openai", UsesToken: true},
	{ID: "volcengine", Title: "火山方舟 · 豆包", Endpoint: "https://ark.cn-beijing.volces.com/api/v3/chat/completions", Model: "doubao-seed-2-0-mini-260428", Models: []string{"doubao-seed-2-0-mini-260428", "doubao-seed-2-0-lite-260428"}, Documentation: "https://ark.volcengine.com/region:cn-beijing/docs/chat-api", UsesToken: true},
	{ID: "siliconflow", Title: "硅基流动", Endpoint: "https://api.siliconflow.cn/v1/chat/completions", Model: "Qwen/Qwen3.6-27B", Models: []string{"Qwen/Qwen3.6-27B"}, Documentation: "https://docs.siliconflow.cn/docs/userguide/capabilities/text-generation", UsesToken: true},
	{ID: "groq", Title: "Groq", Endpoint: "https://api.groq.com/openai/v1/chat/completions", Model: "llama-3.3-70b-versatile", Models: []string{"llama-3.3-70b-versatile", "llama-3.1-8b-instant"}, Documentation: "https://console.groq.com/docs/quickstart", UsesToken: true},
	{ID: "openrouter", Title: "OpenRouter", Endpoint: "https://openrouter.ai/api/v1/chat/completions", Model: "openrouter/auto", Models: []string{"openrouter/auto"}, Documentation: "https://openrouter.ai/docs/quickstart", UsesToken: true},
	{ID: "ollama", Title: "Ollama", Endpoint: "http://localhost:11434/v1/chat/completions", Models: []string{}, Documentation: "https://docs.ollama.com/api/openai-compatibility", DesktopOnly: true, UsesToken: false},
	{ID: "custom", Title: "自定义", Models: []string{}, UsesToken: true},
}

// ProviderCatalog 返回公开预设的独立副本，调用方不能修改共享目录。
func ProviderCatalog() []ProviderPreset {
	out := make([]ProviderPreset, len(providerPresets))
	for i, preset := range providerPresets {
		out[i] = preset
		out[i].Models = append([]string(nil), preset.Models...)
	}
	return out
}

// ProviderUsesToken reports whether the provider expects a bearer token in direct HTTP requests.
func ProviderUsesToken(provider string) bool {
	preset, ok := providerPresetByID(provider)
	return ok && preset.UsesToken
}

// ParseResponse 解析 AI 候选响应，并按调用方上限保留去重后的候选文本。
func ParseResponse(body []byte, limit uint64) ([]string, bool, error) {
	if len(body) > 1<<20 || limit == 0 || limit > 10 {
		return nil, false, fmt.Errorf("invalid AI response buffer")
	}
	var outer map[string]any
	if err := sjson.Unmarshal(body, &outer); err != nil {
		return nil, true, nil
	}
	if value, exists := outer["error"]; exists && value != nil {
		return nil, true, nil
	}
	choices, ok := outer["choices"].([]any)
	if !ok || len(choices) == 0 {
		return nil, true, nil
	}
	choice, ok := choices[0].(map[string]any)
	if !ok {
		return nil, true, nil
	}
	message, ok := choice["message"].(map[string]any)
	if !ok {
		return nil, true, nil
	}
	content, ok := message["content"].(string)
	if !ok {
		return nil, true, nil
	}
	content = stripResponseCodeFence(content)
	var inner map[string]any
	if err := sjson.Unmarshal([]byte(content), &inner); err != nil {
		return nil, true, nil
	}
	entries, ok := inner["candidates"].([]any)
	if !ok {
		return nil, true, nil
	}
	result := make([]string, 0, limit)
	for _, entry := range entries {
		object, ok := entry.(map[string]any)
		if !ok {
			continue
		}
		candidate, ok := object["text"].(string)
		if !ok || strings.TrimSpace(candidate) == "" || !text.IsBoundedText(candidate, 4096) {
			continue
		}
		duplicate := false
		for _, previous := range result {
			if previous == candidate {
				duplicate = true
				break
			}
		}
		if duplicate {
			continue
		}
		result = append(result, candidate)
		if uint64(len(result)) == limit {
			break
		}
	}
	return result, true, nil
}

func stripResponseCodeFence(content string) string {
	trimmed := strings.TrimSpace(content)
	if !strings.HasPrefix(trimmed, "```") || !strings.HasSuffix(trimmed, "```") {
		return trimmed
	}
	fenced := strings.TrimSuffix(strings.TrimPrefix(trimmed, "```"), "```")
	if newline := strings.IndexByte(fenced, '\n'); newline >= 0 {
		return fenced[newline+1:]
	}
	return fenced
}
