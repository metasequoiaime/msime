package prefs

import (
	"errors"
	"fmt"
	"strings"

	"msime/core/base/sjson"
	"msime/core/keychord"
)

// The factory toggle hotkeys (preferences.rs:2708-2711), the defaultBinding values of the legacy Windows v0.11.1 engine/contracts/input_state_shortcuts.h. A binding equal to its factory value is not written.
const (
	ToggleEnglishCandidatesDefault = "Ctrl+Shift+KeyE"
	ToggleFullWidthDefault         = "Ctrl+Shift+Space"
	TogglePunctuationDefault       = "Ctrl+Period"
)

// KeybindingPreferences is keybindings (preferences.rs:2656-3012): the language and mode switches and the four rebindable toggle hotkeys. Every member has a field default equal to the struct default. A toggle hotkey is a keychord spelling; the empty string is stored for "unbound", because a missing key reads back as the factory value.
type KeybindingPreferences struct {
	SwitchLanguageShift bool `json:"switch_language_shift"`
	// SwitchLanguageShiftRequiresEditable makes the lone Shift on macOS act only in a confirmed editable focus; needs the accessibility permission, off by default.
	SwitchLanguageShiftRequiresEditable bool `json:"switch_language_shift_requires_editable"`
	SwitchLanguageCtrl                  bool `json:"switch_language_ctrl"`
	// SwitchLanguageCtrlSpace is handled by Linux by default; off hands the chord back to the application.
	SwitchLanguageCtrlSpace      bool   `json:"switch_language_ctrl_space"`
	SwitchLanguageCtrlAltSpace   bool   `json:"switch_language_ctrl_alt_space"`
	ToggleCharacterSetCtrlShiftF bool   `json:"toggle_character_set_ctrl_shift_f"`
	ToggleFullwidthOptionShiftH  bool   `json:"toggle_fullwidth_option_shift_h"`
	SwitchLanguageCapsLock       bool   `json:"switch_language_caps_lock"`
	ToggleJapaneseCtrlShiftJ     bool   `json:"toggle_japanese_ctrl_shift_j"`
	TrilingualCycle              bool   `json:"trilingual_cycle"`
	ToggleEnglishCandidates      string `json:"toggle_english_candidates"`
	ToggleFullWidth              string `json:"toggle_full_width"`
	TogglePunctuation            string `json:"toggle_punctuation"`
	ToggleVoiceInput             string `json:"toggle_voice_input"`
}

// DefaultKeybindingPreferences is KeybindingPreferences::default.
func DefaultKeybindingPreferences() KeybindingPreferences {
	return KeybindingPreferences{
		SwitchLanguageShift:          true,
		SwitchLanguageCtrlSpace:      true,
		SwitchLanguageCtrlAltSpace:   true,
		ToggleCharacterSetCtrlShiftF: true,
		ToggleFullwidthOptionShiftH:  true,
		ToggleEnglishCandidates:      ToggleEnglishCandidatesDefault,
		ToggleFullWidth:              ToggleFullWidthDefault,
		TogglePunctuation:            TogglePunctuationDefault,
	}
}

type sectionsInputKeybindingsOut struct {
	SwitchLanguageShift                 bool    `json:"switch_language_shift"`
	SwitchLanguageShiftRequiresEditable bool    `json:"switch_language_shift_requires_editable"`
	SwitchLanguageCtrl                  bool    `json:"switch_language_ctrl"`
	SwitchLanguageCtrlSpace             bool    `json:"switch_language_ctrl_space"`
	SwitchLanguageCtrlAltSpace          bool    `json:"switch_language_ctrl_alt_space"`
	ToggleCharacterSetCtrlShiftF        bool    `json:"toggle_character_set_ctrl_shift_f"`
	ToggleFullwidthOptionShiftH         bool    `json:"toggle_fullwidth_option_shift_h"`
	SwitchLanguageCapsLock              bool    `json:"switch_language_caps_lock"`
	ToggleJapaneseCtrlShiftJ            bool    `json:"toggle_japanese_ctrl_shift_j"`
	TrilingualCycle                     bool    `json:"trilingual_cycle"`
	ToggleEnglishCandidates             *string `json:"toggle_english_candidates,omitzero"`
	ToggleFullWidth                     *string `json:"toggle_full_width,omitzero"`
	TogglePunctuation                   *string `json:"toggle_punctuation,omitzero"`
	ToggleVoiceInput                    string  `json:"toggle_voice_input,omitempty"`
}

func sectionsInputUnlessString(value, factory string) *string {
	if value == factory {
		return nil
	}
	return &value
}

// MarshalJSON leaves out the three toggles equal to their factory values (the is_default_toggle_* predicates) and an empty voice toggle.
func (p KeybindingPreferences) MarshalJSON() ([]byte, error) {
	return sjson.Marshal(sectionsInputKeybindingsOut{
		SwitchLanguageShift:                 p.SwitchLanguageShift,
		SwitchLanguageShiftRequiresEditable: p.SwitchLanguageShiftRequiresEditable,
		SwitchLanguageCtrl:                  p.SwitchLanguageCtrl,
		SwitchLanguageCtrlSpace:             p.SwitchLanguageCtrlSpace,
		SwitchLanguageCtrlAltSpace:          p.SwitchLanguageCtrlAltSpace,
		ToggleCharacterSetCtrlShiftF:        p.ToggleCharacterSetCtrlShiftF,
		ToggleFullwidthOptionShiftH:         p.ToggleFullwidthOptionShiftH,
		SwitchLanguageCapsLock:              p.SwitchLanguageCapsLock,
		ToggleJapaneseCtrlShiftJ:            p.ToggleJapaneseCtrlShiftJ,
		TrilingualCycle:                     p.TrilingualCycle,
		ToggleEnglishCandidates:             sectionsInputUnlessString(p.ToggleEnglishCandidates, ToggleEnglishCandidatesDefault),
		ToggleFullWidth:                     sectionsInputUnlessString(p.ToggleFullWidth, ToggleFullWidthDefault),
		TogglePunctuation:                   sectionsInputUnlessString(p.TogglePunctuation, TogglePunctuationDefault),
		ToggleVoiceInput:                    p.ToggleVoiceInput,
	})
}

// UnmarshalJSON starts from the field defaults, which are the struct default.
func (p *KeybindingPreferences) UnmarshalJSON(data []byte) error {
	type plain KeybindingPreferences
	v := plain(DefaultKeybindingPreferences())
	if err := sjson.Unmarshal(data, &v); err != nil {
		return err
	}
	*p = KeybindingPreferences(v)
	return nil
}

// sectionsInputToggleChord is toggle_chord (preferences.rs:2735-2743): the chord of a stored toggle spelling, ok false for the empty string (unbound) and for a spelling that does not parse.
func sectionsInputToggleChord(spelling string) (keychord.Chord, bool) {
	spelling = strings.TrimSpace(spelling)
	if spelling == "" {
		return keychord.Chord{}, false
	}
	chord, err := keychord.Parse(spelling)
	return chord, err == nil
}

// EnglishCandidatesChord is KeybindingPreferences::english_candidates_chord; ok false means unbound. Preferences validation keeps unparseable spellings out of the document.
func (p KeybindingPreferences) EnglishCandidatesChord() (keychord.Chord, bool) {
	return sectionsInputToggleChord(p.ToggleEnglishCandidates)
}

// FullWidthChord is KeybindingPreferences::full_width_chord.
func (p KeybindingPreferences) FullWidthChord() (keychord.Chord, bool) {
	return sectionsInputToggleChord(p.ToggleFullWidth)
}

// PunctuationChord is KeybindingPreferences::punctuation_chord.
func (p KeybindingPreferences) PunctuationChord() (keychord.Chord, bool) {
	return sectionsInputToggleChord(p.TogglePunctuation)
}

// VoiceInputChord is KeybindingPreferences::voice_input_chord.
func (p KeybindingPreferences) VoiceInputChord() (keychord.Chord, bool) {
	return sectionsInputToggleChord(p.ToggleVoiceInput)
}

// ---- ToggleHotkeySlot ----

// ToggleHotkeySlot is one of the rebindable toggle hotkeys (preferences.rs:2745-2760), serialised as its keybindings field name. It has no default; the zero value is the first variant.
type ToggleHotkeySlot uint8

const (
	ToggleSlotEnglishCandidates ToggleHotkeySlot = iota
	ToggleSlotFullWidth
	ToggleSlotPunctuation
	ToggleSlotVoiceInput
)

var sectionsInputToggleHotkeySlotCodec = enumsCodec{rust: "ToggleHotkeySlot", names: []string{"toggle_english_candidates", "toggle_full_width", "toggle_punctuation", "toggle_voice_input"}}

func (s ToggleHotkeySlot) String() string { return sectionsInputToggleHotkeySlotCodec.name(uint8(s)) }

func ParseToggleHotkeySlot(s string) (ToggleHotkeySlot, bool) {
	v, ok := sectionsInputToggleHotkeySlotCodec.parse(s)
	return ToggleHotkeySlot(v), ok
}

func (s ToggleHotkeySlot) MarshalText() ([]byte, error) {
	return sectionsInputToggleHotkeySlotCodec.marshalText(uint8(s))
}

func (s *ToggleHotkeySlot) UnmarshalJSON(data []byte) error {
	return enumsDecodeStrict(&sectionsInputToggleHotkeySlotCodec, data, s)
}

// owner is the ToggleChordOwner a conflict with this slot names.
func (s ToggleHotkeySlot) owner() ToggleChordOwner {
	switch s {
	case ToggleSlotFullWidth:
		return ToggleOwnerFullWidth
	case ToggleSlotPunctuation:
		return ToggleOwnerPunctuation
	case ToggleSlotVoiceInput:
		return ToggleOwnerVoiceInput
	}
	return ToggleOwnerEnglishCandidates
}

// ---- ToggleChordOwner ----

// ToggleChordOwner is who already holds a chord (preferences.rs:2762-2810): another toggle hotkey, or a shortcut or macOS maintenance key that comes with a switch. It has no serde form; ID is what crosses processes.
type ToggleChordOwner uint8

const (
	ToggleOwnerEnglishCandidates ToggleChordOwner = iota
	ToggleOwnerFullWidth
	ToggleOwnerPunctuation
	ToggleOwnerVoiceInput
	// ToggleOwnerSwitchLanguageShift is Shift+Space, which macOS enables with keybindings.switch_language_shift.
	ToggleOwnerSwitchLanguageShift
	// ToggleOwnerSwitchLanguageCtrlSpace is Ctrl+Space with keybindings.switch_language_ctrl_space.
	ToggleOwnerSwitchLanguageCtrlSpace
	// ToggleOwnerSwitchLanguageCtrlAltSpace is Ctrl+Alt+Space with keybindings.switch_language_ctrl_alt_space.
	ToggleOwnerSwitchLanguageCtrlAltSpace
	// ToggleOwnerToggleCharacterSetCtrlShiftF is Ctrl+Shift+KeyF with keybindings.toggle_character_set_ctrl_shift_f.
	ToggleOwnerToggleCharacterSetCtrlShiftF
	// ToggleOwnerToggleJapaneseCtrlShiftJ is Ctrl+Shift+KeyJ with keybindings.toggle_japanese_ctrl_shift_j.
	ToggleOwnerToggleJapaneseCtrlShiftJ
	// ToggleOwnerToggleFullwidthOptionShiftH is macOS's own Alt+Shift+KeyH width entry.
	ToggleOwnerToggleFullwidthOptionShiftH
	// ToggleOwnerMacosScreenKeyboard is macOS's Ctrl+Shift+Meta+KeyK screen keyboard entry, which has no switch.
	ToggleOwnerMacosScreenKeyboard
	// ToggleOwnerVoiceHotkey is Ctrl+F9 and Ctrl+Shift+F9 with voice_input.hotkey_ctrl_f9 (the Windows voice switch looks only at Ctrl held, not Shift).
	ToggleOwnerVoiceHotkey
	// ToggleOwnerMacosMaintenance is macOS's maintenance keys Ctrl+Alt+Shift+KeyC/R/T, which have no switch.
	ToggleOwnerMacosMaintenance
)

var sectionsInputToggleChordOwnerIDs = [...]string{
	"toggle_english_candidates",
	"toggle_full_width",
	"toggle_punctuation",
	"toggle_voice_input",
	"switch_language_shift",
	"switch_language_ctrl_space",
	"switch_language_ctrl_alt_space",
	"toggle_character_set_ctrl_shift_f",
	"toggle_japanese_ctrl_shift_j",
	"toggle_fullwidth_option_shift_h",
	"macos_screen_keyboard",
	"voice_hotkey",
	"macos_maintenance",
}

// ID is ToggleChordOwner::id, the stable identifier handed to the settings page: the document field name of a toggle hotkey or switch, otherwise voice_hotkey, macos_screen_keyboard or macos_maintenance.
func (o ToggleChordOwner) ID() string {
	if int(o) < len(sectionsInputToggleChordOwnerIDs) {
		return sectionsInputToggleChordOwnerIDs[o]
	}
	return ""
}

// String is the Rust Debug name, which ToggleHotkeyRejection's message uses.
func (o ToggleChordOwner) String() string {
	names := [...]string{"EnglishCandidates", "FullWidth", "Punctuation", "VoiceInput", "SwitchLanguageShift", "SwitchLanguageCtrlSpace", "SwitchLanguageCtrlAltSpace", "ToggleCharacterSetCtrlShiftF", "ToggleJapaneseCtrlShiftJ", "ToggleFullwidthOptionShiftH", "MacosScreenKeyboard", "VoiceHotkey", "MacosMaintenance"}
	if int(o) < len(names) {
		return names[o]
	}
	return fmt.Sprintf("ToggleChordOwner(%d)", uint8(o))
}

// ---- ToggleHotkeyRejection ----

// ToggleHotkeyRejection is why a trial toggle binding does not pass (preferences.rs:2811-2822): Invalid carries the parse error, otherwise the chord (normalised) conflicts with Owner.
type ToggleHotkeyRejection struct {
	// Invalid is the parse failure; nil for a conflict.
	Invalid *keychord.Error
	Owner   ToggleChordOwner
	Chord   keychord.Chord
}

// Error is the thiserror message: the parse error's own text, or "conflicts with <Owner:?>".
func (r *ToggleHotkeyRejection) Error() string {
	if r.Invalid != nil {
		return r.Invalid.Error()
	}
	return "conflicts with " + r.Owner.String()
}

type sectionsInputOccupiedChord struct {
	chord keychord.Chord
	owner ToggleChordOwner
}

// occupiedToggleChords is KeybindingPreferences::occupied_toggle_chords (preferences.rs:2838-2913): the chords a toggle hotkey cannot take, the shortcuts that come and go with their switches plus macOS's switchless maintenance keys (InputControllerPhysicalKeys.h Ctrl+Shift+Option+C/R/T, Option spelled Alt). voiceHotkeyCtrlF9 is voice_input.hotkey_ctrl_f9, which occupies both Ctrl+F9 and Ctrl+Shift+F9.
func (p KeybindingPreferences) occupiedToggleChords(voiceHotkeyCtrlF9 bool) []sectionsInputOccupiedChord {
	table := [...]struct {
		enabled  bool
		spelling string
		owner    ToggleChordOwner
	}{
		{p.SwitchLanguageShift, "Shift+Space", ToggleOwnerSwitchLanguageShift},
		{p.ToggleFullwidthOptionShiftH, "Alt+Shift+KeyH", ToggleOwnerToggleFullwidthOptionShiftH},
		{true, "Ctrl+Shift+Meta+KeyK", ToggleOwnerMacosScreenKeyboard},
		{p.SwitchLanguageCtrlSpace, "Ctrl+Space", ToggleOwnerSwitchLanguageCtrlSpace},
		{p.SwitchLanguageCtrlAltSpace, "Ctrl+Alt+Space", ToggleOwnerSwitchLanguageCtrlAltSpace},
		{p.ToggleCharacterSetCtrlShiftF, "Ctrl+Shift+KeyF", ToggleOwnerToggleCharacterSetCtrlShiftF},
		{p.ToggleJapaneseCtrlShiftJ, "Ctrl+Shift+KeyJ", ToggleOwnerToggleJapaneseCtrlShiftJ},
		{voiceHotkeyCtrlF9, "Ctrl+F9", ToggleOwnerVoiceHotkey},
		{voiceHotkeyCtrlF9, "Ctrl+Shift+F9", ToggleOwnerVoiceHotkey},
		{true, "Ctrl+Alt+Shift+KeyC", ToggleOwnerMacosMaintenance},
		{true, "Ctrl+Alt+Shift+KeyR", ToggleOwnerMacosMaintenance},
		{true, "Ctrl+Alt+Shift+KeyT", ToggleOwnerMacosMaintenance},
	}
	var occupied []sectionsInputOccupiedChord
	for _, entry := range table {
		if !entry.enabled {
			continue
		}
		chord, err := keychord.Parse(entry.spelling)
		if err != nil {
			panic("prefs: reserved toggle chord " + entry.spelling + " does not parse: " + err.Error())
		}
		occupied = append(occupied, sectionsInputOccupiedChord{chord: chord, owner: entry.owner})
	}
	return occupied
}

// CheckToggleHotkey is KeybindingPreferences::check_toggle_hotkey (preferences.rs:2914-2951): text tried as the binding of slot. It passes with the canonical spelling (empty for empty text, which unbinds), or fails with the parse error or the owner of the chord it conflicts with: another bound toggle hotkey first (its own slot is skipped, so rewriting the current binding passes), then the occupied chords.
func (p KeybindingPreferences) CheckToggleHotkey(slot ToggleHotkeySlot, text string, voiceHotkeyCtrlF9 bool) (string, *ToggleHotkeyRejection) {
	text = strings.TrimSpace(text)
	if text == "" {
		return "", nil
	}
	chord, err := keychord.Parse(text)
	if err != nil {
		var invalid *keychord.Error
		if !errors.As(err, &invalid) {
			invalid = &keychord.Error{}
		}
		return "", &ToggleHotkeyRejection{Invalid: invalid}
	}
	bound := [...]struct {
		slot     ToggleHotkeySlot
		spelling string
	}{
		{ToggleSlotEnglishCandidates, p.ToggleEnglishCandidates},
		{ToggleSlotFullWidth, p.ToggleFullWidth},
		{ToggleSlotPunctuation, p.TogglePunctuation},
		{ToggleSlotVoiceInput, p.ToggleVoiceInput},
	}
	for _, other := range bound {
		if other.slot == slot {
			continue
		}
		if existing, ok := sectionsInputToggleChord(other.spelling); ok && chord.ConflictsWith(existing) {
			return "", &ToggleHotkeyRejection{Owner: other.slot.owner(), Chord: chord}
		}
	}
	for _, occupied := range p.occupiedToggleChords(voiceHotkeyCtrlF9) {
		if chord.ConflictsWith(occupied.chord) {
			return "", &ToggleHotkeyRejection{Owner: occupied.owner, Chord: chord}
		}
	}
	return chord.String(), nil
}

// NormalizeToggleHotkeys is KeybindingPreferences::normalize_toggle_hotkeys (preferences.rs:2953-2966), which every save applies (preferences.rs:5015-5016): each toggle spelling that parses becomes its canonical form, so aliases and a spelling equivalent to the factory value are stored as the canonical one (and the factory value is then left out); a spelling that does not parse is left for Preferences validation to reject.
func (p *KeybindingPreferences) NormalizeToggleHotkeys() {
	for _, spelling := range []*string{&p.ToggleEnglishCandidates, &p.ToggleFullWidth, &p.TogglePunctuation, &p.ToggleVoiceInput} {
		if chord, err := keychord.Parse(strings.TrimSpace(*spelling)); err == nil {
			*spelling = chord.String()
		}
	}
}
