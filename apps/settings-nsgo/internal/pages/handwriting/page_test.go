package handwriting_test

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
	"msime/settings-nsgo/internal/pages/handwriting"
	"msime/settings-nsgo/internal/platform"
	"msime/settings-nsgo/internal/prefs"
	"msime/settings-nsgo/internal/rust"
	"msime/settings-nsgo/internal/rust/rusttest"
	"msime/settings-nsgo/internal/shell"
)

func TestMain(m *testing.M) { nsgotest.Main(m) }

const dir = "/prefs"

// recorder is a platform shell that records what the page asks for instead of launching anything.
type recorder struct {
	can    map[platform.Capability]bool
	mu     sync.Mutex
	panels []string
	native []string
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
func (r *recorder) CallNative(_ context.Context, name string, _ any) (any, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.native = append(r.native, name)
	return nil, nil
}

func (r *recorder) seen(list *[]string) []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]string(nil), *list...)
}

type fixture struct {
	app   *nsgotest.App
	core  *rusttest.Core
	prefs *rusttest.Preferences
	shell *recorder
	store *prefs.Store
}

// start runs the handwriting page as the shell would show it on platform, over an in-memory core.
func start(t *testing.T, platformName string, can ...platform.Capability) *fixture {
	t.Helper()
	f := &fixture{core: rusttest.New(rusttest.Options{Platform: platformName}), shell: &recorder{can: map[platform.Capability]bool{}}}
	for _, c := range can {
		f.shell.can[c] = true
	}
	f.prefs = f.core.ServePreferences(dir, map[string]any{"handwriting_theme": "follow", "candidate_page_size": 7})
	idiom := core.IdiomDesktop
	if hostenv.IsMobile(platformName) {
		idiom = core.IdiomPhone
	}
	f.app = nsgotest.Start(t, func(cx *core.Scope) core.Node {
		client, err := rust.NewClient(context.Background(), f.core, rust.Options{Graph: cx, PollWait: 200 * time.Millisecond})
		if err != nil {
			t.Fatalf("NewClient: %v", err)
		}
		cx.Cleanup(func() { _ = client.Close() })
		f.store = prefs.Open(cx, client, dir)
		shell.Provide(cx, shell.Deps{
			Env:    hostenv.Env{Platform: platformName, Mobile: hostenv.IsMobile(platformName)},
			Paths:  hostenv.Paths{PreferencesDirectory: dir},
			Client: client,
			Prefs:  f.store,
			Caps:   caps.Caps{Platform: platformName, Mobile: hostenv.IsMobile(platformName), Shell: f.shell},
			Shell:  f.shell,
		})
		return core.View{Style: core.Style{Padding: core.All(16), Gap: 12}, Children: []core.Node{
			prefs.StatusBanner(cx, f.store),
			handwriting.New(cx),
		}}
	}, nsgotest.Environment(core.Environment{Locale: "zh-Hans", Idiom: idiom}), nsgotest.Size(720, 640))
	f.app.WaitUntil(5*time.Second, func() bool { return f.store.State() == prefs.Ready })
	f.app.WaitUntil(5*time.Second, func() bool { return len(f.core.Watched()) == 1 })
	return f
}

func (f *fixture) chooseTheme(label string) {
	f.app.Press("board-theme-select")
	f.app.Press("role:option " + label)
}

func TestChoosingAThemeSavesOnceAtTheNextRevision(t *testing.T) {
	f := start(t, hostenv.PlatformMacOS, platform.CanOpenPanel)
	f.chooseTheme("深色")
	f.app.WaitUntil(5*time.Second, func() bool { return f.prefs.Revision() == 2 })
	if got := f.prefs.Get("handwriting_theme"); got != "dark" {
		t.Fatalf("handwriting_theme = %v, want dark", got)
	}
	if got := f.prefs.Get("candidate_page_size"); got != json.Number("7") {
		t.Errorf("an untouched preference became %#v", got)
	}
	saves := f.core.CallsTo("settings.save_preferences")
	if len(saves) != 1 {
		t.Fatalf("%d saves, want 1", len(saves))
	}
	var req struct {
		Directory        string `json:"directory"`
		ExpectedRevision uint64 `json:"expected_revision"`
		Snapshot         struct {
			FormatVersion int `json:"format_version"`
		} `json:"snapshot"`
	}
	if err := json.Unmarshal(saves[0].Params, &req); err != nil || req.Directory != dir || req.ExpectedRevision != 1 || req.Snapshot.FormatVersion != 1 {
		t.Errorf("save request %s", saves[0].Params)
	}
	f.app.WaitUntil(5*time.Second, func() bool { return f.store.Revision() == 2 && !f.store.Dirty() })
	if !f.app.Exists("text:深色") {
		t.Error("the select does not show the saved theme")
	}
}

func TestAnOutsideWriteRefreshesThePage(t *testing.T) {
	f := start(t, hostenv.PlatformMacOS, platform.CanOpenPanel)
	if !f.app.Exists("text:跟随颜色模式") {
		t.Fatal("the loaded theme is not shown")
	}
	f.prefs.Write("handwriting_theme", "light")
	f.app.WaitFor("text:浅色", 5*time.Second)
	if f.store.Revision() != 2 || len(f.core.CallsTo("settings.save_preferences")) != 0 {
		t.Errorf("revision %d after an outside write, saves %d", f.store.Revision(), len(f.core.CallsTo("settings.save_preferences")))
	}
}

func TestAConflictShowsTheBannerAndReappliesTheEdit(t *testing.T) {
	f := start(t, hostenv.PlatformMacOS, platform.CanOpenPanel)
	f.prefs.RejectNextSave(rusttest.Failf(rusttest.ConflictError, nil))
	f.chooseTheme("深色")
	f.app.WaitFor("prefs-conflict", 5*time.Second)
	if !f.app.Exists("text:深色") {
		t.Error("the kept edit is not shown over the reloaded file")
	}
	f.app.Press("prefs-reapply")
	f.app.WaitForGone("prefs-conflict", 5*time.Second)
	f.app.WaitUntil(5*time.Second, func() bool { return f.prefs.Get("handwriting_theme") == "dark" })
}

func TestDiscardingAfterAConflictShowsTheFile(t *testing.T) {
	f := start(t, hostenv.PlatformMacOS, platform.CanOpenPanel)
	f.prefs.RejectNextSave(rusttest.Failf(rusttest.ConflictError, nil))
	f.chooseTheme("深色")
	f.app.WaitFor("prefs-conflict", 5*time.Second)
	f.app.Press("prefs-discard")
	f.app.WaitForGone("prefs-conflict", 5*time.Second)
	f.app.WaitFor("text:跟随颜色模式", 5*time.Second)
	if f.prefs.Get("handwriting_theme") != "follow" || len(f.core.CallsTo("settings.save_preferences")) != 1 {
		t.Errorf("discarding saved: theme %v, %d saves", f.prefs.Get("handwriting_theme"), len(f.core.CallsTo("settings.save_preferences")))
	}
}

func TestARefusedSaveShowsWhyAndTheFile(t *testing.T) {
	f := start(t, hostenv.PlatformMacOS, platform.CanOpenPanel)
	f.prefs.RejectNextSave(rusttest.Failf("unsupported preferences format", nil))
	f.chooseTheme("深色")
	f.app.WaitFor("prefs-save-error", 5*time.Second)
	if !f.app.Exists("prefs-save-error >> text:unsupported preferences format") {
		t.Errorf("the banner does not say why: %v", f.app.Texts())
	}
	f.app.WaitFor("text:跟随颜色模式", 5*time.Second)
}

func TestTheBoardOpensAsADesktopPanel(t *testing.T) {
	f := start(t, hostenv.PlatformMacOS, platform.CanOpenPanel)
	f.app.Find("label:打开手写识别板的说明")
	f.app.Press("open-board-button")
	f.app.WaitUntil(5*time.Second, func() bool { return len(f.shell.seen(&f.shell.panels)) == 1 })
	if got := f.shell.seen(&f.shell.panels); got[0] != handwriting.PanelSurface {
		t.Errorf("opened %v", got)
	}
}

func TestWithoutPanelsTheBoardRowGivesWayToANote(t *testing.T) {
	f := start(t, hostenv.PlatformLinux, platform.CanOpenURL)
	if f.app.Exists("open-board") {
		t.Fatal("the open row shows where panels cannot open")
	}
	f.app.Find("board-group-note")
	f.app.Find("board-theme")
}

func TestPhonesShowTheKeyboardsHandwriting(t *testing.T) {
	f := start(t, hostenv.PlatformAndroid, platform.CanCallNative, platform.CanOpenURL, platform.CanOpenLegacy)
	f.app.Find("text:Android 键盘手写")
	f.app.Find("label:Android 键盘手写的说明")
	if f.app.Exists("board-theme") || f.app.Exists("open-board") {
		t.Fatal("desktop rows show on a phone")
	}
	f.app.Press("system-settings-button")
	f.app.WaitUntil(5*time.Second, func() bool { return len(f.shell.seen(&f.shell.native)) == 1 })
	if got := f.shell.seen(&f.shell.native); got[0] != platform.NativeOpenIMESettings {
		t.Errorf("native calls %v", got)
	}
	f.app.Press("sdk-privacy-button")
	f.app.WaitUntil(5*time.Second, func() bool { return len(f.shell.seen(&f.shell.urls)) == 1 })
	if got := f.shell.seen(&f.shell.urls); got[0] != handwriting.SDKPrivacyURL {
		t.Errorf("opened %v", got)
	}
}

func TestPageMethodsMatchTheirDescription(t *testing.T) {
	f := start(t, hostenv.PlatformMacOS)
	var d rust.Describe
	if err := json.Unmarshal(describe(t, f.core), &d); err != nil {
		t.Fatal(err)
	}
	if err := rust.CheckMethods(d,
		rust.Spec{Name: "load_preferences", Args: []rust.Arg{{Name: "directory", Enc: rust.EncText}}},
		rust.Spec{Name: "settings.save_preferences"},
	); err != nil {
		t.Fatal(err)
	}
}

func describe(t *testing.T, c *rusttest.Core) json.RawMessage {
	t.Helper()
	raw, err := c.Call(context.Background(), "dispatch.describe", nil)
	if err != nil {
		t.Fatal(err)
	}
	var env struct {
		Value json.RawMessage `json:"value"`
	}
	if err := json.Unmarshal(raw, &env); err != nil {
		t.Fatal(err)
	}
	return env.Value
}
