package ai

import (
	"strings"

	"msime/core/base/sjson"
	"msime/core/base/text"
	"msime/core/base/weburl"
	"msime/core/prefs"
	"msime/core/providers/credentials"
	translationprovider "msime/core/providers/translation"
)

const (
	aiRequestLimit      = 65536
	aiPromptLimit       = 16384
	aiModelLimit        = 256
	aiTokenLimit        = 4096
	aiResponseLimit     = 1 << 20
	aiNormalTimeoutMS   = 8000
	aiThinkingTimeoutMS = 30000
)

// SuggestionRequest 是 AI 候选请求的输入形状。
type SuggestionRequest struct {
	Mode            string   `json:"mode"`
	Input           string   `json:"input"`
	SegmentedPinyin []string `json:"segmented_pinyin"`
	Context         string   `json:"context"`
	CandidateLimit  uint8    `json:"candidate_limit"`
}

// BuildHTTPDescriptor 构造 AI 候选请求描述符，不访问网络，也不持久化凭据。
func BuildHTTPDescriptor(config prefs.AiAssistantPreferences, request SuggestionRequest) (any, string) {
	if !config.Enabled {
		return nil, ""
	}
	if problem, _ := credentials.AIEndpointCheck(config.Endpoint); problem.Problem != nil || request.CandidateLimit != config.CandidateLimit {
		return nil, "AI provider request configuration is invalid"
	}
	if !containsProvider(config.Provider) || config.Model == "" || !text.IsBoundedText(config.Model, aiModelLimit) {
		return nil, "AI provider request configuration is invalid"
	}
	if err := validateSuggestionRequest(request); err != "" {
		return nil, err
	}
	prompt := candidatePrompt(config, request.Mode)
	if !text.IsBoundedTextWithOptions(prompt, aiPromptLimit, true) {
		return nil, "AI provider request configuration is invalid"
	}
	headers, err := requestHeaders(config)
	if err != "" {
		return nil, err
	}
	body, thinking := chatCompletionBody(request, config.Provider, config.Endpoint, config.Model, prompt, config.Thinking)
	if body == nil {
		return nil, "AI provider request configuration is invalid"
	}
	bodyBytes, marshalErr := sjson.Marshal(body)
	if marshalErr != nil || len(bodyBytes) > aiRequestLimit {
		return nil, "AI provider request configuration is invalid"
	}
	timeout := aiNormalTimeoutMS
	if thinking {
		timeout = aiThinkingTimeoutMS
	}
	return map[string]any{
		"url":                config.Endpoint,
		"method":             "POST",
		"headers":            headers,
		"body":               body,
		"timeout_ms":         timeout,
		"connect_timeout_ms": 2500,
		"max_response_bytes": aiResponseLimit,
	}, ""
}

// TranslationRequest 是 AI 翻译请求的输入形状。
type TranslationRequest struct {
	Text           string `json:"text"`
	SourceLanguage string `json:"source_language"`
	TargetLanguage string `json:"target_language"`
}

// BuildTranslationHTTPDescriptor 构造 AI 翻译描述符，不访问网络，也不持久化凭据。
func BuildTranslationHTTPDescriptor(config prefs.AiAssistantPreferences, request TranslationRequest) (any, string) {
	if !config.Enabled {
		return nil, ""
	}
	if !translationprovider.ValidTranslationSourceText(request.Text) {
		return nil, "candidate text is empty or too large"
	}
	if !translationprovider.SupportedTranslationPair(request.SourceLanguage, request.TargetLanguage) || request.SourceLanguage == request.TargetLanguage {
		return nil, "AI provider request configuration is invalid"
	}
	if problem, _ := credentials.AIEndpointCheck(config.Endpoint); problem.Problem != nil || !containsProvider(config.Provider) || config.Model == "" || !text.IsBoundedText(config.Model, aiModelLimit) {
		return nil, "AI provider request configuration is invalid"
	}
	headers, failure := requestHeaders(config)
	if failure != "" {
		return nil, failure
	}
	user := map[string]any{
		"source_language": request.SourceLanguage,
		"target_language": request.TargetLanguage,
		"text":            request.Text,
		"output_format":   "json",
	}
	userBytes, err := sjson.Marshal(user)
	if err != nil {
		return nil, "AI provider request configuration is invalid"
	}
	body := map[string]any{
		"model":           config.Model,
		"stream":          false,
		"temperature":     0.0,
		"max_tokens":      512,
		"response_format": map[string]any{"type": "json_object"},
		"messages": []any{
			map[string]any{"role": "system", "content": DefaultTranslationPrompt},
			map[string]any{"role": "user", "content": string(userBytes)},
		},
	}
	if config.Provider == "deepseek" || disablesArkSeedThinking(config.Provider, config.Endpoint, config.Model) {
		body["thinking"] = map[string]any{"type": "disabled"}
	}
	bodyBytes, marshalErr := sjson.Marshal(body)
	if marshalErr != nil || len(bodyBytes) > aiRequestLimit {
		return nil, "AI provider request configuration is invalid"
	}
	return map[string]any{
		"url":                config.Endpoint,
		"method":             "POST",
		"headers":            headers,
		"body":               body,
		"timeout_ms":         aiNormalTimeoutMS,
		"connect_timeout_ms": 2500,
		"max_response_bytes": aiResponseLimit,
	}, ""
}

const DefaultTranslationPrompt = "你是一个机器翻译服务。把用户给出的文本从 source_language 翻译成 target_language。只翻译文本本身，保留原意和标点，不要解释、注释或改写。只输出合法 JSON，不要输出 Markdown：{\"translation\":\"译文\"}。没有合适译文时输出空字符串。"

func validateSuggestionRequest(request SuggestionRequest) string {
	mode := request.Mode
	if mode == "" {
		mode = "pinyin"
	}
	switch mode {
	case "pinyin":
		if request.Input != "" || len(request.SegmentedPinyin) == 0 || len(request.SegmentedPinyin) > 128 {
			return "segmented pinyin is empty or too large"
		}
		for _, part := range request.SegmentedPinyin {
			if part == "" || !text.IsBoundedText(part, 32) {
				return "segmented pinyin is empty or too large"
			}
		}
	case "english":
		if len(request.SegmentedPinyin) != 0 || request.Input == "" || len(request.Input) > 256 || !text.IsASCIIAlphabetic(request.Input) {
			return "English input is empty, too large or contains non-letters"
		}
	default:
		return "invalid AI request document"
	}
	if !text.IsBoundedTextWithOptions(request.Context, aiPromptLimit, true) {
		return "context is too large"
	}
	if request.CandidateLimit < 1 || request.CandidateLimit > 10 {
		return "candidate limit is invalid"
	}
	return ""
}

func candidatePrompt(config prefs.AiAssistantPreferences, mode string) string {
	prompt := config.PromptCustom1
	switch config.PromptID {
	case "custom_2":
		prompt = config.PromptCustom2
	case "custom_3":
		prompt = config.PromptCustom3
	}
	if strings.TrimSpace(prompt) != "" {
		return prompt
	}
	if mode == "english" {
		return DefaultEnglishCandidatePrompt
	}
	return DefaultCandidatePrompt
}

const DefaultCandidatePrompt = "你是一个中文全拼输入法联想引擎。输入为已经切分好的拼音数组、前文上下文和候选数量。\n\n优先生成与拼音严格对应的中文候选：若有 N 段拼音，首选必须尽量为 N 个汉字，每段拼音对应一个汉字，不得随意增删或改变读音。结合上下文、常用程度、语义完整性和固定搭配排序。\n\n若去掉分词后能明显组成更合理的英文单词、缩写、产品名或技术术语，如 `deep + seek → DeepSeek`、`git + hub → GitHub`，可优先返回英文；不要生造英文或做牵强匹配。\n\n只输出合法 JSON，不要解释或输出 Markdown：\n\n{\n\"candidates\": [\n{\n\"text\": \"候选内容\",\n\"type\": \"chinese或english\",\n\"confidence\": 0.98\n}\n]\n}\n\n候选按推荐程度降序排列，数量不超过指定上限；没有合理结果时返回空数组。"

const DefaultEnglishCandidatePrompt = "你是一个英文输入法补全和拼写纠错服务。用户提供 mode=english、原始字母串 input、前文 context 和候选数量 candidate_limit。结合前文返回最可能的完整英文单词，保留合理的大小写，纠正常见拼写错误。不要把字母当作拼音，不翻译成中文，不解释。只输出合法 JSON：{\"candidates\":[{\"text\":\"英文单词\"}]}。按推荐程度降序，数量不超过 candidate_limit；没有合理结果返回空数组。"

func chatCompletionBody(request SuggestionRequest, provider, endpoint, model, prompt, thinking string) (map[string]any, bool) {
	mode := request.Mode
	if mode == "" {
		mode = "pinyin"
	}
	user := struct {
		Mode            string   `json:"mode,omitempty"`
		Input           string   `json:"input,omitempty"`
		SegmentedPinyin []string `json:"segmented_pinyin"`
		Context         string   `json:"context"`
		CandidateLimit  uint8    `json:"candidate_limit"`
		OutputFormat    string   `json:"output_format"`
	}{
		SegmentedPinyin: request.SegmentedPinyin,
		Context:         request.Context,
		CandidateLimit:  request.CandidateLimit,
		OutputFormat:    "json",
	}
	if mode == "english" {
		user.Mode = mode
		user.Input = request.Input
	}
	userBytes, err := sjson.Marshal(user)
	if err != nil {
		return nil, false
	}
	usesThinking := usesDeepSeekThinking(provider, endpoint, thinking)
	maxTokens := 512
	if usesThinking {
		maxTokens = 8192
	}
	body := map[string]any{
		"model":           model,
		"stream":          false,
		"temperature":     0.2,
		"max_tokens":      maxTokens,
		"response_format": map[string]any{"type": "json_object"},
		"messages": []any{
			map[string]any{"role": "system", "content": prompt},
			map[string]any{"role": "user", "content": string(userBytes)},
		},
	}
	if usesThinking {
		body["thinking"] = map[string]any{"type": "enabled"}
		body["reasoning_effort"] = thinking
	} else if chatVendorFor(provider, endpoint) == vendorDeepSeek || disablesArkSeedThinking(provider, endpoint, model) {
		body["thinking"] = map[string]any{"type": "disabled"}
	}
	return body, usesThinking
}

type vendorKind uint8

const (
	vendorOther vendorKind = iota
	vendorDeepSeek
	vendorSiliconFlow
	vendorGroq
	vendorOpenAI
	vendorArk
)

func chatVendorFor(provider, endpoint string) vendorKind {
	if parsed, err := weburl.Parse(endpoint); err == nil {
		if host, ok := parsed.Host(); ok {
			host = strings.Trim(host, "[]")
			switch {
			case ownedBy(host, "deepseek.com"):
				return vendorDeepSeek
			case ownedBy(host, "siliconflow.cn"):
				return vendorSiliconFlow
			case ownedBy(host, "groq.com"):
				return vendorGroq
			case ownedBy(host, "openai.com"):
				return vendorOpenAI
			case ownedBy(host, "volces.com"):
				return vendorArk
			}
		}
		return vendorOther
	}
	if strings.Contains(endpoint, "://") {
		return vendorOther
	}
	switch provider {
	case "deepseek":
		return vendorDeepSeek
	case "siliconflow":
		return vendorSiliconFlow
	case "groq":
		return vendorGroq
	case "openai":
		return vendorOpenAI
	case "volcengine":
		return vendorArk
	default:
		return vendorOther
	}
}

func ownedBy(host, domain string) bool {
	return host == domain || (strings.HasSuffix(host, "."+domain) && len(host) > len(domain)+1)
}

func usesDeepSeekThinking(provider, endpoint, level string) bool {
	return chatVendorFor(provider, endpoint) == vendorDeepSeek && level != "disabled" && (level == "low" || level == "high" || level == "max")
}

func disablesArkSeedThinking(provider, endpoint, model string) bool {
	return chatVendorFor(provider, endpoint) == vendorArk && strings.HasPrefix(strings.ToLower(strings.TrimSpace(model)), "doubao-seed-")
}

func requestHeaders(config prefs.AiAssistantPreferences) (map[string]string, string) {
	headers := map[string]string{"Content-Type": "application/json"}
	if config.Provider == "ollama" {
		return headers, ""
	}
	token, ok := credentialForEndpoint(config)
	if !ok {
		return nil, "AI provider request configuration is invalid"
	}
	headers["Authorization"] = "Bearer " + token
	return headers, ""
}

func credentialForEndpoint(config prefs.AiAssistantPreferences) (string, bool) {
	result, _ := credentials.AIEndpointCheck(strings.TrimSpace(config.Endpoint))
	if result.Origin == nil {
		return "", false
	}
	origin := *result.Origin
	if token, ok := config.Tokens[origin]; ok {
		if usableToken(token) {
			return strings.TrimSpace(token), true
		}
		return "", false
	}
	if legacyOrigin(config.Provider) != origin {
		return "", false
	}
	if token, ok := config.Tokens[config.Provider]; ok {
		if usableToken(token) {
			return strings.TrimSpace(token), true
		}
		return "", false
	}
	if config.Provider == "deepseek" && usableToken(config.Token) {
		return strings.TrimSpace(config.Token), true
	}
	return "", false
}

func usableToken(value string) bool {
	trimmed := strings.TrimSpace(value)
	return trimmed != "" && text.IsBoundedText(trimmed, aiTokenLimit) && !strings.HasPrefix(trimmed, "FAKESECRET_") && !(strings.HasPrefix(trimmed, "<") && strings.HasSuffix(trimmed, ">"))
}

func legacyOrigin(provider string) string {
	origins := map[string]string{
		"everyapi": "https://api.everyapi.ai:443", "openai": "https://api.openai.com:443", "anthropic": "https://api.anthropic.com:443", "gemini": "https://generativelanguage.googleapis.com:443", "deepseek": "https://api.deepseek.com:443", "qwen": "https://dashscope.aliyuncs.com:443", "kimi": "https://api.moonshot.cn:443", "zhipu": "https://open.bigmodel.cn:443", "minimax": "https://api.minimax.cn:443", "volcengine": "https://ark.cn-beijing.volces.com:443", "siliconflow": "https://api.siliconflow.cn:443", "groq": "https://api.groq.com:443", "openrouter": "https://openrouter.ai:443", "jev": "https://api.typesafe.ai:443",
	}
	return origins[provider]
}

func containsProvider(provider string) bool {
	for _, value := range prefs.AIProviders {
		if provider == value {
			return true
		}
	}
	return false
}
