package voice

import (
	_ "embed"
	"encoding/json"
)

// preset is one service of voice_provider_catalog (client-providers VoiceProviderPreset): its shipped endpoint and model, the models it suggests and its API key documentation.
type preset struct {
	ID            string   `json:"id"`
	Title         string   `json:"title"`
	Endpoint      string   `json:"endpoint"`
	Model         string   `json:"model"`
	Models        []string `json:"models"`
	Documentation string   `json:"documentation"`
}

// streamEndpoint is one of Doubao's streaming endpoints, all of which voice_input.asr_endpoint may hold.
type streamEndpoint struct {
	ID       string `json:"id"`
	Label    string `json:"label"`
	Title    string `json:"title"`
	Endpoint string `json:"endpoint"`
}

// catalog is voice_provider_catalog's value: the public recognition and polish services in the order the page lists them, without the platform's own system and local recognizers, which the page adds by capability.
type catalog struct {
	ASR                   []preset         `json:"asr"`
	Polish                []preset         `json:"polish"`
	DoubaoStreamEndpoints []streamEndpoint `json:"doubao_stream_endpoints"`
}

// asr is the recognition service id, with ok false for system, local and unknown ids.
func (c catalog) asr(id string) (preset, bool) { return find(c.ASR, id) }

// polish is the polish service id.
func (c catalog) polish(id string) (preset, bool) { return find(c.Polish, id) }

func find(list []preset, id string) (preset, bool) {
	for _, p := range list {
		if p.ID == id {
			return p, true
		}
	}
	return preset{}, false
}

// isService reports whether a recognition provider is a network service with credentials (isAsrServiceProvider): one of the catalog's, not system or local.
func (c catalog) isService(provider string) bool {
	_, ok := c.asr(provider)
	return ok
}

// asrEndpoint is the shipped endpoint of a recognition provider, "" for system, local and unknown ones.
func (c catalog) asrEndpoint(provider string) string {
	p, _ := c.asr(provider)
	return p.Endpoint
}

// doubaoEndpointID is the stream endpoint preset an address is, customEndpoint when it is none of them.
func (c catalog) doubaoEndpointID(endpoint string) string {
	for _, e := range c.DoubaoStreamEndpoints {
		if e.Endpoint == endpoint {
			return e.ID
		}
	}
	return customEndpoint
}

// doubaoEndpoint is the address of a stream endpoint preset, with ok false for an unknown id.
func (c catalog) doubaoEndpoint(id string) (string, bool) {
	for _, e := range c.DoubaoStreamEndpoints {
		if e.ID == id {
			return e.Endpoint, true
		}
	}
	return "", false
}

// customEndpoint is the 自定义地址 choice of the Doubao endpoint select.
const customEndpoint = "custom"

// language is one entry of client-providers' voice language catalog (voice-language-catalog.json, exported by export_voice_language_catalog): the value and title a provider recognizer, the platform's system recognizer and the phones' four named choices use.
type language struct {
	ID            string `json:"id"`
	ProviderValue string `json:"provider_value"`
	ProviderTitle string `json:"provider_title"`
	SystemValue   string `json:"system_value"`
	SystemTitle   string `json:"system_title"`
	MobileValue   string `json:"mobile_value"`
	MobileTitle   string `json:"mobile_title"`
}

//go:embed data/languages.json
var languagesJSON []byte

// languages is the voice language catalog; a copy of packages/ui's, which a test keeps equal.
var languages = mustDecode[[]language](languagesJSON)

// languageChoice is one suggestion of the 识别语言 field.
type languageChoice struct{ Value, Label string }

// languageChoices are the codes the 识别语言 field suggests (VoiceLanguageOptions): locale identifiers such as zh-CN for the system recognizer, the short forms for every other.
func languageChoices(systemVoice bool) []languageChoice {
	var out []languageChoice
	for _, l := range languages {
		if systemVoice && l.SystemValue != "" {
			out = append(out, languageChoice{l.SystemValue, l.SystemTitle})
		} else if !systemVoice && l.ProviderValue != "" {
			out = append(out, languageChoice{l.ProviderValue, l.ProviderTitle})
		}
	}
	return out
}

// polishPreset is one built-in polish prompt of client-providers' catalog (polish-prompt-catalog.json, exported by export_polish_prompt_catalog).
type polishPreset struct {
	ID     string `json:"id"`
	Title  string `json:"title"`
	Prompt string `json:"prompt"`
}

//go:embed data/polish_prompts.json
var polishPromptsJSON []byte

// polishPresets are the built-in polish prompts; a copy of packages/ui's, which a test keeps equal.
var polishPresets = mustDecode[[]polishPreset](polishPromptsJSON)

// polishCustomSlots are the three prompts the user writes, stored as polish_prompt_<slot>.
var polishCustomSlots = []string{"custom_1", "custom_2", "custom_3"}

// defaultPolishPrompt is the preset an empty polish_prompt_id selects.
const defaultPolishPrompt = "cleanup"

func isCustomSlot(id string) bool {
	for _, s := range polishCustomSlots {
		if s == id {
			return true
		}
	}
	return false
}

// presetPrompt is the prompt of a built-in preset, "" for a custom slot or an unknown id.
func presetPrompt(id string) string {
	for _, p := range polishPresets {
		if p.ID == id {
			return p.Prompt
		}
	}
	return ""
}

// holdKey is one press-and-hold recording chord of the shared hold key catalog (voice-hold-key-catalog.ts, exported by export_voice_hold_key_catalog): its preference, its names on macOS, the desktops and elsewhere, and whether it is on when the document has no value.
type holdKey struct {
	Key                                     string
	MacOSLabel, DesktopLabel, OtherLabel    string
	MacOSAction, DesktopAction, OtherAction string
	Fallback                                bool
}

// holdKeys are the hold key catalog; a test keeps them equal to packages/ui's.
var holdKeys = []holdKey{
	{Key: "hotkey_ralt", MacOSLabel: "右 Option", DesktopLabel: "右 Alt", OtherLabel: "右 Alt",
		MacOSAction: "按住右 Option 录音", DesktopAction: "长按右 Alt 录音", OtherAction: "右 Alt 切换语音", Fallback: true},
	{Key: "hotkey_rctrl_ralt", MacOSLabel: "右 Control+右 Option", DesktopLabel: "右 Ctrl+右 Alt", OtherLabel: "Ctrl+右 Alt",
		MacOSAction: "按住右 Control+右 Option 录音", DesktopAction: "长按右 Ctrl+右 Alt 录音", OtherAction: "Ctrl+右 Alt 切换语音"},
	{Key: "hotkey_ctrl_win", MacOSLabel: "Control+Command", DesktopLabel: "Ctrl+Win", OtherLabel: "Ctrl+Win",
		MacOSAction: "按住 Control+Command 录音", DesktopAction: "长按 Ctrl+Win 录音", OtherAction: "Ctrl+Win 切换语音"},
}

func mustDecode[T any](data []byte) T {
	var v T
	if err := json.Unmarshal(data, &v); err != nil {
		panic("voice: embedded catalog: " + err.Error())
	}
	return v
}
