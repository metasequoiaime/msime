package prefs

import (
	"fmt"
	"runtime"
	"strings"
	"testing"

	"msime/core/base/sjson"
)

func sectionsInputTestRoundTrip[T any](input string) (string, string) {
	var value T
	if err := sjson.Unmarshal([]byte(input), &value); err != nil {
		return "ERR", err.Error()
	}
	written, err := sjson.Marshal(value)
	if err != nil {
		return "ERR", "marshal: " + err.Error()
	}
	return "OK", string(written)
}

func sectionsInputTestDecode[T any](t *testing.T, input string) T {
	t.Helper()
	var value T
	if err := sjson.Unmarshal([]byte(input), &value); err != nil {
		t.Fatalf("Unmarshal(%s): %v", input, err)
	}
	return value
}

func sectionsInputTestJSON(t *testing.T, value any) string {
	t.Helper()
	written, err := sjson.Marshal(value)
	if err != nil {
		t.Fatalf("Marshal: %v", err)
	}
	return string(written)
}

func sectionsInputTestOption(slot int, ok bool) string {
	if !ok {
		return "None"
	}
	return fmt.Sprintf("Some(%d)", slot)
}

func sectionsInputTestChord(chord fmt.Stringer, ok bool) string {
	if !ok {
		return "-"
	}
	return chord.String()
}

// sectionsInputTestDefault writes the default of a section by its golden name.
func sectionsInputTestDefault(t *testing.T, name string) string {
	t.Helper()
	switch name {
	case "GameCompatibility":
		return sectionsInputTestJSON(t, DefaultGameCompatibilityPreferences())
	case "FloatingToolbar":
		return sectionsInputTestJSON(t, DefaultFloatingToolbarPreferences())
	case "TouchToolbar":
		return sectionsInputTestJSON(t, DefaultTouchToolbarPreferences())
	case "HarmonyToolbar":
		return sectionsInputTestJSON(t, DefaultHarmonyToolbarPreferences())
	case "Plugin":
		return sectionsInputTestJSON(t, DefaultPluginPreferences())
	case "LocalMode":
		return sectionsInputTestJSON(t, DefaultLocalModePreferences())
	case "Multilingual":
		return sectionsInputTestJSON(t, DefaultMultilingualInputPreferences())
	case "MixedInput":
		// The golden was recorded on Linux, where emoji defaults off; Windows and macOS default it on (source_mixed_emoji_default).
		mixed := DefaultMixedInputPreferences()
		if mixed.Emoji != (runtime.GOOS == "windows" || runtime.GOOS == "darwin") {
			t.Fatalf("mixed emoji default on %s is %v", runtime.GOOS, mixed.Emoji)
		}
		mixed.Emoji = false
		return sectionsInputTestJSON(t, mixed)
	case "Frequency":
		return sectionsInputTestJSON(t, DefaultFrequencyPreferences())
	case "SecondThird":
		return sectionsInputTestJSON(t, SecondThirdCandidatePreferences{})
	case "WubiCandidateSelection":
		return sectionsInputTestJSON(t, DefaultWubiCandidateSelectionPreferences())
	case "Navigation":
		return sectionsInputTestJSON(t, DefaultNavigationPreferences())
	case "WordCharacter":
		return sectionsInputTestJSON(t, DefaultWordCharacterPreferences())
	case "Keybinding":
		return sectionsInputTestJSON(t, DefaultKeybindingPreferences())
	case "Fuzzy":
		return sectionsInputTestJSON(t, FuzzyPinyinPreferences{})
	case "Quanpin":
		return sectionsInputTestJSON(t, DefaultQuanpinPreferences())
	case "ShuangpinCustom":
		return sectionsInputTestJSON(t, ShuangpinCustomProfile{})
	case "HelpcodeModes":
		return sectionsInputTestJSON(t, DefaultShuangpinHelpcodeModes())
	case "Helpcode":
		return sectionsInputTestJSON(t, DefaultHelpcodePreferences())
	case "QuanpinHelpcode":
		return sectionsInputTestJSON(t, DefaultQuanpinHelpcode())
	case "ShuangpinHelpcode":
		return sectionsInputTestJSON(t, DefaultShuangpinHelpcode())
	case "ActiveHelpcodeWubi":
		return sectionsInputTestJSON(t, ActiveHelpcode(InputSchemeWubi, DefaultQuanpinHelpcode(), DefaultShuangpinHelpcode()))
	}
	t.Fatalf("no default %s", name)
	return ""
}

// sectionsInputTestAnswer gives the Go answer to one golden case.
func sectionsInputTestAnswer(t *testing.T, kind, input string) (string, string) {
	t.Helper()
	switch kind {
	case "GameCompatibility":
		return sectionsInputTestRoundTrip[GameCompatibilityPreferences](input)
	case "FloatingToolbar":
		return sectionsInputTestRoundTrip[FloatingToolbarPreferences](input)
	case "TouchToolbar":
		return sectionsInputTestRoundTrip[TouchToolbarPreferences](input)
	case "HarmonyToolbar":
		return sectionsInputTestRoundTrip[HarmonyToolbarPreferences](input)
	case "Plugin":
		return sectionsInputTestRoundTrip[PluginPreferences](input)
	case "LocalMode":
		return sectionsInputTestRoundTrip[LocalModePreferences](input)
	case "Multilingual":
		return sectionsInputTestRoundTrip[MultilingualInputPreferences](input)
	case "MixedInput":
		return sectionsInputTestRoundTrip[MixedInputPreferences](input)
	case "Frequency":
		return sectionsInputTestRoundTrip[FrequencyPreferences](input)
	case "SecondThird":
		return sectionsInputTestRoundTrip[SecondThirdCandidatePreferences](input)
	case "WubiCandidateSelection":
		return sectionsInputTestRoundTrip[WubiCandidateSelectionPreferences](input)
	case "Navigation":
		return sectionsInputTestRoundTrip[NavigationPreferences](input)
	case "WordCharacter":
		return sectionsInputTestRoundTrip[WordCharacterPreferences](input)
	case "Keybinding":
		return sectionsInputTestRoundTrip[KeybindingPreferences](input)
	case "Fuzzy":
		return sectionsInputTestRoundTrip[FuzzyPinyinPreferences](input)
	case "Quanpin":
		return sectionsInputTestRoundTrip[QuanpinPreferences](input)
	case "ShuangpinCustom":
		return sectionsInputTestRoundTrip[ShuangpinCustomProfile](input)
	case "HelpcodeModes":
		return sectionsInputTestRoundTrip[ShuangpinHelpcodeModes](input)
	case "Helpcode":
		return sectionsInputTestRoundTrip[HelpcodePreferences](input)
	case "ShuangpinProfile":
		return sectionsInputTestRoundTrip[ShuangpinProfile](input)
	case "NineKey":
		return sectionsInputTestRoundTrip[NineKeyShuangpinProfile](input)
	case "Wubi":
		return sectionsInputTestRoundTrip[WubiProfile](input)
	case "Effect":
		return sectionsInputTestRoundTrip[EffectStyle](input)
	case "KeySoundMode":
		return sectionsInputTestRoundTrip[KeySoundMode](input)
	case "FrequencyMode":
		return sectionsInputTestRoundTrip[FrequencyMode](input)
	case "WordCharacterKeys":
		return sectionsInputTestRoundTrip[WordCharacterKeys](input)
	case "Slot":
		return sectionsInputTestRoundTrip[ToggleHotkeySlot](input)
	case "Language":
		return sectionsInputTestRoundTrip[MultilingualLanguage](input)
	case "Rule":
		return sectionsInputTestRoundTrip[FuzzyPinyinRule](input)
	case "Default":
		return "OK", sectionsInputTestDefault(t, input)
	case "GameValidate":
		return "OK", fmt.Sprint(sectionsInputTestDecode[GameCompatibilityPreferences](t, input).Validate())
	case "PluginValidate":
		return "OK", fmt.Sprint(sectionsInputTestDecode[PluginPreferences](t, input).Validate())
	case "CustomProfileValidate":
		return "OK", fmt.Sprint(sectionsInputTestDecode[ShuangpinCustomProfile](t, input).Validate())
	case "WubiSlots":
		selection := sectionsInputTestDecode[WubiCandidateSelectionPreferences](t, input)
		var slots []string
		for _, key := range []byte(",.;'[a1") {
			slots = append(slots, sectionsInputTestOption(selection.Slot(key)))
		}
		return "OK", fmt.Sprintf("%v [%s]", selection.Validate(), strings.Join(slots, ", "))
	case "SecondThirdSlots":
		selection := sectionsInputTestDecode[SecondThirdCandidatePreferences](t, input)
		var slots []string
		for _, key := range []byte(";'a,") {
			slots = append(slots, sectionsInputTestOption(selection.Slot(key)))
		}
		return "OK", "[" + strings.Join(slots, ", ") + "]"
	case "ActiveLanguages":
		return "OK", sectionsInputTestJSON(t, sectionsInputTestDecode[MultilingualInputPreferences](t, input).ActiveLanguages())
	case "ActiveRules":
		return "OK", fmt.Sprint(sectionsInputTestDecode[FuzzyPinyinPreferences](t, input).ActiveRules())
	case "Normalized":
		return "OK", sectionsInputTestJSON(t, sectionsInputTestDecode[ShuangpinHelpcodeModes](t, input).Normalized())
	case "NormalizeToggles":
		keys := sectionsInputTestDecode[KeybindingPreferences](t, input)
		keys.NormalizeToggleHotkeys()
		return "OK", sectionsInputTestJSON(t, keys)
	case "Chords":
		keys := sectionsInputTestDecode[KeybindingPreferences](t, input)
		english, englishOK := keys.EnglishCandidatesChord()
		width, widthOK := keys.FullWidthChord()
		punctuation, punctuationOK := keys.PunctuationChord()
		voice, voiceOK := keys.VoiceInputChord()
		return "OK", strings.Join([]string{sectionsInputTestChord(english, englishOK), sectionsInputTestChord(width, widthOK), sectionsInputTestChord(punctuation, punctuationOK), sectionsInputTestChord(voice, voiceOK)}, " ")
	case "CheckToggle":
		var request struct {
			Keys KeybindingPreferences `json:"keys"`
			Slot ToggleHotkeySlot      `json:"slot"`
			Text string                `json:"text"`
			F9   bool                  `json:"f9"`
		}
		request.Keys = DefaultKeybindingPreferences()
		if err := sjson.Unmarshal([]byte(input), &request); err != nil {
			t.Fatalf("%s: %v", input, err)
		}
		canonical, rejection := request.Keys.CheckToggleHotkey(request.Slot, request.Text, request.F9)
		switch {
		case rejection == nil:
			return "OK", "ok:" + canonical
		case rejection.Invalid != nil:
			return "OK", "invalid:" + rejection.Error()
		}
		return "OK", fmt.Sprintf("conflict:%s:%s:%s", rejection.Owner.ID(), rejection.Chord, rejection.Error())
	case "SchemaStem":
		stem, ok := CustomSchemaStem(sectionsInputTestDecode[string](t, input))
		if !ok {
			stem = "<none>"
		}
		return "OK", stem
	case "DisplayNames":
		name, nameEn := HelpcodeDisplayNames(sectionsInputTestDecode[string](t, input))
		return "OK", sectionsInputTestJSON(t, []string{name, nameEn})
	case "SlashConflict":
		var request struct {
			Helpcode HelpcodePreferences `json:"helpcode"`
			Slash    bool                `json:"slash"`
		}
		if err := sjson.Unmarshal([]byte(input), &request); err != nil {
			t.Fatalf("%s: %v", input, err)
		}
		conflict, ok := SuperJianpinSlashConflict(request.Helpcode, request.Slash)
		if !ok {
			return "OK", "<none>"
		}
		return "OK", sectionsInputTestJSON(t, conflict)
	}
	t.Fatalf("unknown golden kind %s", kind)
	return "", ""
}

// sectionsInputTestSameFailure reports whether a Go error stands for the recorded serde error. The failure is the contract, not its wording: the Go text carries the json package's location prefix, and serde words type and range errors and the variant lists of one- and two-variant enums its own way, so for those only the kind of failure is compared; every other serde message (missing and duplicate fields, the unknown variants of larger enums, the hand-written errors) must appear in the Go text.
func sectionsInputTestSameFailure(rust, golang string) bool {
	if strings.Contains(golang, rust) {
		return true
	}
	for _, wording := range []string{"invalid type: ", "invalid value: ", "expected value"} {
		if strings.HasPrefix(rust, wording) {
			return true
		}
	}
	if strings.HasPrefix(rust, "unknown variant ") && !strings.Contains(rust, "expected one of") {
		variant, _, _ := strings.Cut(rust, ", expected")
		return strings.Contains(golang, variant+", expected one of")
	}
	return false
}

// TestSectionsInputRustGolden checks every recorded Rust answer: the same success or failure, the same bytes written back, and the same failure (sectionsInputTestSameFailure).
func TestSectionsInputRustGolden(t *testing.T) {
	failures := 0
	for _, row := range sectionsInputGolden {
		status, output := sectionsInputTestAnswer(t, row.kind, row.input)
		same := status == row.status && output == row.output
		if status == "ERR" && row.status == "ERR" {
			same = sectionsInputTestSameFailure(row.output, output)
		}
		if !same {
			failures++
			t.Errorf("%s %s:\n  rust %s %s\n  go   %s %s", row.kind, row.input, row.status, row.output, status, output)
		}
	}
	if failures == 0 && len(sectionsInputGolden) < 290 {
		t.Fatalf("only %d golden rows", len(sectionsInputGolden))
	}
}
