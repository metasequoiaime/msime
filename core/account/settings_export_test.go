package account

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"os/exec"
	"reflect"
	"runtime"
	"testing"
	"time"

	"msime/core/base/sjson"
	"msime/core/prefs"
)

type settingsExportGolden struct {
	Inputs   []json.RawMessage            `json:"inputs"`
	Outputs  map[string][]json.RawMessage `json:"outputs"`
	Sources  map[string]string            `json:"sources"`
	Native   map[string]map[string]string `json:"native"`
	Defaults map[string]json.RawMessage   `json:"defaults,omitempty"`
}

var settingsExportSources = []string{"crates/client-services/src/account/settings_sync.rs", "crates/client-core/src/preferences.rs", "tools/netx-golden/account_settings_export.rs"}

func settingsExportCases() []json.RawMessage {
	rows := []json.RawMessage{json.RawMessage(`{}`)}
	for _, scheme := range []string{"quanpin", "shuangpin", "wubi", "japanese", "korean", "cantonese", "zhuyin", "vietnamese", "tibetan", "stroke"} {
		for _, profile := range []string{"wubi86", "wubi98", "wubixsj"} {
			rows = append(rows, json.RawMessage(`{"scheme":"`+scheme+`","wubi_profile":"`+profile+`"}`))
		}
	}
	for _, profile := range []string{"xiaohe", "ziranma", "shoudao", "microsoft", "smart_abc", "custom"} {
		rows = append(rows, json.RawMessage(`{"shuangpin_profile":"`+profile+`"}`))
	}
	for _, patch := range []string{
		`{"traditional_chinese_output":true,"traditional_chinese_variant":"s2tw"}`,
		`{"traditional_chinese_variant":"s2twp","frequency":{"mode":"linear","trigger_count":8,"linear_step":3}}`,
		`{"learning":false,"chinese_punctuation":false,"smart_punctuation":false,"paired_punctuation":false,"quote_style":"corner","bracket_style":"hollow","enumeration_comma_backslash":false,"enumeration_comma_slash":true,"wubi_code_hint":false,"wubi_auto_commit_unique":false,"wubi_fifth_code_top_commit":true}`,
		`{"mixed_input":{"quick_phrase":true,"quick_phrase_frequency":true},"local_modes":{"symbol":false,"date_time_menu":false},"second_third_candidate":{"enabled":true},"translation_ai":true,"sentence_association":{"grammar_model":"wanxiang"},"plugins":{"plugin_order":["phrase_table/synthetic-b","script/synthetic-a"]}}`,
		`{"global_theme":"custom","custom_theme":{"base":"paper","candidate_skin":"synthetic-light","candidate_skin_dark":"synthetic-dark","candidate_colors":{"text":"#112233","accent":"#445566","selected":"#778899","selected_text":"#AABBCC","hover":"#123456","surface":"#ABCDEF"}},"candidate_theme":"light","candidate_layout":"horizontal","candidate_preedit_style":"empty","candidate_count_mode":"adaptive","candidate_font_weight":"bold"}`,
		`{"candidate_page_size":8,"candidate_font_size":20,"candidate_max_width":650,"candidate_columns":7,"candidate_preedit_font_size":16,"candidate_translation_font_size":17,"candidate_scale_percent":120,"candidate_opacity_percent":80,"candidate_corner_radius":9,"candidate_padding":10,"candidate_padding_horizontal":11,"candidate_padding_vertical":12,"candidate_item_padding_horizontal":13,"candidate_item_padding_vertical":14,"candidate_item_corner_radius":15,"candidate_item_spacing":16,"candidate_window_fit_content":true,"candidate_follow_cursor":false,"show_candidate_page_number":false,"show_candidate_status":false,"show_app_logo":true,"expand_candidates":true,"show_candidate_expand_button":false,"candidate_font_family":"合成字体","candidate_english_font":"Synthetic Sans","candidate_fallback_fonts":["Synthetic A","Synthetic B"]}`,
		`{"candidate_english_font":"","candidate_fallback_fonts":[],"plugins":{"plugin_order":[]},"custom_theme":{"candidate_skin":"","candidate_skin_dark":"","candidate_colors":{"text":""}}}`,
	} {
		rows = append(rows, json.RawMessage(patch))
	}
	return rows
}

func settingsExportPreferences(t *testing.T, patch json.RawMessage) prefs.Preferences {
	t.Helper()
	data, err := sjson.Marshal(prefs.DefaultPreferences())
	if err != nil {
		t.Fatal(err)
	}
	return settingsPreferencesFromDefaults(t, patch, data)
}

// 跨平台回放使用原平台录制的初始偏好，不能用本机出厂值代替另一个平台的输入。
func settingsPreferencesFromDefaults(t *testing.T, patch, data json.RawMessage) prefs.Preferences {
	t.Helper()
	var document, changes map[string]any
	if err := sjson.Unmarshal(data, &document); err != nil {
		t.Fatal(err)
	}
	if err := sjson.Unmarshal(patch, &changes); err != nil {
		t.Fatal(err)
	}
	var merge func(map[string]any, map[string]any)
	merge = func(target, changes map[string]any) {
		for key, value := range changes {
			current, currentOK := target[key].(map[string]any)
			nested, nestedOK := value.(map[string]any)
			if currentOK && nestedOK {
				merge(current, nested)
			} else {
				target[key] = value
			}
		}
	}
	merge(document, changes)
	data, err := sjson.Marshal(document)
	if err != nil {
		t.Fatal(err)
	}
	var preferences prefs.Preferences
	if err := sjson.Unmarshal(data, &preferences); err != nil {
		t.Fatal(err)
	}
	return preferences
}

func settingsExportHost(platform string) DesktopHost {
	if platform == "darwin" {
		return DesktopMacOS
	}
	return DesktopLinux
}

func assertSettingsExport(t *testing.T, inputs, outputs []json.RawMessage, platform string) {
	t.Helper()
	if len(inputs) != len(outputs) {
		t.Fatal("incomplete original desktop export recording")
	}
	for index, patch := range inputs {
		preferences := settingsExportPreferences(t, patch)
		actual, err := sjson.Marshal(map[string]any{"settings": ExportDesktopSettingsFor(settingsExportHost(platform), preferences)})
		if err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(goldenJSONValue(t, actual), goldenJSONValue(t, outputs[index])) {
			t.Fatalf("%s desktop export %d\nGo: %s\nRust: %s", platform, index, actual, outputs[index])
		}
	}
}

func TestAccountDesktopExportMatchesRecordedRust(t *testing.T) {
	data, err := os.ReadFile("testdata/settings-export.json")
	if err != nil {
		t.Fatal(err)
	}
	var golden settingsExportGolden
	if err := json.Unmarshal(data, &golden); err != nil {
		t.Fatal(err)
	}
	inputs, _ := json.Marshal(golden.Inputs)
	expected, _ := json.Marshal(settingsExportCases())
	if !reflect.DeepEqual(goldenJSONValue(t, inputs), goldenJSONValue(t, expected)) {
		t.Fatal("desktop export corpus changed")
	}
	for _, source := range settingsExportSources {
		if accountFileHash(t, "../../"+source) != golden.Sources[source] {
			t.Fatal("original desktop export source changed", source)
		}
	}
	for _, platform := range []string{"darwin", "linux"} {
		for _, artifact := range []string{"oracle", "services_rlib"} {
			if digest, err := hex.DecodeString(golden.Native[platform][artifact]); err != nil || len(digest) != sha256.Size {
				t.Fatal("missing original desktop export provenance")
			}
		}
		assertSettingsExport(t, golden.Inputs, golden.Outputs[platform], platform)
	}
}

func TestRecordOriginalDesktopSettingsExport(t *testing.T) {
	oracle, output, library := os.Getenv("MSIME_SETTINGS_EXPORT_ORACLE"), os.Getenv("MSIME_SETTINGS_EXPORT_OUTPUT"), os.Getenv("MSIME_SETTINGS_EXPORT_LIBRARY")
	if oracle == "" || output == "" || library == "" {
		t.Skip("explicit original desktop export oracle, services library and output required")
	}
	golden := settingsExportGolden{Inputs: settingsExportCases(), Outputs: make(map[string][]json.RawMessage), Sources: make(map[string]string)}
	input, err := json.Marshal(golden.Inputs)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	command := exec.CommandContext(ctx, oracle)
	command.Stdin = bytes.NewReader(input)
	data, err := command.Output()
	if err != nil {
		if exit, ok := err.(*exec.ExitError); ok {
			t.Fatalf("%v: %s", err, exit.Stderr)
		}
		t.Fatal(err)
	}
	var outputs []json.RawMessage
	if err := json.Unmarshal(data, &outputs); err != nil {
		t.Fatal(err)
	}
	assertSettingsExport(t, golden.Inputs, outputs, runtime.GOOS)
	golden.Outputs[runtime.GOOS] = outputs
	for _, source := range settingsExportSources {
		golden.Sources[source] = accountFileHash(t, "../../"+source)
	}
	golden.Native = map[string]map[string]string{runtime.GOOS: {"oracle": accountFileHash(t, oracle), "services_rlib": accountFileHash(t, library)}}
	data, err = json.MarshalIndent(golden, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(output, append(data, '\n'), 0600); err != nil {
		t.Fatal(err)
	}
	t.Logf("recorded %d original desktop export cases", len(golden.Inputs))
}

func TestPreferenceDesktopWindowsDoesNotUploadUnreachableSwitches(t *testing.T) {
	for _, patch := range settingsExportCases() {
		preferences := settingsExportPreferences(t, patch)
		settings := ExportDesktopSettingsFor(DesktopLinux, preferences)
		for _, key := range []string{"mixed_input.quick_phrase", "mixed_input.quick_phrase_frequency", "local_modes.symbol", "local_modes.date_time_menu", "second_third_candidate.enabled", "second_third_candidate.keys", "translation.ai"} {
			delete(settings, key)
		}
		if actual := ExportDesktopSettingsFor(DesktopWindows, preferences); !reflect.DeepEqual(settings, actual) {
			t.Fatal("Windows exported unreachable or missing shared input settings")
		}
	}
}
