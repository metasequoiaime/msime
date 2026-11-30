package theme_test

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"

	"msime/settings-nsgo/internal/caps"
	"msime/settings-nsgo/internal/hostenv"
	"msime/settings-nsgo/internal/pages/skin/theme"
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

func start(t *testing.T, platform string, host map[string]any, doc map[string]any) *fixture {
	t.Helper()
	f := &fixture{core: rusttest.New(rusttest.Options{Platform: platform})}
	f.prefs = f.core.ServePreferences(dir, doc)
	previewtest.Serve(f.core, dir)
	h := map[string]json.RawMessage{}
	for k, v := range host {
		b, _ := json.Marshal(v)
		h[k] = b
	}
	mobile := hostenv.IsMobile(platform)
	f.app = nsgotest.Start(t, func(cx *core.Scope) core.Node {
		client, err := rust.NewClient(context.Background(), f.core, rust.Options{Graph: cx, PollWait: 200 * time.Millisecond})
		if err != nil {
			t.Fatalf("NewClient: %v", err)
		}
		cx.Cleanup(func() { _ = client.Close() })
		f.store = prefs.Open(cx, client, dir)
		shell.Provide(cx, shell.Deps{Env: hostenv.Env{Platform: platform, Mobile: mobile}, Paths: hostenv.Paths{PreferencesDirectory: dir},
			Client: client, Prefs: f.store, Caps: caps.Caps{Platform: platform, Mobile: mobile, Host: h}})
		return core.View{Style: core.Style{Padding: core.All(16)}, Children: []core.Node{core.Dynamic(func(cx *core.Scope) core.Node {
			if f.store.State() != prefs.Ready {
				return core.View{}
			}
			return theme.New(cx)
		})}}
	}, nsgotest.Environment(core.Environment{Locale: "zh-Hans", Idiom: core.IdiomDesktop}), nsgotest.Size(900, 2400))
	f.app.WaitUntil(5*time.Second, func() bool { return f.store.State() == prefs.Ready })
	return f
}

func followHost() map[string]any {
	return map[string]any{"platform": "macos", "surface_themes_follow": true, "candidate_row_colors": true,
		"candidate_selection_appearance": true, "candidate_border_color": true, "candidate_number_color": false}
}

func (f *fixture) colors() map[string]any {
	c, _ := f.prefs.Get("custom_theme").(map[string]any)
	colors, _ := c["candidate_colors"].(map[string]any)
	return colors
}

func TestTheColourModeSavesAndThePreviewFollowsTheTheme(t *testing.T) {
	f := start(t, hostenv.PlatformMacOS, followHost(), map[string]any{"theme": "system", "global_theme": "light"})
	f.app.WaitFor("candidate-preview-card", 5*time.Second)
	f.app.Press("mode-dark")
	f.app.WaitUntil(5*time.Second, func() bool { return f.prefs.Get("theme") == "dark" })
}

func TestHostsWhereSurfacesFollowOnlyKeepTheCandidateWindowsOwnMode(t *testing.T) {
	f := start(t, hostenv.PlatformMacOS, followHost(), map[string]any{"candidate_theme": "follow"})
	f.app.Find("mode >> candidate-theme")
	if f.app.Exists("advanced") {
		t.Fatal("the 高级 group shows where every surface follows the colour mode")
	}
	if f.app.Exists("color-number") {
		t.Error("the number picker shows where the host's numbers follow the theme")
	}
	f.app.Press("candidate-theme-select")
	f.app.Press("role:option 深色")
	f.app.WaitUntil(5*time.Second, func() bool { return f.prefs.Get("candidate_theme") == "dark" })
}

func TestOtherHostsListEachSurfaceUnderAdvanced(t *testing.T) {
	f := start(t, hostenv.PlatformWindows, map[string]any{"platform": "windows", "floating_toolbar": true, "panel_windows": true,
		"candidate_row_colors": true, "candidate_selection_appearance": true, "candidate_border_color": true}, nil)
	for _, id := range []string{"settings-theme", "screen-keyboard-theme", "candidate-theme", "toolbar-theme", "menu-theme", "emoji-theme", "handwriting-theme", "voice-theme"} {
		f.app.Find("advanced >> " + id)
	}
	f.app.Press("toolbar-theme-select")
	f.app.Press("role:option 浅色")
	f.app.WaitUntil(5*time.Second, func() bool { return f.prefs.Get("toolbar_theme") == "light" })
}

func TestLinuxHasNoToolbarOrMenuOverride(t *testing.T) {
	f := start(t, hostenv.PlatformLinux, map[string]any{"platform": "linux", "floating_toolbar": true, "panel_windows": true,
		"candidate_row_colors": true, "candidate_selection_appearance": false, "candidate_border_color": true}, nil)
	f.app.Find("advanced >> emoji-theme")
	if f.app.Exists("toolbar-theme") || f.app.Exists("menu-theme") {
		t.Error("Linux offers overrides its hosts do not read")
	}
	f.app.Press("custom-colors >> role:button")
	f.app.WaitFor("no-hover", 5*time.Second)
	if got := f.app.Find("no-hover").Text; got != "悬停颜色不支持；边框仅在 Fcitx5 经典界面绘制，IBus 候选窗口无边框。" {
		t.Errorf("note %q", got)
	}
	f.app.Find("label:候选编号颜色的说明")
}

func TestFollowingTheThemeAgainClearsOnlyThatColour(t *testing.T) {
	f := start(t, hostenv.PlatformMacOS, followHost(), map[string]any{"global_theme": "light",
		"custom_theme": map[string]any{"base": "night", "candidate_colors": map[string]any{"text": "#112233", "surface": "#445566"}}})
	f.app.Press("custom-colors >> role:button")
	f.app.WaitFor("color-text", 5*time.Second)
	if got := f.app.Find("color-text-status").Text; got != "#112233" {
		t.Errorf("status %q", got)
	}
	f.app.Press("color-text-follow")
	f.app.WaitUntil(5*time.Second, func() bool { return f.colors()["text"] == nil && f.prefs.Revision() == 2 })
	if f.prefs.Get("global_theme") != "light" || f.colors()["surface"] != "#445566" {
		t.Errorf("clearing a colour changed more: theme %v, colours %v", f.prefs.Get("global_theme"), f.colors())
	}
	if f.app.Enabled("color-border-follow") {
		t.Error("a colour that already follows the theme can be reset")
	}
}

func TestTheSelectedTextColourGoesThroughTheCoresRule(t *testing.T) {
	f := start(t, hostenv.PlatformMacOS, followHost(), map[string]any{"global_theme": "custom",
		"custom_theme": map[string]any{"base": "system", "candidate_skin": "sample", "candidate_colors": map[string]any{"selected_text": "#ff0000"}}})
	f.app.Press("custom-colors >> role:button")
	f.app.WaitFor("color-selected_text", 5*time.Second)
	f.app.Press("color-selected_text-follow")
	f.app.WaitUntil(5*time.Second, func() bool { return f.prefs.Revision() == 2 })
	calls := f.core.CallsTo("candidate_color_update")
	if len(calls) != 1 {
		t.Fatalf("%d candidate_color_update calls", len(calls))
	}
	var req map[string]any
	_ = json.Unmarshal(calls[0].Params, &req)
	if req["current"] != "custom" || req["value"] != nil {
		t.Errorf("request %v", req)
	}
	c, _ := f.prefs.Get("custom_theme").(map[string]any)
	if f.colors()["selected_text"] != nil || c["candidate_skin"] != "sample" {
		t.Errorf("clearing the selected text colour changed the skins: %v", c)
	}
}

func TestPhonesDoNotOfferThePickers(t *testing.T) {
	f := start(t, hostenv.PlatformAndroid, map[string]any{"platform": "android"}, nil)
	f.app.Find("mode")
	if f.app.Exists("custom") {
		t.Error("phones show the candidate colour pickers")
	}
	f.app.Find("text:候选栏主题")
}
