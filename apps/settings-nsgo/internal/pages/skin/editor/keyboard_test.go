package editor_test

import (
	"context"
	"encoding/json"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"

	"msime/settings-nsgo/internal/caps"
	"msime/settings-nsgo/internal/hostenv"
	"msime/settings-nsgo/internal/pages/skin/editor"
	"msime/settings-nsgo/internal/pages/skin/editor/keyboard"
	"msime/settings-nsgo/internal/prefs"
	"msime/settings-nsgo/internal/rust"
	"msime/settings-nsgo/internal/rust/rusttest"
	"msime/settings-nsgo/internal/shell"
)

// catalogFixture is a small design catalog in the shape keyboard_skin_design answers.
var catalogFixture = keyboard.Catalog{
	Default:   keyboard.Default(),
	Templates: []keyboard.Template{{Title: "薄荷晨光", Design: keyboard.Design{Background: 0xD8F0E4, KeyBackground: 0xFAFFF9, KeyForeground: 0x173D30, Accent: 0x245A43, ActionBackground: 0x245A43, CornerRadius: 14}}},
	Backgrounds: []keyboard.Backdrop{{Title: "晴空", Start: 0xD6EBFF, End: keyboard.Color(0xF5FAFF), KeyBackground: 0xFFFFFF, KeyForeground: 0x10243A,
		Accent: 0x1D4E89, ActionBackground: 0x1D4E89}},
}

// library is an in-memory custom_skin_library.
type library struct {
	mu      sync.Mutex
	items   []keyboard.Saved
	next    int
	actions []keyboard.Action
}

func (l *library) handle(dir string) rusttest.Handler {
	return func(params json.RawMessage) (any, error) {
		var req struct {
			Directory string           `json:"directory"`
			Action    *keyboard.Action `json:"action"`
		}
		if err := json.Unmarshal(params, &req); err != nil || req.Directory != dir {
			return nil, rusttest.Failf("community_storage", nil)
		}
		l.mu.Lock()
		defer l.mu.Unlock()
		if a := req.Action; a != nil {
			l.actions = append(l.actions, *a)
			switch a.Operation {
			case keyboard.OpCreate:
				if len(l.items) >= keyboard.LibraryLimit {
					return nil, rusttest.Failf("community_skin_library_full", nil)
				}
				for _, it := range l.items {
					if it.Name == a.Name {
						return nil, rusttest.Failf("community_skin_duplicate_name", nil)
					}
				}
				l.next++
				l.items = append(l.items, keyboard.Saved{ID: "00000000-0000-4000-8000-00000000000" + strconv.Itoa(l.next), Name: a.Name, Design: *a.Design})
			case keyboard.OpDelete:
				var kept []keyboard.Saved
				for _, it := range l.items {
					if it.ID != a.ID {
						kept = append(kept, it)
					}
				}
				l.items = kept
			case keyboard.OpUpdate:
				for i := range l.items {
					if l.items[i].ID == a.ID {
						l.items[i].Design = *a.Design
					}
				}
			case keyboard.OpRename:
				for i := range l.items {
					if l.items[i].ID == a.ID {
						l.items[i].Name = a.Name
					}
				}
			}
		}
		return append([]keyboard.Saved{}, l.items...), nil
	}
}

func (l *library) done() []keyboard.Action {
	l.mu.Lock()
	defer l.mu.Unlock()
	return append([]keyboard.Action(nil), l.actions...)
}

type designerFixture struct {
	app   *nsgotest.App
	core  *rusttest.Core
	prefs *rusttest.Preferences
	lib   *library
}

func startDesigner(t *testing.T, doc map[string]any, saved ...keyboard.Saved) *designerFixture {
	t.Helper()
	dir := t.TempDir()
	f := &designerFixture{core: rusttest.New(rusttest.Options{Platform: hostenv.PlatformAndroid}), lib: &library{items: saved}}
	if doc == nil {
		doc = map[string]any{"global_theme": "system"}
	}
	f.prefs = f.core.ServePhonePreferences(dir, doc)
	f.core.Handle(rust.Method{Name: "keyboard_skin_design", Shape: "buf", Args: []rust.Arg{{Name: "request", Enc: rust.EncJSON}}, Ret: "envelope"},
		func(json.RawMessage) (any, error) { return catalogFixture, nil })
	f.core.Handle(rust.Method{Name: "custom_skin_library", Shape: "buf", Args: []rust.Arg{{Name: "request", Enc: rust.EncJSON}}, Ret: "envelope"}, f.lib.handle(dir))
	var store *prefs.Store
	f.app = nsgotest.Start(t, func(cx *core.Scope) core.Node {
		client, err := rust.NewClient(context.Background(), f.core, rust.Options{Graph: cx, PollWait: 200 * time.Millisecond})
		if err != nil {
			t.Fatalf("NewClient: %v", err)
		}
		cx.Cleanup(func() { _ = client.Close() })
		store = prefs.Open(cx, client, dir)
		shell.Provide(cx, shell.Deps{Env: hostenv.Env{Platform: hostenv.PlatformAndroid, Mobile: true}, Paths: hostenv.Paths{PreferencesDirectory: dir},
			Client: client, Prefs: store, Shell: noShell{}, Caps: caps.Caps{Platform: hostenv.PlatformAndroid, Mobile: true, Shell: noShell{}}})
		return core.View{Style: core.Style{Padding: core.All(16)}, Children: []core.Node{core.Dynamic(func(cx *core.Scope) core.Node {
			if store.State() != prefs.Ready {
				return core.View{}
			}
			if !editor.KeyboardOffered(cx) {
				return core.Text{Content: "—", TestID: "not-offered"}
			}
			return editor.NewKeyboard(cx)
		})}}
	}, nsgotest.Environment(core.Environment{Locale: "zh-Hans", Idiom: core.IdiomPhone}), nsgotest.Size(420, 3000))
	f.app.WaitFor("keyboard-designer", 5*time.Second)
	return f
}

func (f *designerFixture) design(t *testing.T) keyboard.Design {
	t.Helper()
	custom, _ := f.prefs.Get("custom_theme").(map[string]any)
	d, ok := keyboard.FromValue(custom["keyboard"])
	if !ok {
		return keyboard.Design{}
	}
	return d
}

func TestABackgroundPresetRecolorsTheDesignAndUndoTakesItBack(t *testing.T) {
	f := startDesigner(t, nil)
	f.app.WaitFor("backdrop-0", 5*time.Second)
	f.app.Press("backdrop-0")
	f.app.WaitUntil(5*time.Second, func() bool { return f.design(t).Background == 0xD6EBFF })
	d := f.design(t)
	if d.GradientEnd == nil || *d.GradientEnd != 0xF5FAFF || d.KeyForeground != 0x10243A || d.Accent != 0x1D4E89 {
		t.Errorf("the preset gave %+v", d)
	}
	if f.prefs.Get("global_theme") != "system" {
		t.Error("editing the design selected the custom theme")
	}
	f.app.Press("design-undo")
	f.app.WaitUntil(5*time.Second, func() bool { return f.design(t).Background == keyboard.Default().Background })
	f.app.Press("design-redo")
	f.app.WaitUntil(5*time.Second, func() bool { return f.design(t).Background == 0xD6EBFF })
}

func TestUsingTheDesignSelectsTheCustomThemeOverTheThemeOnScreen(t *testing.T) {
	f := startDesigner(t, map[string]any{"global_theme": "night", "custom_theme": map[string]any{"candidate_skin": "old"}})
	f.app.Press("design-use")
	f.app.WaitUntil(5*time.Second, func() bool { return f.prefs.Get("global_theme") == "custom" })
	custom, _ := f.prefs.Get("custom_theme").(map[string]any)
	if custom["base"] != "night" || custom["candidate_skin"] != nil || custom["keyboard"] == nil {
		t.Errorf("custom_theme %v", custom)
	}
	f.app.WaitFor("text:正在使用", 5*time.Second)
}

func TestSavingADesignNamesItKeepsItAndWearsIt(t *testing.T) {
	f := startDesigner(t, nil)
	f.app.Press("cat-design")
	f.app.WaitFor("template-0", 5*time.Second)
	f.app.Press("template-0")
	f.app.WaitUntil(5*time.Second, func() bool { return f.design(t).CornerRadius == 14 })
	f.app.Press("design-save")
	f.app.WaitFor("design-name-dialog", 5*time.Second)
	if got := f.app.Find("design-name").Text; got != "我的设计 1" {
		t.Errorf("the suggested name is %q", got)
	}
	f.app.Press("design-name-confirm")
	f.app.WaitFor("text:设计已保存到我的皮肤，键盘已换上它。", 5*time.Second)
	actions := f.lib.done()
	if len(actions) != 1 || actions[0].Operation != keyboard.OpCreate || actions[0].Name != "我的设计 1" || actions[0].Design.CornerRadius != 14 {
		t.Fatalf("library actions %+v", actions)
	}
	f.app.WaitUntil(5*time.Second, func() bool { return f.prefs.Get("global_theme") == "custom" })
	f.app.WaitFor("text:我的皮肤 · 1/12", 5*time.Second)
	id := "00000000-0000-4000-8000-000000000001"
	f.app.Press("saved-" + id + "-delete")
	f.app.WaitFor("design-confirm", 5*time.Second)
	f.app.Find("text:删除“我的设计 1”？")
	f.app.Press("design-confirm-ok")
	f.app.WaitFor("text:已删除这套皮肤。", 5*time.Second)
	f.app.WaitFor("library-empty", 5*time.Second)
}

func TestAFullLibraryTakesNoMoreDesigns(t *testing.T) {
	var full []keyboard.Saved
	for i := range keyboard.LibraryLimit {
		full = append(full, keyboard.Saved{ID: "id-" + strconv.Itoa(i), Name: "n" + strconv.Itoa(i), Design: keyboard.Default()})
	}
	f := startDesigner(t, nil, full...)
	f.app.Press("cat-mine")
	f.app.WaitFor("text:我的皮肤 · 12/12", 5*time.Second)
	if f.app.Enabled("design-save") {
		t.Error("保存设计 is enabled with twelve saved designs")
	}
}

func TestTheDesignerIsOnlyWhereATouchKeyboardWearsIt(t *testing.T) {
	f := startDesigner(t, nil)
	f.app.Find("keyboard-designer")
	if !f.app.Exists("photo-pick") {
		t.Error("the background category has no photo row")
	}
	f.app.Press("cat-text")
	f.app.WaitFor("optimize-contrast", 5*time.Second)
	f.app.Press("optimize-contrast")
	f.app.WaitUntil(5*time.Second, func() bool {
		d := f.design(t)
		return d.KeyForeground == keyboard.ReadableText(d.KeyBackground) && (d.Accent == 0 || d.Accent == 0xFFFFFF)
	})
}
