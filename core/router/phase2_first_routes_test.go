//go:build darwin || (linux && !android)

package router_test

import (
	"bytes"
	"context"
	"encoding/json"
	"runtime"
	"sync/atomic"
	"testing"

	"msime/core/base/sjson"
	"msime/core/prefs"
	"msime/core/router"
	"msime/core/svc"
	"msime/core/wire"
)

var phase2FirstCases = []struct{ method, params string }{
	{"default_preferences", `null`},
	{"text_trackpad_options", `null`},
	{"touch_quick_symbols", `{"symbols":["，","。"]}`},
	{"check_toggle_hotkey", `{"field":"toggle_full_width","chord":"Ctrl+Shift+KeyH","voice_ctrl_f9":false}`},
	{"toggle_hotkey_chords", `{"keybindings":null}`},
	{"host_capabilities", `"linux"`},
	{"parse_surface_route", `"settings:voice"`},
	{"translation_endpoint_issue", `"https://synthetic.invalid/v1"`},
	{"voice_endpoint_issue", `{"endpoint":"https://synthetic.invalid/v1","websocket":false}`},
	{"voice_credential_issue", `{"provider":"doubao","value":"synthetic-key"}`},
	{"voice_punctuation", `{"text":"合成。","mode":"omit_all"}`},
	{"voice_normalize_numbers", `{"text":"一百二十三","kind":"offline_transducer"}`},
	{"read_aloud_text", `{"candidate":"synthetic","gloss":""}`},
	{"desktop.monitor_stop", `null`},
	{"voice_capture_devices", `null`},
}

var phase2FirstAndroidPureMethods = map[string]bool{
	"host_capabilities": true, "parse_surface_route": true, "read_aloud_text": true, "translation_endpoint_issue": true,
	"voice_credential_issue": true, "voice_endpoint_issue": true, "voice_normalize_numbers": true, "voice_punctuation": true,
}

var phase2FirstAllPureMethods = map[string]bool{
	"check_toggle_hotkey": true, "host_capabilities": true, "parse_surface_route": true, "read_aloud_text": true, "translation_endpoint_issue": true,
	"voice_credential_issue": true, "voice_endpoint_issue": true, "voice_normalize_numbers": true, "voice_punctuation": true,
}

var phase2FirstAndroidPrefsMethods = map[string]bool{
	"check_toggle_hotkey": true, "default_preferences": true, "text_trackpad_options": true, "toggle_hotkey_chords": true, "touch_quick_symbols": true,
}

var phase2FirstMobilePrefsMethods = map[string]bool{
	"default_preferences": true, "text_trackpad_options": true, "toggle_hotkey_chords": true, "touch_quick_symbols": true,
}

func phase2FirstDeps() *svc.Deps {
	return &svc.Deps{Getenv: func(string) string { return "" }, HostParams: func() (svc.HostParams, bool) { return svc.HostParams{}, false }}
}

func phase2FirstMethods(t *testing.T) map[string]wire.Method {
	t.Helper()
	core := wire.New(wire.Options{})
	defer core.Close()
	svc.Register(core, phase2FirstDeps())
	out := map[string]wire.Method{}
	for _, test := range phase2FirstCases {
		method, ok := core.Lookup(test.method)
		if !ok {
			t.Fatal("svc method missing", test.method)
		}
		out[test.method] = method
	}
	return out
}

type phase2FirstFallback struct {
	*wire.Core
	calls atomic.Int64
}

func phase2FirstFallbackCore(t *testing.T, methods map[string]wire.Method) *phase2FirstFallback {
	t.Helper()
	fallback := &phase2FirstFallback{Core: wire.New(wire.Options{Platform: "synthetic"})}
	for _, test := range phase2FirstCases {
		name := test.method
		fallback.Handle(methods[name], func(context.Context, json.RawMessage) (any, error) {
			fallback.calls.Add(1)
			return map[string]string{"phase2_owner": "rust", "method": name}, nil
		})
	}
	return fallback
}

func phase2FirstCall(t *testing.T, selected *router.Router, method, params string) wire.Envelope {
	t.Helper()
	raw, err := selected.Call(context.Background(), method, []byte(params))
	if err != nil {
		t.Fatal(method, err)
	}
	envelope, err := wire.ParseEnvelope(raw)
	if err != nil || !envelope.OK {
		t.Fatalf("%s: %s (%v)", method, raw, err)
	}
	return envelope
}

// 新生产默认必须使用实际 svc 注册；不继承旧内部 fixture 的全 Rust 覆盖。每条回滚都经过真正的环境变量解析与 Router.New。
func TestPhase2FirstPureMethodsDefaultToGoAndRollBackIndividually(t *testing.T) {
	t.Setenv(router.EnvRoute, "")
	methods := phase2FirstMethods(t)
	var installs atomic.Int64
	deps := phase2FirstDeps()
	deps.InstallNetwork = func(prefs.NetworkPreferences) { installs.Add(1) }
	fallback := phase2FirstFallbackCore(t, methods)
	selected, err := router.New(fallback, svc.RouterOptions(deps))
	if err != nil {
		t.Fatal(err)
	}
	defer selected.Close()
	for _, test := range phase2FirstCases {
		if selected.State(test.method) != router.Go {
			t.Fatal(test.method, "not Go on", runtime.GOOS)
		}
		envelope := phase2FirstCall(t, selected, test.method, test.params)
		if bytes.Contains(envelope.Value, []byte(`"phase2_owner"`)) {
			t.Fatal(test.method, "answered by Rust")
		}
	}
	if fallback.calls.Load() != 0 || installs.Load() != 0 {
		t.Fatalf("pure methods touched Rust or installed network: rust=%d install=%d", fallback.calls.Load(), installs.Load())
	}
	phase2FirstDescribe(t, selected, methods)
	for _, test := range phase2FirstCases {
		t.Run(test.method, func(t *testing.T) {
			t.Setenv(router.EnvRoute, test.method+"=rust")
			fallback := phase2FirstFallbackCore(t, methods)
			deps := phase2FirstDeps()
			deps.InstallNetwork = func(prefs.NetworkPreferences) { installs.Add(1) }
			selected, err := router.New(fallback, svc.RouterOptions(deps))
			if err != nil {
				t.Fatal(err)
			}
			defer selected.Close()
			for _, other := range phase2FirstCases {
				want := router.Go
				if other.method == test.method {
					want = router.Rust
				}
				if selected.State(other.method) != want {
					t.Fatal(other.method, "rollback changed another route")
				}
			}
			envelope := phase2FirstCall(t, selected, test.method, test.params)
			var value map[string]string
			if err := sjson.Unmarshal(envelope.Value, &value); err != nil || value["phase2_owner"] != "rust" || value["method"] != test.method || fallback.calls.Load() != 1 {
				t.Fatalf("rollback %s: %s %v", test.method, envelope.Value, err)
			}
			phase2FirstDescribe(t, selected, methods)
		})
	}
	if installs.Load() != 0 {
		t.Fatal("pure route or rollback installed network")
	}
}

func phase2FirstDescribe(t *testing.T, selected *router.Router, methods map[string]wire.Method) {
	t.Helper()
	envelope := phase2FirstCall(t, selected, "dispatch.describe", `null`)
	var description wire.Describe
	if err := json.Unmarshal(envelope.Value, &description); err != nil {
		t.Fatal(err)
	}
	counts := map[string]int{}
	for _, method := range description.Methods {
		counts[method.Name]++
		if want, ok := methods[method.Name]; ok {
			gotJSON, err := sjson.Marshal(method)
			if err != nil {
				t.Fatal(err)
			}
			wantJSON, err := sjson.Marshal(want)
			if err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(gotJSON, wantJSON) {
				t.Fatalf("%s metadata changed: %s vs %s", method.Name, gotJSON, wantJSON)
			}
		}
	}
	for _, test := range phase2FirstCases {
		if counts[test.method] != 1 {
			t.Fatal(test.method, "describe registrations", counts[test.method])
		}
	}
}

func TestPhase2FirstStatefulMethodsAndUnverifiedPlatformsStayRust(t *testing.T) {
	table := router.Generated()
	for _, test := range phase2FirstCases {
		route, ok := table[test.method]
		if !ok {
			t.Fatal(test.method, "missing")
		}
		for _, platform := range []string{"darwin", "linux", "windows", "android", "ios", "ohos"} {
			want := router.Rust
			if platform == "darwin" || platform == "linux" || (platform == "windows" || platform == "ios" || platform == "ohos") && (phase2FirstAllPureMethods[test.method] || (platform != "windows" && phase2FirstMobilePrefsMethods[test.method])) {
				want = router.Go
			}
			if platform == "android" && (phase2FirstAndroidPureMethods[test.method] || phase2FirstAndroidPrefsMethods[test.method]) {
				want = router.Go
			}
			if route.On(platform) != want {
				t.Fatal(test.method, platform, route)
			}
		}
	}
	for _, method := range []string{"recover_preferences", "repair_preferences", "restore_default_preferences", "save_preferences"} {
		for _, platform := range []string{"darwin", "linux", "windows"} {
			if table[method].On(platform) != router.Go {
				t.Fatal("preference maintenance route did not move to Go", method, platform)
			}
		}
		for _, platform := range []string{"android", "ios"} {
			want := router.Rust
			if platform == "ios" && (method == "recover_preferences" || method == "repair_preferences" || method == "restore_default_preferences" || method == "save_preferences") {
				want = router.Go
			}
			if table[method].On(platform) != want {
				t.Fatal("preference maintenance route moved on an unverified platform", method, platform)
			}
		}
	}
	for _, method := range []string{"load_preferences", "try_load_preferences"} {
		for _, platform := range []string{"darwin", "linux", "windows"} {
			if table[method].On(platform) != router.Go {
				t.Fatal("preference load route did not move to Go", method, platform)
			}
		}
		for _, platform := range []string{"android", "ios"} {
			want := router.Rust
			if platform == "ios" && (method == "load_preferences" || method == "try_load_preferences") {
				want = router.Go
			}
			if table[method].On(platform) != want {
				t.Fatal("preference load route has unexpected platform state", method, platform)
			}
		}
	}
	for _, method := range []string{"export_settings", "import_settings"} {
		for _, platform := range []string{"darwin", "linux", "windows"} {
			if table[method].On(platform) != router.Go {
				t.Fatal("settings document route did not move to Go", method, platform)
			}
		}
		for _, platform := range []string{"android", "ios"} {
			want := router.Rust
			if platform == "ios" && (method == "export_settings" || method == "import_settings") {
				want = router.Go
			}
			if table[method].On(platform) != want {
				t.Fatal("settings document route moved on an unverified platform", method, platform)
			}
		}
	}
	for _, platform := range []string{"darwin", "linux", "windows"} {
		if table["settings.save_preferences"].On(platform) != router.Go {
			t.Fatal("settings.save_preferences did not move to Go", platform)
		}
	}
	for _, platform := range []string{"android", "ios"} {
		if table["settings.save_preferences"].On(platform) != router.Rust {
			t.Fatal("settings.save_preferences moved on an unverified platform", platform)
		}
	}
}
