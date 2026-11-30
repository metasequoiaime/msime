//go:build linux && !android

package svc

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"msime/core/base/hostplatform"
	"msime/core/base/sjson"
	"msime/core/edition"
	"msime/core/prefs"
	"msime/core/router"
	"msime/core/skin/catalog"
	"msime/core/theme"
	"msime/core/wire"
)

type linuxRuntimeTestCatalog struct {
	calls atomic.Int32
	value catalog.SkinCatalog
}

func (s *linuxRuntimeTestCatalog) SkinCatalog(context.Context, string) (*catalog.SkinCatalog, error) {
	s.calls.Add(1)
	return &s.value, nil
}

func linuxRuntimeTestEnv(values map[string]string) func(string) string {
	return func(key string) string { return values[key] }
}
func linuxRuntimeTestWrite(t *testing.T, path string, value any) {
	t.Helper()
	data, err := sjson.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
}
func linuxRuntimeTestRaw(t *testing.T, value any) []byte {
	t.Helper()
	data, err := sjson.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	return data
}
func linuxRuntimeTestValue(t *testing.T, raw []byte) map[string]any {
	t.Helper()
	var value map[string]any
	if err := sjson.Unmarshal(raw, &value); err != nil {
		t.Fatal(err)
	}
	return value
}

func TestLinuxRuntimeTargetPrecedenceAndStateOverride(t *testing.T) {
	root := t.TempDir()
	state, home := filepath.Join(root, "state"), filepath.Join(root, "home")
	locator := filepath.Join(home, ".config", "msime-client", "runtime-options.json")
	linuxRuntimeTestWrite(t, locator, map[string]any{})
	named, ibus := filepath.Join(root, "named.json"), filepath.Join(root, "ibus.json")
	p := HostParams{Platform: hostplatform.Linux, Edition: edition.Full(), HostOptionsPath: named}
	paths := HostPaths{PreferencesDirectory: state, StateDirectory: state}
	getenv := linuxRuntimeTestEnv(map[string]string{"HOME": home})
	if got := linuxRuntimeTargetFor(p, paths, getenv); got == nil || got.options != named || got.preferences != state || got.skins != filepath.Join(state, "skins") {
		t.Fatalf("named: %+v", got)
	}
	if got := linuxRuntimeTargetFor(p, paths, linuxRuntimeTestEnv(map[string]string{"HOME": home, "MSIME_IBUS_OPTIONS": ibus})); got == nil || got.options != ibus {
		t.Fatalf("ibus: %+v", got)
	}
	p.HostOptionsPath = ""
	if got := linuxRuntimeTargetFor(p, paths, getenv); got == nil || got.options != locator {
		t.Fatalf("locator: %+v", got)
	}
	if got := linuxRuntimeTargetFor(p, paths, linuxRuntimeTestEnv(map[string]string{"HOME": home, "MSIME_CLIENT_STATE_DIR": state})); got != nil {
		t.Fatalf("state override reached user options: %+v", got)
	}
}

func TestLinuxRuntimeWrittenDirectoryUsesEachMethodsParams(t *testing.T) {
	for _, row := range []struct{ method, params, want string }{
		{"save_preferences", `{"directory":"/s","expected_revision":1,"snapshot":{}}`, "/s"},
		{"import_settings", `{"directory":"/s","document":""}`, "/s"},
		{"repair_preferences", `"/s"`, "/s"},
		{"account", `{"directory":"/a","action":{"operation":"preferences_apply","preferences_directory":"/s"}}`, "/s"},
		{"account", `{"directory":"/a","action":{"operation":"status"}}`, ""},
		{"restore_default_preferences", `{"directory":"relative"}`, ""},
	} {
		params, err := ParseValue([]byte(row.params))
		if err != nil {
			t.Fatal(err)
		}
		if got := linuxRuntimeWrittenDirectory(row.method, params); got != row.want {
			t.Errorf("%s: %q", row.method, got)
		}
	}
}

func TestLinuxRuntimeOnlySkinWritesRepublish(t *testing.T) {
	for _, row := range []struct {
		method, params string
		want           bool
	}{
		{"skin_import", `{}`, true}, {"skin.catalog", `{"directory":"/s/skins"}`, true},
		{"candidate_skin_editor", `{"operation":"create"}`, true}, {"candidate_skin_editor", `{"operation":"check"}`, false},
		{"community", `{"action":{"operation":"candidate_skin_sync"}}`, true}, {"community", `{"action":{"operation":"candidate_skin_list"}}`, false},
	} {
		params, _ := ParseValue([]byte(row.params))
		if got := linuxRuntimeChangesSkins(row.method, params); got != row.want {
			t.Errorf("%s %s: %v", row.method, row.params, got)
		}
	}
}

func linuxRuntimeTestHost(t *testing.T) (*linuxRuntimeHost, *linuxRuntimeTarget, *linuxRuntimeTestCatalog) {
	t.Helper()
	state := t.TempDir()
	options := filepath.Join(state, "runtime-options.json")
	linuxRuntimeTestWrite(t, options, map[string]any{"api_version": 1, "resources": "/resources", "preferences_directory": state, "preferences": map[string]any{}})
	p := HostParams{Platform: hostplatform.Linux, Edition: edition.Full(), HostOptionsPath: options}
	d := &Deps{HostParams: func() (HostParams, bool) { return p, true }, Getenv: linuxRuntimeTestEnv(map[string]string{"HOME": filepath.Join(state, "home")})}
	cat := &linuxRuntimeTestCatalog{value: catalog.SkinCatalog{Packages: []catalog.SkinSummary{{ID: "sample", Name: "Sample", Base: theme.Paper, Layouts: []string{"horizontal"}, Themes: []string{"light"}}}}}
	h := &linuxRuntimeHost{d: d, catalog: cat}
	return h, &linuxRuntimeTarget{options: options, preferences: state, skins: filepath.Join(state, "skins")}, cat
}

func TestLinuxRuntimeSavePublishesAndOversizeRollsBack(t *testing.T) {
	h, target, source := linuxRuntimeTestHost(t)
	store := prefs.NewPreferencesStore(target.preferences)
	current, err := store.Load()
	if err != nil {
		t.Fatal(err)
	}
	current.Preferences.CandidatePageSize = 9
	answer := h.saveTo(context.Background(), target, current.Revision, linuxRuntimeTestRaw(t, current))
	if linuxRuntimeTestValue(t, answer)["ok"] != true {
		t.Fatal(string(answer))
	}
	data, err := os.ReadFile(target.options)
	if err != nil {
		t.Fatal(err)
	}
	published := linuxRuntimeTestValue(t, data)
	if published["resources"] != "/resources" || published["preferences"].(map[string]any)["candidate_page_size"] != uint64(9) {
		t.Fatal(published)
	}
	packages := published["candidate_skin_catalog"].(map[string]any)["packages"].([]any)
	if packages[0].(map[string]any)["id"] != "sample" || source.calls.Load() != 1 {
		t.Fatal("catalog was not published exactly once")
	}
	saved, err := store.Load()
	if err != nil {
		t.Fatal(err)
	}
	before := append([]byte(nil), data...)
	oversized := saved
	oversized.Preferences.VoiceInput.PolishPromptCustom1 = strings.Repeat("润色", 4000)
	if got := h.saveTo(context.Background(), target, saved.Revision, linuxRuntimeTestRaw(t, oversized)); !bytes.Equal(got, Err("runtime_options_too_large", nil)) {
		t.Fatal(string(got))
	}
	after, err := os.ReadFile(target.options)
	if err != nil || !bytes.Equal(before, after) {
		t.Fatal("runtime document changed after rejected save", err)
	}
	rolled, err := store.Load()
	if err != nil {
		t.Fatal(err)
	}
	if rolled.Preferences.VoiceInput.PolishPromptCustom1 != saved.Preferences.VoiceInput.PolishPromptCustom1 {
		t.Fatal("oversized preferences were not rolled back")
	}
	for _, row := range []struct{ snapshot, code string }{
		{`{"format_version":2,"revision":0,"preferences":{}}`, prefsFormatUnsupported}, {`{"format_version":1,"preferences":{}}`, prefsSnapshotInvalid},
	} {
		if got := h.saveTo(context.Background(), target, rolled.Revision, []byte(row.snapshot)); !bytes.Equal(got, Err(row.code, nil)) {
			t.Fatal(string(got))
		}
	}
	if got := h.saveTo(context.Background(), target, 0, linuxRuntimeTestRaw(t, saved)); linuxRuntimeTestValue(t, got)["error"] != "preferences changed; reload before saving" {
		t.Fatal(string(got))
	}
}

func TestLinuxRuntimePostHookReportsPublishFailure(t *testing.T) {
	h, target, _ := linuxRuntimeTestHost(t)
	target.options = filepath.Join(target.preferences, "missing", "runtime-options.json")
	envelope := OK(prefs.DefaultPreferencesSnapshot())
	value, _ := linuxRuntimeOK(envelope)
	if got := h.publishSnapshot(context.Background(), target, value, envelope); !bytes.Equal(got, Err("storage", nil)) {
		t.Fatal(string(got))
	}
	if got := h.publishSnapshot(context.Background(), target, nil, envelope); !bytes.Equal(got, envelope) {
		t.Fatal(string(got))
	}
	if _, ok := linuxRuntimeOK(Err("conflict", nil)); ok {
		t.Fatal("failure treated as success")
	}
}

func TestLinuxRuntimeHooksOnlyPublishOwnDirectoryAndSuccessfulWrites(t *testing.T) {
	h, target, source := linuxRuntimeTestHost(t)
	before, err := os.ReadFile(target.options)
	if err != nil {
		t.Fatal(err)
	}
	envelope := OK(prefs.DefaultPreferencesSnapshot())
	other := linuxRuntimeTestRaw(t, map[string]any{"directory": filepath.Join(target.preferences, "other")})
	if got := h.afterWritten(context.Background(), "save_preferences", other, envelope); !bytes.Equal(got, envelope) || source.calls.Load() != 0 {
		t.Fatal("published someone else's preferences")
	}
	own := linuxRuntimeTestRaw(t, map[string]any{"directory": target.preferences})
	failed := Err("conflict", nil)
	if got := h.afterWritten(context.Background(), "save_preferences", own, failed); !bytes.Equal(got, failed) || source.calls.Load() != 0 {
		t.Fatal("published failed save")
	}
	after, err := os.ReadFile(target.options)
	if err != nil || !bytes.Equal(before, after) {
		t.Fatal("unrelated call changed runtime options", err)
	}
	if got := h.afterWritten(context.Background(), "save_preferences", own, envelope); !bytes.Equal(got, envelope) || source.calls.Load() != 1 {
		t.Fatal(string(got))
	}
	if got := h.afterSkins(context.Background(), "candidate_skin_editor", []byte(`{"operation":"check"}`), OK(nil)); !bytes.Equal(got, OK(nil)) || source.calls.Load() != 1 {
		t.Fatal("read-only editor action rescanned")
	}
	if got := h.afterSkins(context.Background(), "skin_import", []byte(`{}`), OK(nil)); !bytes.Equal(got, OK(nil)) || source.calls.Load() != 2 {
		t.Fatal("skin write did not rescan")
	}
}

func TestLinuxRuntimeHooksScopeAndRepairClearing(t *testing.T) {
	h, target, source := linuxRuntimeTestHost(t)
	history := filepath.Join(target.preferences, "clipboard_history.json")
	linuxRuntimeTestWrite(t, history, []string{"synthetic"})
	snapshot := prefs.DefaultPreferencesSnapshot()
	snapshot.Preferences.ClipboardHistory = false
	envelope := OK(map[string]any{"recovered": false, "snapshot": snapshot})
	params := linuxRuntimeTestRaw(t, target.preferences)
	got := h.afterRecovered(context.Background(), "recover_preferences", params, envelope)
	if !bytes.Equal(got, envelope) || source.calls.Load() != 1 {
		t.Fatal(string(got))
	}
	if _, err := os.Stat(history); !os.IsNotExist(err) {
		t.Fatalf("disabled history stayed: %v", err)
	}
	hooks := linuxRuntimePostHooks(h.d)
	seen := map[string]bool{}
	for _, hook := range hooks {
		if hook.Scope != router.GoRouted || seen[hook.Method] {
			t.Fatal("duplicate or wrong hook scope", hook.Method)
		}
		seen[hook.Method] = true
	}
	if len(seen) != 12 {
		t.Fatal(len(seen))
	}
}

func TestLinuxRuntimeHookRunsOncePerCallAndJobResult(t *testing.T) {
	h, target, source := linuxRuntimeTestHost(t)
	fallback := wire.New(wire.Options{})
	// 此例只注册 account，显式隔离其它生产默认路由；account 的 Go 路由及 hook/job 断言不变。
	routes := make(map[string]router.State)
	for name := range router.Generated() {
		routes[name] = router.Rust
	}
	routes["account"] = router.Go
	r, err := router.New(fallback, router.Options{
		Register: func(c *wire.Core) {
			Handle(c, Spec{Name: "account", Flags: FlagJobAllowed}, func(*Request) []byte { return OK(prefs.DefaultPreferencesSnapshot()) })
		},
		Routes:    routes,
		PostHooks: []router.Hook{{Method: "account", Scope: router.GoRouted, Fn: h.afterWritten}},
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = r.Close() })
	params := map[string]any{"action": map[string]any{"operation": "preferences_apply", "preferences_directory": target.preferences}}
	call := func(method string, value any) []byte {
		t.Helper()
		raw, err := r.Call(context.Background(), method, linuxRuntimeTestRaw(t, value))
		if err != nil {
			t.Fatal(err)
		}
		return raw
	}
	if got := call("account", params); linuxRuntimeTestValue(t, got)["ok"] != true || source.calls.Load() != 1 {
		t.Fatal(string(got))
	}
	started := call("job.start", map[string]any{"method": "account", "params": params})
	var job struct {
		Value struct {
			Job uint64 `json:"job"`
		} `json:"value"`
	}
	if err := sjson.Unmarshal(started, &job); err != nil || job.Value.Job == 0 {
		t.Fatal(string(started), err)
	}
	deadline := time.Now().Add(10 * time.Second)
	var result []byte
	for {
		result = call("job.result", map[string]uint64{"job": job.Value.Job})
		if !bytes.Contains(result, []byte(wire.CodeJobPending)) {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("job did not complete")
		}
		time.Sleep(2 * time.Millisecond)
	}
	if source.calls.Load() != 2 {
		t.Fatalf("hook scans=%d, want two", source.calls.Load())
	}
	if again := call("job.result", map[string]uint64{"job": job.Value.Job}); !bytes.Contains(again, []byte(wire.CodeUnknownJob)) || source.calls.Load() != 2 {
		t.Fatalf("re-reading job result ran hook: %s", again)
	}
}

func TestLinuxRuntimePublishesInstalledSkinWithoutRustCatalog(t *testing.T) {
	host, target, _ := linuxRuntimeTestHost(t)
	host.catalog = nil
	host.d.Rust = skinResourcesRustMustNotRun{}
	skin := filepath.Join(target.skins, "sample")
	if err := os.MkdirAll(skin, 0o700); err != nil {
		t.Fatal(err)
	}
	manifest := "schema_version=2\nid='sample'\nname='Sample'\nversion='1'\nbase='paper'\npreview='preview.png'\n[supports]\nlayouts=['horizontal']\nthemes=['light']\n[candidate_window]\n"
	if err := os.WriteFile(filepath.Join(skin, "skin.toml"), []byte(manifest), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(skin, "preview.png"), []byte("synthetic legacy preview"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := host.publish(context.Background(), target, prefs.DefaultPreferences()); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(target.options)
	if err != nil {
		t.Fatal(err)
	}
	published := linuxRuntimeTestValue(t, data)
	entries := published["candidate_skin_catalog"].(map[string]any)["packages"].([]any)
	if len(entries) != 1 || entries[0].(map[string]any)["id"] != "sample" {
		t.Fatalf("published skin entries = %#v", entries)
	}
}
