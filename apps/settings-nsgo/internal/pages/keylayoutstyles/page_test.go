package keylayoutstyles_test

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
	"msime/settings-nsgo/internal/pages/keylayoutstyles"
	"msime/settings-nsgo/internal/platform"
	"msime/settings-nsgo/internal/prefs"
	"msime/settings-nsgo/internal/rust"
	"msime/settings-nsgo/internal/rust/rusttest"
	"msime/settings-nsgo/internal/shell"
	"msime/settings-nsgo/internal/widgets/reorder"
)

func TestMain(m *testing.M) { nsgotest.Main(m) }

const dir = "/prefs"

// android is the Android host as the page sees it: it records the native calls and answers the migration.
type android struct {
	mu     sync.Mutex
	native []string
}

func (a *android) Can(c platform.Capability) bool {
	return c == platform.CanCallNative || c == platform.CanOpenLegacy
}
func (a *android) OpenPanel(context.Context, string) error     { return platform.ErrUnavailable }
func (a *android) OpenLegacy(context.Context, string) error    { return nil }
func (a *android) OpenDirectory(context.Context, string) error { return platform.ErrUnavailable }
func (a *android) OpenURL(context.Context, string) error       { return platform.ErrUnavailable }
func (a *android) CallNative(_ context.Context, name string, _ any) (any, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.native = append(a.native, name)
	return map[string]any{"migrated": true}, nil
}

type fixture struct {
	app   *nsgotest.App
	core  *rusttest.Core
	prefs *rusttest.Preferences
	host  *android
}

func start(t *testing.T, schemes []string, doc map[string]any) *fixture {
	t.Helper()
	f := &fixture{core: rusttest.New(rusttest.Options{Platform: hostenv.PlatformAndroid}), host: &android{}}
	f.prefs = f.core.ServePhonePreferences(dir, doc)
	h := map[string]json.RawMessage{}
	b, _ := json.Marshal(schemes)
	h["input_schemes"] = b
	var store *prefs.Store
	f.app = nsgotest.Start(t, func(cx *core.Scope) core.Node {
		client, err := rust.NewClient(context.Background(), f.core, rust.Options{Graph: cx, PollWait: 200 * time.Millisecond})
		if err != nil {
			t.Fatalf("NewClient: %v", err)
		}
		cx.Cleanup(func() { _ = client.Close() })
		store = prefs.Open(cx, client, dir)
		shell.Provide(cx, shell.Deps{Env: hostenv.Env{Platform: hostenv.PlatformAndroid, Mobile: true}, Paths: hostenv.Paths{PreferencesDirectory: dir},
			Client: client, Prefs: store, Shell: f.host, Caps: caps.Caps{Platform: hostenv.PlatformAndroid, Mobile: true, Host: h, Shell: f.host}})
		return core.View{Style: core.Style{Padding: core.All(16)}, Children: []core.Node{core.Dynamic(func(cx *core.Scope) core.Node {
			if store.State() != prefs.Ready {
				return core.View{}
			}
			return keylayoutstyles.New(cx)
		})}}
	}, nsgotest.Environment(core.Environment{Locale: "zh-Hans", Idiom: core.IdiomPhone}), nsgotest.Size(420, 2400))
	f.app.WaitUntil(5*time.Second, func() bool { return store.State() == prefs.Ready })
	return f
}

var allSchemes = []string{"quanpin", "shuangpin", "wubi"}

func TestTheDeviceSettingsMigrateBeforeThePageReadsThem(t *testing.T) {
	f := start(t, allSchemes, nil)
	f.app.WaitUntil(5*time.Second, func() bool { return len(f.core.CallsTo("load_preferences")) >= 2 })
	f.host.mu.Lock()
	defer f.host.mu.Unlock()
	if !slices.Equal(f.host.native, []string{platform.NativeMigrateKeyLayout}) {
		t.Errorf("native calls %v", f.host.native)
	}
}

func TestAStyleChipWritesTheShownKindAndThePictureFollows(t *testing.T) {
	f := start(t, allSchemes, map[string]any{"scheme": "quanpin", "touch_keyboard_layout": "twenty_six_key"})
	f.app.Find("layout-preview-key-SoftSymbol")
	if f.app.Exists("style-note") {
		t.Error("the standard style has a note")
	}
	f.app.Press("style-long_space")
	f.app.WaitUntil(5*time.Second, func() bool { return f.prefs.Get("touch_twenty_six_key_style") == "long_space" })
	f.app.WaitFor("text:符号键移到工具栏。", 5*time.Second)
	if f.app.Find("layout-preview-key-Space").Style.Outline.Width == 0 {
		t.Error("the long space is not ringed")
	}
	if f.app.Exists("layout-preview-key-SoftSymbol") {
		t.Error("the long space style still draws 符")
	}
}

// A change of the preferences that keeps the kind shown, as a reload after an outside write, keeps the chips, so a press on one is never lost to its being built again.
func TestTheChipsStayAcrossAReload(t *testing.T) {
	f := start(t, allSchemes, map[string]any{"scheme": "quanpin", "touch_keyboard_layout": "twenty_six_key"})
	chip := f.app.Find("style-long_space").ID
	f.app.WaitUntil(5*time.Second, func() bool { return len(f.core.Watched()) == 1 })
	f.prefs.Write("touch_twenty_six_key_style", "long_space")
	f.app.WaitFor("text:符号键移到工具栏。", 5*time.Second)
	if f.app.Find("style-long_space").ID != chip {
		t.Error("a reload built the style chips again")
	}
}

func TestSwitchingTheKindWritesNothingAndShowsItsOwnRows(t *testing.T) {
	f := start(t, allSchemes, map[string]any{"scheme": "quanpin"})
	f.app.Find("symbol-first")
	f.app.Press("kind-2")
	f.app.WaitFor("nine-sidebar", 5*time.Second)
	f.app.Find("style-tall_return")
	if f.app.Exists("symbol-first") || f.app.Exists("letter-widths-group") {
		t.Error("9 keys show the 26-key swap or the 14/18-key widths")
	}
	f.app.Press("kind-1")
	f.app.WaitFor("letter-widths-group", 5*time.Second)
	f.app.Press("width-varied")
	f.app.WaitUntil(5*time.Second, func() bool { return f.prefs.Get("touch_fourteen_key_letter_widths") == "varied" })
	if f.prefs.Revision() != 2 {
		t.Errorf("switching kinds wrote: revision %d", f.prefs.Revision())
	}
}

func TestTheKindStartsOnTheKeyboardInUse(t *testing.T) {
	f := start(t, allSchemes, map[string]any{"touch_keyboard_schemes": map[string]any{"selected": "nine_key", "enabled": []any{"quanpin", "nine_key"}}})
	f.app.Find("nine-sidebar")
	if got := f.app.Find("nine-sidebar-status").Text; got != "， 。 ？" {
		t.Errorf("the factory sidebar reads %q", got)
	}
}

func TestAnEditionWithOnlyStrokeHasNoNumberRowOrTabs(t *testing.T) {
	f := start(t, []string{"stroke"}, nil)
	f.app.Find("nine-sidebar")
	if f.app.Exists("kind") || f.app.Exists("number-row") {
		t.Error("a single kind shows the control, or the number row shows without 26 or 14 keys")
	}
	f.app.Find("number-pad-group")
}

func TestTheNumberPadSpaceAndTheSwitchesWriteTheirPreferences(t *testing.T) {
	f := start(t, allSchemes, map[string]any{"touch_number_pad_space": "platform_default"})
	f.app.Find("space-right_column")
	f.app.Press("space-before_zero")
	f.app.WaitUntil(5*time.Second, func() bool { return f.prefs.Get("touch_number_pad_space") == "before_zero" })
	f.app.Press("language-left-switch")
	f.app.WaitUntil(5*time.Second, func() bool { return f.prefs.Get("touch_language_key_side") == "left" })
	f.app.Press("number-row-switch")
	f.app.WaitUntil(5*time.Second, func() bool { return f.prefs.Get("touch_number_row") == true })
	f.app.WaitFor("layout-preview-key-Digit1", 5*time.Second)
	if f.app.Find("layout-preview-key-SoftLanguage").Style.Outline.Width == 0 {
		t.Error("the moved 中/英 is not ringed")
	}
}

func symbols(v any) []string {
	var out []string
	list, _ := v.([]any)
	for _, s := range list {
		out = append(out, s.(string))
	}
	return out
}

func TestTheSidebarOrderChangesByButtonsAndByDragAndIsSaved(t *testing.T) {
	f := start(t, allSchemes, map[string]any{"touch_keyboard_layout": "nine_key"})
	f.app.Press("nine-sidebar-edit")
	f.app.WaitFor("letter-editor-order-row-，", 5*time.Second)
	f.app.Press("letter-editor-order-down-，")
	f.app.WaitFor("text:2.", 5*time.Second)
	f.app.Pan("letter-editor-order-handle-？", core.Point{X: 0, Y: -reorder.RowHeight}, core.Point{X: 0, Y: -2 * reorder.RowHeight})
	f.app.Press("letter-editor-save")
	f.app.WaitUntil(5*time.Second, func() bool { return f.prefs.Revision() == 2 })
	if got := symbols(f.prefs.Get("touch_nine_key_sidebar_symbols")); !slices.Equal(got, []string{"？", "。", "，"}) {
		t.Fatalf("saved %q", got)
	}
	f.app.WaitUntil(5*time.Second, func() bool { return f.app.Find("nine-sidebar-status").Text == "？ 。 ，" })
	f.app.WaitFor("layout-preview-key-NineKeySidebar", 5*time.Second)
}

func TestTheEditorChecksTheTableAndStoresTheFactoryOneAsEmpty(t *testing.T) {
	f := start(t, allSchemes, map[string]any{"touch_nine_key_digit_sidebar_symbols": []any{"+", "-"}})
	f.app.Press("digit-sidebar-edit")
	f.app.WaitFor("digit-editor-order-row-+", 5*time.Second)
	f.app.Press("digit-editor-delete-+")
	f.app.Press("digit-editor-delete--")
	f.app.WaitFor("text:至少保留一个符号", 5*time.Second)
	if f.app.Enabled("digit-editor-save") {
		t.Fatal("an empty table can be saved")
	}
	f.app.Press("digit-editor-add-button")
	f.app.Press("digit-editor-add-、")
	f.app.Type("digit-editor-type-input", "abcde")
	f.app.WaitFor("digit-editor-type-problem", 5*time.Second)
	if f.app.Enabled("digit-editor-type-button") {
		t.Error("a five-character symbol can be added")
	}
	f.app.Clear("digit-editor-type-input")
	f.app.Type("digit-editor-type-input", " :-) ")
	f.app.Press("digit-editor-type-button")
	f.app.Press("digit-editor-save")
	f.app.WaitUntil(5*time.Second, func() bool { return f.prefs.Revision() == 2 })
	if got := symbols(f.prefs.Get("touch_nine_key_digit_sidebar_symbols")); !slices.Equal(got, []string{"、", ":-)"}) {
		t.Fatalf("saved %q", got)
	}
	f.app.Press("digit-sidebar-edit")
	f.app.Press("digit-editor-restore-button")
	f.app.Press("digit-editor-save")
	f.app.WaitUntil(5*time.Second, func() bool { return f.prefs.Revision() == 3 })
	if got := f.prefs.Get("touch_nine_key_digit_sidebar_symbols"); len(symbols(got)) != 0 {
		t.Errorf("the factory table is stored as %v", got)
	}
}
