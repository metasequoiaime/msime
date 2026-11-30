// Package shortcuts is the 快捷键 settings page (route settings:shortcuts): the mode switching keys, the rebindable toggle hotkeys, number-row selection, and a reference of the keys candidates answer to. It ports packages/ui/src/settings/pages/shortcuts-page.tsx and the sections it renders (input-mode-shortcuts-section.tsx, toggle-hotkeys-section.tsx, candidate-shortcuts-section.tsx, panel-shortcuts-section.tsx); HarmonyOS's own layout of the page is not ported, as the app has no HarmonyOS target.
package shortcuts

import (
	"context"
	"encoding/json"
	"maps"
	"strings"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/icons/lucide"
	"github.com/nsgo-dev/nsgo/ui"

	"msime/settings-nsgo/internal/caps"
	"msime/settings-nsgo/internal/hostenv"
	"msime/settings-nsgo/internal/pages/shortcuts/locales"
	"msime/settings-nsgo/internal/prefs"
	"msime/settings-nsgo/internal/rust"
	"msime/settings-nsgo/internal/shell"
	"msime/settings-nsgo/internal/widgets/hotkey"
	"msime/settings-nsgo/internal/widgets/row"
	"msime/settings-nsgo/internal/widgets/selectrow"
	"msime/settings-nsgo/internal/widgets/switchrow"
)

// ID is the page's route id.
const ID = "shortcuts"

// The toggle hotkey methods of host-api (msime_client.h): decode the rebindable hotkeys, and check one before it is written.
const (
	MethodToggleHotkeyChords = "toggle_hotkey_chords"
	MethodCheckToggleHotkey  = "check_toggle_hotkey"
)

func init() {
	shell.Register(shell.Page{ID: ID, Title: locales.Title, Icon: lucide.Command, New: New,
		Keywords: func(cx *core.Scope) []string { return strings.Fields(locales.Keywords(cx)) }})
}

// DefaultKeybindings is client-core's keybindings default (keybinding-defaults.ts).
var DefaultKeybindings = map[string]any{
	"switch_language_shift": true, "switch_language_shift_requires_editable": false, "switch_language_ctrl": false,
	"switch_language_ctrl_space": true, "switch_language_ctrl_alt_space": true, "toggle_character_set_ctrl_shift_f": true,
	"toggle_fullwidth_option_shift_h": true, "switch_language_caps_lock": false, "toggle_japanese_ctrl_shift_j": false,
	"trilingual_cycle": false, "toggle_english_candidates": "Ctrl+Shift+KeyE", "toggle_full_width": "Ctrl+Shift+Space",
	"toggle_punctuation": "Ctrl+Period",
}

// page is what the page's groups read.
type page struct {
	cx       *core.Scope
	st       *prefs.Store
	caps     caps.Caps
	client   *rust.Client
	platform string
	mobile   bool
}

func (p *page) macos() bool   { return p.platform == hostenv.PlatformMacOS }
func (p *page) windows() bool { return p.platform == hostenv.PlatformWindows }
func (p *page) linux() bool   { return p.platform == hostenv.PlatformLinux }
func (p *page) busy() bool    { return p.st.State() != prefs.Ready }

// keybindings is the keybindings object over its defaults, a copy the caller may change.
func (p *page) keybindings() map[string]any {
	out := make(map[string]any, len(DefaultKeybindings)+4)
	for k, v := range DefaultKeybindings {
		out[k] = v
	}
	if m, ok := p.st.Get("keybindings").(map[string]any); ok {
		for k, v := range m {
			if v != nil {
				out[k] = v
			}
		}
	}
	return out
}

func (p *page) binding(key string) bool {
	b, _ := p.keybindings()[key].(bool)
	return b
}

// setKeys writes the keybindings changed by patch, as one object, so a choice that turns several keys on and off reaches the file at once.
func (p *page) setKeys(patch map[string]any) {
	kb := core.Untracked(p.cx, p.keybindings)
	for k, v := range patch {
		kb[k] = v
	}
	p.st.Set("keybindings", kb)
}

func (p *page) switchKey(key string) func(bool) {
	return func(on bool) { p.setKeys(map[string]any{key: on}) }
}

// New builds the page: on desktops the settings and the reference as two tabs; on phones one column with the reference folded.
func New(cx *core.Scope) core.Node {
	st := prefs.Use(cx)
	if st == nil {
		return core.View{}
	}
	c := caps.Use(cx)
	p := &page{cx: cx, st: st, caps: c, client: rust.Use(cx), platform: c.Platform, mobile: c.Mobile}
	if p.platform == "" {
		env := hostenv.Use(cx)
		p.platform, p.mobile = env.Platform, env.Mobile
	}
	settings := func(cx *core.Scope) core.Node { return settingsTab(cx, p) }
	if p.mobile {
		return settings(cx)
	}
	selected := core.NewSignal(cx, "settings")
	return core.View{TestID: "shortcuts", Style: core.Style{Gap: 16}, Children: []core.Node{
		ui.Tabs[string]{Label: locales.TabsLabel(cx), Value: selected.Get, OnChange: selected.Set, Options: []ui.Option[string]{
			{Value: "settings", Label: locales.TabSettings(cx), TestID: "tab-settings"},
			{Value: "reference", Label: locales.TabReference(cx), TestID: "tab-reference"},
		}},
		core.Dynamic(func(cx *core.Scope) core.Node {
			if selected.Get() == "reference" {
				return referenceTab(cx, p)
			}
			return settings(cx)
		}),
	}}
}

// settingsTab is the editable shortcuts; the page's overall note goes behind the "?" of the first group shown.
func settingsTab(cx *core.Scope, p *page) core.Node {
	intro := locales.Intro(cx)
	if p.mobile {
		intro = locales.IntroMobile(cx)
	}
	var groups []core.Node
	showModes := p.caps.Bool("mode_switch_shortcuts", false)
	if showModes {
		groups = append(groups, modeGroup(cx, p, intro))
		intro = ""
	}
	if g := toggleHotkeysGroup(cx, p, intro); g != nil {
		groups = append(groups, g)
		intro = ""
	}
	groups = append(groups, candidateGroup(cx, p, intro))
	return core.View{TestID: "shortcuts-settings", Style: core.Style{Gap: 20}, Children: groups}
}

// LanguageSwitchChoice is the 切换中英文 choice the keybindings hold: the first of Shift, Ctrl, Ctrl+Space (Linux, where a document without the key reads on) and Ctrl+Alt+Space that is on, else none. Opening the page never rewrites them.
func LanguageSwitchChoice(kb map[string]any, linux bool) string {
	on := func(key string, def bool) bool {
		if b, ok := kb[key].(bool); ok {
			return b
		}
		return def
	}
	switch {
	case on("switch_language_shift", false):
		return "shift"
	case on("switch_language_ctrl", false):
		return "ctrl"
	case linux && on("switch_language_ctrl_space", true):
		return "ctrl_space"
	case on("switch_language_ctrl_alt_space", false):
		return "ctrl_alt_space"
	}
	return "none"
}

// LanguageSwitchPatch turns the chosen language switch on and the others the platform supports off; Ctrl+Space is Linux's alone.
func LanguageSwitchPatch(choice string, linux bool) map[string]any {
	patch := map[string]any{
		"switch_language_shift":          choice == "shift",
		"switch_language_ctrl":           choice == "ctrl",
		"switch_language_ctrl_alt_space": choice == "ctrl_alt_space",
	}
	if linux {
		patch["switch_language_ctrl_space"] = choice == "ctrl_space"
	}
	return patch
}

// editionOffersJapaneseAndChinese reports whether this edition has Japanese and a Chinese scheme, as offersJapaneseToggle and offersTrilingualCycle require; a host without an edition has both.
func editionOffersJapaneseAndChinese(c caps.Caps) bool {
	var ed struct {
		InputSchemes []string `json:"input_schemes"`
	}
	raw, ok := c.Host["edition"]
	if !ok || json.Unmarshal(raw, &ed) != nil || ed.InputSchemes == nil {
		return true
	}
	japanese, chinese := false, false
	for _, s := range ed.InputSchemes {
		switch s {
		case "japanese":
			japanese = true
		case "korean", "vietnamese", "tibetan":
		default:
			chinese = true
		}
	}
	return japanese && chinese
}

// modeGroup is the input mode switching keys.
func modeGroup(cx *core.Scope, p *page, intro string) core.Node {
	opts := []ui.Option[string]{{Value: "shift", Label: "Shift"}}
	if p.macos() {
		opts = append(opts, ui.Option[string]{Value: "ctrl", Label: locales.SingleControl(cx)})
	} else {
		opts = append(opts, ui.Option[string]{Value: "ctrl", Label: locales.SingleCtrl(cx)})
	}
	if p.linux() {
		opts = append(opts, ui.Option[string]{Value: "ctrl_space", Label: "Ctrl+Space"})
	}
	if p.macos() {
		opts = append(opts, ui.Option[string]{Value: "ctrl_alt_space", Label: "Control+Option+Space"})
	} else {
		opts = append(opts, ui.Option[string]{Value: "ctrl_alt_space", Label: "Ctrl+Alt+Space"})
	}
	opts = append(opts, ui.Option[string]{Value: "none", Label: locales.NotUsed(cx)})
	var switchHelp []string
	if p.linux() {
		switchHelp = []string{locales.LanguageSwitchHelpLinux(cx)}
	}
	rows := []core.Node{selectrow.Row[string]{Title: locales.LanguageSwitch(cx), Help: switchHelp, TestID: "language-switch", Options: opts,
		Value:    func() string { return LanguageSwitchChoice(p.keybindings(), p.linux()) },
		OnChange: func(v string) { p.setKeys(LanguageSwitchPatch(v, p.linux())) }, Disabled: p.busy}}
	if p.macos() {
		rows = append(rows, switchrow.Row{Title: locales.ShiftEditable(cx), Help: []string{locales.ShiftEditableHelp(cx)}, TestID: "shift-editable",
			Checked:  func() bool { return p.binding("switch_language_shift_requires_editable") },
			OnChange: p.switchKey("switch_language_shift_requires_editable"), Disabled: p.busy})
	}
	// Caps Lock is a key of its own beside the chosen switch, not one of the choices.
	if p.caps.Bool("caps_lock_language_switch", false) {
		help := locales.CapsLockHelp(cx)
		switch {
		case p.macos():
			help += locales.CapsLockHelpMacos(cx)
		case p.linux():
			help += locales.CapsLockHelpLinux(cx)
		}
		rows = append(rows, switchrow.Row{Title: locales.CapsLock(cx), Help: []string{help}, TestID: "caps-lock",
			Checked:  func() bool { return p.binding("switch_language_caps_lock") },
			OnChange: p.switchKey("switch_language_caps_lock"), Disabled: p.busy})
	}
	if p.caps.Bool("japanese_toggle_shortcut", false) && editionOffersJapaneseAndChinese(p.caps) {
		rows = append(rows, switchrow.Row{Title: locales.JapaneseToggle(cx), Help: []string{locales.JapaneseToggleHelp(cx)}, TestID: "japanese-toggle",
			Checked:  func() bool { return p.binding("toggle_japanese_ctrl_shift_j") },
			OnChange: p.switchKey("toggle_japanese_ctrl_shift_j"), Disabled: p.busy})
	}
	if p.caps.Bool("trilingual_cycle", false) && editionOffersJapaneseAndChinese(p.caps) {
		rows = append(rows, switchrow.Row{Title: locales.Trilingual(cx), Help: []string{locales.TrilingualHelp(cx)}, TestID: "trilingual",
			Checked:  func() bool { return p.binding("trilingual_cycle") },
			OnChange: p.switchKey("trilingual_cycle"), Disabled: p.busy})
	}
	characterSet := locales.CharacterSet(cx)
	if p.macos() {
		characterSet = locales.CharacterSetMacos(cx)
	}
	rows = append(rows, switchrow.Row{Title: characterSet, TestID: "character-set",
		Checked:  func() bool { return p.binding("toggle_character_set_ctrl_shift_f") },
		OnChange: p.switchKey("toggle_character_set_ctrl_shift_f"), Disabled: p.busy})
	if p.caps.Bool("fullwidth_chord", false) {
		chord := "Alt+Shift+H"
		if p.macos() {
			chord = "Option+Shift+H"
		}
		rows = append(rows, switchrow.Row{Title: locales.FullwidthChord(cx, chord), Help: []string{locales.FullwidthChordHelp(cx)}, TestID: "fullwidth-chord",
			Checked:  func() bool { return p.binding("toggle_fullwidth_option_shift_h") },
			OnChange: p.switchKey("toggle_fullwidth_option_shift_h"), Disabled: p.busy})
	}
	// Ctrl+Space is Windows' own: the row only says where to change it.
	if p.windows() {
		rows = append(rows, row.Row{Title: locales.WindowsCtrlSpace(cx), Help: []string{locales.WindowsCtrlSpaceHelp(cx)}, TestID: "windows-ctrl-space"})
	}
	help := []string{locales.ModeGroupHelp(cx)}
	if intro != "" {
		help = append([]string{intro}, help...)
	}
	return row.Group{Title: locales.ModeGroup(cx), Help: help, Rows: rows, TestID: "mode-group"}
}

// The rebindable toggle hotkeys the page edits, in order; the voice hotkey is the voice page's.
var toggleFields = []string{"toggle_english_candidates", "toggle_full_width", "toggle_punctuation"}

// decodedKeys are toggle_hotkey_chords' members by keybindings field.
var decodedKeys = map[string]string{
	"toggle_english_candidates": "english_candidates",
	"toggle_full_width":         "full_width",
	"toggle_punctuation":        "punctuation",
	"toggle_voice_input":        "voice_input",
}

// ChordText writes c as KeyChord's canonical form: the modifiers Ctrl, Alt, Shift and Meta in that order, then the key; "" for no chord, which unbinds.
func ChordText(c hotkey.Chord) string {
	if c.IsZero() {
		return ""
	}
	var b strings.Builder
	for _, m := range []struct {
		on   bool
		name string
	}{{c.Ctrl, "Ctrl+"}, {c.Alt, "Alt+"}, {c.Shift, "Shift+"}, {c.Meta, "Meta+"}} {
		if m.on {
			b.WriteString(m.name)
		}
	}
	b.WriteString(c.Key)
	return b.String()
}

// typingKey reports whether a chord without modifiers would take a key away from typing: letters, digits, the space bar and punctuation; a function key alone is a fair binding.
func typingKey(key string) bool {
	return key != "" && !(len(key) >= 2 && key[0] == 'F' && key[1] >= '0' && key[1] <= '9')
}

// checkResult is check_toggle_hotkey's value.
type checkResult struct {
	OK    bool   `json:"ok"`
	Chord string `json:"chord"`
	Kind  string `json:"kind"`
	Owner string `json:"owner"`
}

// toggleHotkeysGroup is the rebindable toggle hotkeys, on hosts that read them (toggle_hotkey_chords) and whose core can check a chord before it is written, so nothing bypasses the shared syntax and conflict table. A chord is edited with widgets/hotkey; every change is checked, a valid one written in its canonical form, a conflict shown with what holds the chord.
func toggleHotkeysGroup(cx *core.Scope, p *page, intro string) core.Node {
	if !p.caps.Bool("toggle_hotkey_chords", false) || p.client == nil || !p.client.Has(MethodCheckToggleHotkey) || !p.client.Has(MethodToggleHotkeyChords) {
		return nil
	}
	keysJSON := core.NewMemo(cx, func() string {
		b, _ := json.Marshal(p.keybindings())
		return string(b)
	})
	client := p.client
	decoded := core.NewResource(cx, func() (string, bool) { return keysJSON.Get(), true },
		func(ctx context.Context, keys string, _ core.ResourceInfo) (map[string]*hotkey.Chord, error) {
			var out map[string]*hotkey.Chord
			err := client.Call(ctx, MethodToggleHotkeyChords, map[string]json.RawMessage{"keybindings": json.RawMessage(keys)}, &out)
			return out, err
		})
	var rows []core.Node
	for _, f := range toggleFields {
		field := f
		draft := core.NewSignalFunc[*hotkey.Chord](cx, nil, nil)
		problem := core.NewSignal(cx, "")
		value := func() hotkey.Chord {
			if d := draft.Get(); d != nil {
				return *d
			}
			if m, ok := decoded.Get(); ok && m[decodedKeys[field]] != nil {
				return *m[decodedKeys[field]]
			}
			return hotkey.Chord{}
		}
		commit := func(c hotkey.Chord) {
			if !c.IsZero() && !c.Ctrl && !c.Alt && !c.Shift && !c.Meta && typingKey(c.Key) {
				draft.Set(&c)
				problem.Set(locales.HotkeyNeedsModifier(cx))
				return
			}
			draft.Set(&c)
			problem.Set("")
			request := map[string]any{"field": field, "chord": ChordText(c), "keybindings": core.Untracked(cx, p.keybindings),
				"voice_ctrl_f9": core.Untracked(cx, prefs.Bool(p.st, "voice_input.hotkey_ctrl_f9", true))}
			rust.Do(cx, func(ctx context.Context) error {
				var res checkResult
				err := client.Call(ctx, MethodCheckToggleHotkey, request, &res)
				cx.Post(func() {
					if d := draft.GetUntracked(); d == nil || *d != c {
						return
					}
					switch {
					case err != nil:
						problem.Set(locales.HotkeyCheckFailed(cx))
					case res.OK:
						draft.Set(nil)
						p.setKeys(map[string]any{field: res.Chord})
						// The row shows the chord at once: the keybindings are decoded again on a goroutine, and until that answers the row would show the old chord, which the next modifier or key the user picks would start from.
						next := map[string]*hotkey.Chord{}
						if m, ok := decoded.Get(); ok {
							maps.Copy(next, m)
						}
						next[decodedKeys[field]] = &c
						decoded.Mutate(next)
					case res.Kind == "conflict":
						problem.Set(locales.HotkeyConflict(cx, OwnerLabel(cx, res.Owner)))
					default:
						problem.Set(locales.HotkeyInvalid(cx))
					}
				})
				return nil
			}, nil)
		}
		rows = append(rows, hotkey.Row{Title: fieldTitle(cx, field), Platform: p.platform, TestID: "hotkey-" + strings.ReplaceAll(strings.TrimPrefix(field, "toggle_"), "_", "-"),
			Value: value, OnChange: commit, Problem: problem.Get, Disabled: p.busy})
	}
	help := []string{locales.HotkeysHelp(cx)}
	if intro != "" {
		help = append([]string{intro}, help...)
	}
	return row.Group{Title: locales.HotkeysGroup(cx), Help: help, Rows: rows, TestID: "hotkeys-group"}
}

// fieldTitle names a toggle hotkey field.
func fieldTitle(cx *core.Scope, field string) string {
	switch field {
	case "toggle_english_candidates":
		return locales.OwnerEnglishCandidates(cx)
	case "toggle_full_width":
		return locales.OwnerFullWidth(cx)
	case "toggle_punctuation":
		return locales.OwnerPunctuation(cx)
	}
	return locales.OwnerVoiceInput(cx)
}

// OwnerLabel names what check_toggle_hotkey reports holding a chord: another toggle hotkey by its row's title, a switch by what it switches.
func OwnerLabel(cx *core.Scope, owner string) string {
	switch owner {
	case "toggle_english_candidates", "toggle_full_width", "toggle_punctuation", "toggle_voice_input":
		return fieldTitle(cx, owner)
	case "switch_language_shift":
		return locales.OwnerShiftSpace(cx)
	case "switch_language_ctrl_space":
		return locales.OwnerCtrlSpace(cx)
	case "switch_language_ctrl_alt_space":
		return locales.OwnerCtrlAltSpace(cx)
	case "toggle_character_set_ctrl_shift_f":
		return locales.OwnerCharacterSet(cx)
	case "toggle_japanese_ctrl_shift_j":
		return locales.OwnerJapanese(cx)
	case "toggle_fullwidth_option_shift_h":
		return locales.OwnerFullwidthChord(cx)
	case "macos_screen_keyboard":
		return locales.OwnerScreenKeyboard(cx)
	case "voice_hotkey":
		return locales.OwnerVoiceHotkey(cx)
	case "macos_maintenance":
		return locales.OwnerMaintenance(cx)
	}
	return owner
}

// candidateGroup is number-row selection, on hosts whose candidates take it (number_row_selection), and on phones the reference folded under it.
func candidateGroup(cx *core.Scope, p *page, intro string) core.Node {
	var rows []core.Node
	if p.caps.Bool("number_row_selection", false) {
		rows = append(rows, switchrow.Row{Title: locales.NumberRow(cx), Help: []string{locales.NumberRowHelp(cx)}, TestID: "number-row",
			Checked: prefs.Bool(p.st, "number_row_selection", true), OnChange: func(v bool) { p.st.Set("number_row_selection", v) },
			Disabled: p.busy})
	}
	var groups []core.Node
	if len(rows) > 0 {
		help := []string{locales.CandidateGroupHelp(cx)}
		if intro != "" {
			help = append([]string{intro}, help...)
		}
		groups = append(groups, row.Group{Title: locales.CandidateGroup(cx), Help: help, Rows: rows, TestID: "candidate-group"})
	}
	if p.mobile {
		open := core.NewSignal(cx, false)
		groups = append(groups, row.Group{Title: locales.ReferenceGroup(cx), TestID: "reference-group", Rows: []core.Node{
			core.View{Style: core.Style{Padding: core.Symmetric(4, 8)}, Children: []core.Node{ui.Collapsible{
				Text: locales.MoreOptions(cx), Open: open.Get, OnOpenChange: open.Set, TestID: "reference-more",
				Content: core.View{Children: referenceRows(cx, p)},
			}}},
		}})
	}
	return core.View{Style: core.Style{Gap: 20}, Children: groups}
}

// referenceTab is the desktop reference, unfolded.
func referenceTab(cx *core.Scope, p *page) core.Node {
	rows := referenceRows(cx, p)
	return row.Group{Title: locales.ReferenceGroup(cx), Rows: rows, TestID: "reference-group"}
}

// pagingKeys are the paging key groups, in the order of the input page's paging list.
var pagingKeys = []struct{ key, chord string }{
	{"minus_equal", "- / ="}, {"comma_period", ", / ."}, {"brackets", "[ / ]"},
	{"tab", "Shift+Tab / Tab"}, {"page_up_down", "Page Up / Page Down"},
}

// navigationDefaults are client-core's paging defaults; left_right reads on while unset, mouse_wheel off.
var navigationDefaults = map[string]bool{
	"minus_equal": true, "comma_period": true, "brackets": false, "tab": true, "page_up_down": true,
	"arrows": true, "left_right": true, "mouse_wheel": false,
}

// referenceRows list the keys candidates answer to now: selection, the paging keys in effect (Tab and PageUp/PageDown always where the host fixes them on), the wheel and arrows when on, word to character's keys while it is on (not on iOS, whose keyboard gets no hardware keys), and the fixed editing keys; where the host has panel shortcuts, the screen keyboard's.
func referenceRows(cx *core.Scope, p *page) []core.Node {
	nav := func(key string) bool {
		if b, ok := p.st.Get("navigation." + key).(bool); ok {
			if !p.caps.Bool("tab_page_paging_switches", true) && (key == "tab" || key == "page_up_down") {
				return true
			}
			return b
		}
		return navigationDefaults[key]
	}
	keyRow := func(title func() string, chord func() string, id string) core.Node {
		return core.Show{When: func() bool { return chord() != "" }, Then: func(cx *core.Scope) core.Node {
			return row.Row{Title: title(), TestID: "ref-" + id,
				Control: ui.Textf(chord, 13, ui.Medium, ui.ColorsOf(cx).Text)}
		}}
	}
	fixed := func(s string) func() string { return func() string { return s } }
	wheelTitle := locales.RefWheel(cx)
	if p.mobile {
		wheelTitle = locales.RefWheelMobile(cx)
	}
	rows := []core.Node{
		keyRow(fixed(locales.RefSelect(cx)), func() string {
			if prefs.Bool(p.st, "number_row_selection", true)() {
				return locales.RefSelectChordDigits(cx)
			}
			return "Space"
		}, "select"),
		keyRow(fixed(locales.RefPaging(cx)), func() string {
			var chords []string
			for _, k := range pagingKeys {
				if nav(k.key) {
					chords = append(chords, k.chord)
				}
			}
			return strings.Join(chords, "　")
		}, "paging"),
		keyRow(fixed(wheelTitle), func() string {
			if nav("mouse_wheel") {
				return locales.RefWheelChord(cx)
			}
			return ""
		}, "wheel"),
		keyRow(fixed(locales.RefArrows(cx)), func() string {
			if nav("arrows") {
				return "↑ / ↓"
			}
			return ""
		}, "arrows"),
		keyRow(fixed(locales.RefLeftRight(cx)), func() string {
			if nav("left_right") {
				return "← / →"
			}
			return ""
		}, "left-right"),
	}
	if p.platform != hostenv.PlatformIOS {
		rows = append(rows, keyRow(fixed(locales.RefWordCharacter(cx)), func() string {
			on, _ := p.st.Get("word_character.enabled").(bool)
			if v := p.st.Get("word_character.enabled"); v == nil {
				on = true
			}
			if !on {
				return ""
			}
			if keys, _ := p.st.Get("word_character.keys").(string); keys == "minus_equal" {
				return "- / ="
			}
			return "[ / ]"
		}, "word-character"))
	}
	home := locales.RefHome(cx)
	if p.mobile {
		home = locales.RefHomeMobile(cx)
	}
	rows = append(rows,
		keyRow(fixed(home), fixed("Home / End"), "home"),
		keyRow(fixed(locales.RefEdit(cx)), fixed("← / → / Backspace"), "edit"))
	if !p.mobile {
		rows = append(rows, keyRow(fixed(locales.RefSyllable(cx)), fixed("Shift + ← / →"), "syllable"))
	}
	rows = append(rows, keyRow(fixed(locales.RefCommit(cx)), fixed("Enter / Esc"), "commit"))
	if p.caps.Bool("panel_shortcuts", false) {
		help := locales.PanelNote(cx)
		chord := "Ctrl+Shift+Super+K"
		if p.macos() {
			help, chord = locales.PanelNoteMacos(cx), "Ctrl+Shift+Command+K"
		}
		rows = append(rows, row.Row{Title: locales.PanelKeyboard(cx), Help: []string{help}, TestID: "ref-panel",
			Control: ui.Text(chord, 13, ui.Medium, ui.ColorsOf(cx).Text)})
	}
	return rows
}
