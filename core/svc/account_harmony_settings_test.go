package svc

import (
	"encoding/json"
	"testing"

	"msime/core/account"
	"msime/core/base/sjson"
	"msime/core/prefs"
	"msime/core/wire"
)

func TestAccountHarmonySettingsExportAndApplyUseGo(t *testing.T) {
	directory := t.TempDir()
	feedback := &account.HostKeyboardFeedback{SoundEnabled: true, HapticsEnabled: false, HapticStrength: "medium"}
	schema := map[string]any{
		"fields": map[string]any{
			"input.character_set":              map[string]string{"type": "string"},
			"platform.harmony.keyboard_layout": map[string]string{"type": "string"},
			"platform.harmony.sound_enabled":   map[string]string{"type": "boolean"},
			"platform.harmony.haptic_strength": map[string]string{"type": "string"},
			"platform.harmony.split_keyboard":  map[string]string{"type": "boolean"},
			"local_modes.symbol":               map[string]string{"type": "boolean"},
			"second_third_candidate.enabled":   map[string]string{"type": "boolean"},
			"second_third_candidate.keys":      map[string]string{"type": "string"},
		},
		"maximum_bytes":     1048576,
		"update_mode":       "replace",
		"revision_required": true,
	}
	exportParams, err := sjson.Marshal(map[string]any{
		"preferences_directory": directory,
		"feedback":              feedback,
		"schema":                schema,
	})
	if err != nil {
		t.Fatal(err)
	}
	exported := accountHarmonySettingsExport(&Request{Method: "account_harmony_settings_export", Params: exportParams})
	exportEnvelope, err := wire.ParseEnvelope(exported)
	if err != nil || !exportEnvelope.OK {
		t.Fatalf("export = %s, err=%v", exported, err)
	}

	cloud := map[string]any{
		"revision": 3,
		"settings": map[string]any{
			"input.character_set":              "traditional",
			"platform.harmony.keyboard_layout": "nine_key",
			"platform.harmony.sound_enabled":   false,
			"platform.harmony.haptic_strength": "strong",
			"platform.harmony.split_keyboard":  true,
			"local_modes.symbol":               true,
			"second_third_candidate.enabled":   true,
			"second_third_candidate.keys":      "semicolon_quote",
		},
	}
	applyParams, err := sjson.Marshal(map[string]any{
		"preferences_directory": directory,
		"cloud":                 cloud,
		"schema":                schema,
		"feedback":              feedback,
	})
	if err != nil {
		t.Fatal(err)
	}
	applied := accountHarmonySettingsApply(&Request{Method: "account_harmony_settings_apply", Params: applyParams})
	applyEnvelope, err := wire.ParseEnvelope(applied)
	if err != nil || !applyEnvelope.OK {
		t.Fatalf("apply = %s, err=%v", applied, err)
	}
	var value struct {
		Preferences prefs.PreferencesSnapshot     `json:"preferences"`
		Feedback    *account.HostKeyboardFeedback `json:"feedback"`
	}
	if err := json.Unmarshal(applyEnvelope.Value, &value); err != nil {
		t.Fatal(err)
	}
	if !value.Preferences.Preferences.TraditionalChineseOutput || value.Preferences.Preferences.TouchKeyboardLayout != prefs.TouchLayoutNineKey || !value.Preferences.Preferences.TouchKeyboardSplit {
		t.Fatal("Harmony preferences were not applied")
	}
	if value.Feedback == nil || value.Feedback.HapticStrength != "strong" {
		t.Fatal("Harmony feedback was not returned")
	}
}

func TestAccountHarmonySettingsApplyRejectsMissingFeedback(t *testing.T) {
	params, err := sjson.Marshal(map[string]any{
		"preferences_directory": t.TempDir(),
		"cloud": map[string]any{
			"revision": 1,
			"settings": map[string]any{"platform.harmony.sound_enabled": false},
		},
		"schema": map[string]any{
			"fields":        map[string]any{"platform.harmony.sound_enabled": map[string]string{"type": "boolean"}},
			"maximum_bytes": 1024, "update_mode": "replace", "revision_required": true,
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	result := accountHarmonySettingsApply(&Request{Method: "account_harmony_settings_apply", Params: params})
	envelope, err := wire.ParseEnvelope(result)
	if err != nil || envelope.OK || envelope.Err == nil || envelope.Err.Code != account.Invalid.Code() {
		t.Fatalf("missing feedback = %s, err=%v", result, err)
	}
}
