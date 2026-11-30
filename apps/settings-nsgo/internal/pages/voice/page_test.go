package voice_test

import (
	"context"
	"encoding/json"
	"sync"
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
	"msime/settings-nsgo/internal/rust/rusttest"
	"msime/settings-nsgo/internal/shell"
)

func TestMain(m *testing.M) { nsgotest.Main(m) }

const (
	dir  = "/prefs"
	root = "/data/app.msime.macos/voice-models"
)

// recorder is a platform shell that records what the page asks for instead of launching anything.
type recorder struct {
	can    map[platform.Capability]bool
	mu     sync.Mutex
	panels []string
	urls   []string
}

func (r *recorder) Can(c platform.Capability) bool { return r.can[c] }
func (r *recorder) OpenPanel(_ context.Context, s string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.panels = append(r.panels, s)
	return nil
}
func (r *recorder) OpenLegacy(context.Context, string) error    { return platform.ErrUnavailable }
func (r *recorder) OpenDirectory(context.Context, string) error { return platform.ErrUnavailable }
func (r *recorder) OpenURL(_ context.Context, u string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.urls = append(r.urls, u)
	return nil
}
func (r *recorder) CallNative(context.Context, string, any) (any, error) {
	return nil, platform.ErrUnavailable
}

func (r *recorder) seen(list *[]string) []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]string(nil), *list...)
}

// catalog is a small voice_provider_catalog in the export's shape.
var catalog = map[string]any{
	"asr": []map[string]any{
		{"id": "openai", "title": "OpenAI", "endpoint": "https://api.openai.com/v1/audio/transcriptions", "model": "whisper-1",
			"models": []string{"whisper-1", "gpt-4o-transcribe"}, "documentation": "https://platform.openai.com/api-keys"},
		{"id": "doubao", "title": "豆包语音", "endpoint": "wss://openspeech.bytedance.com/api/v3/sauc/bigmodel", "model": "",
			"models": []string{}, "documentation": "https://console.volcengine.com/speech"},
	},
	"polish": []map[string]any{
		{"id": "siliconflow", "title": "硅基流动", "endpoint": "https://api.siliconflow.cn/v1/chat/completions", "model": "Qwen/Qwen3-8B",
			"models": []string{"Qwen/Qwen3-8B"}, "documentation": ""},
		{"id": "deepseek", "title": "DeepSeek", "endpoint": "https://api.deepseek.com/chat/completions", "model": "deepseek-chat",
			"models": []string{"deepseek-chat"}, "documentation": ""},
	},
	"doubao_stream_endpoints": []map[string]any{
		{"id": "bidirectional", "label": "bidirectional", "title": "双向流式", "endpoint": "wss://openspeech.bytedance.com/api/v3/sauc/bigmodel"},
		{"id": "nostream", "label": "nostream", "title": "整句流式", "endpoint": "wss://openspeech.bytedance.com/api/v3/sauc/bigmodel_nostream"},
	},
}

// models is voice_local_models' list under root.
func models(installed bool) map[string]any {
	return map[string]any{"default": "sense", "models": []map[string]any{{
		"id": "sense", "title": "SenseVoice", "description": "多语种整段识别", "languages": []string{"zh", "en"}, "streaming": false,
		"default": true, "desktop_only": false, "installed": installed, "path": root + "/sense", "installed_size": 240e6,
		"archive_size": 160e6, "memory": 500e6, "license_spdx": "Apache-2.0", "license_source": "https://example.invalid/sense",
		"license_terms": "", "license_notice": "", "hotwords": "native",
		"import_files": []map[string]any{{"name": "sense.tar.bz2", "url": "https://example.invalid/sense.tar.bz2", "size": 160e6}},
	}}}
}

type fixture struct {
	t     *testing.T
	app   *nsgotest.App
	core  *rusttest.Core
	prefs *rusttest.Preferences
	store *prefs.Store
	shell *recorder

	mu        sync.Mutex
	updates   []json.RawMessage
	update    func(json.RawMessage) any
	installed bool
	release   chan struct{}
	installs  []json.RawMessage
	removes   int
	devices   []map[string]string
	picked    []string
}

type options struct {
	platform string
	doc      map[string]any
	host     map[string]any
	can      []platform.Capability
	// installed has the store list the model installed.
	installed bool
	// hostOptions is the HostOptions path the launcher passed; core registers further methods before the page starts.
	hostOptions string
	core        func(c *rusttest.Core)
	// transport, when set, is what the client calls instead of the core itself.
	transport func(c *rusttest.Core) rust.Transport
}

func start(t *testing.T, o options) *fixture {
	t.Helper()
	f := &fixture{t: t, core: rusttest.New(rusttest.Options{Platform: o.platform}), shell: &recorder{can: map[platform.Capability]bool{}},
		release: make(chan struct{}), installed: o.installed}
	for _, c := range o.can {
		f.shell.can[c] = true
	}
	if o.doc == nil {
		o.doc = map[string]any{}
	}
	mobile := hostenv.IsMobile(o.platform)
	if mobile {
		f.prefs = f.core.ServePhonePreferences(dir, o.doc)
	} else {
		f.prefs = f.core.ServePreferences(dir, o.doc)
	}
	f.serve()
	if o.core != nil {
		o.core(f.core)
	}
	host := map[string]any{"voice_provider_settings": true, "panel_windows": !mobile, "voice_capture_devices": !mobile,
		"voice_capture_backends": o.platform == hostenv.PlatformLinux, "voice_cue_switches": mobile, "voice_space_lock_switch": mobile,
		"voice_commit_mode":    o.platform == hostenv.PlatformMacOS || o.platform == hostenv.PlatformWindows,
		"voice_stream_preedit": !mobile, "voice_punctuation": false}
	for k, v := range o.host {
		host[k] = v
	}
	raw := map[string]json.RawMessage{}
	for k, v := range host {
		b, _ := json.Marshal(v)
		raw[k] = b
	}
	idiom := core.IdiomDesktop
	if mobile {
		idiom = core.IdiomPhone
	}
	var tr rust.Transport = f.core
	if o.transport != nil {
		tr = o.transport(f.core)
	}
	f.app = nsgotest.Start(t, func(cx *core.Scope) core.Node {
		client, err := rust.NewClient(context.Background(), tr, rust.Options{Graph: cx, PollWait: 100 * time.Millisecond})
		if err != nil {
			t.Fatalf("NewClient: %v", err)
		}
		cx.Cleanup(func() { _ = client.Close() })
		f.store = prefs.Open(cx, client, dir)
		shell.Provide(cx, shell.Deps{
			Env:    hostenv.Env{Platform: o.platform, Mobile: mobile, HostOptions: o.hostOptions},
			Paths:  hostenv.Paths{PreferencesDirectory: dir},
			Client: client,
			Prefs:  f.store,
			Caps:   caps.Caps{Platform: o.platform, Mobile: mobile, Host: raw, Shell: f.shell},
			Shell:  f.shell,
		})
		return core.View{Style: core.Style{Padding: core.All(16), Gap: 12}, Children: []core.Node{
			prefs.StatusBanner(cx, f.store),
			voice.New(cx),
		}}
	}, nsgotest.Environment(core.Environment{Locale: "zh-Hans", Idiom: idiom}), nsgotest.Size(900, 4000))
	f.app.PickFiles = func(r core.FilesRequest) []core.File {
		f.mu.Lock()
		defer f.mu.Unlock()
		var files []core.File
		for _, p := range f.picked {
			files = append(files, core.File{Name: p, Path: p})
		}
		return files
	}
	f.app.WaitUntil(5*time.Second, func() bool { return f.store.State() == prefs.Ready })
	return f
}

// serve registers the voice methods of the core, described as table.rs and desktop_voice.rs describe them.
func (f *fixture) serve() {
	c := f.core
	c.Handle(rust.Method{Name: voice.MethodCatalog, Shape: "void", Ret: "envelope"}, func(json.RawMessage) (any, error) { return catalog, nil })
	c.Handle(rust.Method{Name: voice.MethodProviderUpdate, Shape: "buf", Args: []rust.Arg{{Name: "request", Enc: rust.EncJSON}}, Ret: "envelope"},
		func(params json.RawMessage) (any, error) {
			f.mu.Lock()
			defer f.mu.Unlock()
			f.updates = append(f.updates, params)
			if f.update != nil {
				return f.update(params), nil
			}
			var req struct {
				Provider string `json:"provider"`
			}
			_ = json.Unmarshal(params, &req)
			return map[string]any{"provider": req.Provider, "token": "", "tokens": map[string]string{}}, nil
		})
	c.Handle(rust.Method{Name: voice.MethodEndpointIssue, Shape: "multi", Args: []rust.Arg{{Name: "endpoint", Enc: rust.EncText}, {Name: "websocket", Enc: rust.EncBool}}, Ret: "envelope"},
		func(params json.RawMessage) (any, error) {
			var req struct {
				Endpoint  string `json:"endpoint"`
				Websocket bool   `json:"websocket"`
			}
			_ = json.Unmarshal(params, &req)
			if req.Endpoint == "" || (!req.Websocket && len(req.Endpoint) > 8 && req.Endpoint[:8] == "https://") {
				return map[string]any{"accepted": true, "issue": nil}, nil
			}
			return map[string]any{"accepted": false, "issue": "接口地址要以 https:// 开头，且不能带用户名或密码"}, nil
		})
	c.Handle(rust.Method{Name: voice.MethodCredentialIssue, Shape: "multi", Args: []rust.Arg{{Name: "provider", Enc: rust.EncText}, {Name: "value", Enc: rust.EncText}}, Ret: "envelope"},
		func(params json.RawMessage) (any, error) {
			var req struct {
				Value string `json:"value"`
			}
			_ = json.Unmarshal(params, &req)
			for _, r := range req.Value {
				if r < 0x20 {
					return map[string]bool{"accepted": false}, nil
				}
			}
			return map[string]bool{"accepted": true}, nil
		})
	c.Handle(rust.Method{Name: voice.MethodModelSettingCheck, Shape: "buf", Args: []rust.Arg{{Name: "request", Enc: rust.EncJSON}}, Ret: "envelope"},
		func(params json.RawMessage) (any, error) {
			var req map[string]string
			_ = json.Unmarshal(params, &req)
			out := map[string]bool{}
			for k, v := range req {
				out[k] = v == "" || v[0] == '/'
			}
			return out, nil
		})
	c.Handle(rust.Method{Name: voice.MethodModelRoot, Shape: "void", Ret: "envelope"}, func(json.RawMessage) (any, error) {
		return map[string]string{"root": root}, nil
	})
	c.Handle(rust.Method{Name: voice.MethodLocalModels, Shape: "buf", Args: []rust.Arg{{Name: "request", Enc: rust.EncJSON}}, Ret: "envelope"},
		func(json.RawMessage) (any, error) {
			f.mu.Lock()
			defer f.mu.Unlock()
			return models(f.installed), nil
		})
	c.HandleJob(rust.Method{Name: voice.MethodModelInstall, Shape: "buf", Args: []rust.Arg{{Name: "request", Enc: rust.EncJSON}}, Ret: "envelope", Job: rust.JobRequired},
		func(job *rusttest.Job, params json.RawMessage) (any, error) {
			f.mu.Lock()
			f.installs = append(f.installs, params)
			release := f.release
			f.mu.Unlock()
			var req struct {
				ID    string   `json:"id"`
				Files []string `json:"files"`
			}
			_ = json.Unmarshal(params, &req)
			stage := "download"
			if req.Files != nil {
				stage = "import"
			}
			job.Progress(map[string]any{"id": req.ID, "stage": stage, "downloaded": 40e6, "total": 160e6})
			select {
			case <-job.Cancelled():
				return nil, rusttest.Failf("local_model_cancelled", nil)
			case <-release:
			}
			f.mu.Lock()
			f.installed = true
			f.mu.Unlock()
			return map[string]string{"path": root + "/" + req.ID}, nil
		})
	c.Handle(rust.Method{Name: voice.MethodModelRemove, Shape: "buf", Args: []rust.Arg{{Name: "request", Enc: rust.EncJSON}}, Ret: "envelope"},
		func(json.RawMessage) (any, error) {
			f.mu.Lock()
			defer f.mu.Unlock()
			f.removes++
			f.installed = false
			return nil, nil
		})
	c.Handle(rust.Method{Name: voice.MethodDesktopDevices, Shape: "void", Ret: "envelope"}, func(json.RawMessage) (any, error) {
		f.mu.Lock()
		defer f.mu.Unlock()
		return f.devices, nil
	})
	c.HandleJob(rust.Method{Name: voice.MethodTestCredential, Shape: "buf", Args: []rust.Arg{{Name: "request", Enc: rust.EncJSON}}, Ret: "envelope"},
		func(_ *rusttest.Job, params json.RawMessage) (any, error) {
			var req struct {
				Service string `json:"service"`
			}
			_ = json.Unmarshal(params, &req)
			if req.Service == "voice.polish" {
				return map[string]any{"ok": false, "message": "润色服务拒绝了凭据"}, nil
			}
			return map[string]any{"ok": true, "message": "识别配置可用"}, nil
		})
}

func (f *fixture) calls(list *[]json.RawMessage) []json.RawMessage {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]json.RawMessage(nil), *list...)
}

func (f *fixture) choose(selectID, label string) {
	f.t.Helper()
	option := "role:option " + label
	f.app.Press(selectID)
	// Some options come after the page opens (the providers are read from the core's catalog on a goroutine), and the select built again with them closes its list: open it again until the option is there.
	f.app.WaitUntil(wait, func() bool {
		if f.app.Exists(option) {
			return true
		}
		if len(f.app.Query("role:option")) == 0 && f.app.Exists(selectID) && f.app.Enabled(selectID) {
			f.app.Press(selectID)
		}
		return false
	})
	f.app.Press(option)
}

// waitEnabled waits until the view id shows and takes input.
func (f *fixture) waitEnabled(id string) {
	f.t.Helper()
	f.app.WaitUntil(wait, func() bool { return f.app.Exists(id) && f.app.Enabled(id) })
}

func (f *fixture) waitPref(path string, want any) {
	f.t.Helper()
	f.app.WaitUntil(5*time.Second, func() bool { return equal(f.prefs.Get(path), want) })
}

func equal(a, b any) bool {
	ja, _ := json.Marshal(a)
	jb, _ := json.Marshal(b)
	return string(ja) == string(jb)
}

func (f *fixture) openService() {
	f.t.Helper()
	f.app.Press("service-config-open")
	f.app.WaitFor("voice-service", 5*time.Second)
}

func rustMethod(name string) rust.Method { return rust.Method{Name: name, Ret: "envelope"} }

// restart shows the page again over f's core and preferences, for methods registered after the first start.
func restart(t *testing.T, f *fixture) *fixture {
	t.Helper()
	g := &fixture{t: t, core: f.core, prefs: f.prefs, shell: f.shell, release: f.release}
	g.app = nsgotest.Start(t, func(cx *core.Scope) core.Node {
		client, err := rust.NewClient(context.Background(), g.core, rust.Options{Graph: cx, PollWait: 100 * time.Millisecond})
		if err != nil {
			t.Fatalf("NewClient: %v", err)
		}
		cx.Cleanup(func() { _ = client.Close() })
		g.store = prefs.Open(cx, client, dir)
		raw := map[string]json.RawMessage{"voice_provider_settings": json.RawMessage("true"), "panel_windows": json.RawMessage("true")}
		shell.Provide(cx, shell.Deps{
			Env: hostenv.Env{Platform: hostenv.PlatformLinux}, Paths: hostenv.Paths{PreferencesDirectory: dir}, Client: client, Prefs: g.store,
			Caps: caps.Caps{Platform: hostenv.PlatformLinux, Host: raw, Shell: g.shell}, Shell: g.shell,
		})
		return core.View{Style: core.Style{Padding: core.All(16), Gap: 12}, Children: []core.Node{voice.New(cx)}}
	}, nsgotest.Environment(core.Environment{Locale: "zh-Hans", Idiom: core.IdiomDesktop}), nsgotest.Size(900, 4000))
	g.app.WaitUntil(5*time.Second, func() bool { return g.store.State() == prefs.Ready })
	return g
}
