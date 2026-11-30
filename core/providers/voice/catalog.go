package voice

import "msime/core/base/serde"

// ProviderPreset 是语音识别或文本润色的公开服务商预设。
type ProviderPreset struct {
	ID            string   `json:"id"`
	Title         string   `json:"title"`
	Endpoint      string   `json:"endpoint"`
	Model         string   `json:"model"`
	Models        []string `json:"models"`
	Documentation string   `json:"documentation"`
}

// ProviderFields 是语音服务切换前的编辑值。
type ProviderFields struct {
	_        serde.Serde       `serde:"ProviderFields,deny_unknown_fields"`
	Provider string            `json:"provider" serde:"provider,default"`
	Endpoint string            `json:"endpoint" serde:"endpoint,default"`
	Model    string            `json:"model" serde:"model,default"`
	Token    string            `json:"token" serde:"token,default"`
	Tokens   map[string]string `json:"tokens" serde:"tokens,default"`
}

// ProviderUpdate 是语音服务切换时写回的补丁。
type ProviderUpdate struct {
	Provider string            `json:"provider"`
	Token    string            `json:"token"`
	Tokens   map[string]string `json:"tokens"`
	Endpoint *string           `json:"endpoint,omitzero"`
	Model    *string           `json:"model,omitzero"`
}

const (
	ProviderServiceASR    = "voice.asr"
	ProviderServicePolish = "voice.polish"
	ProviderFieldFill     = "fill_defaults"
	ProviderFieldClear    = "clear"
)

// ProviderUpdateFor 计算 ASR 或润色服务切换补丁。
func ProviderUpdateFor(service, provider string, current ProviderFields, fieldPolicy string) (ProviderUpdate, bool) {
	asr := service == ProviderServiceASR
	polish := service == ProviderServicePolish
	if !asr && !polish {
		return ProviderUpdate{}, false
	}
	tokens := cloneVoiceStringMap(current.Tokens)
	if current.Provider != "" {
		if current.Token == "" {
			delete(tokens, current.Provider)
		} else {
			tokens[current.Provider] = current.Token
		}
	}
	offline := asr && (provider == "system" || provider == "local")
	if offline {
		delete(tokens, provider)
	}
	token := tokens[provider]
	if offline {
		token = ""
	}
	table := polishProviderPresets
	if asr {
		table = asrProviderPresets
	}
	var next *ProviderPreset
	for i := range table {
		if table[i].ID == provider {
			next = &table[i]
			break
		}
	}
	if fieldPolicy == "" {
		fieldPolicy = ProviderFieldFill
	}
	var endpoint, model *string
	if fieldPolicy == ProviderFieldClear {
		if provider != current.Provider {
			emptyEndpoint, emptyModel := "", ""
			endpoint, model = &emptyEndpoint, &emptyModel
		}
	} else if fieldPolicy == ProviderFieldFill {
		var defaultEndpoint, defaultModel string
		if offline {
			defaultEndpoint, defaultModel = "", ""
		} else if next != nil {
			defaultEndpoint, defaultModel = next.Endpoint, next.Model
		} else {
			return ProviderUpdate{Provider: provider, Token: token, Tokens: tokens}, true
		}
		if voiceFieldIsDefault(current.Endpoint, table, func(p ProviderPreset) string { return p.Endpoint }) {
			endpoint = &defaultEndpoint
		}
		if voiceFieldIsDefault(current.Model, table, func(p ProviderPreset) string { return p.Model }) {
			model = &defaultModel
		}
	} else {
		return ProviderUpdate{}, false
	}
	return ProviderUpdate{Provider: provider, Token: token, Tokens: tokens, Endpoint: endpoint, Model: model}, true
}

func cloneVoiceStringMap(value map[string]string) map[string]string {
	if value == nil {
		return map[string]string{}
	}
	out := make(map[string]string, len(value))
	for key, item := range value {
		out[key] = item
	}
	return out
}

func voiceFieldIsDefault(current string, table []ProviderPreset, field func(ProviderPreset) string) bool {
	current = trimVoiceUIWhitespace(current)
	if current == "" {
		return true
	}
	for _, preset := range table {
		if value := field(preset); value != "" && value == current {
			return true
		}
	}
	return false
}

func trimVoiceUIWhitespace(value string) string {
	start, end := 0, len(value)
	for start < end && value[start] <= ' ' {
		start++
	}
	for end > start && value[end-1] <= ' ' {
		end--
	}
	return value[start:end]
}

// DoubaoStreamEndpointPreset 是豆包流式识别的公开接口选项。
type DoubaoStreamEndpointPreset struct {
	ID       string `json:"id"`
	Label    string `json:"label"`
	Title    string `json:"title"`
	Endpoint string `json:"endpoint"`
}

var doubaoStreamEndpoints = []DoubaoStreamEndpointPreset{
	{ID: "nostream", Label: "整句流式", Title: "整句流式（准确率更高）", Endpoint: "wss://openspeech.bytedance.com/api/v3/sauc/bigmodel_nostream"},
	{ID: "async", Label: "双向流式", Title: "双向流式（增量结果）", Endpoint: "wss://openspeech.bytedance.com/api/v3/sauc/bigmodel_async"},
}

var asrProviderPresets = []ProviderPreset{
	{ID: "doubao", Title: "豆包", Endpoint: "wss://openspeech.bytedance.com/api/v3/sauc/bigmodel_async", Models: []string{}, Documentation: "https://www.volcengine.com/docs/6561/1354869"},
	{ID: "siliconflow", Title: "SiliconFlow", Endpoint: "https://api.siliconflow.cn/v1/audio/transcriptions", Model: "FunAudioLLM/SenseVoiceSmall", Models: []string{"FunAudioLLM/SenseVoiceSmall"}, Documentation: "https://siliconflow.readme.io/reference/createaudiotranscriptions"},
	{ID: "openai", Title: "OpenAI", Endpoint: "https://api.openai.com/v1/audio/transcriptions", Model: "whisper-1", Models: []string{"gpt-4o-mini-transcribe", "gpt-4o-transcribe", "whisper-1"}, Documentation: "https://developers.openai.com/api/docs/guides/speech-to-text"},
	{ID: "groq", Title: "Groq", Endpoint: "https://api.groq.com/openai/v1/audio/transcriptions", Model: "whisper-large-v3-turbo", Models: []string{"whisper-large-v3-turbo", "whisper-large-v3"}, Documentation: "https://console.groq.com/docs/speech-to-text"},
	{ID: "everyapi", Title: "EveryAPI", Endpoint: "https://api.everyapi.ai/v1/audio/transcriptions", Model: "volc.seedasr.sauc.duration", Models: []string{"volc.seedasr.sauc.duration"}, Documentation: "https://everyapi.ai/models"},
	{ID: "mistral", Title: "Mistral · Voxtral", Endpoint: "https://api.mistral.ai/v1/audio/transcriptions", Model: "voxtral-mini-latest", Models: []string{"voxtral-mini-latest"}, Documentation: "https://docs.mistral.ai/studio/audio/speech_to_text/offline_transcription"},
	{ID: "bailian", Title: "阿里云百炼 · 千问", Endpoint: "https://dashscope.aliyuncs.com/compatible-mode/v1/chat/completions", Model: "qwen3-asr-flash", Models: []string{"qwen3-asr-flash", "qwen3-asr-flash-2026-02-10"}, Documentation: "https://help.aliyun.com/zh/model-studio/qwen-speech-recognition"},
	{ID: "zhipu", Title: "智谱 · GLM", Endpoint: "https://open.bigmodel.cn/api/paas/v4/audio/transcriptions", Model: "glm-asr", Models: []string{"glm-asr", "glm-asr-2512"}, Documentation: "https://docs.bigmodel.cn/cn/guide/models/sound-and-video/glm-asr"},
	{ID: "minimax", Title: "MiniMax", Endpoint: "https://api.minimax.cn/v1/speech_to_text", Model: "asr-1.0", Models: []string{"asr-1.0"}, Documentation: "https://platform.minimax.cn/docs/api-reference/speech-to-text"},
	{ID: "custom", Title: "自定义", Models: []string{}, Documentation: ""},
}

var polishProviderPresets = []ProviderPreset{
	{ID: "siliconflow", Title: "SiliconFlow", Endpoint: "https://api.siliconflow.cn/v1/chat/completions", Model: "Qwen/Qwen3-8B", Models: []string{"Qwen/Qwen3-8B", "Qwen/Qwen3.6-27B"}, Documentation: "https://docs.siliconflow.cn/docs/userguide/capabilities/text-generation"},
	{ID: "openai", Title: "OpenAI", Endpoint: "https://api.openai.com/v1/chat/completions", Model: "gpt-4o-mini", Models: []string{"gpt-4o-mini", "gpt-4.1-mini"}, Documentation: "https://developers.openai.com/api/docs/models/gpt-4.1-mini"},
	{ID: "deepseek", Title: "DeepSeek", Endpoint: "https://api.deepseek.com/chat/completions", Model: "deepseek-v4-flash", Models: []string{"deepseek-v4-flash", "deepseek-v4-pro"}, Documentation: "https://api-docs.deepseek.com/"},
	{ID: "groq", Title: "Groq", Endpoint: "https://api.groq.com/openai/v1/chat/completions", Model: "llama-3.3-70b-versatile", Models: []string{"llama-3.3-70b-versatile", "llama-3.1-8b-instant"}, Documentation: "https://console.groq.com/docs/quickstart"},
	{ID: "minimax", Title: "MiniMax", Endpoint: "https://api.minimax.cn/v1/chat/completions", Model: "MiniMax-M3.1-Flash", Models: []string{"MiniMax-M3.1-Flash", "MiniMax-M3"}, Documentation: "https://platform.minimax.cn/docs/api-reference/text-chat-openai"},
	{ID: "kimi", Title: "Kimi · 月之暗面", Endpoint: "https://api.moonshot.cn/v1/chat/completions", Model: "kimi-k2-0905-preview", Models: []string{"kimi-k2-0905-preview", "kimi-k2.6", "kimi-k2.5"}, Documentation: "https://platform.kimi.com/docs/api/chat"},
	{ID: "zhipu", Title: "智谱 · GLM", Endpoint: "https://open.bigmodel.cn/api/paas/v4/chat/completions", Model: "glm-4-flash", Models: []string{"glm-4-flash", "glm-4.7", "glm-4.7-flashx"}, Documentation: "https://docs.bigmodel.cn/cn/guide/models/text/glm-4.7"},
	{ID: "qwen", Title: "通义千问 · 阿里云百炼", Endpoint: "https://dashscope.aliyuncs.com/compatible-mode/v1/chat/completions", Model: "qwen-plus", Models: []string{"qwen-plus"}, Documentation: "https://help.aliyun.com/zh/model-studio/compatibility-of-openai-with-dashscope"},
	{ID: "volcengine", Title: "火山方舟 · 豆包", Endpoint: "https://ark.cn-beijing.volces.com/api/v3/chat/completions", Model: "doubao-seed-2-0-mini-260428", Models: []string{"doubao-seed-2-0-mini-260428", "doubao-seed-2-0-lite-260428"}, Documentation: "https://ark.volcengine.com/region:cn-beijing/docs/chat-api"},
	{ID: "openrouter", Title: "OpenRouter", Endpoint: "https://openrouter.ai/api/v1/chat/completions", Model: "openrouter/auto", Models: []string{"openrouter/auto"}, Documentation: "https://openrouter.ai/docs/quickstart"},
	{ID: "custom", Title: "自定义", Models: []string{}, Documentation: ""},
}

// ProviderCatalog 返回语音目录的独立副本。
func ProviderCatalog() (asr, polish []ProviderPreset, endpoints []DoubaoStreamEndpointPreset) {
	asr = cloneProviderPresets(asrProviderPresets)
	polish = cloneProviderPresets(polishProviderPresets)
	endpoints = append([]DoubaoStreamEndpointPreset(nil), doubaoStreamEndpoints...)
	return asr, polish, endpoints
}

func cloneProviderPresets(source []ProviderPreset) []ProviderPreset {
	out := make([]ProviderPreset, len(source))
	for i, preset := range source {
		out[i] = preset
		out[i].Models = append([]string(nil), preset.Models...)
	}
	return out
}
