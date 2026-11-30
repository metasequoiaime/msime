//go:build bridge

package voice_test

// The voice page against the real Rust core through crates/host-bridge (see internal/rust/bridge_test.go for how to build it): the methods are described as the page calls them, a service switch clears or keeps fields exactly as client-providers computes it, the endpoint check is the core's, the model store is where the Tauri settings keep it, and macOS lists its capture devices. HOME points at a temporary directory for the bridge, so the model root is never the user's own.

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"

	"msime/settings-nsgo/internal/caps"
	"msime/settings-nsgo/internal/hostenv"
	"msime/settings-nsgo/internal/pages/voice"
	"msime/settings-nsgo/internal/platform"
	"msime/settings-nsgo/internal/prefs"
	"msime/settings-nsgo/internal/rust"
	"msime/settings-nsgo/internal/shell"
)

type bridged struct {
	t     *testing.T
	app   *nsgotest.App
	tr    rust.Transport
	dir   string
	home  string
	store *prefs.Store
}

// call calls method on the bridge and decodes the envelope's value into out.
func (b *bridged) call(method string, params, out any) error {
	b.t.Helper()
	raw, err := json.Marshal(params)
	if err != nil {
		b.t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	reply, err := b.tr.Call(ctx, method, raw)
	if err != nil {
		b.t.Fatal(err)
	}
	var env struct {
		OK    bool            `json:"ok"`
		Error string          `json:"error"`
		Value json.RawMessage `json:"value"`
	}
	if err := json.Unmarshal(reply, &env); err != nil {
		b.t.Fatal(err)
	}
	if !env.OK {
		return &rust.Error{Code: env.Error}
	}
	if out != nil {
		return json.Unmarshal(env.Value, out)
	}
	return nil
}

// seed writes voice to the temporary preferences before the page opens.
func (b *bridged) seed(voiceInput map[string]any) {
	b.t.Helper()
	var snap map[string]any
	if err := b.call("load_preferences", b.dir, &snap); err != nil {
		b.t.Fatal(err)
	}
	preferences, _ := snap["preferences"].(map[string]any)
	vi, _ := preferences["voice_input"].(map[string]any)
	if vi == nil {
		vi = map[string]any{}
	}
	for k, v := range voiceInput {
		vi[k] = v
	}
	preferences["voice_input"] = vi
	if err := b.call("settings.save_preferences", map[string]any{"directory": b.dir, "expected_revision": snap["revision"], "snapshot": snap}, nil); err != nil {
		b.t.Fatal(err)
	}
}

// file is voice_input.key on disk.
func (b *bridged) file(key string) any {
	b.t.Helper()
	var snap struct {
		Preferences struct {
			VoiceInput map[string]any `json:"voice_input"`
		} `json:"preferences"`
	}
	if err := b.call("load_preferences", b.dir, &snap); err != nil {
		b.t.Fatal(err)
	}
	return snap.Preferences.VoiceInput[key]
}

func (b *bridged) until(cond func() bool) {
	b.t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for {
		b.app.Settle()
		if cond() {
			return
		}
		if time.Now().After(deadline) {
			b.t.Fatalf("the condition did not hold\n%s", strings.Join(b.app.Texts(), " | "))
		}
		time.Sleep(50 * time.Millisecond)
	}
}

func openBridge(t *testing.T) *bridged {
	t.Helper()
	p := os.Getenv(hostenv.EnvBridge)
	if p == "" || !filepath.IsAbs(p) {
		t.Fatalf("%s must be the absolute path of msime-host-bridge", hostenv.EnvBridge)
	}
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_DATA_HOME", filepath.Join(home, "data"))
	t.Setenv("APPDATA", filepath.Join(home, "AppData"))
	tr, err := rust.OpenBridge(p)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = tr.Close() })
	return &bridged{t: t, tr: tr, dir: t.TempDir(), home: home}
}

func (b *bridged) show(platformName string, host map[string]any) {
	t := b.t
	raw := map[string]json.RawMessage{}
	for k, v := range host {
		j, _ := json.Marshal(v)
		raw[k] = j
	}
	sh := &recorder{can: map[platform.Capability]bool{}}
	b.app = nsgotest.Start(t, func(cx *core.Scope) core.Node {
		client, err := rust.NewClient(context.Background(), b.tr, rust.Options{Graph: cx, PollWait: 200 * time.Millisecond})
		if err != nil {
			t.Fatal(err)
		}
		cx.Cleanup(func() { _ = client.Close() })
		b.store = prefs.Open(cx, client, b.dir)
		shell.Provide(cx, shell.Deps{
			Env: hostenv.Env{Platform: platformName, Mobile: hostenv.IsMobile(platformName)}, Paths: hostenv.Paths{PreferencesDirectory: b.dir},
			Client: client, Prefs: b.store, Shell: sh,
			Caps: caps.Caps{Platform: platformName, Mobile: hostenv.IsMobile(platformName), Host: raw, Shell: sh},
		})
		return core.View{Style: core.Style{Padding: core.All(16), Gap: 12}, Children: []core.Node{prefs.StatusBanner(cx, b.store), voice.New(cx)}}
	}, nsgotest.Environment(core.Environment{Locale: "zh-Hans", Idiom: core.IdiomDesktop}), nsgotest.Size(900, 4000))
	b.until(func() bool { return b.store.State() == prefs.Ready })
}

func (b *bridged) choose(selectID, label string) {
	b.t.Helper()
	b.until(func() bool { return b.app.Exists(selectID) })
	b.app.Press(selectID)
	b.app.Press("role:option " + label)
}

// title is a recognition service's title in the real catalog.
func (b *bridged) title(id string) string {
	b.t.Helper()
	var c struct {
		ASR []struct {
			ID    string `json:"id"`
			Title string `json:"title"`
		} `json:"asr"`
	}
	if err := b.call(voice.MethodCatalog, nil, &c); err != nil {
		b.t.Fatal(err)
	}
	for _, p := range c.ASR {
		if p.ID == id {
			return p.Title
		}
	}
	b.t.Fatalf("no %s in the catalog", id)
	return ""
}

func TestBridgeTheVoiceMethodsAreDescribedAsThePageCallsThem(t *testing.T) {
	b := openBridge(t)
	var d rust.Describe
	if err := b.call("dispatch.describe", nil, &d); err != nil {
		t.Fatal(err)
	}
	request := []rust.Arg{{Name: "request", Enc: rust.EncJSON}}
	specs := []rust.Spec{
		{Name: voice.MethodCatalog, Job: rust.JobNever},
		{Name: voice.MethodProviderUpdate, Args: request, Job: rust.JobNever},
		{Name: voice.MethodEndpointIssue, Args: []rust.Arg{{Name: "endpoint", Enc: rust.EncText}, {Name: "websocket", Enc: rust.EncBool}}},
		{Name: voice.MethodCredentialIssue, Args: []rust.Arg{{Name: "provider", Enc: rust.EncText}, {Name: "value", Enc: rust.EncText}}},
		{Name: voice.MethodModelSettingCheck, Args: request},
		{Name: voice.MethodTestCredential, Args: request, Job: rust.JobAllowed},
		{Name: voice.MethodLocalModels, Args: request},
		{Name: voice.MethodModelInstall, Args: request, Job: rust.JobRequired},
		{Name: voice.MethodModelRemove, Args: request},
		{Name: voice.MethodHotwords, Args: request},
		{Name: voice.MethodModelRoot},
		{Name: "check_toggle_hotkey", Args: request},
		{Name: "toggle_hotkey_chords", Args: request},
	}
	if hostenvPlatform() != hostenv.PlatformWindows {
		specs = append(specs, rust.Spec{Name: voice.MethodDesktopDevices})
	} else {
		specs = append(specs, rust.Spec{Name: voice.MethodWindowsDevices})
	}
	if err := rust.CheckMethods(d, specs...); err != nil {
		t.Fatal(err)
	}
	var install rust.Method
	for _, m := range d.Methods {
		if m.Name == voice.MethodModelInstall {
			install = m
		}
	}
	if c := string(install.Cancel); c == "" || c == "null" {
		t.Errorf("voice_local_model_install has no cancel: %+v", install)
	}
}

func TestBridgeASwitchKeepsACustomEndpointOnDesktops(t *testing.T) {
	b := openBridge(t)
	b.seed(map[string]any{"asr_provider": "openai", "asr_endpoint": "https://proxy.example/v1", "asr_token": "sk-1"})
	b.show(hostenvPlatform(), map[string]any{"voice_provider_settings": true, "panel_windows": true})
	b.choose("asr-provider-select", b.title("doubao"))
	b.until(func() bool { return b.file("asr_provider") == "doubao" })
	if got := b.file("asr_endpoint"); got != "https://proxy.example/v1" {
		t.Errorf("asr_endpoint = %v, want the custom one kept", got)
	}
	if b.file("asr_token") != "" {
		t.Errorf("Doubao took OpenAI's token: %v", b.file("asr_token"))
	}
	tokens, _ := b.file("asr_tokens").(map[string]any)
	if tokens["openai"] != "sk-1" {
		t.Errorf("OpenAI's token is not in its slot: %v", tokens)
	}
}

func TestBridgeASwitchClearsTheEndpointOnAndroid(t *testing.T) {
	b := openBridge(t)
	b.seed(map[string]any{"asr_provider": "openai", "asr_endpoint": "https://proxy.example/v1", "asr_model": "whisper-1"})
	b.show(hostenv.PlatformAndroid, map[string]any{"voice_provider_settings": true})
	b.choose("asr-provider-select", b.title("doubao"))
	b.until(func() bool { return b.file("asr_provider") == "doubao" })
	if b.file("asr_endpoint") != "" || b.file("asr_model") != "" {
		t.Errorf("Android kept endpoint %v and model %v", b.file("asr_endpoint"), b.file("asr_model"))
	}
}

func TestBridgeTheCoreRefusesAnHTTPEndpoint(t *testing.T) {
	b := openBridge(t)
	// 空地址使用服务默认值，因此「更多选项」初始折叠；Linux 的地址在独立服务凭据编辑器里。
	b.seed(map[string]any{"asr_provider": "openai", "asr_endpoint": ""})
	b.show(hostenvPlatform(), map[string]any{"voice_provider_settings": true, "panel_windows": true})
	// 页面先显示，服务清单稍后返回；等选框显示实际服务名称后再打开配置。
	openai := b.title("openai")
	b.until(func() bool { return b.app.Exists("asr-provider-select >> text:" + openai) })
	b.app.Press("service-config-open")
	b.until(func() bool { return b.app.Exists("label:更多选项") })
	b.app.Press("label:更多选项")
	endpointID := "asr-endpoint"
	var savedCredentials json.RawMessage
	if hostenvPlatform() == hostenv.PlatformLinux {
		endpointID = "credential-asr-endpoint"
		if err := b.call(voice.MethodCredentialStatus, nil, &savedCredentials); err != nil {
			t.Fatal(err)
		}
	}
	b.until(func() bool { return b.app.Exists(endpointID + "-input") })
	b.app.Type(endpointID+"-input", "http://proxy.example\n")
	b.until(func() bool { return b.app.Exists(endpointID + "-problem") })
	if got := b.app.Find(endpointID + "-problem").Text; !strings.Contains(got, "https://") {
		t.Errorf("problem %q", got)
	}
	if b.file("asr_endpoint") != "" && b.file("asr_endpoint") != nil {
		t.Errorf("the refused endpoint reached the file: %v", b.file("asr_endpoint"))
	}
	if savedCredentials != nil {
		var after json.RawMessage
		if err := b.call(voice.MethodCredentialStatus, nil, &after); err != nil {
			t.Fatal(err)
		}
		if string(after) != string(savedCredentials) {
			t.Error("被拒绝的地址改变了 Linux 服务凭据")
		}
	}
}

func TestBridgeTheModelStoreIsTheTauriSettingsOne(t *testing.T) {
	b := openBridge(t)
	var root struct {
		Root string `json:"root"`
	}
	if err := b.call(voice.MethodModelRoot, nil, &root); err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(root.Root, b.home) || filepath.Base(root.Root) != "voice-models" {
		t.Fatalf("root %q outside the test's HOME %q", root.Root, b.home)
	}
	var list struct {
		Models []struct {
			ID string `json:"id"`
		} `json:"models"`
	}
	if err := b.call(voice.MethodLocalModels, map[string]string{"root": root.Root}, &list); err != nil || len(list.Models) == 0 {
		t.Fatalf("models %v, %v", list, err)
	}
	b.show(hostenvPlatform(), map[string]any{"voice_provider_settings": true, "panel_windows": true})
	b.app.Press("service-config-open")
	b.until(func() bool { return b.app.Exists("model-" + list.Models[0].ID + "-install") })
}

func TestBridgeCaptureDevicesAreListedOnMacOS(t *testing.T) {
	if hostenvPlatform() != hostenv.PlatformMacOS {
		t.Skip("macOS lists CoreAudio devices")
	}
	b := openBridge(t)
	var devices []struct {
		Backend string `json:"backend"`
		ID      string `json:"id"`
	}
	if err := b.call(voice.MethodDesktopDevices, nil, &devices); err != nil {
		t.Fatal(err)
	}
	for _, d := range devices {
		if d.Backend != "macos" || d.ID == "" {
			t.Errorf("device %+v", d)
		}
	}
	b.show(hostenv.PlatformMacOS, map[string]any{"voice_capture_devices": true, "voice_capture_backends": false, "panel_windows": true})
	b.app.Press("voice-tab-recording")
	b.until(func() bool { return b.app.Exists("microphone-select") && b.app.Enabled("microphone-select") })
	b.app.Press("microphone-select")
	b.until(func() bool { return len(b.app.Query("role:option")) == len(devices)+1 })
}

// hostenvPlatform is the desktop platform the bridge was built for.
func hostenvPlatform() string {
	switch runtime.GOOS {
	case "darwin":
		return hostenv.PlatformMacOS
	case "windows":
		return hostenv.PlatformWindows
	}
	return hostenv.PlatformLinux
}
