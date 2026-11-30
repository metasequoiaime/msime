package appearance_test

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"

	"msime/settings-nsgo/internal/caps"
	"msime/settings-nsgo/internal/hostenv"
	"msime/settings-nsgo/internal/pages/appearance"
	"msime/settings-nsgo/internal/prefs"
	"msime/settings-nsgo/internal/rust"
	"msime/settings-nsgo/internal/rust/rusttest"
	"msime/settings-nsgo/internal/shell"
	"msime/settings-nsgo/internal/widgets/candidatepreview"
	"msime/settings-nsgo/internal/widgets/candidatepreview/previewtest"
)

func TestMain(m *testing.M) { nsgotest.Main(m) }

const dir = "/prefs"

type fixture struct {
	app   *nsgotest.App
	core  *rusttest.Core
	prefs *rusttest.Preferences
	fake  *previewtest.Fake
	store *prefs.Store
}

// desktopHost is what settings.host_capabilities reports for a macOS host, the members the page reads.
func desktopHost(platform string) map[string]any {
	return map[string]any{
		"platform": platform, "candidate_font_controls": true, "candidate_preedit_font": true, "candidate_english_font": false,
		"candidate_window_scale": true, "candidate_window_opacity": true, "candidate_corner_radius": true, "candidate_padding": true,
		"candidate_item_geometry": false, "candidate_page_number": true, "app_logo": true, "expand_candidates": true,
		"candidate_follow_cursor": false, "max_candidate_page_size": 10, "shuangpin_preedit": true,
	}
}

func encode(t *testing.T, m map[string]any) map[string]json.RawMessage {
	t.Helper()
	out := map[string]json.RawMessage{}
	for k, v := range m {
		b, err := json.Marshal(v)
		if err != nil {
			t.Fatal(err)
		}
		out[k] = b
	}
	return out
}

func baseDoc() map[string]any {
	return map[string]any{
		"global_theme": "light", "theme": "light", "candidate_theme": "follow", "candidate_layout": "vertical",
		"candidate_page_size": 6, "candidate_font_family": "Noto Sans SC", "candidate_fallback_fonts": []any{"Noto Sans SC", "Microsoft YaHei"},
		"candidate_font_size": 18, "candidate_preedit_font_size": 15, "candidate_scale_percent": 100, "candidate_opacity_percent": 100,
		"show_app_logo": false, "scheme": "quanpin",
	}
}

func start(t *testing.T, platform string, host map[string]any, doc map[string]any, setup ...func(*previewtest.Fake)) *fixture {
	t.Helper()
	f := &fixture{core: rusttest.New(rusttest.Options{Platform: platform})}
	f.prefs = f.core.ServePreferences(dir, doc)
	f.fake = previewtest.Serve(f.core, dir)
	for _, s := range setup {
		s(f.fake)
	}
	mobile := hostenv.IsMobile(platform)
	idiom := core.IdiomDesktop
	if mobile {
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
			Env:    hostenv.Env{Platform: platform, Mobile: mobile},
			Paths:  hostenv.Paths{PreferencesDirectory: dir},
			Client: client,
			Prefs:  f.store,
			Caps:   caps.Caps{Platform: platform, Mobile: mobile, Host: encode(t, host)},
		})
		return ui(cx, f.store)
	}, nsgotest.Environment(core.Environment{Locale: "zh-Hans", Idiom: idiom}), nsgotest.Size(900, 1400))
	f.app.WaitUntil(5*time.Second, func() bool { return f.store.State() == prefs.Ready })
	// Another process's write reaches the store through its watch, which the store asks for on a goroutine: a test's prefs.Write before it is in place is never heard.
	f.app.WaitUntil(5*time.Second, func() bool { return len(f.core.Watched()) == 1 })
	return f
}

func ui(cx *core.Scope, st *prefs.Store) core.Node {
	return core.View{Style: core.Style{Padding: core.All(16), Gap: 12}, Children: []core.Node{
		prefs.StatusBanner(cx, st),
		core.Dynamic(func(cx *core.Scope) core.Node {
			if st.State() != prefs.Ready {
				return core.View{}
			}
			return appearance.New(cx)
		}),
	}}
}

func (f *fixture) cardColor() core.Color {
	return f.app.Find("candidate-preview-card").Style.Background
}

func (f *fixture) waitCard(t *testing.T, want uint32) {
	t.Helper()
	f.app.WaitUntil(5*time.Second, func() bool {
		return f.app.Exists("candidate-preview-card") && f.cardColor() == core.RGB(want)
	})
}

// resolvedWith waits until some resolve_theme request satisfies ok. The preview resolves on goroutines of its own, so a request for a key that has since changed may reach the core after the one for the current key: the last request is not always the current one.
func (f *fixture) resolvedWith(t *testing.T, ok func(candidatepreview.ResolveRequest) bool) {
	t.Helper()
	f.app.WaitUntil(5*time.Second, func() bool {
		for _, c := range f.core.CallsTo("resolve_theme") {
			var req candidatepreview.ResolveRequest
			if json.Unmarshal(c.Params, &req) == nil && ok(req) {
				return true
			}
		}
		return false
	})
}

// lastResolve is the last resolve_theme request.
func (f *fixture) lastResolve(t *testing.T) candidatepreview.ResolveRequest {
	t.Helper()
	calls := f.core.CallsTo("resolve_theme")
	if len(calls) == 0 {
		t.Fatal("resolve_theme was never called")
	}
	var req candidatepreview.ResolveRequest
	if err := json.Unmarshal(calls[len(calls)-1].Params, &req); err != nil {
		t.Fatal(err)
	}
	return req
}

// waitText waits for the text view id to say want.
func (f *fixture) waitText(t *testing.T, id, want string) {
	t.Helper()
	f.app.WaitUntil(5*time.Second, func() bool { return f.app.Exists(id) && f.app.Find(id).Text == want })
}

func (f *fixture) saves() []rusttest.Call { return f.core.CallsTo("settings.save_preferences") }

func TestThePreviewDrawsTheThemeResolveThemeGives(t *testing.T) {
	f := start(t, hostenv.PlatformMacOS, desktopHost("macos"), baseDoc())
	// The card is white before resolve_theme answers as well, so the card alone does not show that it was asked.
	f.app.WaitUntil(5*time.Second, func() bool { return len(f.core.CallsTo("resolve_theme")) > 0 })
	f.waitCard(t, 0xFFFFFF)
	req := f.lastResolve(t)
	if req.GlobalTheme != "light" || req.Dark || req.Layout != "vertical" || req.SkinsDirectory != "" {
		t.Errorf("resolve_theme request %+v", req)
	}
	f.prefs.Write("global_theme", "night")
	f.waitCard(t, 0x101418)
	if f.app.Exists("candidate-preview-decoration") {
		t.Error("a built-in theme draws a skin decoration")
	}
}

func TestSwitchingSkinsChangesThePreviewAsResolveThemeSays(t *testing.T) {
	doc := baseDoc()
	doc["global_theme"] = "custom"
	doc["custom_theme"] = map[string]any{"base": "system", "candidate_skin": "sample"}
	f := start(t, hostenv.PlatformMacOS, desktopHost("macos"), doc, func(fake *previewtest.Fake) {
		sample := previewtest.Package("sample", "样例", "system", []string{"vertical", "horizontal"}, []string{"light", "dark"})
		deco := "images/deco.png"
		sample.DecorationTopDip, sample.DecorationWidthDip, sample.DecorationImage = 20, 60, &deco
		dusk := previewtest.Package("dusk", "暮色", "system", []string{"vertical"}, []string{"light", "dark"})
		fake.SetPackages(sample, dusk)
		fake.Images["sample/images/deco.png"] = previewtest.PNG(6, 2)
	})
	f.waitCard(t, 0x123456)
	if req := f.lastResolve(t); req.SkinsDirectory != f.fake.SkinsDir() || req.GlobalTheme != "custom" {
		t.Errorf("a skin resolved without the skin root: %+v", req)
	}
	f.app.WaitFor("candidate-preview-decoration", 5*time.Second)

	// Another skin in the slot: the preview follows resolve_theme's answer for it, without the first skin's art.
	f.prefs.Write("custom_theme", map[string]any{"base": "system", "candidate_skin": "dusk"})
	f.waitCard(t, 0x654321)
	f.app.WaitForGone("candidate-preview-decoration", 5*time.Second)

	// A layout the skin does not declare draws its base, as resolve_theme decides.
	f.prefs.Write("candidate_layout", "horizontal")
	f.app.WaitUntil(5*time.Second, func() bool { return f.cardColor() != core.RGB(0x654321) })
	f.resolvedWith(t, func(req candidatepreview.ResolveRequest) bool { return req.Layout == "horizontal" })
}

func TestAPresetWritesTheFamilyAndItsFallbackChainInOneSave(t *testing.T) {
	f := start(t, hostenv.PlatformMacOS, desktopHost("macos"), baseDoc())
	f.app.Press("appearance-tab-font")
	f.app.Press("preset-song")
	f.app.WaitUntil(5*time.Second, func() bool { return f.prefs.Revision() == 2 })
	if got := f.prefs.Get("candidate_font_family"); got != "Songti SC" {
		t.Fatalf("family %v", got)
	}
	chain, _ := f.prefs.Get("candidate_fallback_fonts").([]any)
	want := []any{"Songti SC", "SimSun", "Noto Serif CJK SC", "Noto Serif SC", "Noto Sans SC", "Microsoft YaHei"}
	if len(chain) != len(want) {
		t.Fatalf("fallback %v", chain)
	}
	for i := range want {
		if chain[i] != want[i] {
			t.Fatalf("fallback %v, want %v", chain, want)
		}
	}
	if n := len(f.saves()); n != 1 {
		t.Errorf("%d saves for one preset", n)
	}
	if f.app.Exists("main-font") {
		t.Error("the main font field shows for a preset font")
	}
}

func TestAnUnavailableFontCatalogShowsTheUnsupportedState(t *testing.T) {
	doc := baseDoc()
	doc["candidate_font_family"] = "LXGW WenKai"
	f := start(t, hostenv.PlatformLinux, desktopHost("linux"), doc, func(fake *previewtest.Fake) {
		fake.SetFonts(nil, rusttest.Failf("unsupported", nil))
	})
	f.app.Press("appearance-tab-font")
	f.app.Find("text:当前为自定义字体 LXGW WenKai，可在下方修改")
	f.app.Focus("main-font-input")
	f.waitText(t, "main-font-status", "当前宿主未接入系统字体列表，请输入完整字体名。")
	if f.app.Enabled("main-font-refresh") || f.app.Exists("main-font-menu") {
		t.Error("an unsupported font list still offers a refresh or a list")
	}
	// Free typing still works.
	f.app.Clear("main-font-input")
	f.app.Type("main-font-input", "Sarasa Gothic SC")
	f.app.Submit("main-font-input")
	f.app.WaitUntil(5*time.Second, func() bool { return f.prefs.Get("candidate_font_family") == "Sarasa Gothic SC" })
}

func TestTheFontListOffersInstalledFamiliesAsTheUserTypes(t *testing.T) {
	doc := baseDoc()
	doc["candidate_font_family"] = "LXGW WenKai"
	f := start(t, hostenv.PlatformWindows, desktopHost("windows"), doc, func(fake *previewtest.Fake) {
		fake.SetFonts([]string{"Segoe UI", "LXGW WenKai", "Sarasa Gothic SC", "Sarasa Mono SC"}, nil)
	})
	f.app.Press("appearance-tab-font")
	f.app.Focus("main-font-input")
	f.app.WaitFor("main-font-menu", 5*time.Second)
	f.app.Clear("main-font-input")
	f.app.Type("main-font-input", "sarasa")
	f.app.WaitForGone("main-font-font-Segoe UI", 5*time.Second)
	f.app.Press("main-font-font-Sarasa Mono SC")
	f.app.WaitUntil(5*time.Second, func() bool { return f.prefs.Get("candidate_font_family") == "Sarasa Mono SC" })
	// Windows draws Chinese from the fallback chain, so the family leads it there, without the previous main family.
	chain, _ := f.prefs.Get("candidate_fallback_fonts").([]any)
	if len(chain) == 0 || chain[0] != "Sarasa Mono SC" {
		t.Errorf("fallback %v", chain)
	}
	for _, name := range chain {
		if name == "LXGW WenKai" {
			t.Errorf("the previous main family stayed in %v", chain)
		}
	}
}

func TestTheLayoutSegmentSavesAndRedrawsThePreview(t *testing.T) {
	f := start(t, hostenv.PlatformWindows, desktopHost("windows"), baseDoc())
	f.waitCard(t, 0xFFFFFF)
	f.app.Press("layout-horizontal")
	f.app.WaitUntil(5*time.Second, func() bool { return f.prefs.Get("candidate_layout") == "horizontal" })
	f.resolvedWith(t, func(req candidatepreview.ResolveRequest) bool { return req.Layout == "horizontal" })
	if f.app.Exists("count-mode") {
		t.Error("the count mode shows outside macOS")
	}
}

func TestMacOSHorizontalWindowsOfferTheCountMode(t *testing.T) {
	doc := baseDoc()
	doc["candidate_layout"] = "horizontal"
	doc["candidate_count_mode"] = "adaptive"
	f := start(t, hostenv.PlatformMacOS, desktopHost("macos"), doc)
	f.app.Find("count-mode")
	f.app.Find("max-width")
	f.app.Find("columns")
	if f.app.Exists("page-size") {
		t.Error("the page size shows in adaptive mode")
	}
	f.app.Press("count-fixed")
	f.app.WaitFor("page-size", 5*time.Second)
	f.app.WaitUntil(5*time.Second, func() bool { return f.prefs.Get("candidate_count_mode") == "fixed" })
}

func TestTheCornerRadiusFollowsTheSkinAgainOnRequest(t *testing.T) {
	doc := baseDoc()
	doc["candidate_corner_radius"] = 12
	f := start(t, hostenv.PlatformMacOS, desktopHost("macos"), doc)
	f.app.Press("appearance-tab-style")
	f.waitText(t, "corner-radius-status", "12pt")
	f.app.Press("corner-radius-follow")
	f.app.WaitUntil(5*time.Second, func() bool { return f.prefs.Revision() == 2 })
	if got := f.prefs.Get("candidate_corner_radius"); got != nil {
		t.Errorf("corner radius %v after following the skin", got)
	}
	f.waitText(t, "corner-radius-status", "跟随皮肤")
	if f.app.Enabled("corner-radius-follow") {
		t.Error("following can be pressed while the radius already follows")
	}
}

func TestAPanelTheDesktopDrawsSaysSoUnderThePreview(t *testing.T) {
	host := desktopHost("linux")
	host["candidate_panel_limit"] = "gnome_shell"
	host["candidate_font_controls"] = false
	f := start(t, hostenv.PlatformLinux, host, baseDoc())
	f.app.Find("preview-group-note")
	f.app.Find("label:候选窗口预览的说明")
	f.app.Press("appearance-tab-font")
	f.app.Find("font-unsupported")
	if f.app.Exists("font-preset") || f.app.Exists("font-size") {
		t.Error("font rows show where the desktop takes no fonts")
	}
}

func TestMacOSPreeditTabHasTheStatusDecoration(t *testing.T) {
	f := start(t, hostenv.PlatformMacOS, desktopHost("macos"), baseDoc())
	f.app.Press("appearance-tab-preedit")
	f.app.Find("candidate-preedit")
	f.app.Find("inline-preedit")
	f.app.Find("show-status")
	if f.app.Exists("shuangpin-preedit") {
		t.Error("desktops set the shuangpin preedit on the input page, not here")
	}
	f.app.Press("show-status-switch")
	f.app.WaitUntil(5*time.Second, func() bool { return f.prefs.Get("show_candidate_status") == false })
}

func TestPhonesListTheRowsWithMoreOptions(t *testing.T) {
	host := desktopHost("android")
	host["app_logo"] = false
	f := start(t, hostenv.PlatformAndroid, host, baseDoc())
	f.app.Find("text:候选栏预览")
	if f.app.Exists("appearance-tab-font") {
		t.Fatal("phones show the desktop tabs")
	}
	f.app.Find("group-layout-font")
	f.app.Press("more-options >> role:button")
	f.app.WaitFor("shuangpin-preedit", 5*time.Second)
	f.app.Find("scale")
	f.app.Find("text:候选栏大小")
	if f.app.Exists("candidate-preedit") || f.app.Exists("inline-preedit") {
		t.Error("touch keyboards show the candidate window's preedit rows")
	}
	f.app.Press("shuangpin-preedit-select")
	f.app.Press("role:option 拼音分词")
	f.app.WaitUntil(5*time.Second, func() bool { return f.prefs.Get("shuangpin_preedit_uses_raw") == false })
	if n := len(f.saves()); n != 1 {
		t.Errorf("%d saves for one choice", n)
	}
	if f.prefs.Get("shuangpin_preedit_separated") != false {
		t.Error("the split stayed on with the expanded pinyin")
	}
}

func TestPageMethodsMatchTheirDescription(t *testing.T) {
	f := start(t, hostenv.PlatformMacOS, desktopHost("macos"), baseDoc())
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
		rust.Spec{Name: "resolve_theme", Args: []rust.Arg{{Name: "request", Enc: rust.EncJSON}}},
		rust.Spec{Name: "skin.catalog", Args: []rust.Arg{{Name: "preferences_directory", Enc: rust.EncText}}},
		rust.Spec{Name: "skin_resource", Args: []rust.Arg{{Name: "request", Enc: rust.EncJSON}}},
		rust.Spec{Name: "list_font_families", Args: []rust.Arg{}},
		rust.Spec{Name: "resolve_font_families", Args: []rust.Arg{{Name: "value", Enc: rust.EncJSON}}},
	); err != nil {
		t.Fatal(err)
	}
}
