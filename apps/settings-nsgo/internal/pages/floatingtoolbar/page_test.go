package floatingtoolbar_test

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"

	"msime/settings-nsgo/internal/caps"
	"msime/settings-nsgo/internal/hostenv"
	"msime/settings-nsgo/internal/pages/floatingtoolbar"
	"msime/settings-nsgo/internal/prefs"
	"msime/settings-nsgo/internal/rust"
	"msime/settings-nsgo/internal/rust/rusttest"
	"msime/settings-nsgo/internal/shell"
	"msime/settings-nsgo/internal/widgets/candidatepreview/previewtest"
)

func TestMain(m *testing.M) { nsgotest.Main(m) }

const dir = "/prefs"

type fixture struct {
	app   *nsgotest.App
	core  *rusttest.Core
	prefs *rusttest.Preferences
	store *prefs.Store
}

func host(platform string, extra map[string]any) map[string]json.RawMessage {
	m := map[string]any{"platform": platform, "floating_toolbar": true, "floating_toolbar_appearance": true,
		"floating_toolbar_components": true, "floating_toolbar_idle_behavior": true, "floating_toolbar_handwriting": true,
		"floating_toolbar_voice": true, "floating_toolbar_input_scheme": true, "surface_themes_follow": true}
	for k, v := range extra {
		m[k] = v
	}
	out := map[string]json.RawMessage{}
	for k, v := range m {
		b, _ := json.Marshal(v)
		out[k] = b
	}
	return out
}

func start(t *testing.T, platform string, h map[string]json.RawMessage, doc map[string]any) *fixture {
	t.Helper()
	f := &fixture{core: rusttest.New(rusttest.Options{Platform: platform})}
	f.prefs = f.core.ServePreferences(dir, doc)
	previewtest.Serve(f.core, dir)
	f.app = nsgotest.Start(t, func(cx *core.Scope) core.Node {
		client, err := rust.NewClient(context.Background(), f.core, rust.Options{Graph: cx, PollWait: 200 * time.Millisecond})
		if err != nil {
			t.Fatalf("NewClient: %v", err)
		}
		cx.Cleanup(func() { _ = client.Close() })
		f.store = prefs.Open(cx, client, dir)
		shell.Provide(cx, shell.Deps{Env: hostenv.Env{Platform: platform}, Paths: hostenv.Paths{PreferencesDirectory: dir},
			Client: client, Prefs: f.store, Caps: caps.Caps{Platform: platform, Host: h}})
		return core.View{Style: core.Style{Padding: core.All(16)}, Children: []core.Node{core.Dynamic(func(cx *core.Scope) core.Node {
			if f.store.State() != prefs.Ready {
				return core.View{}
			}
			return floatingtoolbar.New(cx)
		})}}
	}, nsgotest.Environment(core.Environment{Locale: "zh-Hans", Idiom: core.IdiomDesktop}), nsgotest.Size(900, 1400))
	f.app.WaitUntil(5*time.Second, func() bool { return f.store.State() == prefs.Ready })
	return f
}

func (f *fixture) toolbar(t *testing.T) map[string]any {
	t.Helper()
	m, _ := f.prefs.Get("floating_toolbar").(map[string]any)
	return m
}

func TestAButtonWritesTheWholeToolbarAndShowsInThePreview(t *testing.T) {
	f := start(t, hostenv.PlatformMacOS, host("macos", nil), map[string]any{"theme": "light", "global_theme": "light"})
	f.app.WaitFor("toolbar-preview-bar", 5*time.Second)
	if f.app.Exists("toolbar-preview-emoji") {
		t.Fatal("the emoji button shows while off by default")
	}
	f.app.Press("button-emoji")
	f.app.WaitUntil(5*time.Second, func() bool { return f.prefs.Revision() == 2 })
	tb := f.toolbar(t)
	if tb["emoji"] != true || tb["settings"] != true || tb["scale_percent"] != json.Number("100") || tb["auto_hide_delay"] != json.Number("5") {
		t.Errorf("floating_toolbar %v", tb)
	}
	if len(tb) != len(floatingtoolbar.Defaults) {
		t.Errorf("floating_toolbar has %d members, want the %d of the defaults", len(tb), len(floatingtoolbar.Defaults))
	}
	f.app.WaitFor("toolbar-preview-emoji", 5*time.Second)
}

func TestTheSizeWritesZoomAndIconTogether(t *testing.T) {
	f := start(t, hostenv.PlatformMacOS, host("macos", nil), map[string]any{
		"floating_toolbar": map[string]any{"scale_percent": 125, "font_size": 20}})
	f.app.Find("text:自定义（缩放 125%，图标 20）")
	f.app.Press("size-select")
	f.app.Press("role:option 175%")
	f.app.WaitUntil(5*time.Second, func() bool { return f.prefs.Revision() == 2 })
	tb := f.toolbar(t)
	if tb["scale_percent"] != json.Number("150") || tb["font_size"] != json.Number("28") {
		t.Errorf("size wrote %v", tb)
	}
	if n := len(f.core.CallsTo("settings.save_preferences")); n != 1 {
		t.Errorf("%d saves", n)
	}
	f.app.WaitForGone("text:自定义（缩放 125%，图标 20）", 5*time.Second)
}

func TestTheDelayStaysButIsOffWhileAutoHideIs(t *testing.T) {
	f := start(t, hostenv.PlatformWindows, host("windows", nil), map[string]any{"floating_toolbar": map[string]any{"auto_hide_delay": 90}})
	f.app.Find("auto-hide-delay")
	if f.app.Find("auto-hide-delay-status").Text != "5 秒" {
		t.Errorf("an out-of-range delay reads %q", f.app.Find("auto-hide-delay-status").Text)
	}
	if f.app.Enabled("auto-hide-delay-slider") {
		t.Error("the delay can be moved while auto-hide is off")
	}
	f.app.Press("auto-hide-switch")
	f.app.WaitUntil(5*time.Second, func() bool { return f.app.Enabled("auto-hide-delay-slider") })
}

func TestHostsWithoutAButtonDoNotOfferIt(t *testing.T) {
	f := start(t, hostenv.PlatformWindows, host("windows", map[string]any{"floating_toolbar_voice": false, "floating_toolbar_idle_behavior": false}), nil)
	f.app.Find("button-handwriting")
	if f.app.Exists("button-voice") {
		t.Error("the voice button is offered where the host has none")
	}
	if f.app.Exists("auto-hide") || f.app.Exists("shadow") {
		t.Error("idle behaviour rows show where the host does not read them")
	}
}

func TestLinuxMenuToolbarsGetANoteInsteadOfAPreview(t *testing.T) {
	f := start(t, hostenv.PlatformLinux, host("linux", map[string]any{"floating_toolbar_appearance": false}), nil)
	f.app.Find("menu-notice-note")
	f.app.Find("text:在输入法菜单显示工具栏")
	f.app.Find("label:按钮的说明")
	if f.app.Exists("toolbar-preview") || f.app.Exists("group-size") || f.app.Exists("auto-hide") {
		t.Error("a menu-only host shows the floating window's preview, size or idle rows")
	}
}

func TestGnomeShellSaysTheSwitchDoesNotApply(t *testing.T) {
	f := start(t, hostenv.PlatformLinux, host("linux", map[string]any{"floating_toolbar_appearance": false, "candidate_panel_limit": "gnome_shell"}), nil)
	if f.app.Find("enabled-status").Text != "当前 GNOME 桌面的输入源菜单没有「工具栏」子菜单，这个开关在这里不生效" {
		t.Errorf("status %q", f.app.Find("enabled-status").Text)
	}
}

func TestLinuxFloatingWindowsExplainWhereTheyShow(t *testing.T) {
	f := start(t, hostenv.PlatformLinux, host("linux", nil), nil)
	f.app.WaitFor("toolbar-preview-bar", 5*time.Second)
	f.app.Find("preview-group-note")
}
