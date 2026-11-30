package voice

import (
	"context"
	"encoding/json"
	"strings"

	"github.com/nsgo-dev/nsgo/core"

	"msime/settings-nsgo/internal/caps"
	"msime/settings-nsgo/internal/hostenv"
	"msime/settings-nsgo/internal/platform"
	"msime/settings-nsgo/internal/prefs"
	"msime/settings-nsgo/internal/rust"
)

// The Rust methods the page calls (msime_client.h, and crates/settings-host/src/desktop_voice.rs for desktop.*).
const (
	MethodCatalog           = "voice_provider_catalog"
	MethodProviderUpdate    = "voice_provider_update"
	MethodEndpointIssue     = "voice_endpoint_issue"
	MethodCredentialIssue   = "voice_credential_issue"
	MethodModelSettingCheck = "voice_model_setting_check"
	MethodTestCredential    = "test_voice_credential"
	MethodLocalModels       = "voice_local_models"
	MethodModelInstall      = "voice_local_model_install"
	MethodModelRemove       = "voice_local_model_remove"
	MethodHotwords          = "voice_hotwords"
	MethodModelRoot         = "desktop.voice_model_root"
	MethodDesktopDevices    = "desktop.voice_capture_devices"
	MethodWindowsDevices    = "voice_capture_devices"
)

// prefix is where the voice preferences live in the shared document.
const prefix = "voice_input."

// defaults are client-core's voice input defaults for the members the page reads with one (defaultVoiceInput): a document without voice_input reads as these.
var defaults = map[string]string{
	"language":         "zh-CN",
	"asr_provider":     "local",
	"doubao_auth_mode": "api_key",
	"asr_resource_id":  "volc.seedasr.sauc.duration",
}

// page is one showing of the voice page: what the host offers, read once, and the preferences, read as they change.
type page struct {
	cx     *core.Scope
	st     *prefs.Store
	client *rust.Client
	caps   caps.Caps
	shell  platform.Shell
	env    hostenv.Env
	dir    string

	platform                       string
	macos, windows, linux, android bool
	ios, mobile                    bool
	catalog                        *core.Resource[catalog]
	models                         *models
	runtime                        *runtimePack
	creds                          *credentials
	folds                          map[string]*core.Signal[bool]
	serviceOpen                    *core.Signal[bool]
	tab                            *core.Signal[string]
}

func newPage(cx *core.Scope, st *prefs.Store) *page {
	c := caps.Use(cx)
	env := hostenv.Use(cx)
	p := &page{cx: cx, st: st, client: rust.Use(cx), caps: c, shell: platform.Use(cx), env: env, dir: st.Directory(),
		platform: c.Platform, mobile: c.Mobile}
	if p.platform == "" {
		p.platform, p.mobile = env.Platform, env.Mobile
	}
	p.macos = p.platform == hostenv.PlatformMacOS
	p.windows = p.platform == hostenv.PlatformWindows
	p.linux = p.platform == hostenv.PlatformLinux
	p.android = p.platform == hostenv.PlatformAndroid
	p.ios = p.platform == hostenv.PlatformIOS
	p.serviceOpen = core.NewSignal(cx, false)
	p.folds = map[string]*core.Signal[bool]{}
	p.tab = core.NewSignal(cx, "input")
	client := p.client
	p.catalog = core.NewResource(cx, func() (bool, bool) { return true, client != nil && client.Has(MethodCatalog) },
		func(ctx context.Context, _ bool, _ core.ResourceInfo) (catalog, error) {
			var out catalog
			err := client.Call(ctx, MethodCatalog, nil, &out)
			return out, err
		})
	p.models = newModels(cx, p)
	p.runtime = newRuntimePack(cx, p)
	return p
}

// has reports whether the connected core offers method.
func (p *page) has(method string) bool { return p.client != nil && p.client.Has(method) }

// cat is the provider catalog, empty until it is read.
func (p *page) cat() catalog {
	c, _ := p.catalog.Get()
	return c
}

// str is voice_input.key as a string, tracked, its client-core default when absent.
func (p *page) str(key string) string { return prefs.String(p.st, prefix+key, defaults[key])() }

// flag is voice_input.key as a boolean, tracked, def when absent.
func (p *page) flag(key string, def bool) bool { return prefs.Bool(p.st, prefix+key, def)() }

// tokens is a credential slot map (asr_tokens, polish_tokens): its string members only, as the shared page reads them.
func (p *page) tokens(key string) map[string]string {
	out := map[string]string{}
	if m, ok := p.st.Get(prefix + key).(map[string]any); ok {
		for k, v := range m {
			if s, ok := v.(string); ok {
				out[k] = s
			}
		}
	}
	return out
}

// set saves the voice members of patch together, as one change of the shared page's draft did.
func (p *page) set(patch map[string]any) {
	values := make(map[string]any, len(patch))
	for k, v := range patch {
		values[prefix+k] = v
	}
	p.st.SetMany(values)
}

func (p *page) setBool(key string) func(bool) { return func(v bool) { p.set(map[string]any{key: v}) } }
func (p *page) setString(key string) func(string) {
	return func(v string) { p.set(map[string]any{key: v}) }
}

// busy reports whether the preferences cannot take an edit now, tracked.
func (p *page) busy() bool { return p.st.State() != prefs.Ready }

// provider is the recognition provider.
func (p *page) provider() string { return p.str("asr_provider") }

// native reports whether the host has a system recognizer that needs no API key: macOS's Speech, Android's SpeechRecognizer and Windows' SAPI dictation.
func (p *page) native() bool { return p.macos || p.android || p.windows }

// localAvailable reports whether the local provider can run here: macOS always ships it; elsewhere it needs the model store.
func (p *page) localAvailable() bool { return p.macos || p.models != nil }

func (p *page) systemVoice() bool  { return p.native() && p.provider() == "system" }
func (p *page) localVoice() bool   { return p.localAvailable() && p.provider() == "local" }
func (p *page) serviceVoice() bool { return !p.systemVoice() && !p.localVoice() }
func (p *page) doubao() bool       { return p.provider() == "doubao" }

// authMode is Doubao's authentication mode, api_key unless the document says legacy.
func (p *page) authMode() string {
	if p.str("doubao_auth_mode") == "legacy" {
		return "legacy"
	}
	return "api_key"
}

// polishEnabled reports whether either persisted polish switch is on (isVoicePolishEnabled).
func (p *page) polishEnabled() bool {
	return p.flag("polish_text", false) || p.flag("polish_enabled", false)
}

// polishProvider is the polish service, siliconflow when none is chosen.
func (p *page) polishProvider() string {
	if v := p.str("polish_provider"); v != "" {
		return v
	}
	return "siliconflow"
}

// systemHostName names the platform's system recognizer.
func (p *page) systemHostName() string {
	switch {
	case p.android:
		return "Android"
	case p.windows:
		return "Windows"
	}
	return "macOS"
}

// Capability projections, as settings-capabilities.ts derives them from the host's report.

func (p *page) showProviderSettings() bool { return p.caps.Bool("voice_provider_settings", true) }
func (p *page) showStreamPreedit() bool    { return p.caps.Bool("voice_stream_preedit", true) }
func (p *page) showPunctuation() bool      { return p.caps.Bool("voice_punctuation", false) }
func (p *page) showCommitMode() bool       { return p.caps.Bool("voice_commit_mode", true) }
func (p *page) showSpaceLock() bool        { return p.caps.Bool("voice_space_lock_switch", true) }
func (p *page) showCueSwitches() bool      { return p.caps.Bool("voice_cue_switches", true) }
func (p *page) showBackends() bool         { return p.caps.Bool("voice_capture_backends", true) }
func (p *page) showPolish() bool           { return p.caps.Bool("ai_generation", true) }

// showHotkeys: hosts that draw desktop panels, or that report voice hotkeys of their own.
func (p *page) showHotkeys() bool {
	return p.caps.Bool("panel_windows", !p.mobile) || p.caps.Bool("voice_hotkeys", false)
}

// showCaptureDevices: not Android, the host enumerates capture devices and the core can list them here.
func (p *page) showCaptureDevices() bool {
	return !p.android && p.caps.Bool("voice_capture_devices", false) && p.deviceMethod() != ""
}

// deviceMethod is the method listing capture devices on this platform, "" where there is none.
func (p *page) deviceMethod() string {
	switch {
	case p.has(MethodDesktopDevices):
		return MethodDesktopDevices
	case p.windows && p.has(MethodWindowsDevices):
		return MethodWindowsDevices
	}
	return ""
}

// canTest reports whether the configuration checks of the saved preferences run here: the core resolves them from the preferences, which on Linux hold no credentials (the voice service keeps them and checks them itself, linuxTests).
func (p *page) canTest() bool { return !p.linux && p.has(MethodTestCredential) }

// backendOptions are the recording backends the host offers (voiceCaptureBackendOptions), by value and label; auto's label is the page's.
func (p *page) backendOptions() [][2]string {
	out := [][2]string{{"auto", ""}}
	switch {
	case p.linux:
		out = append(out, [2]string{"pulse", "PulseAudio"}, [2]string{"pipewire", "PipeWire"}, [2]string{"alsa", "ALSA"})
	case p.macos:
		out = append(out, [2]string{"macos", "CoreAudio"})
	case p.windows:
		out = append(out, [2]string{"windows", "Windows Audio"})
	}
	return out
}

// asrCredentialVisible: Linux keeps recognition credentials in its voice service, edited on this page for a network service.
func (p *page) asrCredentialVisible() bool {
	return p.linux && p.linuxCredentials() && p.cat().isService(p.provider())
}

// doubaoOptionsVisible: Doubao's recognition switches show while Doubao recognizes.
func (p *page) doubaoOptionsVisible() bool { return p.showProviderSettings() && p.doubao() }

// providerConfigVisible: the 识别服务 group has something to configure, or on Linux the voice service's check to run.
func (p *page) providerConfigVisible() bool {
	return (p.showProviderSettings() && (p.serviceVoice() || p.doubao())) || p.localVoice() || p.asrCredentialVisible() || p.linuxTests()
}

// polishVisible: the 文本润色 group shows.
func (p *page) polishVisible() bool { return p.showProviderSettings() && p.showPolish() }

// serviceStatus is what the desktop 服务配置 row says on its right (desktopVoiceServiceStatus): whether the chosen service has its key, or whether a local model is chosen; "" for the system recognizer and on Linux, whose voice service keeps its keys out of the preferences.
func (p *page) serviceStatus() string {
	if p.localVoice() {
		if p.str("asr_model_path") != "" {
			return statusModelChosen
		}
		return statusNoModel
	}
	if !p.serviceVoice() || p.linux {
		return ""
	}
	provider := p.provider()
	token := strings.TrimSpace(p.str("asr_token"))
	if token == "" {
		token = strings.TrimSpace(p.tokens("asr_tokens")[provider])
	}
	if provider != "doubao" {
		if token != "" {
			return statusFilled
		}
		return statusEmpty
	}
	appKey := strings.TrimSpace(p.str("asr_app_key"))
	legacy := p.str("doubao_auth_mode") == "legacy"
	switch {
	case token == "" && (!legacy || appKey == ""):
		return statusEmpty
	case token == "" || (legacy && appKey == ""):
		return statusIncomplete
	}
	return statusFilled
}

// The service states serviceStatus reports; the page says them through its catalog.
const (
	statusModelChosen = "model_chosen"
	statusNoModel     = "no_model"
	statusFilled      = "filled"
	statusEmpty       = "empty"
	statusIncomplete  = "incomplete"
)

// selectedHoldKey is the hold chord in force: the first of the catalog whose value, or factory default when absent, is on; "" when none is.
func (p *page) selectedHoldKey() string {
	for _, h := range holdKeys {
		if p.flag(h.Key, h.Fallback) {
			return h.Key
		}
	}
	return ""
}

// holdKeyPatch turns key on and the other hold chords off; "" turns them all off.
func holdKeyPatch(key string) map[string]any {
	patch := make(map[string]any, len(holdKeys))
	for _, h := range holdKeys {
		patch[h.Key] = h.Key == key
	}
	return patch
}

// hostOptions reads the HostOptions document the launcher handed over, nil when there is none or it does not read as a JSON object. voice_hotwords takes it as msime_client_dictionary does.
func hostOptions(path string, read func(string) ([]byte, error)) json.RawMessage {
	if path == "" {
		return nil
	}
	data, err := read(path)
	if err != nil {
		return nil
	}
	var doc map[string]json.RawMessage
	if json.Unmarshal(data, &doc) != nil || doc == nil {
		return nil
	}
	return json.RawMessage(data)
}
