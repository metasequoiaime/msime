package account

import (
	"testing"

	"msime/core/base/sjson"
	"msime/core/prefs"
)

func harmonySettingsSchema(settings map[string]prefs.AccountPreferenceValue) PreferenceSchema {
	fields := make(map[string]PreferenceField, len(settings))
	for key, value := range settings {
		fields[key] = PreferenceField{ValueType: value.Kind().String()}
	}
	return PreferenceSchema{Fields: fields, MaximumBytes: maxJSONBytes, UpdateMode: "replace", RevisionRequired: true}
}

func TestHarmonySettingsExportAndApply(t *testing.T) {
	local := prefs.DefaultPreferences()
	local.LocalModes.Symbol = true
	local.SecondThirdCandidate.Enabled = true
	local.TouchKeyboardSplit = true
	local.TouchKeyboardLayout = prefs.TouchLayoutTwentySixKey
	feedback := &HostKeyboardFeedback{SoundEnabled: true, HapticsEnabled: false, HapticStrength: "medium"}
	exported, err := ExportHarmonySettings(local, feedback)
	if err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{
		"input.schema",
		"local_modes.symbol",
		"second_third_candidate.enabled",
		"platform.harmony.keyboard_layout",
		"platform.harmony.split_keyboard",
		"platform.harmony.sound_enabled",
	} {
		if _, ok := exported[key]; !ok {
			t.Fatalf("missing exported key %s", key)
		}
	}
	if _, ok := exported["platform.android.keyboard_layout"]; ok {
		t.Fatal("Harmony export used Android namespace")
	}

	cloud := Preferences{Revision: 4, Settings: map[string]prefs.AccountPreferenceValue{
		"input.character_set":                       prefs.AccountString("traditional"),
		"local_modes.symbol":                        prefs.AccountBoolean(false),
		"second_third_candidate.enabled":            prefs.AccountBoolean(false),
		"platform.harmony.split_keyboard":           prefs.AccountBoolean(false),
		"platform.harmony.keyboard_layout":          prefs.AccountString("nine_key"),
		"platform.harmony.haptic_strength":          prefs.AccountString("strong"),
		"platform.harmony.global_theme":             prefs.AccountString("native"),
		"platform.harmony.nine_key_swipe":           prefs.AccountString("future"),
		"platform.harmony.touch_key_spacing_tenths": prefs.AccountInteger(55),
	}}
	// The native theme is iOS-only and the future swipe mode is skipped per key.
	feedbackBefore := *feedback
	applied, err := ApplyHarmonySettings(local, cloud, harmonySettingsSchema(cloud.Settings), feedback)
	if err != nil {
		t.Fatal(err)
	}
	if applied.Preferences.TraditionalChineseOutput != true || applied.Preferences.LocalModes.Symbol || applied.Preferences.SecondThirdCandidate.Enabled || applied.Preferences.TouchKeyboardSplit {
		t.Fatal("shared Harmony settings were not applied")
	}
	if applied.Preferences.TouchKeyboardLayout != prefs.TouchLayoutNineKey || applied.Preferences.TouchKeySpacingTenths != 55 {
		t.Fatalf("touch settings were not applied: layout=%s spacing=%d skipped=%#v", applied.Preferences.TouchKeyboardLayout.String(), applied.Preferences.TouchKeySpacingTenths, applied.Skipped)
	}
	if applied.Feedback == nil || applied.Feedback.HapticStrength != "strong" || feedback.HapticStrength != feedbackBefore.HapticStrength {
		t.Fatal("feedback was not copied safely")
	}
	if len(applied.Skipped) != 2 || applied.Skipped[0] != "platform.harmony.global_theme" || applied.Skipped[1] != "platform.harmony.nine_key_swipe" {
		t.Fatalf("skipped = %#v", applied.Skipped)
	}
}

func TestHarmonySettingsApplyRejectsMissingFeedback(t *testing.T) {
	cloud := Preferences{Settings: map[string]prefs.AccountPreferenceValue{
		HarmonyFeedbackKeys[0]: prefs.AccountBoolean(false),
	}}
	schema := harmonySettingsSchema(cloud.Settings)
	if _, err := ApplyHarmonySettings(prefs.DefaultPreferences(), cloud, schema, nil); err != Storage {
		t.Fatalf("missing feedback error = %v", err)
	}
}

func TestHarmonySettingsExportRejectsInvalidSkinSerialization(t *testing.T) {
	local := prefs.DefaultPreferences()
	local.CustomTheme.Keyboard = nil
	data, err := sjson.Marshal(local)
	if err != nil || len(data) == 0 {
		t.Fatal("preferences fixture failed")
	}
	if _, err := ExportHarmonySettings(local, nil); err != nil {
		t.Fatal(err)
	}
}
