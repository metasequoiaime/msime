package svc

import (
	"encoding/json"
	"testing"

	"msime/core/base/sjson"
	"msime/core/prefs"
	"msime/core/wire"
)

func TestAccountSettingsExportAndApplyUseTheGoPreferencesStore(t *testing.T) {
	directory := t.TempDir()
	exportParams, err := sjson.Marshal(map[string]any{
		"preferences_directory": directory,
		"feedback":              map[string]any{"soundEnabled": true, "hapticsEnabled": false, "hapticStrength": "medium"},
	})
	if err != nil {
		t.Fatal(err)
	}
	exported := accountSettingsExport(&Request{Method: "account_settings_export", Params: exportParams})
	exportEnvelope, err := wire.ParseEnvelope(exported)
	if err != nil || !exportEnvelope.OK {
		t.Fatalf("export = %s, err=%v", exported, err)
	}
	var exportValue struct {
		Settings map[string]prefs.AccountPreferenceValue `json:"settings"`
	}
	if err := json.Unmarshal(exportEnvelope.Value, &exportValue); err != nil {
		t.Fatal(err)
	}
	if _, ok := exportValue.Settings["input.learning"]; !ok {
		t.Fatal("export omitted input.learning")
	}

	applyParams, err := sjson.Marshal(map[string]any{
		"preferences_directory": directory,
		"cloud": map[string]any{
			"revision": 3,
			"settings": map[string]any{"input.learning": false},
		},
		"schema": map[string]any{
			"fields":            map[string]any{"input.learning": map[string]string{"type": "boolean"}},
			"maximum_bytes":     1048576,
			"update_mode":       "replace",
			"revision_required": true,
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	applied := accountSettingsApply(&Request{Method: "account_settings_apply", Params: applyParams})
	applyEnvelope, err := wire.ParseEnvelope(applied)
	if err != nil || !applyEnvelope.OK {
		t.Fatalf("apply = %s, err=%v", applied, err)
	}
	var applyValue struct {
		Preferences prefs.PreferencesSnapshot `json:"preferences"`
	}
	if err := json.Unmarshal(applyEnvelope.Value, &applyValue); err != nil {
		t.Fatal(err)
	}
	if applyValue.Preferences.Preferences.Learning {
		t.Fatal("apply left learning enabled")
	}
	if applyValue.Preferences.Revision != 1 {
		t.Fatalf("apply revision = %d, want 1", applyValue.Preferences.Revision)
	}
}
