package local_test

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"

	"msime/settings-nsgo/internal/caps"
	"msime/settings-nsgo/internal/hostenv"
	"msime/settings-nsgo/internal/pages/skin/local"
	"msime/settings-nsgo/internal/platform"
	"msime/settings-nsgo/internal/prefs"
	"msime/settings-nsgo/internal/rust"
	"msime/settings-nsgo/internal/rust/rusttest"
	"msime/settings-nsgo/internal/shell"
	"msime/settings-nsgo/internal/widgets/candidatepreview"
	"msime/settings-nsgo/internal/widgets/candidatepreview/previewtest"
)

func TestMain(m *testing.M) { nsgotest.Main(m) }

// recorder is a platform shell that records the folders it is asked to reveal.
type recorder struct {
	can    map[platform.Capability]bool
	mu     sync.Mutex
	opened []string
}

func (r *recorder) Can(c platform.Capability) bool           { return r.can[c] }
func (r *recorder) OpenPanel(context.Context, string) error  { return platform.ErrUnavailable }
func (r *recorder) OpenLegacy(context.Context, string) error { return platform.ErrUnavailable }
func (r *recorder) OpenURL(context.Context, string) error    { return platform.ErrUnavailable }
func (r *recorder) CallNative(context.Context, string, any) (any, error) {
	return nil, platform.ErrUnavailable
}
func (r *recorder) OpenDirectory(_ context.Context, p string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.opened = append(r.opened, p)
	return nil
}

func (r *recorder) seen() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]string(nil), r.opened...)
}

type fixture struct {
	app   *nsgotest.App
	core  *rusttest.Core
	prefs *rusttest.Preferences
	fake  *previewtest.Fake
	store *prefs.Store
	shell *recorder
	dir   string
}

func packages() []candidatepreview.Package {
	sample := previewtest.Package("sample", "样例", "system", []string{"vertical", "horizontal"}, []string{"light", "dark"})
	author := "水杉"
	sample.Author = &author
	dusk := previewtest.Package("dusk", "暮色", "night", []string{"vertical", "horizontal"}, []string{"dark"})
	wide := previewtest.Package("wide", "宽屏", "system", []string{"horizontal"}, []string{"light", "dark"})
	return []candidatepreview.Package{sample, dusk, wide}
}

func start(t *testing.T, platformName string, doc map[string]any, can ...platform.Capability) *fixture {
	t.Helper()
	dir := t.TempDir()
	f := &fixture{core: rusttest.New(rusttest.Options{Platform: platformName}), shell: &recorder{can: map[platform.Capability]bool{}}, dir: dir}
	for _, c := range can {
		f.shell.can[c] = true
	}
	if doc == nil {
		doc = map[string]any{"global_theme": "system", "theme": "light", "candidate_layout": "vertical"}
	}
	f.prefs = f.core.ServePreferences(dir, doc)
	f.fake = previewtest.Serve(f.core, dir)
	f.fake.SetPackages(packages()...)
	host := map[string]json.RawMessage{"platform": json.RawMessage(`"` + platformName + `"`)}
	f.app = nsgotest.Start(t, func(cx *core.Scope) core.Node {
		client, err := rust.NewClient(context.Background(), f.core, rust.Options{Graph: cx, PollWait: 200 * time.Millisecond})
		if err != nil {
			t.Fatalf("NewClient: %v", err)
		}
		cx.Cleanup(func() { _ = client.Close() })
		f.store = prefs.Open(cx, client, dir)
		shell.Provide(cx, shell.Deps{Env: hostenv.Env{Platform: platformName}, Paths: hostenv.Paths{PreferencesDirectory: dir},
			Client: client, Prefs: f.store, Shell: f.shell, Caps: caps.Caps{Platform: platformName, Host: host, Shell: f.shell}})
		return core.View{Style: core.Style{Padding: core.All(16)}, Children: []core.Node{core.Dynamic(func(cx *core.Scope) core.Node {
			if f.store.State() != prefs.Ready {
				return core.View{}
			}
			return local.New(cx)
		})}}
	}, nsgotest.Environment(core.Environment{Locale: "zh-Hans", Idiom: core.IdiomDesktop}), nsgotest.Size(900, 2400))
	f.app.WaitUntil(5*time.Second, func() bool { return f.store.State() == prefs.Ready })
	f.app.WaitFor("package-sample", 5*time.Second)
	return f
}

func (f *fixture) custom() map[string]any {
	m, _ := f.prefs.Get("custom_theme").(map[string]any)
	return m
}

func TestTheCardsAreTheOfferedThemesAndTheInstalledSkins(t *testing.T) {
	f := start(t, hostenv.PlatformMacOS, nil, platform.CanOpenDirectory)
	for _, id := range []string{"theme-system", "theme-shuishan", "theme-light", "theme-custom", "package-sample", "package-dusk", "package-wide"} {
		f.app.Find(id)
	}
	if f.app.Exists("theme-native") {
		t.Error("the iOS-only native theme is offered on macOS")
	}
	f.app.Find("theme-system-in-use")
	f.app.Find("text:基于 夜间")
	f.app.Find("text:sample · v1.0 · 水杉")
	f.app.Find("text:深色皮肤，用在深色模式")
}

func TestChoosingABuiltInThemeSavesIt(t *testing.T) {
	f := start(t, hostenv.PlatformMacOS, nil)
	f.app.Press("theme-night-switch")
	f.app.WaitUntil(5*time.Second, func() bool { return f.prefs.Get("global_theme") == "night" })
	f.app.WaitFor("theme-night-in-use", 5*time.Second)
}

func TestASkinGoesInTheSlotOfItsBaseAndComesOutAgain(t *testing.T) {
	f := start(t, hostenv.PlatformMacOS, nil)
	f.app.Press("package-dusk-switch")
	f.app.WaitUntil(5*time.Second, func() bool { return f.prefs.Get("global_theme") == "custom" })
	c := f.custom()
	if c["candidate_skin_dark"] != "dusk" || c["base"] != "night" || c["candidate_skin"] != nil {
		t.Fatalf("custom_theme %v", c)
	}
	if n := len(f.core.CallsTo("settings.save_preferences")); n != 1 {
		t.Errorf("%d saves for one choice", n)
	}
	f.app.WaitFor("package-dusk-in-use", 5*time.Second)
	f.app.WaitFor("text:浅色模式不用皮肤，深色模式用「暮色」。", 5*time.Second)
	if f.app.Exists("theme-custom-in-use") {
		t.Error("the plain custom card shows in use while a skin is")
	}

	f.app.Press("package-dusk-switch")
	f.app.WaitUntil(5*time.Second, func() bool { return f.custom()["candidate_skin_dark"] == nil })
	if f.custom()["base"] != "system" {
		t.Errorf("taking off the last skin left base %v", f.custom()["base"])
	}
}

func TestTheSkinCardsPreviewWhatResolveThemeDraws(t *testing.T) {
	f := start(t, hostenv.PlatformMacOS, nil)
	f.app.WaitUntil(5*time.Second, func() bool {
		return f.app.Exists("package-sample-vertical-card") &&
			f.app.Find("package-sample-vertical-card").Style.Background == core.RGB(0x123456)
	})
	var asked bool
	for _, call := range f.core.CallsTo("resolve_theme") {
		var req candidatepreview.ResolveRequest
		_ = json.Unmarshal(call.Params, &req)
		if req.GlobalTheme == "custom" && candidatepreview.SkinFor(req.CustomTheme, req.Dark) == "sample" && req.SkinsDirectory == f.fake.SkinsDir() {
			asked = true
		}
	}
	if !asked {
		t.Error("the sample card was not resolved over the skin root")
	}
	// The dark skin over a dark base previews dark whatever the mode.
	f.app.WaitUntil(5*time.Second, func() bool {
		return f.app.Exists("package-dusk-vertical-card") && f.app.Find("package-dusk-vertical-card").Style.Background == core.RGB(0x654321)
	})
	if f.app.Exists("package-dusk-preview-mode") {
		t.Error("a fixed-appearance skin offers a preview toggle")
	}
}

func TestASkinTheLayoutCannotDrawCannotBeChosen(t *testing.T) {
	f := start(t, hostenv.PlatformMacOS, nil)
	f.app.Find("text:当前布局或明暗模式不受支持（horizontal，light/dark）")
	if f.app.Enabled("package-wide-switch") {
		t.Error("an unsupported skin can be switched on")
	}
}

func TestAToolbarStylesheetIsCheckedButDrawnByTheInputMethodOnly(t *testing.T) {
	f := start(t, hostenv.PlatformMacOS, nil)
	sheet := "toolbar.css"
	styled := previewtest.Package("styled", "样式", "system", []string{"vertical"}, []string{"light", "dark"})
	styled.ToolbarStylesheet = &sheet
	broken := previewtest.Package("broken", "坏样式", "system", []string{"vertical"}, []string{"light", "dark"})
	broken.ToolbarStylesheet = &sheet
	f.fake.BrokenSheets["broken"] = true
	f.fake.SetPackages(append(packages(), styled, broken)...)
	f.app.Press("skin-refresh")
	f.app.WaitFor("package-styled", 5*time.Second)
	f.app.WaitUntil(5*time.Second, func() bool {
		return f.app.Exists("package-styled-note-1") && f.app.Find("package-styled-note-1").Text == "当前宿主不支持外部工具栏样式。" &&
			f.app.Exists("package-broken-note-1") && f.app.Find("package-broken-note-1").Text == "工具栏样式加载失败，保留基础预览。可刷新皮肤重试。"
	})
}

func TestDeletingASkinAsksFirstAndRemovesItsCard(t *testing.T) {
	f := start(t, hostenv.PlatformMacOS, nil)
	f.app.Press("package-sample-delete")
	f.app.WaitFor("delete-confirm", 5*time.Second)
	f.app.Press("delete-confirm-button")
	f.app.WaitForGone("package-sample", 5*time.Second)
	calls := f.core.CallsTo("skin_delete")
	if len(calls) != 1 {
		t.Fatalf("%d deletions", len(calls))
	}
	var req map[string]string
	_ = json.Unmarshal(calls[0].Params, &req)
	if req["id"] != "sample" || req["directory"] != f.fake.SkinsDir() || req["preferences_directory"] != f.dir {
		t.Errorf("skin_delete %v", req)
	}
	f.app.WaitFor("text:已删除「样例」。", 5*time.Second)
}

func TestCancellingADeletionKeepsTheSkin(t *testing.T) {
	f := start(t, hostenv.PlatformMacOS, nil)
	f.app.Press("package-sample-delete")
	f.app.WaitFor("delete-confirm", 5*time.Second)
	f.app.Press("delete-cancel")
	f.app.WaitForGone("delete-confirm", 5*time.Second)
	if len(f.core.CallsTo("skin_delete")) != 0 || !f.app.Exists("package-sample") {
		t.Error("cancelling deleted the skin")
	}
}

func TestASkinStillInASlotIsNotDeleted(t *testing.T) {
	f := start(t, hostenv.PlatformMacOS, map[string]any{"global_theme": "light", "theme": "light", "candidate_layout": "vertical",
		"custom_theme": map[string]any{"candidate_skin": "sample"}})
	f.fake.InUse["sample"] = true
	f.app.Press("package-sample-delete")
	f.app.WaitFor("delete-confirm", 5*time.Second)
	f.app.Press("delete-confirm-button")
	f.app.WaitFor("delete-notice", 5*time.Second)
	if got := f.app.Find("delete-notice").Text; got != "自定义主题里还留着「样例」，切回自定义主题时会用上它。先打开再关掉它的开关，把它从自定义主题里取下，再删除。这样做会换成自定义主题，删完再选回原来的主题。" {
		t.Errorf("notice %q", got)
	}
	f.app.Find("package-sample")
}

func TestTheFolderRowRevealsTheSkinRootAndRescans(t *testing.T) {
	f := start(t, hostenv.PlatformMacOS, nil, platform.CanOpenDirectory)
	if got := f.app.Find("external-status").Text; got != f.fake.SkinsDir() {
		t.Errorf("status %q", got)
	}
	f.app.Press("skin-folder")
	f.app.WaitUntil(5*time.Second, func() bool { return len(f.shell.seen()) == 1 })
	if got := f.shell.seen()[0]; got != filepath.Join(f.dir, "skins") {
		t.Errorf("revealed %q", got)
	}
	// Creating the folder is the shell's (settings-host's macos.open_directory, which refuses a symbolic link on the way); the page must not create it through one.
	if _, err := os.Lstat(filepath.Join(f.dir, "skins")); !os.IsNotExist(err) {
		t.Errorf("the page created the skin root itself: %v", err)
	}
	scans := len(f.core.CallsTo("skin.catalog"))
	f.fake.SetPackages(packages()[:1]...)
	f.app.Press("skin-refresh")
	f.app.WaitForGone("package-dusk", 5*time.Second)
	if len(f.core.CallsTo("skin.catalog")) <= scans {
		t.Error("refreshing did not scan")
	}
}

func TestDesktopsThatCannotRevealAFolderImportOne(t *testing.T) {
	f := start(t, hostenv.PlatformWindows, nil)
	picked := filepath.Join(t.TempDir(), "my-skin")
	f.app.PickDirectories = func(core.DirectoriesRequest) []core.Directory {
		return []core.Directory{{Name: "my-skin", Path: picked}}
	}
	f.app.Find("text:导入皮肤")
	scans := len(f.core.CallsTo("skin.catalog"))
	f.app.Press("skin-folder")
	f.app.WaitUntil(5*time.Second, func() bool { return len(f.fake.ImportedFolders()) == 1 })
	if got := f.fake.ImportedFolders()[0]; got != picked {
		t.Errorf("imported %q", got)
	}
	// The list catches up with the import by itself.
	f.app.WaitUntil(5*time.Second, func() bool { return len(f.core.CallsTo("skin.catalog")) > scans })
}

func TestTabMethodsMatchTheirDescription(t *testing.T) {
	f := start(t, hostenv.PlatformMacOS, nil)
	raw, err := f.core.Call(context.Background(), "dispatch.describe", nil)
	if err != nil {
		t.Fatal(err)
	}
	var env struct {
		Value rust.Describe `json:"value"`
	}
	if err := json.Unmarshal(raw, &env); err != nil {
		t.Fatal(err)
	}
	if err := rust.CheckMethods(env.Value,
		rust.Spec{Name: "theme_catalog", Args: []rust.Arg{}},
		rust.Spec{Name: "skin.catalog", Args: []rust.Arg{{Name: "preferences_directory", Enc: rust.EncText}}},
		rust.Spec{Name: "skin_delete", Args: []rust.Arg{{Name: "request", Enc: rust.EncJSON}}},
		rust.Spec{Name: "skin_import", Args: []rust.Arg{{Name: "request", Enc: rust.EncJSON}}, Job: rust.JobAllowed},
		rust.Spec{Name: "resolve_theme", Args: []rust.Arg{{Name: "request", Enc: rust.EncJSON}}},
	); err != nil {
		t.Fatal(err)
	}
}
