//go:build bridge

package scheme_test

// The scheme tab against the real Rust core through crates/host-bridge (built with `cargo build -p msime-host-bridge --features dispatch-test`, named by MSIME_HOST_BRIDGE): the method contract, the real table checks and built-in tables, the real pack list, and the tab saving into a real preferences file. Everything lives in temporary directories; nothing here reads or writes the installed input method's state, and the macOS input source methods, which ask the installed input method, are only checked against their description.

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"

	"msime/settings-nsgo/internal/caps"
	"msime/settings-nsgo/internal/hostenv"
	"msime/settings-nsgo/internal/pages/input/scheme"
	"msime/settings-nsgo/internal/prefs"
	"msime/settings-nsgo/internal/rust"
	"msime/settings-nsgo/internal/shell"
)

func bridge(t *testing.T) rust.Transport {
	t.Helper()
	p := os.Getenv(hostenv.EnvBridge)
	if p == "" || !filepath.IsAbs(p) {
		t.Fatalf("%s must be the absolute path of msime-host-bridge", hostenv.EnvBridge)
	}
	if os.Getenv("MSIME_CLIENT_HOST_OPTIONS") != "" {
		t.Fatal("MSIME_CLIENT_HOST_OPTIONS is set: the bridge would read a real HostOptions document")
	}
	// The first TempDir of a test registers the removal of all of them. Made before the bridge, that removal runs after the bridge is closed, which keeps writing into them until it exits.
	t.TempDir()
	tr, err := rust.OpenBridge(p)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = tr.Close() })
	return tr
}

// bridgePlatform is the desktop platform the bridge was built for, which is this test's.
func bridgePlatform() string {
	switch runtime.GOOS {
	case "darwin":
		return hostenv.PlatformMacOS
	case "windows":
		return hostenv.PlatformWindows
	}
	return hostenv.PlatformLinux
}

// connect opens a client on the bridge under a headless app and returns it with the app.
func connect(t *testing.T, tr rust.Transport) (*nsgotest.App, *rust.Client) {
	t.Helper()
	var c *rust.Client
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		client, err := rust.NewClient(context.Background(), tr, rust.Options{Graph: cx, PollWait: 200 * time.Millisecond})
		if err != nil {
			t.Fatal(err)
		}
		cx.Cleanup(func() { _ = client.Close() })
		c = client
		return core.View{}
	})
	return app, c
}

// offGraph runs fn on a goroutine of its own and waits for it: the test's goroutine is the app's graph goroutine, where the client refuses to block.
func offGraph(fn func()) {
	done := make(chan struct{})
	go func() {
		defer close(done)
		fn()
	}()
	<-done
}

func call(t *testing.T, c *rust.Client, method string, params, out any) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	var err error
	offGraph(func() { err = c.Call(ctx, method, params, out) })
	if err != nil {
		t.Fatalf("%s: %v", method, err)
	}
}

func TestTheTabsMethodsMatchTheRealCore(t *testing.T) {
	_, c := connect(t, bridge(t))
	d := c.Describe()
	if err := rust.CheckMethods(d, scheme.MethodSpecs(bridgePlatform())...); err != nil {
		t.Fatal(err)
	}
	install, _ := d.Lookup("resource_pack_install")
	if !strings.Contains(string(install.Cancel), scheme.CancelTarget()) {
		t.Errorf("resource_pack_install cancels through %s, want %s", install.Cancel, scheme.CancelTarget())
	}
}

func TestTheRealCoreChecksAndFillsTables(t *testing.T) {
	_, c := connect(t, bridge(t))
	var xiaohe map[string]map[string]string
	call(t, c, "settings.builtin_shuangpin_table", map[string]string{"name": "xiaohe"}, &xiaohe)
	if len(xiaohe["finals"]) != 33 || len(xiaohe["zero_initials"]) != 12 || xiaohe["initials"]["zh"] == "" {
		t.Fatalf("xiaohe = %v", xiaohe)
	}
	var none json.RawMessage
	call(t, c, "settings.validate_shuangpin_custom_profile", map[string]any{"profile": xiaohe}, &none)
	if string(none) != "null" {
		t.Fatalf("the built-in table is not usable: %s", none)
	}
	xiaohe["initials"]["zh"] = "b"
	var p struct {
		Kind, Part, Unit, Key string
	}
	call(t, c, "settings.validate_shuangpin_custom_profile", map[string]any{"profile": xiaohe}, &p)
	if p.Kind == "" || p.Part != "initials" || p.Unit != "zh" {
		t.Errorf("zh on b: %+v, want the zh cell named", p)
	}
	var layout struct {
		Effective string                       `json:"effective"`
		Table     map[string]map[string]string `json:"table"`
		Problem   json.RawMessage              `json:"problem"`
	}
	call(t, c, "nine_key_shuangpin_layout", map[string]any{"profile": "migala3", "table": map[string]any{}}, &layout)
	if layout.Effective != "migala3" || len(layout.Table["initials"]) != 23 || string(layout.Problem) != "null" {
		t.Errorf("migala3 = %+v", layout)
	}
	call(t, c, "nine_key_shuangpin_layout", map[string]any{"profile": "custom", "table": map[string]any{}}, &layout)
	if string(layout.Problem) == "null" {
		t.Error("an empty nine-key table passes")
	}
}

func TestTheRealPackListAndAnInstallJob(t *testing.T) {
	_, c := connect(t, bridge(t))
	root := t.TempDir()
	var packs []scheme.PackStatus
	call(t, c, "input.resource_packs", map[string]any{"state_root": root}, &packs)
	ids := make([]string, len(packs))
	for i, p := range packs {
		ids[i] = p.ID
		if p.State != "missing" {
			t.Errorf("%s is %s in an empty state root", p.ID, p.State)
		}
	}
	if !slices.Contains(ids, scheme.PackJapanese) {
		t.Errorf("the desktop does not offer the Japanese dictionary: %v", ids)
	}
	for _, never := range []string{"local-translation", "offline-glosses", "voice-runtime", "rerank-model-small", "grammar-model-baishuang"} {
		if slices.Contains(ids, never) {
			t.Errorf("%s offered on the desktop", never)
		}
	}
	// A local import of a file that is not there fails before any download: the job round trip without the network.
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	var err error
	offGraph(func() {
		var job *rust.Job
		job, err = c.Start(ctx, "resource_pack_install", map[string]any{"state_root": root, "pack": scheme.PackJapanese,
			"files": []string{filepath.Join(root, "missing.dic")}})
		if err == nil {
			err = job.Wait(ctx, nil)
		}
	})
	var re *rust.Error
	if !errors.As(err, &re) || !strings.HasPrefix(re.Code, "local_model_import_missing") {
		t.Errorf("install of a missing file: %v", err)
	}
}

// startReal shows the tab over the real core with its preferences in a temporary directory. The caps say Linux whatever the bridge's platform, so the tab never asks the installed macOS input method anything.
func startReal(t *testing.T) (*nsgotest.App, *prefs.Store, string, rust.Transport) {
	t.Helper()
	tr := bridge(t)
	dir := t.TempDir()
	resources := t.TempDir()
	var store *prefs.Store
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		client, err := rust.NewClient(context.Background(), tr, rust.Options{Graph: cx, PollWait: 200 * time.Millisecond})
		if err != nil {
			t.Fatal(err)
		}
		cx.Cleanup(func() { _ = client.Close() })
		store = prefs.Open(cx, client, dir)
		host := map[string]json.RawMessage{"input_schemes": json.RawMessage(`["quanpin","shuangpin","wubi","japanese","korean"]`)}
		shell.Provide(cx, shell.Deps{
			Env:    hostenv.Env{Platform: hostenv.PlatformLinux},
			Paths:  hostenv.Paths{PreferencesDirectory: dir, Resources: resources},
			Client: client,
			Prefs:  store,
			Caps:   caps.Caps{Platform: hostenv.PlatformLinux, Host: host, Shell: noShell{}},
			Shell:  noShell{},
		})
		return core.View{Style: core.Style{Padding: core.All(16)}, Children: []core.Node{scheme.New(cx)}}
	}, nsgotest.Environment(core.Environment{Locale: "zh-Hans", Idiom: core.IdiomDesktop}), nsgotest.Size(900, 6000))
	app.WaitUntil(20*time.Second, func() bool { return store.State() == prefs.Ready })
	return app, store, dir, tr
}

func onDisk(t *testing.T, tr rust.Transport, dir string) map[string]json.RawMessage {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	b, _ := json.Marshal(dir)
	reply, err := tr.Call(ctx, "load_preferences", b)
	if err != nil {
		t.Fatal(err)
	}
	var env struct {
		Value struct {
			Preferences map[string]json.RawMessage `json:"preferences"`
		} `json:"value"`
	}
	if err := json.Unmarshal(reply, &env); err != nil {
		t.Fatal(err)
	}
	return env.Value.Preferences
}

func advance(t *testing.T, app *nsgotest.App, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(20 * time.Second)
	for !cond() {
		if time.Now().After(deadline) {
			t.Fatalf("the condition did not hold\n%s", app.Dump())
		}
		app.Advance(50 * time.Millisecond)
		time.Sleep(2 * time.Millisecond)
	}
}

func TestTheTabWritesTheRealFile(t *testing.T) {
	app, store, dir, tr := startReal(t)
	app.Press("chinese-scheme-select")
	app.Press("role:option 双拼")
	app.WaitFor("shuangpin-profile", 20*time.Second)
	app.Press("shuangpin-profile-select")
	app.Press("role:option 自然码双拼")
	app.WaitUntil(20*time.Second, func() bool { return !store.Dirty() && prefs.String(store, "shuangpin_profile", "")() == "ziranma" })
	doc := onDisk(t, tr, dir)
	if string(doc["scheme"]) != `"shuangpin"` || string(doc["shuangpin_profile"]) != `"ziranma"` || string(doc["last_chinese_scheme"]) != `"shuangpin"` {
		t.Fatalf("the file holds scheme %s profile %s last %s", doc["scheme"], doc["shuangpin_profile"], doc["last_chinese_scheme"])
	}
}

func TestTheEditorAgainstTheRealChecks(t *testing.T) {
	app, store, dir, tr := startReal(t)
	app.Press("chinese-scheme-select")
	app.Press("role:option 双拼")
	app.WaitFor("shuangpin-profile", 20*time.Second)
	app.Press("shuangpin-profile-select")
	if !app.Exists("role:option 自定义双拼") {
		t.Fatalf("no custom option: %v", app.Texts())
	}
	app.Press("role:option 自定义双拼")
	app.WaitFor("shuangpin-editor", 20*time.Second)
	app.Press("editor-fill")
	advance(t, app, func() bool { return app.Enabled("editor-save-button") })

	// A conflict the real core finds marks the cell it names.
	app.Clear("key-initials-zh")
	app.Type("key-initials-zh", "b")
	advance(t, app, func() bool { return app.Exists("editor-problem") })
	if !app.Find("key-initials-zh").Props.Invalid {
		t.Errorf("the zh cell is not marked: %v", app.Texts())
	}
	app.Clear("key-initials-zh")
	app.Press("editor-fill")
	if len(app.Alerts()) == 1 {
		app.Answer(1)
	}
	advance(t, app, func() bool { return app.Enabled("editor-save-button") && !app.Exists("editor-problem") })
	app.Press("editor-save-button")
	app.WaitUntil(20*time.Second, func() bool { return !store.Dirty() && prefs.String(store, "shuangpin_profile", "")() == "custom" })

	// Restoring the built-in table saved exactly what settings.builtin_shuangpin_table answers.
	doc := onDisk(t, tr, dir)
	var saved map[string]map[string]string
	if err := json.Unmarshal(doc["shuangpin_custom_profile"], &saved); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	reply, err := tr.Call(ctx, "settings.builtin_shuangpin_table", []byte(`{"name":"xiaohe"}`))
	if err != nil {
		t.Fatal(err)
	}
	var env struct {
		Value map[string]map[string]string `json:"value"`
	}
	if err := json.Unmarshal(reply, &env); err != nil {
		t.Fatal(err)
	}
	for _, part := range []string{"initials", "finals", "zero_initials"} {
		if len(saved[part]) != len(env.Value[part]) {
			t.Errorf("%s: saved %d units, built-in %d", part, len(saved[part]), len(env.Value[part]))
		}
		for unit, key := range env.Value[part] {
			if saved[part][unit] != key {
				t.Errorf("%s %s saved %q, built-in %q", part, unit, saved[part][unit], key)
			}
		}
	}
}
