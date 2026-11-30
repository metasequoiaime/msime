package prefs

import (
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"

	"msime/core/base/sjson"
)

// The input-side preference sections: game compatibility, the toolbars, plugins and sounds, the quick modes and mixed input, navigation and keybindings, pinyin, shuangpin, wubi and helpcode. They follow the encoding conventions of doc.go. A Rust struct without #[serde(default)] fails on a missing member that has no field default; its UnmarshalJSON here starts from the field defaults and then reports the first missing required member as serde does ("missing field `x`"), after the members that are present were read.

// sectionsInputRequire fails like serde's derived Deserialize does when a member without a default is missing. data has already been read into the struct, so it is an object here.
func sectionsInputRequire(data []byte, names ...string) error {
	var members map[string]any
	if err := sjson.Unmarshal(data, &members); err != nil {
		return err
	}
	for _, name := range names {
		if _, ok := members[name]; !ok {
			return fmt.Errorf("missing field `%s`", name)
		}
	}
	return nil
}

// sectionsInputUnlessTrue is the written form of a bool behind skip_serializing_if = "is_true": nil (left out) when true.
func sectionsInputUnlessTrue(value bool) *bool {
	if value {
		return nil
	}
	return &value
}

// sectionsInputEqualStrings is Vec<String> equality: nil and empty are the same list.
func sectionsInputEqualStrings(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// sectionsInputContains is <[String]>::contains.
func sectionsInputContains(list []string, value string) bool {
	for _, entry := range list {
		if entry == value {
			return true
		}
	}
	return false
}

// sectionsInputASCIILower is str::to_ascii_lowercase.
func sectionsInputASCIILower(value string) string {
	return strings.Map(func(r rune) rune {
		if r >= 'A' && r <= 'Z' {
			return r + ('a' - 'A')
		}
		return r
	}, value)
}

// ---- GameCompatibilityPreferences ----

// GameCompatibilityPreferences is the Windows game compatibility section (preferences.rs:1985-2045), #[serde(default)]: when a game says it draws its own candidates and does not, MSIME's candidate window shows them. The DLL reads it on every activation. Left out of the document while it equals the default (IsZero), so versions without the key still read it.
type GameCompatibilityPreferences struct {
	// CandidateOverlay is the master switch; off, no process is forced onto MSIME's candidate window and both lists are ignored.
	CandidateOverlay bool `json:"candidate_overlay"`
	// OverlayProcesses are process base names (game.exe) that always get MSIME's candidate window, ahead of the built-in rules.
	OverlayProcesses []string `json:"overlay_processes"`
	// ExcludedProcesses never get MSIME's candidate window, ahead of OverlayProcesses and the built-in rules.
	ExcludedProcesses []string `json:"excluded_processes"`
	// OverlayAnchorTop puts the fallback anchor in the upper part of the client area when a game gives no trustworthy caret. Off by default: most games have their chat box at the bottom left, where GameCandidateAnchor.h places it.
	OverlayAnchorTop bool `json:"overlay_anchor_top"`
}

const (
	// GameCompatibilityMaxProcesses is GameCompatibilityPreferences::MAX_PROCESSES, the entries of both lists together.
	GameCompatibilityMaxProcesses = 32
	// GameCompatibilityMaxProcessNameChars is GameCompatibilityPreferences::MAX_PROCESS_NAME_CHARS.
	GameCompatibilityMaxProcessNameChars = 64
)

// DefaultGameCompatibilityPreferences is GameCompatibilityPreferences::default: the overlay on, both lists empty.
func DefaultGameCompatibilityPreferences() GameCompatibilityPreferences {
	return GameCompatibilityPreferences{CandidateOverlay: true}
}

// Equal is the derived PartialEq.
func (p GameCompatibilityPreferences) Equal(other GameCompatibilityPreferences) bool {
	return p.CandidateOverlay == other.CandidateOverlay && sectionsInputEqualStrings(p.OverlayProcesses, other.OverlayProcesses) && sectionsInputEqualStrings(p.ExcludedProcesses, other.ExcludedProcesses) && p.OverlayAnchorTop == other.OverlayAnchorTop
}

// IsZero is GameCompatibilityPreferences::is_default, the skip_serializing_if of the preferences document.
func (p GameCompatibilityPreferences) IsZero() bool {
	return p.Equal(DefaultGameCompatibilityPreferences())
}

// Validate is GameCompatibilityPreferences::validate: every entry a valid process base name, the two lists together unique ASCII case-insensitively (as the WinUI GameProcessList.h checks; the DLL compares names case-insensitively) and at most GameCompatibilityMaxProcesses entries.
func (p GameCompatibilityPreferences) Validate() bool {
	if len(p.OverlayProcesses)+len(p.ExcludedProcesses) > GameCompatibilityMaxProcesses {
		return false
	}
	seen := make(map[string]bool)
	for _, list := range [][]string{p.OverlayProcesses, p.ExcludedProcesses} {
		for _, name := range list {
			if !sectionsInputValidProcessName(name) {
				return false
			}
			lower := sectionsInputASCIILower(name)
			if seen[lower] {
				return false
			}
			seen[lower] = true
		}
	}
	return true
}

// sectionsInputValidProcessName is valid_process_name (preferences.rs:2033-2044): at most 64 characters, no control character, path separator or wildcard (\ / : * ? " < > |), and a .exe suffix compared ASCII case-insensitively.
func sectionsInputValidProcessName(name string) bool {
	if utf8.RuneCountInString(name) > GameCompatibilityMaxProcessNameChars {
		return false
	}
	for _, r := range name {
		if unicode.IsControl(r) || strings.ContainsRune(`\/:*?"<>|`, r) {
			return false
		}
	}
	return len(name) >= 4 && sectionsInputASCIILower(name[len(name)-4:]) == ".exe"
}

// UnmarshalJSON starts from the default, as #[serde(default)] does.
func (p *GameCompatibilityPreferences) UnmarshalJSON(data []byte) error {
	type plain GameCompatibilityPreferences
	v := plain(DefaultGameCompatibilityPreferences())
	if err := sjson.Unmarshal(data, &v); err != nil {
		return err
	}
	*p = GameCompatibilityPreferences(v)
	return nil
}

// ---- FloatingToolbarPreferences ----

// FloatingToolbarPreferences is the desktop floating toolbar (preferences.rs:2046-2111, Default at :2178-2199). Every member has a field default equal to the struct default, so a missing member takes it.
type FloatingToolbarPreferences struct {
	Enabled     bool `json:"enabled"`
	EnglishMode bool `json:"english_mode"`
	// InputScheme is the button that lists the input schemes; on by default, because on macOS 27 menu bar entries for Cantonese or Zhuyin can only be added by the user in System Settings.
	InputScheme  bool   `json:"input_scheme"`
	ScalePercent uint16 `json:"scale_percent"`
	FontSize     uint16 `json:"font_size"`
	Fullwidth    bool   `json:"fullwidth"`
	Punctuation  bool   `json:"punctuation"`
	CharacterSet bool   `json:"character_set"`
	// Emoji, Handwriting and Voice are off by default so a new profile gets the compact toolbar.
	Emoji          bool `json:"emoji"`
	Handwriting    bool `json:"handwriting"`
	ScreenKeyboard bool `json:"screen_keyboard"`
	Voice          bool `json:"voice"`
	Settings       bool `json:"settings"`
	// AutoHide fades the toolbar out after a while without interaction (off, as Windows v0.11.1 floating_toolbar_auto_hide).
	AutoHide bool `json:"auto_hide"`
	// AutoHideDelay is that while in seconds; Windows takes 1-60 and reads anything else as 5.
	AutoHideDelay uint16 `json:"auto_hide_delay"`
	Shadow        bool   `json:"shadow"`
}

// DefaultFloatingToolbarPreferences is FloatingToolbarPreferences::default.
func DefaultFloatingToolbarPreferences() FloatingToolbarPreferences {
	return FloatingToolbarPreferences{
		Enabled:       true,
		EnglishMode:   true,
		InputScheme:   true,
		ScalePercent:  100,
		FontSize:      24,
		Fullwidth:     true,
		Punctuation:   true,
		CharacterSet:  true,
		Settings:      true,
		AutoHideDelay: 5,
		Shadow:        true,
	}
}

// UnmarshalJSON starts from the field defaults (default_toolbar_scale 100, default_toolbar_font_size 24, default_toolbar_auto_hide_delay 5, enabled_by_default), which are the struct default.
func (p *FloatingToolbarPreferences) UnmarshalJSON(data []byte) error {
	type plain FloatingToolbarPreferences
	v := plain(DefaultFloatingToolbarPreferences())
	if err := sjson.Unmarshal(data, &v); err != nil {
		return err
	}
	*p = FloatingToolbarPreferences(v)
	return nil
}

// ---- TouchToolbarPreferences ----

// TouchToolbarPreferences is the optional buttons of the touch toolbar (preferences.rs:2113-2145), #[serde(default)]; undo and redo are provided by the Android host only, the other hosts keep the setting.
type TouchToolbarPreferences struct {
	// Undo and Redo hand undo and redo to the current editor; hidden by default, the input method keeps no text history.
	Undo         bool `json:"undo"`
	Redo         bool `json:"redo"`
	Layout       bool `json:"layout"`
	Emoji        bool `json:"emoji"`
	Skin         bool `json:"skin"`
	Clipboard    bool `json:"clipboard"`
	AI           bool `json:"ai"`
	CharacterSet bool `json:"character_set"`
	Fullwidth    bool `json:"fullwidth"`
	Punctuation  bool `json:"punctuation"`
}

// DefaultTouchToolbarPreferences is TouchToolbarPreferences::default: layout, emoji and skin shown.
func DefaultTouchToolbarPreferences() TouchToolbarPreferences {
	return TouchToolbarPreferences{Layout: true, Emoji: true, Skin: true}
}

// UnmarshalJSON starts from the default, as #[serde(default)] does.
func (p *TouchToolbarPreferences) UnmarshalJSON(data []byte) error {
	type plain TouchToolbarPreferences
	v := plain(DefaultTouchToolbarPreferences())
	if err := sjson.Unmarshal(data, &v); err != nil {
		return err
	}
	*p = TouchToolbarPreferences(v)
	return nil
}

// ---- HarmonyToolbarPreferences ----

// HarmonyToolbarPreferences is the tools and display mode of the HarmonyOS phone keyboard's idle toolbar (preferences.rs:2147-2176), #[serde(default)]. The logo and collapse keys are fixed at the two ends and are not here. Left out of the document while it equals the default (IsZero).
type HarmonyToolbarPreferences struct {
	Emoji     bool `json:"emoji"`
	Phrase    bool `json:"phrase"`
	Clipboard bool `json:"clipboard"`
	Skin      bool `json:"skin"`
	Scheme    bool `json:"scheme"`
	// Hidden is the "hidden" display mode: the idle row is not shown, the candidate bar still is while composing.
	Hidden bool `json:"hidden"`
}

// DefaultHarmonyToolbarPreferences is HarmonyToolbarPreferences::default: every tool shown.
func DefaultHarmonyToolbarPreferences() HarmonyToolbarPreferences {
	return HarmonyToolbarPreferences{Emoji: true, Phrase: true, Clipboard: true, Skin: true, Scheme: true}
}

// IsZero is HarmonyToolbarPreferences::is_default.
func (p HarmonyToolbarPreferences) IsZero() bool { return p == DefaultHarmonyToolbarPreferences() }

// UnmarshalJSON starts from the default, as #[serde(default)] does.
func (p *HarmonyToolbarPreferences) UnmarshalJSON(data []byte) error {
	type plain HarmonyToolbarPreferences
	v := plain(DefaultHarmonyToolbarPreferences())
	if err := sjson.Unmarshal(data, &v); err != nil {
		return err
	}
	*p = HarmonyToolbarPreferences(v)
	return nil
}
