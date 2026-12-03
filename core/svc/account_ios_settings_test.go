package svc

import (
	"encoding/json"
	"testing"

	"msime/core/base/sjson"
	"msime/core/ioskeyboard"
	"msime/core/prefs"
	"msime/core/wire"
)

type accountIOSSettingsNativeFake struct {
	exportAnswer []byte
	applyAnswer  []byte
	exportCalls  int
	applyCalls   int
}

func (f *accountIOSSettingsNativeFake) AccountIOSSettingsExport([]byte) ([]byte, error) {
	f.exportCalls++
	return f.exportAnswer, nil
}

func (f *accountIOSSettingsNativeFake) AccountIOSSettingsApply([]byte) ([]byte, error) {
	f.applyCalls++
	return f.applyAnswer, nil
}

func TestAccountIOSSettingsUsesNativeBoundaryWhenAvailable(t *testing.T) {
	fake := &accountIOSSettingsNativeFake{
		exportAnswer: []byte(`{"ok":true,"value":{"exported":true}}`),
		applyAnswer:  []byte(`{"ok":true,"value":{"applied":true}}`),
	}
	deps := &Deps{AccountIOSSettingsEngine: fake}
	export := accountIOSSettingsExport(&Request{Method: "account_ios_settings_export", Params: []byte(`{"preferences_directory":"/synthetic","schema":{"fields":{}}}`)}, deps)
	apply := accountIOSSettingsApply(&Request{Method: "account_ios_settings_apply", Params: []byte(`{"preferences_directory":"/synthetic","cloud":{"revision":1,"settings":{}},"step":"plan"}`)}, deps)
	if string(export) != string(fake.exportAnswer) || string(apply) != string(fake.applyAnswer) || fake.exportCalls != 1 || fake.applyCalls != 1 {
		t.Fatalf("export=%s apply=%s calls=%d/%d", export, apply, fake.exportCalls, fake.applyCalls)
	}
}

func accountIOSTestNative() ioskeyboard.Preferences {
	return ioskeyboard.Preferences{
		InputScheme:                    "quanpin",
		HapticStrength:                 "medium",
		GlobalTheme:                    "system",
		HapticsAvailable:               true,
		DictionaryLearning:             true,
		EnglishSuggestions:             true,
		CandidatePaletteFollowsDesktop: false,
	}
}

func TestAccountIOSSettingsExportPlanAndCommitUseGo(t *testing.T) {
	directory := t.TempDir()
	native := accountIOSTestNative()
	schema := map[string]any{
		"fields": map[string]any{
			"input.schema":                     map[string]string{"type": "string"},
			"input.character_set":              map[string]string{"type": "string"},
			"platform.ios.dictionary_learning": map[string]string{"type": "boolean"},
		},
		"maximum_bytes":     1048576,
		"update_mode":       "replace",
		"revision_required": true,
	}
	exportParams, err := sjson.Marshal(map[string]any{
		"preferences_directory": directory,
		"ios_native":            native,
		"schema":                schema,
	})
	if err != nil {
		t.Fatal(err)
	}
	exported := accountIOSSettingsExport(&Request{Method: "account_ios_settings_export", Params: exportParams})
	exportEnvelope, err := wire.ParseEnvelope(exported)
	if err != nil || !exportEnvelope.OK {
		t.Fatalf("export = %s, err=%v", exported, err)
	}

	cloud := map[string]any{"revision": 3, "settings": map[string]any{"input.character_set": "traditional", "platform.ios.dictionary_learning": false}}
	planParams, err := sjson.Marshal(map[string]any{
		"preferences_directory": directory,
		"cloud":                 cloud,
		"step":                  "plan",
		"ios_native":            native,
	})
	if err != nil {
		t.Fatal(err)
	}
	planned := accountIOSSettingsApply(&Request{Method: "account_ios_settings_apply", Params: planParams})
	planEnvelope, err := wire.ParseEnvelope(planned)
	if err != nil || !planEnvelope.OK {
		t.Fatalf("plan = %s, err=%v", planned, err)
	}
	var planValue struct {
		Native ioskeyboard.Preferences `json:"ios_native"`
	}
	if err := json.Unmarshal(planEnvelope.Value, &planValue); err != nil {
		t.Fatal(err)
	}
	if !planValue.Native.TraditionalChineseOutput {
		t.Fatal("plan did not request traditional output")
	}

	savedNative := planValue.Native
	commitParams, err := sjson.Marshal(map[string]any{
		"preferences_directory": directory,
		"cloud":                 cloud,
		"step":                  "commit",
		"saved_native":          savedNative,
	})
	if err != nil {
		t.Fatal(err)
	}
	committed := accountIOSSettingsApply(&Request{Method: "account_ios_settings_apply", Params: commitParams})
	commitEnvelope, err := wire.ParseEnvelope(committed)
	if err != nil || !commitEnvelope.OK {
		t.Fatalf("commit = %s, err=%v", committed, err)
	}
	var commitValue struct {
		Preferences prefs.PreferencesSnapshot `json:"preferences"`
	}
	if err := json.Unmarshal(commitEnvelope.Value, &commitValue); err != nil {
		t.Fatal(err)
	}
	if commitValue.Preferences.Preferences.Learning {
		t.Fatal("commit left learning enabled")
	}
}
