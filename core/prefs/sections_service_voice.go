package prefs

import (
	"maps"
	"reflect"
	"runtime"
	"strings"

	"msime/core/base/sjson"
	"msime/core/base/text"
	"msime/core/base/weburl"
)

// ---- source defaults of the voice and AI sections ----

const (
	// SourceDeepSeekEndpoint is SOURCE_DEEPSEEK_ENDPOINT (engine-runtime prefs/types.rs:1033-1034), the endpoint the source product's factory template gives the AI assistant and voice polishing.
	SourceDeepSeekEndpoint = "https://api.deepseek.com/chat/completions"
	// SourceDeepSeekModel is SOURCE_DEEPSEEK_MODEL (types.rs:1036-1037).
	SourceDeepSeekModel = "deepseek-v4-flash"
	// DefaultThinkingLevel is default_thinking_level (types.rs:637-640), the factory level of ai_assistant.thinking and voice_input.polish_thinking.
	DefaultThinkingLevel = "disabled"
	// DefaultAIProvider is default_ai_provider (types.rs:643-646), kept equal to AiAssistantPreferences::default().provider.
	DefaultAIProvider = "deepseek"
)

// sectionsServiceSourceDefault is source_voice_default (preferences.rs:3127-3134) and source_ai_default (types.rs:1025-1031), cfg!(any(windows, target_os = "macos")): Windows follows the source product's factory template and macOS the desktop product it ports, the other hosts keep what they have shipped. It answers only for a document without the key; a stored value is never changed.
func sectionsServiceSourceDefault() bool {
	return runtime.GOOS == "windows" || runtime.GOOS == "darwin"
}

// sectionsServicePolishService is PolishService and default_polish_service (preferences.rs:3136-3156): the first-run polish provider with the endpoint and model that belong to it, DeepSeek where the source default applies and SiliconFlow with Qwen/Qwen3-8B elsewhere.
func sectionsServicePolishService() (provider, endpoint, model string) {
	if sectionsServiceSourceDefault() {
		return "deepseek", SourceDeepSeekEndpoint, SourceDeepSeekModel
	}
	return "siliconflow", "https://api.siliconflow.cn/v1/chat/completions", "Qwen/Qwen3-8B"
}

// ---- VoiceInputPreferences ----

const (
	// VoicePauseMillisMin, VoicePauseMillisMax, VoicePauseMillisStep and VoicePauseMillisDefault are VOICE_PAUSE_MILLIS_RANGE, VOICE_PAUSE_MILLIS_STEP and VOICE_PAUSE_MILLIS_DEFAULT (preferences.rs:3315-3318), the same range as Android's AndroidLocalSettings.VOICE_PAUSE_*.
	VoicePauseMillisMin     = 500
	VoicePauseMillisMax     = 5000
	VoicePauseMillisStep    = 100
	VoicePauseMillisDefault = 1500
	// VoiceStopSensitivityMin, VoiceStopSensitivityMax and VoiceStopSensitivityDefault are VOICE_STOP_SENSITIVITY_RANGE and VOICE_STOP_SENSITIVITY_DEFAULT (preferences.rs:3319-3321); 50 is the former fixed VAD threshold 0.5.
	VoiceStopSensitivityMin     = 10
	VoiceStopSensitivityMax     = 90
	VoiceStopSensitivityDefault = 50
	// VoicePunctuationModeDefault is VOICE_PUNCTUATION_MODE_DEFAULT (preferences.rs:3338-3339): recognised text is committed as it is.
	VoicePunctuationModeDefault = "auto"
)

// sectionsServiceRetiredEveryAPIASRModel is RETIRED_EVERYAPI_ASR_MODEL (preferences.rs:1843): the EveryAPI recognition default that never had a channel there (503 model_not_found), written into asr_model by the shared settings page.
const sectionsServiceRetiredEveryAPIASRModel = "openai/whisper-large-v3-turbo"

// VoiceInputPreferences is voice_input (preferences.rs:1719-1840, Default at :1878-1929). Every member has a field default, and several differ from the struct default (language, asr_provider, asr_endpoint, asr_resource_id and the polish service are empty when the member is missing), so UnmarshalJSON starts from the field defaults. PauseMillis, StopSensitivity and PunctuationMode are left out while they equal their defaults; everything else is always written.
type VoiceInputPreferences struct {
	// HotkeyGlobal lets the voice key fire under other input methods on macOS; off by default.
	HotkeyGlobal    bool `json:"hotkey_global"`
	Enabled         bool `json:"enabled"`
	SoundEnabled    bool `json:"sound_enabled"`
	StartSound      bool `json:"start_sound"`
	EndSound        bool `json:"end_sound"`
	MuteSystemAudio bool `json:"mute_system_audio"`
	// Language is the recognition language: BCP 47 regional form for the system recogniser (zh-CN, en-US), short form for the other services (zh-cn, en, ja, auto). The factory value is zh-CN; a document without the member keeps each host's own fallback.
	Language string `json:"language"`
	// CaptureBackend and CaptureDevice empty inherit the user-managed Linux recording service defaults.
	CaptureBackend string `json:"capture_backend"`
	CaptureDevice  string `json:"capture_device"`
	CommitMode     string `json:"commit_mode"`
	// ASRProvider is one of ASRProviders; the factory value is local (an offline on-device model).
	ASRProvider string `json:"asr_provider"`
	ASRAppKey   string `json:"asr_app_key"`
	// DoubaoAuthMode is api_key or legacy, the two Doubao console types; empty means api_key.
	DoubaoAuthMode string `json:"doubao_auth_mode"`
	ASRToken       string `json:"asr_token"`
	// ASRTokens holds one recognition token per provider id, so switching provider never sends the previous provider's key to the new endpoint.
	ASRTokens   map[string]string `json:"asr_tokens"`
	ASREndpoint string            `json:"asr_endpoint"`
	ASRModel    string            `json:"asr_model"`
	// ASRModelPath is the absolute path of the installed model directory the local provider runs; only its shape is checked (ValidModelPath), because the same document is read on every OS.
	ASRModelPath string `json:"asr_model_path"`
	// ASRModelMirror is an optional https:// prefix put in front of every local model download URL (ValidModelMirror).
	ASRModelMirror string `json:"asr_model_mirror"`
	ASRResourceID  string `json:"asr_resource_id"`
	PolishEnabled  bool   `json:"polish_enabled"`
	PolishText     bool   `json:"polish_text"`
	PolishProvider string `json:"polish_provider"`
	PolishToken    string `json:"polish_token"`
	// PolishThinking is DeepSeek's thinking level for polishing: disabled, low, high or max.
	PolishThinking string `json:"polish_thinking"`
	// PolishTokens holds one polish token per provider id, for the same reason as ASRTokens.
	PolishTokens   map[string]string `json:"polish_tokens"`
	PolishEndpoint string            `json:"polish_endpoint"`
	PolishModel    string            `json:"polish_model"`
	PolishPromptID string            `json:"polish_prompt_id"`
	// StreamInlinePreedit shows streaming recognition updates in the host preedit while recording.
	StreamInlinePreedit   bool   `json:"stream_inline_preedit"`
	PolishPromptCustom1   string `json:"polish_prompt_custom_1"`
	PolishPromptCustom2   string `json:"polish_prompt_custom_2"`
	PolishPromptCustom3   string `json:"polish_prompt_custom_3"`
	HotkeyRAlt            bool   `json:"hotkey_ralt"`
	HotkeyCtrlWin         bool   `json:"hotkey_ctrl_win"`
	HotkeyRCtrlRAlt       bool   `json:"hotkey_rctrl_ralt"`
	HotkeyHoldSpaceLock   bool   `json:"hotkey_hold_space_lock"`
	HotkeyCtrlF9          bool   `json:"hotkey_ctrl_f9"`
	DoubaoEnableITN       bool   `json:"doubao_enable_itn"`
	DoubaoEnablePunc      bool   `json:"doubao_enable_punc"`
	DoubaoEnableDDC       bool   `json:"doubao_enable_ddc"`
	DoubaoBoostingTableID string `json:"doubao_boosting_table_id"`
	// PauseMillis is how long tap-to-start local recognition waits after text before it stops recording, VoicePauseMillisMin to VoicePauseMillisMax in VoicePauseMillisStep steps. Local to the device; not written while it equals VoicePauseMillisDefault.
	PauseMillis uint16 `json:"pause_millis"`
	// StopSensitivity is how readily the pause-ended local models decide speech has ended, VoiceStopSensitivityMin to VoiceStopSensitivityMax; not written while it equals VoiceStopSensitivityDefault.
	StopSensitivity uint8 `json:"stop_sensitivity"`
	// PunctuationMode is how punctuation of recognised text is committed: auto, omit_trailing, omit_all or space. Not validated, so a newer option does not make an older version fail to read the document; not written while it equals VoicePunctuationModeDefault.
	PunctuationMode string `json:"punctuation_mode"`
}

// DefaultVoiceInputPreferences is VoiceInputPreferences::default (preferences.rs:1878-1929).
func DefaultVoiceInputPreferences() VoiceInputPreferences {
	source := sectionsServiceSourceDefault()
	polishProvider, polishEndpoint, polishModel := sectionsServicePolishService()
	return VoiceInputPreferences{
		Enabled:             true,
		SoundEnabled:        true,
		StartSound:          true,
		EndSound:            true,
		MuteSystemAudio:     source,
		Language:            "zh-CN",
		CommitMode:          "tsf",
		ASRProvider:         "local",
		DoubaoAuthMode:      "api_key",
		ASREndpoint:         "wss://openspeech.bytedance.com/api/v3/sauc/bigmodel_async",
		ASRResourceID:       "volc.seedasr.sauc.duration",
		PolishText:          source,
		PolishProvider:      polishProvider,
		PolishThinking:      DefaultThinkingLevel,
		PolishEndpoint:      polishEndpoint,
		PolishModel:         polishModel,
		PolishPromptID:      "cleanup",
		StreamInlinePreedit: true,
		HotkeyRAlt:          true,
		HotkeyHoldSpaceLock: true,
		HotkeyCtrlF9:        true,
		DoubaoEnableITN:     true,
		DoubaoEnablePunc:    true,
		DoubaoEnableDDC:     source,
		PauseMillis:         VoicePauseMillisDefault,
		StopSensitivity:     VoiceStopSensitivityDefault,
		PunctuationMode:     VoicePunctuationModeDefault,
	}
}

// sectionsServiceVoiceFieldDefaults is what a missing member of voice_input reads as: the #[serde(default = ...)] functions (enabled_by_default, source_voice_default, default_commit_mode, default_doubao_auth_mode, default_thinking_level, default_voice_pause_millis, default_voice_stop_sensitivity, default_voice_punctuation_mode) and the type default of every other member.
func sectionsServiceVoiceFieldDefaults() VoiceInputPreferences {
	source := sectionsServiceSourceDefault()
	return VoiceInputPreferences{
		Enabled:             true,
		SoundEnabled:        true,
		StartSound:          true,
		EndSound:            true,
		MuteSystemAudio:     source,
		CommitMode:          "tsf",
		DoubaoAuthMode:      "api_key",
		PolishText:          source,
		PolishThinking:      DefaultThinkingLevel,
		StreamInlinePreedit: true,
		HotkeyRAlt:          true,
		HotkeyHoldSpaceLock: true,
		HotkeyCtrlF9:        true,
		DoubaoEnableITN:     true,
		DoubaoEnablePunc:    true,
		DoubaoEnableDDC:     source,
		PauseMillis:         VoicePauseMillisDefault,
		StopSensitivity:     VoiceStopSensitivityDefault,
		PunctuationMode:     VoicePunctuationModeDefault,
	}
}

// Equal is the derived PartialEq; a nil and an empty token map are the same BTreeMap.
func (p VoiceInputPreferences) Equal(other VoiceInputPreferences) bool {
	if !maps.Equal(p.ASRTokens, other.ASRTokens) || !maps.Equal(p.PolishTokens, other.PolishTokens) {
		return false
	}
	a, b := p, other
	a.ASRTokens, b.ASRTokens, a.PolishTokens, b.PolishTokens = nil, nil, nil, nil
	return reflect.DeepEqual(a, b)
}

// sectionsServiceVoiceOut is the written form: the three members behind skip_serializing_if are nil (left out) while they equal their defaults.
type sectionsServiceVoiceOut struct {
	HotkeyGlobal          bool              `json:"hotkey_global"`
	Enabled               bool              `json:"enabled"`
	SoundEnabled          bool              `json:"sound_enabled"`
	StartSound            bool              `json:"start_sound"`
	EndSound              bool              `json:"end_sound"`
	MuteSystemAudio       bool              `json:"mute_system_audio"`
	Language              string            `json:"language"`
	CaptureBackend        string            `json:"capture_backend"`
	CaptureDevice         string            `json:"capture_device"`
	CommitMode            string            `json:"commit_mode"`
	ASRProvider           string            `json:"asr_provider"`
	ASRAppKey             string            `json:"asr_app_key"`
	DoubaoAuthMode        string            `json:"doubao_auth_mode"`
	ASRToken              string            `json:"asr_token"`
	ASRTokens             map[string]string `json:"asr_tokens"`
	ASREndpoint           string            `json:"asr_endpoint"`
	ASRModel              string            `json:"asr_model"`
	ASRModelPath          string            `json:"asr_model_path"`
	ASRModelMirror        string            `json:"asr_model_mirror"`
	ASRResourceID         string            `json:"asr_resource_id"`
	PolishEnabled         bool              `json:"polish_enabled"`
	PolishText            bool              `json:"polish_text"`
	PolishProvider        string            `json:"polish_provider"`
	PolishToken           string            `json:"polish_token"`
	PolishThinking        string            `json:"polish_thinking"`
	PolishTokens          map[string]string `json:"polish_tokens"`
	PolishEndpoint        string            `json:"polish_endpoint"`
	PolishModel           string            `json:"polish_model"`
	PolishPromptID        string            `json:"polish_prompt_id"`
	StreamInlinePreedit   bool              `json:"stream_inline_preedit"`
	PolishPromptCustom1   string            `json:"polish_prompt_custom_1"`
	PolishPromptCustom2   string            `json:"polish_prompt_custom_2"`
	PolishPromptCustom3   string            `json:"polish_prompt_custom_3"`
	HotkeyRAlt            bool              `json:"hotkey_ralt"`
	HotkeyCtrlWin         bool              `json:"hotkey_ctrl_win"`
	HotkeyRCtrlRAlt       bool              `json:"hotkey_rctrl_ralt"`
	HotkeyHoldSpaceLock   bool              `json:"hotkey_hold_space_lock"`
	HotkeyCtrlF9          bool              `json:"hotkey_ctrl_f9"`
	DoubaoEnableITN       bool              `json:"doubao_enable_itn"`
	DoubaoEnablePunc      bool              `json:"doubao_enable_punc"`
	DoubaoEnableDDC       bool              `json:"doubao_enable_ddc"`
	DoubaoBoostingTableID string            `json:"doubao_boosting_table_id"`
	PauseMillis           *uint16           `json:"pause_millis,omitzero"`
	StopSensitivity       *uint8            `json:"stop_sensitivity,omitzero"`
	PunctuationMode       *string           `json:"punctuation_mode,omitzero"`
}

// MarshalJSON leaves out pause_millis, stop_sensitivity and punctuation_mode while they equal their defaults (is_default_voice_pause_millis, is_default_voice_stop_sensitivity, is_default_voice_punctuation_mode).
func (p VoiceInputPreferences) MarshalJSON() ([]byte, error) {
	out := sectionsServiceVoiceOut{
		HotkeyGlobal:          p.HotkeyGlobal,
		Enabled:               p.Enabled,
		SoundEnabled:          p.SoundEnabled,
		StartSound:            p.StartSound,
		EndSound:              p.EndSound,
		MuteSystemAudio:       p.MuteSystemAudio,
		Language:              p.Language,
		CaptureBackend:        p.CaptureBackend,
		CaptureDevice:         p.CaptureDevice,
		CommitMode:            p.CommitMode,
		ASRProvider:           p.ASRProvider,
		ASRAppKey:             p.ASRAppKey,
		DoubaoAuthMode:        p.DoubaoAuthMode,
		ASRToken:              p.ASRToken,
		ASRTokens:             p.ASRTokens,
		ASREndpoint:           p.ASREndpoint,
		ASRModel:              p.ASRModel,
		ASRModelPath:          p.ASRModelPath,
		ASRModelMirror:        p.ASRModelMirror,
		ASRResourceID:         p.ASRResourceID,
		PolishEnabled:         p.PolishEnabled,
		PolishText:            p.PolishText,
		PolishProvider:        p.PolishProvider,
		PolishToken:           p.PolishToken,
		PolishThinking:        p.PolishThinking,
		PolishTokens:          p.PolishTokens,
		PolishEndpoint:        p.PolishEndpoint,
		PolishModel:           p.PolishModel,
		PolishPromptID:        p.PolishPromptID,
		StreamInlinePreedit:   p.StreamInlinePreedit,
		PolishPromptCustom1:   p.PolishPromptCustom1,
		PolishPromptCustom2:   p.PolishPromptCustom2,
		PolishPromptCustom3:   p.PolishPromptCustom3,
		HotkeyRAlt:            p.HotkeyRAlt,
		HotkeyCtrlWin:         p.HotkeyCtrlWin,
		HotkeyRCtrlRAlt:       p.HotkeyRCtrlRAlt,
		HotkeyHoldSpaceLock:   p.HotkeyHoldSpaceLock,
		HotkeyCtrlF9:          p.HotkeyCtrlF9,
		DoubaoEnableITN:       p.DoubaoEnableITN,
		DoubaoEnablePunc:      p.DoubaoEnablePunc,
		DoubaoEnableDDC:       p.DoubaoEnableDDC,
		DoubaoBoostingTableID: p.DoubaoBoostingTableID,
	}
	if p.PauseMillis != VoicePauseMillisDefault {
		out.PauseMillis = &p.PauseMillis
	}
	if p.StopSensitivity != VoiceStopSensitivityDefault {
		out.StopSensitivity = &p.StopSensitivity
	}
	if p.PunctuationMode != VoicePunctuationModeDefault {
		out.PunctuationMode = &p.PunctuationMode
	}
	return sjson.Marshal(out)
}

// UnmarshalJSON starts from the field defaults (sectionsServiceVoiceFieldDefaults), not from the struct default.
func (p *VoiceInputPreferences) UnmarshalJSON(data []byte) error {
	type plain VoiceInputPreferences
	v := plain(sectionsServiceVoiceFieldDefaults())
	if err := sjson.Unmarshal(data, &v); err != nil {
		return err
	}
	*p = VoiceInputPreferences(v)
	return nil
}

// ValidPause is the voice pause check of Preferences::validate (preferences.rs:3955-3961, PreferencesError::InvalidVoicePause): PauseMillis within VoicePauseMillisMin..VoicePauseMillisMax on a VoicePauseMillisStep step from the minimum, and StopSensitivity within VoiceStopSensitivityMin..VoiceStopSensitivityMax.
func (p VoiceInputPreferences) ValidPause() bool {
	return p.PauseMillis >= VoicePauseMillisMin && p.PauseMillis <= VoicePauseMillisMax && (p.PauseMillis-VoicePauseMillisMin)%VoicePauseMillisStep == 0 && p.StopSensitivity >= VoiceStopSensitivityMin && p.StopSensitivity <= VoiceStopSensitivityMax
}

// RetireUnavailableASRModel is retire_unavailable_asr_model (preferences.rs:1845-1852), run on every document read: under EveryAPI the retired default model (sectionsServiceRetiredEveryAPIASRModel, compared after trimming) is cleared so voice::provider fills in today's default. Any other model is left alone; the file changes only at the next save.
func (p *VoiceInputPreferences) RetireUnavailableASRModel() {
	if p.ASRProvider == "everyapi" && strings.TrimSpace(p.ASRModel) == sectionsServiceRetiredEveryAPIASRModel {
		p.ASRModel = ""
	}
}

// ---- retired Volcengine Ark models ----

// RetiredVolcengineModels is RETIRED_VOLCENGINE_MODELS (preferences.rs:1855-1859): the former default and alternative of the Volcengine Ark preset, retired by Ark on 2026-09-21, and the successors Ark names for them (both LTS).
var RetiredVolcengineModels = [2][2]string{
	{"doubao-seed-1.6-flash", "doubao-seed-2-0-mini-260428"},
	{"doubao-seed-1.6", "doubao-seed-2-0-lite-260428"},
}

// VolcengineSuccessorModel is volcengine_successor_model (preferences.rs:1861-1876): the successor of a retired Ark model name (trimmed), when the endpoint (trimmed) is empty (the preset's own) or its host is volces.com or below it, compared ASCII case-insensitively. Another gateway in the Ark slot may really serve that name, so it is left alone, as is any other model; ok is false then.
func VolcengineSuccessorModel(endpoint, model string) (string, bool) {
	endpoint = strings.TrimSpace(endpoint)
	if endpoint != "" {
		url, err := weburl.Parse(endpoint)
		if err != nil {
			return "", false
		}
		host, ok := url.Host()
		if !ok {
			return "", false
		}
		host = sectionsInputASCIILower(host)
		if host != "volces.com" && !strings.HasSuffix(host, ".volces.com") {
			return "", false
		}
	}
	model = strings.TrimSpace(model)
	for _, pair := range RetiredVolcengineModels {
		if pair[0] == model {
			return pair[1], true
		}
	}
	return "", false
}

// ---- model path and mirror ----

// IsAbsoluteModelPath is is_absolute_model_path (preferences.rs:3549-3564): absolute on any OS a document may be read on, checked textually: a Unix path, a Windows drive path (C:\ or C:/), or two leading backslashes followed by something other than a backslash (\\?\, \\.\ and UNC shares).
func IsAbsoluteModelPath(path string) bool {
	if strings.HasPrefix(path, "/") {
		return true
	}
	if len(path) >= 3 && text.IsASCIIAlphabetic(path[:1]) && path[1] == ':' && (path[2] == '\\' || path[2] == '/') {
		return true
	}
	return len(path) > 2 && path[0] == '\\' && path[1] == '\\' && path[2] != '\\'
}

// ValidModelPath is valid_model_path (preferences.rs:3566-3569): voice_input.asr_model_path is empty or an absolute path (IsAbsoluteModelPath) of at most 4096 bytes without control characters.
func ValidModelPath(path string) bool {
	return text.IsBoundedText(path, 4096) && (path == "" || IsAbsoluteModelPath(path))
}

// ValidModelMirror is valid_model_mirror (preferences.rs:3571-3590): empty, or at most 2048 bytes without control or whitespace characters, starting https:// with something other than / after it, with the endpoint shape (ValidEndpointShape) and no query.
func ValidModelMirror(mirror string) bool {
	if mirror == "" {
		return true
	}
	if len(mirror) > 2048 || sectionsServiceHasControlOrSpace(mirror) {
		return false
	}
	rest, ok := strings.CutPrefix(mirror, "https://")
	if !ok || rest == "" || rest[0] == '/' {
		return false
	}
	url, err := weburl.Parse(mirror)
	if err != nil {
		return false
	}
	_, query := url.Query()
	return ValidEndpointShape(mirror, url, "https") && !query
}

// ---- provider lists ----

// ASRProviders is ASR_PROVIDERS (preferences.rs:3592-3605), the persisted recognition provider ids; system is the platform speech adapter and local an installed on-device model directory named by asr_model_path.
var ASRProviders = [12]string{"doubao", "siliconflow", "openai", "groq", "everyapi", "mistral", "bailian", "zhipu", "minimax", "custom", "system", "local"}

// AIProviders is AI_PROVIDERS (preferences.rs:3606-3625), the OpenAI-compatible AI services every host shares.
var AIProviders = [15]string{"everyapi", "openai", "anthropic", "gemini", "deepseek", "qwen", "kimi", "zhipu", "minimax", "volcengine", "siliconflow", "groq", "openrouter", "ollama", "custom"}

// PolishProviders is POLISH_PROVIDERS (preferences.rs:3626-3642): polishing also takes DeepSeek, which offers no recognition, and doubao.
var PolishProviders = [12]string{"siliconflow", "openai", "deepseek", "groq", "doubao", "minimax", "kimi", "zhipu", "qwen", "volcengine", "openrouter", "custom"}

// ValidProviders is the provider, model path and mirror check of Preferences::validate (preferences.rs:3948-3954, PreferencesError::InvalidVoiceInput).
func (p VoiceInputPreferences) ValidProviders() bool {
	return sectionsInputContains(ASRProviders[:], p.ASRProvider) && sectionsInputContains(PolishProviders[:], p.PolishProvider) && ValidModelPath(p.ASRModelPath) && ValidModelMirror(p.ASRModelMirror)
}

// ---- AiAssistantPreferences ----

// AiAssistantPreferences is ai_assistant (engine-runtime prefs/types.rs:595-629, Default at :648-671). Every member has a field default; a missing provider reads as DefaultAIProvider, so a hand-edited {"enabled": true} still loads. Every member is always written.
type AiAssistantPreferences struct {
	Enabled  bool              `json:"enabled"`
	Provider string            `json:"provider"`
	Model    string            `json:"model"`
	Token    string            `json:"token"`
	Tokens   map[string]string `json:"tokens"`
	Endpoint string            `json:"endpoint"`
	// Endpoints and Models are the endpoint and model each provider id remembers; a slot holds only a custom value, an empty or missing slot means the catalogue default.
	Endpoints map[string]string `json:"endpoints"`
	Models    map[string]string `json:"models"`
	// Thinking is DeepSeek's thinking level: disabled, low, high or max, used only when the endpoint belongs to DeepSeek.
	Thinking       string `json:"thinking"`
	CandidateLimit uint8  `json:"candidate_limit"`
	PromptID       string `json:"prompt_id"`
	PromptCustom1  string `json:"prompt_custom_1"`
	PromptCustom2  string `json:"prompt_custom_2"`
	PromptCustom3  string `json:"prompt_custom_3"`
}

// DefaultAiAssistantPreferences is AiAssistantPreferences::default: on with DeepSeek's endpoint and model where the source default applies, off with neither elsewhere; being on without a token sends nothing.
func DefaultAiAssistantPreferences() AiAssistantPreferences {
	p := AiAssistantPreferences{
		Enabled:        sectionsServiceSourceDefault(),
		Provider:       DefaultAIProvider,
		Thinking:       DefaultThinkingLevel,
		CandidateLimit: 3,
		PromptID:       "custom_1",
	}
	if p.Enabled {
		p.Endpoint, p.Model = SourceDeepSeekEndpoint, SourceDeepSeekModel
	}
	return p
}

// Equal is the derived PartialEq; nil and empty maps are the same BTreeMap.
func (p AiAssistantPreferences) Equal(other AiAssistantPreferences) bool {
	if !maps.Equal(p.Tokens, other.Tokens) || !maps.Equal(p.Endpoints, other.Endpoints) || !maps.Equal(p.Models, other.Models) {
		return false
	}
	a, b := p, other
	a.Tokens, b.Tokens, a.Endpoints, b.Endpoints, a.Models, b.Models = nil, nil, nil, nil, nil, nil
	return reflect.DeepEqual(a, b)
}

// Validate is the ai_assistant check of Preferences::validate (preferences.rs:3938-3942, PreferencesError::InvalidAiAssistant): a candidate limit of 1 to 10 and a provider of AIProviders.
func (p AiAssistantPreferences) Validate() bool {
	return p.CandidateLimit >= 1 && p.CandidateLimit <= 10 && sectionsInputContains(AIProviders[:], p.Provider)
}

// UnmarshalJSON starts from the field defaults (source_ai_default, default_ai_provider, default_thinking_level, default_ai_candidate_limit 3, empty otherwise), not from the struct default.
func (p *AiAssistantPreferences) UnmarshalJSON(data []byte) error {
	type plain AiAssistantPreferences
	v := plain{
		Enabled:        sectionsServiceSourceDefault(),
		Provider:       DefaultAIProvider,
		Thinking:       DefaultThinkingLevel,
		CandidateLimit: 3,
	}
	if err := sjson.Unmarshal(data, &v); err != nil {
		return err
	}
	*p = AiAssistantPreferences(v)
	return nil
}
