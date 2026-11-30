package shortcuts_test

import (
	"context"
	"encoding/json"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"

	"msime/settings-nsgo/internal/caps"
	"msime/settings-nsgo/internal/hostenv"
	"msime/settings-nsgo/internal/pages/shortcuts"
	"msime/settings-nsgo/internal/platform"
	"msime/settings-nsgo/internal/prefs"
	"msime/settings-nsgo/internal/rust"
	"msime/settings-nsgo/internal/rust/rusttest"
	"msime/settings-nsgo/internal/shell"
	"msime/settings-nsgo/internal/widgets/hotkey"
)

func TestMain(m *testing.M) { nsgotest.Main(m) }

const dir = "/prefs"

type noShell struct{}

func (noShell) Can(platform.Capability) bool                { return false }
func (noShell) OpenPanel(context.Context, string) error     { return platform.ErrUnavailable }
func (noShell) OpenLegacy(context.Context, string) error    { return platform.ErrUnavailable }
func (noShell) OpenURL(context.Context, string) error       { return platform.ErrUnavailable }
func (noShell) OpenDirectory(context.Context, string) error { return platform.ErrUnavailable }
func (noShell) CallNative(context.Context, string, any) (any, error) {
	return nil, platform.ErrUnavailable
}

type fixture struct {
	t     *testing.T
	app   *nsgotest.App
	core  *rusttest.Core
	prefs *rusttest.Preferences
	store *prefs.Store
}

func start(t *testing.T, platformName string, doc map[string]any, host map[string]any, register func(*rusttest.Core)) *fixture {
	t.Helper()
	f := &fixture{t: t, core: rusttest.New(rusttest.Options{Platform: platformName})}
	if doc == nil {
		doc = map[string]any{}
	}
	f.prefs = f.core.ServePreferences(dir, doc)
	if register != nil {
		register(f.core)
	}
	raw := map[string]json.RawMessage{}
	for k, v := range host {
		b, _ := json.Marshal(v)
		raw[k] = b
	}
	mobile := hostenv.IsMobile(platformName)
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
			Env: hostenv.Env{Platform: platformName, Mobile: mobile}, Paths: hostenv.Paths{PreferencesDirectory: dir},
			Client: client, Prefs: f.store, Shell: noShell{},
			Caps: caps.Caps{Platform: platformName, Mobile: mobile, Host: raw, Shell: noShell{}},
		})
		return core.View{Style: core.Style{Padding: core.All(16), Gap: 12}, Children: []core.Node{prefs.StatusBanner(cx, f.store), shortcuts.New(cx)}}
	}, nsgotest.Environment(core.Environment{Locale: "zh-Hans", Idiom: idiom}), nsgotest.Size(900, 2000))
	f.app.WaitUntil(5*time.Second, func() bool { return f.store.State() == prefs.Ready })
	return f
}

func (f *fixture) saved(path string, want any) {
	f.t.Helper()
	w, _ := json.Marshal(want)
	f.app.WaitUntil(5*time.Second, func() bool {
		g, _ := json.Marshal(f.prefs.Get(path))
		return string(g) == string(w)
	})
}

// chooseKey picks key in the hotkey row id's key select, typing it into the select's search field first, as the list shows only what fits.
func (f *fixture) chooseKey(id, key string) {
	f.t.Helper()
	f.app.Press(id + "-key")
	f.app.Type("role:textbox", key)
	f.app.Press(`role:option "` + key + `"`)
}

func (f *fixture) waitText(id, want string) {
	f.t.Helper()
	f.app.WaitUntil(5*time.Second, func() bool { return f.app.Exists(id) && strings.Contains(f.app.Find(id).Text, want) })
}

func TestLanguageSwitchChoice(t *testing.T) {
	both := map[string]any{"switch_language_shift": true, "switch_language_ctrl_alt_space": true}
	if got := shortcuts.LanguageSwitchChoice(both, false); got != "shift" {
		t.Errorf("choice = %q", got)
	}
	if got := shortcuts.LanguageSwitchChoice(map[string]any{}, true); got != "ctrl_space" {
		t.Errorf("Linux without the key reads %q", got)
	}
	if got := shortcuts.LanguageSwitchChoice(map[string]any{"switch_language_ctrl_space": true}, false); got != "none" {
		t.Errorf("Ctrl+Space counts off Linux: %q", got)
	}
	if p := shortcuts.LanguageSwitchPatch("ctrl", false); len(p) != 3 || p["switch_language_ctrl"] != true {
		t.Errorf("patch = %v", p)
	}
	if p := shortcuts.LanguageSwitchPatch("none", true); p["switch_language_ctrl_space"] != false || len(p) != 4 {
		t.Errorf("Linux patch = %v", p)
	}
}

func TestChordText(t *testing.T) {
	for c, want := range map[hotkey.Chord]string{
		{Key: "KeyJ", Ctrl: true, Shift: true}:            "Ctrl+Shift+KeyJ",
		{Key: "Space", Meta: true, Alt: true, Ctrl: true}: "Ctrl+Alt+Meta+Space",
		{Key: "F9"}: "F9",
		{}:          "",
	} {
		if got := shortcuts.ChordText(c); got != want {
			t.Errorf("ChordText(%+v) = %q, want %q", c, got, want)
		}
	}
}

func TestChoosingTheLanguageSwitchWritesEveryKey(t *testing.T) {
	f := start(t, hostenv.PlatformMacOS, map[string]any{"keybindings": map[string]any{"switch_language_shift": true, "switch_language_ctrl_alt_space": true, "toggle_punctuation": "Ctrl+Comma"}},
		map[string]any{"mode_switch_shortcuts": true, "fullwidth_chord": true}, nil)
	f.app.Find("label:输入模式切换的说明")
	f.app.Find("text:Option+Shift+H 切换全半角")
	f.app.Press("language-switch-select")
	f.app.Press(`role:option "单击 Control"`)
	f.saved("keybindings.switch_language_ctrl", true)
	for key, want := range map[string]any{"switch_language_shift": false, "switch_language_ctrl_alt_space": false, "toggle_punctuation": "Ctrl+Comma", "toggle_full_width": "Ctrl+Shift+Space"} {
		if got := f.prefs.Get("keybindings." + key); got != want {
			t.Errorf("%s = %v, want %v", key, got, want)
		}
	}
	f.app.Press("shift-editable-switch")
	f.saved("keybindings.switch_language_shift_requires_editable", true)
}

// hotkeyCore serves toggle_hotkey_chords and check_toggle_hotkey over a tiny model of client-core's: Ctrl+Shift+KeyE is taken by the English candidates hotkey, Ctrl+Shift+KeyF by the character set switch.
func hotkeyCore(checks *[]map[string]any, mu *sync.Mutex) func(*rusttest.Core) {
	return func(c *rusttest.Core) {
		c.Handle(rust.Method{Name: shortcuts.MethodToggleHotkeyChords}, func(params json.RawMessage) (any, error) {
			var p struct {
				Keybindings map[string]any `json:"keybindings"`
			}
			_ = json.Unmarshal(params, &p)
			decode := func(s any) any {
				text, _ := s.(string)
				if text == "" {
					return nil
				}
				parts := strings.Split(text, "+")
				chord := map[string]any{"key": parts[len(parts)-1], "ctrl": false, "alt": false, "shift": false, "meta": false}
				for _, m := range parts[:len(parts)-1] {
					chord[strings.ToLower(m)] = true
				}
				return chord
			}
			return map[string]any{
				"english_candidates": decode(p.Keybindings["toggle_english_candidates"]),
				"full_width":         decode(p.Keybindings["toggle_full_width"]),
				"punctuation":        decode(p.Keybindings["toggle_punctuation"]),
				"voice_input":        nil,
			}, nil
		})
		c.Handle(rust.Method{Name: shortcuts.MethodCheckToggleHotkey}, func(params json.RawMessage) (any, error) {
			var p map[string]any
			_ = json.Unmarshal(params, &p)
			mu.Lock()
			*checks = append(*checks, p)
			mu.Unlock()
			switch p["chord"] {
			case "Ctrl+Shift+KeyE":
				return map[string]any{"ok": false, "kind": "conflict", "owner": "toggle_english_candidates"}, nil
			case "Ctrl+Shift+KeyF":
				return map[string]any{"ok": false, "kind": "conflict", "owner": "toggle_character_set_ctrl_shift_f"}, nil
			}
			return map[string]any{"ok": true, "chord": p["chord"]}, nil
		})
	}
}

func TestRecordingAToggleHotkeyChecksAndSavesItsChord(t *testing.T) {
	var mu sync.Mutex
	var checks []map[string]any
	f := start(t, hostenv.PlatformMacOS, map[string]any{"keybindings": map[string]any{"toggle_full_width": "Ctrl+Shift+Space"}},
		map[string]any{"toggle_hotkey_chords": true}, hotkeyCore(&checks, &mu))
	f.waitText("hotkey-full-width-status", "Ctrl+Shift+Space")
	f.chooseKey("hotkey-full-width", "J")
	f.saved("keybindings.toggle_full_width", "Ctrl+Shift+KeyJ")
	f.waitText("hotkey-full-width-status", "Ctrl+Shift+J")
	mu.Lock()
	last := checks[len(checks)-1]
	mu.Unlock()
	if last["field"] != "toggle_full_width" || last["chord"] != "Ctrl+Shift+KeyJ" || last["voice_ctrl_f9"] != true {
		t.Errorf("check request %v", last)
	}
	if kb, ok := last["keybindings"].(map[string]any); !ok || kb["toggle_english_candidates"] != "Ctrl+Shift+KeyE" {
		t.Errorf("the check did not carry the keybindings: %v", last["keybindings"])
	}
}

func TestAConflictShowsItsOwnerAndIsNotSaved(t *testing.T) {
	var mu sync.Mutex
	var checks []map[string]any
	f := start(t, hostenv.PlatformMacOS, nil, map[string]any{"toggle_hotkey_chords": true}, hotkeyCore(&checks, &mu))
	f.waitText("hotkey-punctuation-status", "Ctrl+.")
	f.app.Press("hotkey-punctuation-shift")
	f.chooseKey("hotkey-punctuation", "F")
	f.waitText("hotkey-punctuation-problem", "与「Ctrl+Shift+F 简繁切换」相同，请换一个组合键")
	if got := f.prefs.Get("keybindings.toggle_punctuation"); got == "Ctrl+Shift+KeyF" {
		t.Errorf("a conflicting chord was saved: %v", got)
	}
	f.waitText("hotkey-punctuation-status", "Ctrl+Shift+F")
	f.chooseKey("hotkey-punctuation", "E")
	f.waitText("hotkey-punctuation-problem", "中英切换（英文候选模式）")
	f.chooseKey("hotkey-punctuation", "K")
	f.saved("keybindings.toggle_punctuation", "Ctrl+Shift+KeyK")
	f.app.WaitForGone("hotkey-punctuation-problem", 5*time.Second)
}

func TestABareLetterIsNotBound(t *testing.T) {
	var mu sync.Mutex
	var checks []map[string]any
	f := start(t, hostenv.PlatformWindows, nil, map[string]any{"toggle_hotkey_chords": true}, hotkeyCore(&checks, &mu))
	f.waitText("hotkey-english-candidates-status", "Ctrl+Shift+E")
	f.app.Press("hotkey-english-candidates-clear")
	f.saved("keybindings.toggle_english_candidates", "")
	f.chooseKey("hotkey-english-candidates", "Q")
	f.waitText("hotkey-english-candidates-problem", "请再选一个修饰键")
	f.app.Press("hotkey-english-candidates-alt")
	f.saved("keybindings.toggle_english_candidates", "Alt+KeyQ")
}

func TestToggleHotkeysNeedTheHost(t *testing.T) {
	f := start(t, hostenv.PlatformLinux, nil, map[string]any{"number_row_selection": true}, nil)
	if f.app.Exists("hotkeys-group") || f.app.Exists("mode-group") {
		t.Error("groups the host does not offer show")
	}
	f.app.Find("label:候选操作的说明")
	f.app.Press("number-row-switch")
	f.saved("number_row_selection", false)
}

func TestTheReferenceListsTheKeysInEffect(t *testing.T) {
	f := start(t, hostenv.PlatformMacOS, map[string]any{
		"navigation":     map[string]any{"minus_equal": false, "comma_period": true, "brackets": true, "tab": false, "page_up_down": false, "arrows": true, "left_right": false, "mouse_wheel": true},
		"word_character": map[string]any{"enabled": true, "keys": "minus_equal"},
	}, map[string]any{"tab_page_paging_switches": false, "panel_shortcuts": true}, nil)
	f.app.Press("tab-reference")
	f.app.WaitFor("reference-group", 5*time.Second)
	for _, want := range []string{", / .", "[ / ]", "Shift+Tab / Tab", "Page Up / Page Down"} {
		f.app.Find("ref-paging >> text:" + want)
	}
	if f.app.Exists("ref-paging >> text:- / =") {
		t.Error("paging lists an unused key")
	}
	if f.app.Exists("ref-left-right") {
		t.Error("left/right shows while off")
	}
	f.app.Find("ref-wheel")
	f.app.Find("ref-word-character >> text:- / =")
	f.app.Find("ref-select >> text:Space 或 1–9")
	f.app.Find("ref-panel >> text:Ctrl+Shift+Command+K")
}
