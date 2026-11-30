package screenkeyboard_test

import (
	"context"
	"encoding/json"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"

	"msime/settings-nsgo/internal/caps"
	"msime/settings-nsgo/internal/hostenv"
	_ "msime/settings-nsgo/internal/pages/keylayoutstyles"
	"msime/settings-nsgo/internal/pages/screenkeyboard"
	_ "msime/settings-nsgo/internal/pages/tablet"
	"msime/settings-nsgo/internal/platform"
	"msime/settings-nsgo/internal/prefs"
	"msime/settings-nsgo/internal/rust"
	"msime/settings-nsgo/internal/rust/rusttest"
	"msime/settings-nsgo/internal/shell"
)

func TestMain(m *testing.M) { nsgotest.Main(m) }

const dir = "/prefs"

// recorder is a platform shell that records what the page asks for instead of opening anything.
type recorder struct {
	can     map[platform.Capability]bool
	mu      sync.Mutex
	panels  []string
	legacys []string
}

func (r *recorder) Can(c platform.Capability) bool { return r.can[c] }
func (r *recorder) OpenPanel(_ context.Context, s string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.panels = append(r.panels, s)
	return nil
}
func (r *recorder) OpenLegacy(_ context.Context, route string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.legacys = append(r.legacys, route)
	return nil
}
func (r *recorder) OpenDirectory(context.Context, string) error { return platform.ErrUnavailable }
func (r *recorder) OpenURL(context.Context, string) error       { return platform.ErrUnavailable }
func (r *recorder) CallNative(context.Context, string, any) (any, error) {
	return nil, platform.ErrUnavailable
}

func (r *recorder) seen(list *[]string) []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return slices.Clone(*list)
}

type setup struct {
	platform string
	host     map[string]any
	doc      map[string]any
	can      []platform.Capability
	idiom    core.Idiom
	// serve adds the methods a test answers itself.
	serve func(*rusttest.Core)
}

type fixture struct {
	app   *nsgotest.App
	core  *rusttest.Core
	prefs *rusttest.Preferences
	shell *recorder
}

func raw(m map[string]any) map[string]json.RawMessage {
	out := map[string]json.RawMessage{}
	for k, v := range m {
		b, _ := json.Marshal(v)
		out[k] = b
	}
	return out
}

// defaults is what default_preferences answers, as far as 恢复默认 reads it.
var defaults = map[string]any{
	"touch_key_spacing_tenths": 60, "touch_row_spacing_tenths": 70, "touch_keyboard_height_adjustment": 0, "touch_voice_shortcut": false,
	"touch_toolbar": map[string]any{"undo": false, "redo": false, "layout": true, "emoji": true, "skin": true, "clipboard": false, "ai": false,
		"character_set": false, "fullwidth": false, "punctuation": false},
	"harmony_toolbar": map[string]any{"emoji": true, "phrase": true, "clipboard": true, "skin": true, "scheme": true, "hidden": false},
	"global_theme":    "system",
}

func start(t *testing.T, s setup) *fixture {
	t.Helper()
	mobile := hostenv.IsMobile(s.platform)
	f := &fixture{core: rusttest.New(rusttest.Options{Platform: s.platform}), shell: &recorder{can: map[platform.Capability]bool{}}}
	for _, c := range s.can {
		f.shell.can[c] = true
	}
	if mobile {
		f.prefs = f.core.ServePhonePreferences(dir, s.doc)
	} else {
		f.prefs = f.core.ServePreferences(dir, s.doc)
	}
	f.core.Handle(rust.Method{Name: "theme_catalog", Shape: "void"}, func(json.RawMessage) (any, error) {
		return map[string]any{"themes": []any{map[string]any{"id": "system"},
			map[string]any{"id": "night", "keyboard": map[string]any{"background": "#0F1B22", "key": "#1D3340", "text": "#E6F1F4", "accent": "#4FD1C5", "function_key": "#15252E"}}},
			"default": "system"}, nil
	})
	f.core.Handle(rust.Method{Name: "default_preferences", Shape: "void"}, func(json.RawMessage) (any, error) { return defaults, nil })
	if s.serve != nil {
		s.serve(f.core)
	}
	idiom := s.idiom
	if idiom == 0 && !mobile {
		idiom = core.IdiomDesktop
	}
	var store *prefs.Store
	f.app = nsgotest.Start(t, func(cx *core.Scope) core.Node {
		client, err := rust.NewClient(context.Background(), f.core, rust.Options{Graph: cx, PollWait: 200 * time.Millisecond})
		if err != nil {
			t.Fatalf("NewClient: %v", err)
		}
		cx.Cleanup(func() { _ = client.Close() })
		store = prefs.Open(cx, client, dir)
		shell.Provide(cx, shell.Deps{Env: hostenv.Env{Platform: s.platform, Mobile: mobile}, Paths: hostenv.Paths{PreferencesDirectory: dir},
			Client: client, Prefs: store, Shell: f.shell, Caps: caps.Caps{Platform: s.platform, Mobile: mobile, Host: raw(s.host), Shell: f.shell}})
		return ui(cx, store)
	}, nsgotest.Environment(core.Environment{Locale: "zh-Hans", Idiom: idiom}), nsgotest.Size(900, 2600))
	f.app.WaitUntil(5*time.Second, func() bool { return store.State() == prefs.Ready })
	return f
}

func ui(cx *core.Scope, store *prefs.Store) core.Node {
	return core.View{Style: core.Style{Padding: core.All(16)}, Children: []core.Node{core.Dynamic(func(cx *core.Scope) core.Node {
		if store.State() != prefs.Ready {
			return core.View{}
		}
		return screenkeyboard.New(cx)
	})}}
}

func TestMacOSShowsItsFixedKeyboardAndOpensThePanel(t *testing.T) {
	f := start(t, setup{platform: hostenv.PlatformMacOS, can: []platform.Capability{platform.CanOpenPanel},
		host: map[string]any{"touch_keyboard_height": false, "touch_keyboard_spacing": false, "surface_themes_follow": true},
		doc:  map[string]any{"touch_key_spacing_tenths": 40}})
	f.app.Find("keyboard-preview")
	if got := f.app.Find("keyboard-preview").Props.Label; got != "屏幕键盘完整布局预览" {
		t.Errorf("a host with fixed spacing offers a draggable picture: %q", got)
	}
	f.app.Find("keyboard-preview-key-CapsLock")
	for _, id := range []string{"size-group", "toolbar-group", "layout-group", "gesture-group", "device-group", "quick-symbols-group", "trackpad-group"} {
		if f.app.Exists(id) {
			t.Errorf("macOS shows %s", id)
		}
	}
	f.app.Press("open-keyboard-button")
	f.app.WaitUntil(5*time.Second, func() bool { return len(f.shell.seen(&f.shell.panels)) == 1 })
	if got := f.shell.seen(&f.shell.panels); got[0] != screenkeyboard.PanelSurface {
		t.Errorf("opened %v", got)
	}
}

func TestDesktopSizesShowTheirValuesAndTheDragWritesBothSpacingsOnce(t *testing.T) {
	f := start(t, setup{platform: hostenv.PlatformWindows, host: map[string]any{"touch_keyboard_height": true, "touch_keyboard_spacing": true},
		doc: map[string]any{"touch_keyboard_height_adjustment": 12, "touch_key_spacing_tenths": 45, "touch_row_spacing_tenths": 70}})
	if got := f.app.Find("height-status").Text; got != "+12 dp" {
		t.Errorf("height reads %q", got)
	}
	if got := f.app.Find("key-spacing-status").Text; got != "4.5 dp" {
		t.Errorf("key spacing reads %q", got)
	}
	if f.app.Exists("open-keyboard") {
		t.Error("a host that cannot open the panel offers it")
	}
	f.app.Find("voice-shortcut")
	f.app.Pan("keyboard-preview", core.Point{X: 2, Y: 1}, core.Point{X: 18, Y: 2})
	f.app.WaitUntil(5*time.Second, func() bool { return f.prefs.Revision() == 2 })
	if f.prefs.Get("touch_key_spacing_tenths") != json.Number("55") || f.prefs.Get("touch_row_spacing_tenths") != json.Number("70") {
		t.Errorf("the drag wrote %v / %v", f.prefs.Get("touch_key_spacing_tenths"), f.prefs.Get("touch_row_spacing_tenths"))
	}
	if n := len(f.core.CallsTo("settings.save_preferences")); n != 1 {
		t.Errorf("%d saves for one drag", n)
	}
	f.app.WaitUntil(5*time.Second, func() bool { return f.app.Find("key-spacing-status").Text == "5.5 dp" })
}

func TestResetAsksThenPutsBackTheCoresDefaults(t *testing.T) {
	f := start(t, setup{platform: hostenv.PlatformAndroid, host: map[string]any{"touch_toolbar_components": true},
		doc: map[string]any{"touch_keyboard_height_adjustment": 20, "touch_key_spacing_tenths": 45, "touch_row_spacing_tenths": 90, "touch_voice_shortcut": true,
			"touch_toolbar": map[string]any{"emoji": false, "undo": true}, "global_theme": "night"}})
	f.app.Press("reset-button")
	f.app.Find("text:高度、间距、顶部语音入口和工具栏按钮都会回到默认。")
	f.app.Press("reset-cancel")
	if f.prefs.Revision() != 1 {
		t.Fatal("cancelling reset wrote")
	}
	f.app.Press("reset-button")
	f.app.Press("reset-confirm")
	f.app.WaitUntil(5*time.Second, func() bool { return f.prefs.Revision() == 2 })
	if f.prefs.Get("touch_key_spacing_tenths") != json.Number("60") || f.prefs.Get("touch_keyboard_height_adjustment") != json.Number("0") ||
		f.prefs.Get("touch_voice_shortcut") != false || f.prefs.Get("touch_toolbar.emoji") != true || f.prefs.Get("touch_toolbar.undo") != false {
		t.Errorf("reset left %v", f.prefs.Snapshot())
	}
	if f.prefs.Get("global_theme") != "night" {
		t.Error("reset touched a member it does not own")
	}
	f.app.WaitFor("text:屏幕键盘设置已恢复默认。", 5*time.Second)
}

func plugins(core *rusttest.Core) {
	core.Handle(rust.Method{Name: "plugins", Shape: "buf", Args: []rust.Arg{{Name: "request", Enc: rust.EncJSON}}}, func(json.RawMessage) (any, error) {
		return map[string]any{"packages": []any{
			map[string]any{"id": "default", "name": "清脆键盘", "kind": "sound", "mode": "keys"},
			map[string]any{"id": "msime-8bit", "name": "8 位游戏机", "kind": "sound"},
			map[string]any{"id": "msime-canon", "name": "卡农", "kind": "sound", "mode": "sequence"},
			map[string]any{"id": "pinyin-helpcode", "name": "辅助码", "kind": "helpcode"},
		}, "issues": []any{}}, nil
	})
}

func TestAndroidOffersTheTouchRowsTheTrackpadAndTheDeviceAndLayoutEntries(t *testing.T) {
	f := start(t, setup{platform: hostenv.PlatformAndroid, can: []platform.Capability{platform.CanOpenLegacy, platform.CanCallNative},
		host: map[string]any{"touch_toolbar_components": true, "input_schemes": []string{"quanpin", "shuangpin", "wubi"}},
		doc:  map[string]any{"touch_toolbar": map[string]any{"undo": true}, "plugins": map[string]any{"key_sound": map[string]any{"pack": "default", "volume": 30}}},
		serve: func(c *rusttest.Core) {
			plugins(c)
			c.Handle(rust.Method{Name: "text_trackpad_options", Shape: "void"}, func(json.RawMessage) (any, error) {
				return map[string]any{"defaults": map[string]any{"enabled": false, "hold_to_open": false, "horizontal_dp": 12, "vertical_dp": 28,
					"tap_selection": true, "haptics": true, "trail": true, "magnifier": true},
					"horizontal_dp": map[string]any{"minimum": 4, "maximum": 48}, "vertical_dp": map[string]any{"minimum": 8, "maximum": 96}}, nil
			})
		}})
	if f.app.Exists("open-keyboard") {
		t.Error("a phone offers the desktop panel")
	}
	f.app.Find("keyboard-preview-key-SoftSymbol")
	f.app.Find("key-layout")
	f.app.Find("shuangpin-key-hints")
	if f.app.Exists("tablet") {
		t.Error("Android offers the iPad page")
	}
	f.app.Press("toolbar-clipboard")
	f.app.WaitUntil(5*time.Second, func() bool { return f.prefs.Revision() == 2 })
	if f.prefs.Get("touch_toolbar.clipboard") != true || f.prefs.Get("touch_toolbar.undo") != true {
		t.Errorf("touch_toolbar is %v", f.prefs.Get("touch_toolbar"))
	}
	f.app.Press("nine-key-swipe-select")
	f.app.Press("role:option 上滑")
	f.app.WaitUntil(5*time.Second, func() bool { return f.prefs.Get("touch_nine_key_swipe_digits") == "up" })

	f.app.WaitFor("trackpad-enabled", 5*time.Second)
	if got := f.app.Find("trackpad-horizontal_dp-status").Text; got != "12 dp" {
		t.Errorf("the horizontal distance reads %q", got)
	}
	f.app.Press("trackpad-enabled-switch")
	f.app.WaitUntil(5*time.Second, func() bool { return f.prefs.Get("android_text_trackpad.enabled") == true })

	f.app.WaitFor("sound-pack", 5*time.Second)
	f.app.Press("sound-pack-select")
	if f.app.Exists("role:option 卡农") || f.app.Exists("role:option 辅助码") {
		t.Error("the sound list offers a melody or a non-sound pack")
	}
	f.app.Press("role:option 8 位游戏机")
	f.app.WaitUntil(5*time.Second, func() bool { return f.prefs.Get("plugins.key_sound.pack") == "msime-8bit" })
	if f.prefs.Get("plugins.key_sound.volume") != json.Number("30") {
		t.Errorf("choosing a pack lost the volume: %v", f.prefs.Get("plugins"))
	}
	if calls := f.core.CallsTo("plugins"); len(calls) != 1 || !jsonHas(calls[0].Params, "state_root", dir) {
		t.Errorf("the catalog was asked %v", calls)
	}

	f.app.Press("device-settings-open")
	f.app.WaitUntil(5*time.Second, func() bool { return len(f.shell.seen(&f.shell.legacys)) == 1 })
	if got := f.shell.seen(&f.shell.legacys)[0]; got != "settings:screen-keyboard" {
		t.Errorf("the device page opened %q", got)
	}
}

func jsonHas(raw json.RawMessage, key string, want any) bool {
	var m map[string]any
	return json.Unmarshal(raw, &m) == nil && m[key] == want
}

func TestASelectedPackTheCatalogLacksShowsAsNotFound(t *testing.T) {
	f := start(t, setup{platform: hostenv.PlatformIOS, doc: map[string]any{"plugins": map[string]any{"key_sound": map[string]any{"pack": "gone"}}}, serve: plugins})
	f.app.WaitFor("sound-pack", 5*time.Second)
	f.app.Press("sound-pack-select")
	f.app.Find("role:option gone（未找到）")
	f.app.Find("role:option 清脆键盘")
}

func TestIOSHasQuickSymbolsAndTheIPadEntryButNoVoiceButton(t *testing.T) {
	var asked [][]string
	var mu sync.Mutex
	f := start(t, setup{platform: hostenv.PlatformIOS, idiom: core.IdiomTablet, host: map[string]any{"touch_toolbar_components": true},
		doc: map[string]any{"touch_quick_punctuation_symbols": []any{"，", "。"}}, serve: func(c *rusttest.Core) {
			c.Handle(rust.Method{Name: "touch_quick_symbols", Shape: "buf", Args: []rust.Arg{{Name: "value", Enc: rust.EncJSON}}}, func(p json.RawMessage) (any, error) {
				var req struct {
					Symbols []string `json:"symbols"`
				}
				_ = json.Unmarshal(p, &req)
				mu.Lock()
				asked = append(asked, req.Symbols)
				mu.Unlock()
				var out []string
				for _, s := range req.Symbols {
					if s != " " && !slices.Contains(out, s) {
						out = append(out, s)
					}
				}
				return out, nil
			})
		}})
	if f.app.Exists("voice-shortcut") {
		t.Error("iOS offers the toolbar voice button it does not have")
	}
	f.app.Find("toolbar-buttons")
	f.app.Find("tablet")
	if f.app.Exists("key-layout") || f.app.Exists("trackpad-group") {
		t.Error("iOS shows an Android entry")
	}
	if got := f.app.Find("quick-symbols-input").Text; got != "，。" {
		t.Errorf("the field reads %q", got)
	}
	f.app.Clear("quick-symbols-input")
	f.app.Type("quick-symbols-input", "！ 👍🏽！\n")
	f.app.WaitUntil(5*time.Second, func() bool { return f.prefs.Revision() == 2 })
	mu.Lock()
	got := asked[0]
	mu.Unlock()
	if !slices.Equal(got, []string{"！", " ", "👍🏽", "！"}) {
		t.Errorf("asked to normalize %q", got)
	}
	if list, _ := f.prefs.Get("touch_quick_punctuation_symbols").([]any); len(list) != 2 || list[0] != "！" || list[1] != "👍🏽" {
		t.Errorf("saved %v", f.prefs.Get("touch_quick_punctuation_symbols"))
	}
}

func TestAPhoneWithoutPinyinNineKeyHasNoSwipeRow(t *testing.T) {
	f := start(t, setup{platform: hostenv.PlatformAndroid, host: map[string]any{"input_schemes": []string{"japanese", "korean"}}})
	for _, id := range []string{"gesture-group", "key-layout", "shuangpin-key-hints"} {
		if f.app.Exists(id) {
			t.Errorf("an edition without the keyboards shows %s", id)
		}
	}
	f.app.Find("quanpin-shift")
}

func TestTheSplitKeyboardRowsAreOffWhileItIs(t *testing.T) {
	f := start(t, setup{platform: hostenv.PlatformAndroid, host: map[string]any{"touch_keyboard_split": true, "touch_one_handed_side_panel": true}})
	if f.app.Enabled("split-threshold-slider") || f.app.Enabled("split-gap-slider") {
		t.Error("the split sliders move while the split keyboard is off")
	}
	if got := f.app.Find("split-threshold-status").Text; got != "600 dp" {
		t.Errorf("the threshold reads %q", got)
	}
	f.app.Press("split-switch")
	f.app.WaitUntil(5*time.Second, func() bool { return f.app.Enabled("split-gap-slider") })
	f.app.Press("one-handed-switch")
	f.app.WaitUntil(5*time.Second, func() bool { return f.prefs.Get("touch_one_handed_side_panel") == "number_pad" })
}
