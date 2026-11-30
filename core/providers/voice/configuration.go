package voice

import (
	"strings"

	"msime/core/base/text"
	"msime/core/prefs"
	"msime/core/providers/credentials"
)

// VoiceRequestHeader 是语音宿主需要的已解析请求头。
type VoiceRequestHeader struct {
	Name  string `json:"name"`
	Value string `json:"value"`
}

// MobileVoiceProviderConfiguration 是 Android 语音宿主消费的共享解析结果。
type MobileVoiceProviderConfiguration struct {
	Provider          string               `json:"provider"`
	RequestFormat     string               `json:"requestFormat"`
	Endpoint          string               `json:"endpoint"`
	Model             string               `json:"model"`
	Token             string               `json:"token"`
	Headers           []VoiceRequestHeader `json:"headers"`
	EnableITN         bool                 `json:"enableItn"`
	EnablePunctuation bool                 `json:"enablePunctuation"`
	EnableDDC         bool                 `json:"enableDdc"`
	BoostingTableID   string               `json:"boostingTableId"`
	ModelPath         string               `json:"modelPath"`
}

// MobileVoicePolishConfiguration 是 Android 语音润色宿主消费的共享解析结果。
type MobileVoicePolishConfiguration struct {
	Endpoint      string `json:"endpoint"`
	Model         string `json:"model"`
	Token         string `json:"token"`
	PromptID      string `json:"promptId"`
	PromptCustom1 string `json:"promptCustom1"`
	PromptCustom2 string `json:"promptCustom2"`
	PromptCustom3 string `json:"promptCustom3"`
}

type mobileVoiceResolvedFields struct {
	Endpoint string
	Model    string
	Token    string
}

// AsrRequestFormat 返回宿主应使用的识别请求格式。
func AsrRequestFormat(provider string) (string, bool) {
	switch provider {
	case "doubao":
		return "doubao_websocket", true
	case "openai", "siliconflow", "groq", "everyapi", "mistral", "zhipu", "minimax", "custom":
		return "multipart", true
	case "bailian":
		return "chat_audio", true
	case "local":
		return "local", true
	default:
		return "", false
	}
}

func asrProviderDefaults(provider string) (string, string, bool) {
	for _, preset := range asrProviderPresets {
		if preset.ID == provider {
			return preset.Endpoint, preset.Model, true
		}
	}
	return "", "", false
}

func polishProviderDefaults(provider string) (string, string, bool) {
	for _, preset := range polishProviderPresets {
		if preset.ID == provider {
			return preset.Endpoint, preset.Model, true
		}
	}
	switch provider {
	case "dashscope":
		return "https://dashscope.aliyuncs.com/compatible-mode/v1/chat/completions", "qwen-plus", true
	case "moonshot":
		return "https://api.moonshot.cn/v1/chat/completions", "kimi-k2-0905-preview", true
	}
	return "", "", false
}

func resolveMobileVoiceFields(provider, endpoint, model, token string, tokens map[string]string, defaults [2]string, table []ProviderPreset) mobileVoiceResolvedFields {
	endpoint = strings.TrimSpace(endpoint)
	model = strings.TrimSpace(model)
	token = strings.TrimSpace(token)
	if voiceFieldIsDefault(endpoint, table, func(p ProviderPreset) string { return p.Endpoint }) {
		endpoint = defaults[0]
	}
	if voiceFieldIsDefault(model, table, func(p ProviderPreset) string { return p.Model }) {
		model = defaults[1]
	}
	if strings.TrimSpace(token) == "" && tokens != nil {
		token = strings.TrimSpace(tokens[provider])
	}
	return mobileVoiceResolvedFields{Endpoint: endpoint, Model: model, Token: token}
}

func mobileVoiceEndpointValid(endpoint string, websocket bool) bool {
	return credentials.ValidMobileVoiceEndpoint(endpoint, websocket)
}

// MobileVoiceProviderConfigurationFor 解析偏好中的识别服务，不访问网络或设备。
func MobileVoiceProviderConfigurationFor(preferences prefs.Preferences) (*MobileVoiceProviderConfiguration, bool) {
	voice := preferences.VoiceInput
	if voice.ASRProvider == "local" {
		modelPath := strings.TrimSpace(voice.ASRModelPath)
		if modelPath == "" || !prefs.ValidModelPath(modelPath) {
			return nil, false
		}
		return &MobileVoiceProviderConfiguration{
			Provider:          voice.ASRProvider,
			RequestFormat:     "local",
			EnableITN:         voice.DoubaoEnableITN,
			EnablePunctuation: voice.DoubaoEnablePunc,
			EnableDDC:         voice.DoubaoEnableDDC,
			ModelPath:         modelPath,
		}, true
	}
	defaultEndpoint, defaultModel, ok := asrProviderDefaults(voice.ASRProvider)
	if !ok {
		return nil, false
	}
	requestFormat, ok := AsrRequestFormat(voice.ASRProvider)
	if !ok {
		return nil, false
	}
	fields := resolveMobileVoiceFields(voice.ASRProvider, voice.ASREndpoint, voice.ASRModel, voice.ASRToken, voice.ASRTokens, [2]string{defaultEndpoint, defaultModel}, asrProviderPresets)
	boostingTableID := strings.TrimSpace(voice.DoubaoBoostingTableID)
	if !mobileVoiceEndpointValid(fields.Endpoint, voice.ASRProvider == "doubao") || !prefsVoiceFieldsBounded(fields) || !text.IsBoundedText(boostingTableID, 4096) {
		return nil, false
	}
	headers := []VoiceRequestHeader{}
	token := fields.Token
	if voice.ASRProvider == "doubao" {
		resourceID := strings.TrimSpace(voice.ASRResourceID)
		if resourceID == "" {
			resourceID = "volc.seedasr.sauc.duration"
		}
		rawHeaders, ok := credentials.DoubaoAuthHeaders(voice.DoubaoAuthMode, voice.ASRAppKey, fields.Token, resourceID)
		if !ok {
			return nil, false
		}
		for _, header := range rawHeaders {
			headers = append(headers, VoiceRequestHeader{Name: header[0], Value: header[1]})
		}
		token = ""
	}
	return &MobileVoiceProviderConfiguration{
		Provider:          voice.ASRProvider,
		RequestFormat:     requestFormat,
		Endpoint:          fields.Endpoint,
		Model:             fields.Model,
		Token:             token,
		Headers:           headers,
		EnableITN:         voice.DoubaoEnableITN,
		EnablePunctuation: voice.DoubaoEnablePunc,
		EnableDDC:         voice.DoubaoEnableDDC,
		BoostingTableID:   boostingTableID,
	}, true
}

// MobileVoicePolishConfigurationFor 解析偏好中的润色服务，不访问网络或设备。
func MobileVoicePolishConfigurationFor(preferences prefs.Preferences) (*MobileVoicePolishConfiguration, bool) {
	voice := preferences.VoiceInput
	if !voice.PolishEnabled && !voice.PolishText {
		return nil, false
	}
	defaultEndpoint, defaultModel, ok := polishProviderDefaults(voice.PolishProvider)
	if !ok {
		return nil, false
	}
	fields := resolveMobileVoiceFields(voice.PolishProvider, voice.PolishEndpoint, voice.PolishModel, voice.PolishToken, voice.PolishTokens, [2]string{defaultEndpoint, defaultModel}, polishProviderPresets)
	if !mobileVoiceEndpointValid(fields.Endpoint, false) || !prefsVoiceFieldsBounded(fields) || fields.Model == "" || strings.TrimSpace(fields.Token) == "" {
		return nil, false
	}
	return &MobileVoicePolishConfiguration{
		Endpoint:      fields.Endpoint,
		Model:         fields.Model,
		Token:         fields.Token,
		PromptID:      voice.PolishPromptID,
		PromptCustom1: voice.PolishPromptCustom1,
		PromptCustom2: voice.PolishPromptCustom2,
		PromptCustom3: voice.PolishPromptCustom3,
	}, true
}

// CredentialTestConfig 从偏好中解析语音凭据测试所需的字段，不访问网络或文件。
func CredentialTestConfig(preferences prefs.Preferences, service string) (map[string]any, bool) {
	voice := preferences.VoiceInput
	switch service {
	case ProviderServiceASR:
		defaultEndpoint, defaultModel, ok := asrProviderDefaults(voice.ASRProvider)
		if !ok {
			return nil, false
		}
		fields := resolveMobileVoiceFields(voice.ASRProvider, voice.ASREndpoint, voice.ASRModel, voice.ASRToken, voice.ASRTokens, [2]string{defaultEndpoint, defaultModel}, asrProviderPresets)
		result := map[string]any{
			"provider": voice.ASRProvider,
			"endpoint": fields.Endpoint,
			"model":    fields.Model,
			"token":    fields.Token,
		}
		if voice.ASRProvider == "doubao" {
			mode := "api_key"
			if strings.TrimSpace(voice.DoubaoAuthMode) == "legacy" {
				mode = "legacy"
			}
			resourceID := strings.TrimSpace(voice.ASRResourceID)
			if resourceID == "" {
				resourceID = "volc.seedasr.sauc.duration"
			}
			result["auth_mode"] = mode
			result["app_id"] = strings.TrimSpace(voice.ASRAppKey)
			result["resource_id"] = resourceID
			result["doubao_enable_itn"] = voice.DoubaoEnableITN
			result["doubao_enable_punc"] = voice.DoubaoEnablePunc
			result["doubao_enable_ddc"] = voice.DoubaoEnableDDC
			result["doubao_boosting_table_id"] = strings.TrimSpace(voice.DoubaoBoostingTableID)
			if mode == "api_key" {
				result["app_id"] = ""
			}
		}
		return result, true
	case ProviderServicePolish:
		defaultEndpoint, defaultModel, ok := polishProviderDefaults(voice.PolishProvider)
		if !ok {
			return nil, false
		}
		fields := resolveMobileVoiceFields(voice.PolishProvider, voice.PolishEndpoint, voice.PolishModel, voice.PolishToken, voice.PolishTokens, [2]string{defaultEndpoint, defaultModel}, polishProviderPresets)
		return map[string]any{
			"provider": voice.PolishProvider,
			"endpoint": fields.Endpoint,
			"model":    fields.Model,
			"token":    fields.Token,
		}, true
	default:
		return nil, false
	}
}

func prefsVoiceFieldsBounded(fields mobileVoiceResolvedFields) bool {
	return text.IsBoundedText(fields.Endpoint, 2048) && text.IsBoundedText(fields.Model, 512) && text.IsBoundedText(fields.Token, 16*1024)
}
