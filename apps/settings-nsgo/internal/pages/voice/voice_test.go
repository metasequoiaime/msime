package voice_test

import (
	"context"
	"encoding/json"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/nsgotest"

	"msime/settings-nsgo/internal/hostenv"
	"msime/settings-nsgo/internal/pages/voice"
	"msime/settings-nsgo/internal/platform"
	"msime/settings-nsgo/internal/rust"
	"msime/settings-nsgo/internal/rust/rusttest"
)

const wait = 5 * time.Second

func decode(t *testing.T, raw json.RawMessage) map[string]any {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal(raw, &m); err != nil {
		t.Fatalf("%s: %v", raw, err)
	}
	return m
}

// shownText is the text of the view id, "" while none shows, for conditions on a line that appears once work ends.
func shownText(app *nsgotest.App, id string) string {
	if !app.Exists(id) {
		return ""
	}
	return app.Find(id).Text
}

func TestSwitchingTheServiceWritesTheCoresPatchInOneSave(t *testing.T) {
	f := start(t, options{platform: hostenv.PlatformMacOS, doc: map[string]any{"voice_input": map[string]any{
		"asr_provider": "system", "asr_tokens": map[string]any{"openai": "sk-old"}, "asr_endpoint": "", "language": "zh-CN"}}})
	f.update = func(json.RawMessage) any {
		return map[string]any{"provider": "openai", "token": "sk-old", "tokens": map[string]string{},
			"endpoint": "https://api.openai.com/v1/audio/transcriptions", "model": "whisper-1"}
	}
	f.choose("asr-provider-select", "OpenAI")
	f.waitPref("voice_input.asr_provider", "openai")
	if got := f.prefs.Get("voice_input.asr_endpoint"); got != "https://api.openai.com/v1/audio/transcriptions" {
		t.Errorf("asr_endpoint = %v", got)
	}
	if f.prefs.Get("voice_input.asr_model") != "whisper-1" || f.prefs.Get("voice_input.asr_token") != "sk-old" ||
		!equal(f.prefs.Get("voice_input.asr_tokens"), map[string]any{}) {
		t.Errorf("patch not applied: %v", f.prefs.Get("voice_input"))
	}
	updates := f.calls(&f.updates)
	if len(updates) != 1 {
		t.Fatalf("%d provider updates", len(updates))
	}
	req := decode(t, updates[0])
	current := req["current"].(map[string]any)
	if req["service"] != "voice.asr" || req["provider"] != "openai" || req["field_policy"] != "fill_defaults" ||
		current["provider"] != "system" || current["tokens"].(map[string]any)["openai"] != "sk-old" {
		t.Errorf("request %s", updates[0])
	}
	if n := len(f.core.CallsTo("settings.save_preferences")); n != 1 {
		t.Errorf("%d saves, want the switch in one", n)
	}
}

func TestAndroidClearsTheEndpointAndModelAsItsNativePageDoes(t *testing.T) {
	f := start(t, options{platform: hostenv.PlatformAndroid, doc: map[string]any{"voice_input": map[string]any{
		"asr_provider": "openai", "asr_endpoint": "https://proxy.example/v1", "asr_model": "my-model", "asr_token": "sk-1"}}})
	f.update = func(json.RawMessage) any {
		return map[string]any{"provider": "doubao", "token": "", "tokens": map[string]string{"openai": "sk-1"}, "endpoint": "", "model": ""}
	}
	f.choose("asr-provider-select", "豆包语音")
	f.waitPref("voice_input.asr_provider", "doubao")
	req := decode(t, f.calls(&f.updates)[0])
	if req["field_policy"] != "clear" {
		t.Errorf("field_policy = %v", req["field_policy"])
	}
	if f.prefs.Get("voice_input.asr_endpoint") != "" || f.prefs.Get("voice_input.asr_model") != "" || f.prefs.Get("voice_input.asr_token") != "" ||
		!equal(f.prefs.Get("voice_input.asr_tokens"), map[string]any{"openai": "sk-1"}) {
		t.Errorf("fields after the switch: %v", f.prefs.Get("voice_input"))
	}
}

func TestTheSystemRecognizerTakesALocaleAndLinuxDropsDoubaoIds(t *testing.T) {
	f := start(t, options{platform: hostenv.PlatformMacOS, doc: map[string]any{"voice_input": map[string]any{"asr_provider": "openai", "language": "auto"}}})
	f.choose("asr-provider-select", "macOS 系统识别")
	f.waitPref("voice_input.asr_provider", "system")
	if got := f.prefs.Get("voice_input.language"); got != "zh-CN" {
		t.Errorf("language = %v, want zh-CN", got)
	}

	l := start(t, options{platform: hostenv.PlatformLinux, doc: map[string]any{"voice_input": map[string]any{
		"asr_provider": "doubao", "asr_resource_id": "volc.custom", "doubao_boosting_table_id": "table"}}})
	l.choose("asr-provider-select", "OpenAI")
	l.waitPref("voice_input.asr_provider", "openai")
	if l.prefs.Get("voice_input.asr_resource_id") != "" || l.prefs.Get("voice_input.doubao_boosting_table_id") != "" {
		t.Errorf("Linux kept Doubao's ids: %v", l.prefs.Get("voice_input"))
	}
}

func TestAFailedSwitchSaysWhyAndKeepsTheService(t *testing.T) {
	f := start(t, options{platform: hostenv.PlatformMacOS, doc: map[string]any{"voice_input": map[string]any{"asr_provider": "system"}}})
	f.update = func(json.RawMessage) any {
		return map[string]any{"provider": "doubao", "token": "", "tokens": map[string]string{}}
	}
	f.choose("asr-provider-select", "OpenAI")
	f.app.WaitFor("asr-provider-problem", wait)
	if f.prefs.Get("voice_input.asr_provider") != "system" || len(f.core.CallsTo("settings.save_preferences")) != 0 {
		t.Errorf("a mismatched answer was saved: %v", f.prefs.Get("voice_input"))
	}
}

func TestModelDownloadsCanBeCancelled(t *testing.T) {
	f := start(t, options{platform: hostenv.PlatformMacOS, doc: map[string]any{"voice_input": map[string]any{"asr_model_mirror": "https://mirror.example"}}})
	if got := f.app.Find("service-config-status").Text; got != "未选模型" {
		t.Errorf("service state %q", got)
	}
	f.openService()
	f.app.WaitFor("model-sense-install", wait)
	f.app.Press("model-sense-install")
	f.app.WaitUntil(wait, func() bool { return strings.HasPrefix(f.app.Find("model-sense-status").Text, "25%") })
	if !strings.Contains(f.app.Find("model-sense-status").Text, "下载中") {
		t.Errorf("status %q lacks the stage", f.app.Find("model-sense-status").Text)
	}
	req := decode(t, f.calls(&f.installs)[0])
	if req["root"] != root || req["id"] != "sense" || req["mirror"] != "https://mirror.example" || req["files"] != nil {
		t.Errorf("install request %v", req)
	}
	f.app.Press("model-sense-cancel")
	f.app.WaitUntil(wait, func() bool { return shownText(f.app, "models-status") == "已取消下载「SenseVoice」。" })
	f.app.WaitFor("model-sense-install", wait)
	if got := f.prefs.Get("voice_input.asr_model_path"); got != nil {
		t.Errorf("a cancelled download chose %v", got)
	}
}

func TestAFirstDownloadedModelIsUsed(t *testing.T) {
	f := start(t, options{platform: hostenv.PlatformMacOS})
	f.openService()
	f.app.WaitFor("model-sense-install", wait)
	f.app.Press("model-sense-install")
	f.app.WaitFor("model-sense-cancel", wait)
	close(f.release)
	f.waitPref("voice_input.asr_model_path", root+"/sense")
	f.app.WaitUntil(wait, func() bool { return shownText(f.app, "models-status") == "「SenseVoice」已下载。" })
	f.app.WaitUntil(wait, func() bool { return strings.Contains(f.app.Find("model-sense-status").Text, "正在使用") })
	// The status follows the saved path at once; the 使用 button comes with the list read again after the download.
	f.app.WaitFor("model-sense-use", wait)
	if f.app.Enabled("model-sense-use") {
		t.Error("the model in use can be chosen again")
	}
}

func TestImportInstallsFromThePickedFiles(t *testing.T) {
	f := start(t, options{platform: hostenv.PlatformMacOS})
	f.mu.Lock()
	f.picked = []string{"/Users/someone/Downloads/renamed.bin"}
	f.mu.Unlock()
	f.openService()
	f.app.WaitFor("model-sense-import", wait)
	f.app.Press("model-sense-import")
	f.app.WaitUntil(wait, func() bool { return len(f.calls(&f.installs)) == 1 })
	req := decode(t, f.calls(&f.installs)[0])
	files, _ := req["files"].([]any)
	if len(files) != 1 || files[0] != "/Users/someone/Downloads/renamed.bin" || req["mirror"] != nil {
		t.Errorf("import request %v", req)
	}
	f.app.WaitUntil(wait, func() bool { return strings.Contains(f.app.Find("model-sense-status").Text, "导入中") })
	f.app.Press("model-sense-cancel")
	f.app.WaitUntil(wait, func() bool { return shownText(f.app, "models-status") == "已取消导入「SenseVoice」。" })
}

// startGate holds job.start until hold is closed, so a press lands before the job is known.
type startGate struct {
	*rusttest.Core
	hold chan struct{}
}

func (g startGate) Call(ctx context.Context, method string, params []byte) ([]byte, error) {
	if method == "job.start" {
		<-g.hold
	}
	return g.Core.Call(ctx, method, params)
}

// 取消 shows as soon as the import is asked for, before job.start answers; a press then still cancels the import once it is known.
func TestCancellingAnImportBeforeItStartedStillStopsIt(t *testing.T) {
	hold := make(chan struct{})
	release := sync.OnceFunc(func() { close(hold) })
	f := start(t, options{platform: hostenv.PlatformMacOS, transport: func(c *rusttest.Core) rust.Transport { return startGate{Core: c, hold: hold} }})
	t.Cleanup(release)
	f.mu.Lock()
	f.picked = []string{"/Users/someone/Downloads/renamed.bin"}
	f.mu.Unlock()
	f.openService()
	f.app.WaitFor("model-sense-import", wait)
	f.app.Press("model-sense-import")
	f.app.WaitUntil(wait, func() bool { return strings.Contains(f.app.Find("model-sense-status").Text, "导入中") })
	f.app.Press("model-sense-cancel")
	release()
	f.app.WaitUntil(wait, func() bool { return shownText(f.app, "models-status") == "已取消导入「SenseVoice」。" })
}

func TestRemovingTheModelInUseAsksAndClearsIt(t *testing.T) {
	f := start(t, options{platform: hostenv.PlatformMacOS, doc: map[string]any{"voice_input": map[string]any{"asr_model_path": root + "/sense/"}}, installed: true})
	f.openService()
	f.app.WaitFor("model-sense-remove", wait)
	f.app.Press("model-sense-remove")
	alerts := f.app.Alerts()
	if len(alerts) != 1 || !strings.Contains(alerts[0].Message, "正在使用") {
		t.Fatalf("alerts %v", alerts)
	}
	f.app.Answer(1)
	f.waitPref("voice_input.asr_model_path", "")
	f.mu.Lock()
	removes := f.removes
	f.mu.Unlock()
	if removes != 1 {
		t.Errorf("%d removals", removes)
	}
}

func TestCaptureDevicesAreListedOnMacOS(t *testing.T) {
	f := start(t, options{platform: hostenv.PlatformMacOS})
	f.devices = []map[string]string{{"backend": "macos", "id": "uid-usb", "label": "USB 麦克风"}, {"backend": "macos", "id": "uid-built-in", "label": "内建麦克风"}}
	f.app.Press("voice-tab-recording")
	f.waitEnabled("microphone-select")
	f.choose("microphone-select", "USB 麦克风")
	f.waitPref("voice_input.capture_device", "uid-usb")
	if f.prefs.Get("voice_input.capture_backend") != "macos" {
		t.Errorf("backend %v", f.prefs.Get("voice_input.capture_backend"))
	}
	f.choose("microphone-select", "系统默认设备")
	f.waitPref("voice_input.capture_device", "")
	if f.prefs.Get("voice_input.capture_backend") != "" {
		t.Errorf("backend %v after the default", f.prefs.Get("voice_input.capture_backend"))
	}
	if n := len(f.core.CallsTo("desktop.voice_capture_devices")); n < 1 {
		t.Errorf("devices read %d times", n)
	}
}

// The microphone list opens only once the devices are read: their answer builds the select again, which closed a list opened before it.
func TestTheMicrophoneOpensOnceTheDevicesAreRead(t *testing.T) {
	read := make(chan struct{})
	f := start(t, options{platform: hostenv.PlatformMacOS, core: func(c *rusttest.Core) {
		c.Handle(rust.Method{Name: voice.MethodDesktopDevices, Shape: "void", Ret: "envelope"}, func(json.RawMessage) (any, error) {
			<-read
			return []map[string]string{{"backend": "macos", "id": "uid-usb", "label": "USB 麦克风"}}, nil
		})
	}})
	f.app.Press("voice-tab-recording")
	f.app.WaitUntil(wait, func() bool { return len(f.core.CallsTo(voice.MethodDesktopDevices)) == 1 })
	if f.app.Enabled("microphone-select") {
		t.Error("the microphone list opens before the devices are read")
	}
	close(read)
	f.waitEnabled("microphone-select")
	f.app.Press("microphone-select")
	if got := len(f.app.Query("role:option")); got != 2 {
		t.Errorf("%d options, want the default and the device", got)
	}
}

func TestAnotherPlatformsBackendReadsAsTheIgnoredDefault(t *testing.T) {
	f := start(t, options{platform: hostenv.PlatformMacOS, doc: map[string]any{"voice_input": map[string]any{"capture_backend": "pulse", "capture_device": "alsa_input.usb"}}})
	f.app.Press("voice-tab-recording")
	f.app.WaitFor("text:系统默认设备（已忽略其他平台的录音设置）", wait)
	if len(f.core.CallsTo("settings.save_preferences")) != 0 {
		t.Error("opening the tab rewrote the foreign backend")
	}
}

func TestLinuxChoosesTheBackendAndReadsDevicesOnRequest(t *testing.T) {
	f := start(t, options{platform: hostenv.PlatformLinux, doc: map[string]any{"voice_input": map[string]any{"capture_backend": "pipewire", "capture_device": "old"}}})
	f.devices = []map[string]string{{"backend": "pulse", "id": "alsa_input.usb", "label": "USB"}}
	f.app.Press("voice-tab-recording")
	f.app.WaitFor("capture-backend-select", wait)
	if len(f.core.CallsTo("desktop.voice_capture_devices")) != 0 {
		t.Error("Linux read the devices before the user asked")
	}
	f.choose("capture-backend-select", "ALSA")
	f.waitPref("voice_input.capture_backend", "alsa")
	if f.prefs.Get("voice_input.capture_device") != "" {
		t.Error("a backend change kept the device")
	}
	f.app.Press("devices-refresh-button")
	f.app.WaitUntil(wait, func() bool {
		return shownText(f.app, "devices-refresh-status") == "选择设备后从下一次录音生效"
	})
	f.choose("devices-available-select", "USB (pulse)")
	f.waitPref("voice_input.capture_device", "alsa_input.usb")
	if f.prefs.Get("voice_input.capture_backend") != "pulse" {
		t.Errorf("backend %v", f.prefs.Get("voice_input.capture_backend"))
	}
}

func TestARefusedEndpointStaysInTheFieldWithWhy(t *testing.T) {
	f := start(t, options{platform: hostenv.PlatformWindows, doc: map[string]any{"voice_input": map[string]any{"asr_provider": "openai"}}})
	f.openService()
	f.app.Press("label:更多选项")
	f.app.WaitFor("asr-endpoint-input", wait)
	f.app.Type("asr-endpoint-input", "http://proxy.example\n")
	f.app.WaitFor("asr-endpoint-problem", wait)
	if got := f.app.Find("asr-endpoint-problem").Text; got != "接口地址要以 https:// 开头，且不能带用户名或密码" {
		t.Errorf("problem %q", got)
	}
	if len(f.core.CallsTo("settings.save_preferences")) != 0 {
		t.Fatal("a refused endpoint was saved")
	}
	f.app.Clear("asr-endpoint-input")
	f.app.Type("asr-endpoint-input", "https://proxy.example\n")
	f.waitPref("voice_input.asr_endpoint", "https://proxy.example")
}

func TestTheRecognitionCheckRunsOnTheSavedConfiguration(t *testing.T) {
	f := start(t, options{platform: hostenv.PlatformMacOS, doc: map[string]any{"voice_input": map[string]any{"asr_provider": "openai"}}})
	if got := f.app.Find("service-config-status").Text; got != "未填写" {
		t.Errorf("service state %q", got)
	}
	f.openService()
	f.app.WaitFor("asr-test-button", wait)
	if f.app.Enabled("asr-test-button") {
		t.Fatal("the check runs without a key")
	}
	f.app.Type("asr-token-input", "sk-test\n")
	f.waitPref("voice_input.asr_token", "sk-test")
	f.app.WaitUntil(wait, func() bool { return f.app.Enabled("asr-test-button") })
	f.app.Press("asr-test-button")
	f.app.WaitUntil(wait, func() bool {
		return f.app.Exists("asr-test-status") && f.app.Find("asr-test-status").Text == "识别配置可用"
	})
	calls := f.core.CallsTo("job.start")
	var found bool
	for _, c := range calls {
		var start struct {
			Method string          `json:"method"`
			Params json.RawMessage `json:"params"`
		}
		_ = json.Unmarshal(c.Params, &start)
		if start.Method == "test_voice_credential" {
			p := decode(t, start.Params)
			found = p["preferences_directory"] == dir && p["service"] == "voice.asr"
		}
	}
	if !found {
		t.Errorf("no test_voice_credential job in %v", calls)
	}
}

func TestOneHoldChordIsChosenForAll(t *testing.T) {
	f := start(t, options{platform: hostenv.PlatformMacOS})
	f.choose("voice-hold-select", "右 Control+右 Option")
	f.waitPref("voice_input.hotkey_rctrl_ralt", true)
	if f.prefs.Get("voice_input.hotkey_ralt") != false || f.prefs.Get("voice_input.hotkey_ctrl_win") != false {
		t.Errorf("hold chords %v", f.prefs.Get("voice_input"))
	}
	f.choose("voice-hold-select", "不使用")
	f.waitPref("voice_input.hotkey_rctrl_ralt", false)
}

func TestPolishingShowsItsServiceOnceTurnedOn(t *testing.T) {
	f := start(t, options{platform: hostenv.PlatformMacOS})
	f.openService()
	if f.app.Exists("polish-provider") {
		t.Fatal("the polish service shows while polishing is off")
	}
	f.app.Press("polish-enable-switch")
	f.waitPref("voice_input.polish_text", true)
	if f.prefs.Get("voice_input.polish_enabled") != true {
		t.Error("polish_enabled was not written with polish_text")
	}
	f.app.WaitFor("polish-provider", wait)
	if v := f.app.Find("polish-prompt-text-input"); !strings.Contains(v.Text, "语音转写整理助手") || !v.Input.Readonly {
		t.Errorf("the preset prompt is not shown read-only: %q", v.Text)
	}
	f.choose("polish-prompt-select", "自定义一")
	f.waitPref("voice_input.polish_prompt_id", "custom_1")
	f.app.WaitUntil(wait, func() bool { return !f.app.Find("polish-prompt-text-input").Input.Readonly })
	if f.app.Enabled("polish-test-button") {
		t.Fatal("the polish check runs without a token")
	}
	f.app.Type("polish-token-input", "sk-polish\n")
	f.waitPref("voice_input.polish_token", "sk-polish")
	f.app.WaitUntil(wait, func() bool { return f.app.Enabled("polish-test-button") })
	f.app.Press("polish-test-button")
	f.app.WaitUntil(wait, func() bool {
		return f.app.Exists("polish-test-problem") && f.app.Find("polish-test-problem").Text == "润色服务拒绝了凭据"
	})
}

func TestThePhonePageIsOneColumnWithoutTheLocalStore(t *testing.T) {
	f := start(t, options{platform: hostenv.PlatformIOS, doc: map[string]any{"voice_input": map[string]any{"asr_provider": "openai"}}})
	f.app.WaitFor("voice-mobile", wait)
	if f.app.Exists("voice-tabs") || f.app.Exists("service-config") {
		t.Fatal("desktop navigation shows on a phone")
	}
	f.app.Find("asr-service-group")
	f.app.Find("asr-token")
	f.app.Find("voice-cue-group")
	f.app.Press("asr-provider-select")
	if !f.app.Exists("text:本地模型（当前平台不可用）") && f.app.Exists("text:本地模型（离线）") {
		t.Error("a phone without the store offers local recognition")
	}
}

func TestTheVoicePanelOpensWhereTheShellCan(t *testing.T) {
	f := start(t, options{platform: hostenv.PlatformWindows, doc: map[string]any{"voice_input": map[string]any{"asr_provider": "openai"}},
		can: []platform.Capability{platform.CanOpenPanel}})
	f.app.Press("open-panel-button")
	f.app.WaitUntil(wait, func() bool { return len(f.shell.seen(&f.shell.panels)) == 1 })
	if got := f.shell.seen(&f.shell.panels)[0]; got != "voice" {
		t.Errorf("opened %q", got)
	}
}

func TestDoubaoHidesTheLanguageOnDesktopsAndChoosesItsEndpoint(t *testing.T) {
	f := start(t, options{platform: hostenv.PlatformMacOS, doc: map[string]any{"voice_input": map[string]any{"asr_provider": "doubao", "language": "zh-CN"}}})
	if f.app.Exists("voice-language") {
		t.Error("the language shows for Doubao on macOS")
	}
	f.app.Find("voice-auto-punctuation")
	f.openService()
	f.app.Press("label:更多选项")
	f.choose("doubao-endpoint-select", "整句流式")
	f.waitPref("voice_input.asr_endpoint", "wss://openspeech.bytedance.com/api/v3/sauc/bigmodel_nostream")
	f.choose("doubao-endpoint-select", "自定义地址")
	f.app.WaitFor("doubao-endpoint-address-input", wait)
	f.choose("doubao-auth-select", "旧版 App ID + Access Token")
	f.waitPref("voice_input.doubao_auth_mode", "legacy")
	f.app.WaitFor("asr-app-key", wait)
}

func TestSavingAnEditKeepsTheFieldsMounted(t *testing.T) {
	f := start(t, options{platform: hostenv.PlatformMacOS, doc: map[string]any{"voice_input": map[string]any{"asr_provider": "openai"}}})
	f.openService()
	before := f.app.Find("asr-token-input").ID
	f.app.Type("asr-token-input", "sk-1\n")
	f.waitPref("voice_input.asr_token", "sk-1")
	f.app.WaitUntil(wait, func() bool { return !f.store.Dirty() })
	if after := f.app.Find("asr-token-input").ID; after != before {
		t.Errorf("a save rebuilt the field: %v then %v", before, after)
	}
}

func TestLinuxCredentialsGoToTheVoiceService(t *testing.T) {
	var saved []json.RawMessage
	f := start(t, options{platform: hostenv.PlatformLinux, doc: map[string]any{"voice_input": map[string]any{"asr_provider": "openai", "asr_model": "whisper-1"}}})
	status := map[string]any{"voiceAsr": []map[string]any{}, "voicePolish": []map[string]any{}, "voiceInvalid": false}
	f.core.Handle(rustMethod("linux.provider_credentials_status"), func(json.RawMessage) (any, error) { return status, nil })
	f.core.Handle(rustMethod("linux.save_voice_credential"), func(params json.RawMessage) (any, error) {
		f.mu.Lock()
		saved = append(saved, params)
		f.mu.Unlock()
		return map[string]any{"status": map[string]any{"voiceAsr": []map[string]any{{"provider": "openai", "model": "whisper-1", "endpoint": ""}}}, "serviceUpdated": true}, nil
	})
	f.core.Handle(rustMethod("linux.clear_voice_credential"), func(json.RawMessage) (any, error) {
		return map[string]any{"status": status, "serviceUpdated": true}, nil
	})
	// The credential methods register after the client described the core, so a fresh start sees them.
	g := restart(t, f)
	g.openService()
	g.app.WaitFor("credential-asr", wait)
	if g.app.Exists("asr-token") {
		t.Fatal("Linux shows the preferences token field")
	}
	if got := g.app.Find("credential-asr-status").Text; got != "尚未保存" {
		t.Errorf("status %q", got)
	}
	if g.app.Enabled("credential-asr-save") {
		t.Error("save is enabled without a token")
	}
	g.app.Type("credential-asr-token-input", "sk-linux\n")
	g.app.WaitUntil(wait, func() bool { return g.app.Enabled("credential-asr-save") })
	g.app.Press("credential-asr-save")
	g.app.WaitUntil(wait, func() bool {
		return shownText(g.app, "credential-asr-actions-status") == "凭据已保存，语音服务下次请求时生效。"
	})
	f.mu.Lock()
	req := decode(t, saved[0])
	f.mu.Unlock()
	if req["kind"] != "asr" || req["provider"] != "openai" || req["token"] != "sk-linux" || req["model"] != "whisper-1" || req["auth_mode"] != "" {
		t.Errorf("save request %v", req)
	}
	if got := g.app.Find("credential-asr-token-input").Text; got != "" {
		t.Errorf("the saved token stays in the field: %q", got)
	}
	if got := g.app.Find("credential-asr-status").Text; got != "已保存，留空则保留原凭据" {
		t.Errorf("status after saving %q", got)
	}
	if g.prefs.Get("voice_input.asr_token") != nil {
		t.Error("the token reached the preferences")
	}
}
