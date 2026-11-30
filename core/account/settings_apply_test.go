package account

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"maps"
	"os"
	"os/exec"
	"reflect"
	"runtime"
	"slices"
	"testing"
	"time"

	"msime/core/base/sjson"
	"msime/core/prefs"
)

var settingsApplySources = []string{"crates/client-services/src/account/settings_sync.rs", "crates/client-core/src/preferences.rs", "tools/netx-golden/account_settings_apply.rs"}

func settingsApplyCases() []json.RawMessage {
	var rows []json.RawMessage
	appendRow := func(local, settings, fields any, omitted []string) {
		if local == nil {
			local = map[string]any{}
		}
		row := map[string]any{"local": local, "settings": settings}
		if fields != nil {
			row["fields"] = fields
		}
		if omitted != nil {
			row["omitted"] = omitted
		}
		data, err := sjson.Marshal(row)
		if err != nil {
			panic(err)
		}
		rows = append(rows, data)
	}
	appendRow(nil, map[string]any{}, nil, nil)
	defaults := ExportDesktopSettingsFor(DesktopMacOS, prefs.DefaultPreferences())
	for _, key := range slices.Sorted(maps.Keys(defaults)) {
		value := defaults[key]
		appendRow(nil, map[string]any{key: value}, nil, nil)
		appendRow(nil, map[string]any{key: value}, nil, []string{key})
		switch value.Kind() {
		case prefs.AccountPreferenceBoolean:
			value, _ := value.Bool()
			appendRow(nil, map[string]any{key: !value}, nil, nil)
			appendRow(nil, map[string]any{key: true}, map[string]string{key: "string"}, nil)
		case prefs.AccountPreferenceInteger:
			for _, value := range []any{int64(-2), int64(-1), int64(0), int64(1), int64(255), int64(256), int64(65536), float64(8), 1.5, 1e30, -1e30} {
				appendRow(nil, map[string]any{key: value}, nil, nil)
			}
			appendRow(nil, map[string]any{key: 8}, map[string]string{key: "string"}, nil)
		case prefs.AccountPreferenceString:
			appendRow(nil, map[string]any{key: "future-unknown-value"}, nil, nil)
			appendRow(nil, map[string]any{key: ""}, nil, nil)
			appendRow(nil, map[string]any{key: "synthetic"}, map[string]string{key: "boolean"}, nil)
		}
	}
	for _, scheme := range []string{"cantonese", "zhuyin", "vietnamese", "tibetan", "stroke"} {
		appendRow(map[string]any{"scheme": scheme}, map[string]any{"input.schema": "quanpin", "input.learning": false}, nil, nil)
	}
	for _, profile := range []string{"smart_abc", "custom"} {
		appendRow(map[string]any{"shuangpin_profile": profile}, map[string]any{"input.shuangpin_schema": "xiaohe"}, nil, nil)
	}
	appendRow(map[string]any{"wubi_profile": "wubixsj"}, map[string]any{"input.wubi_schema": "wubi98"}, nil, nil)
	appendRow(nil, map[string]any{"input.wubi_schema": "wubixsj"}, nil, nil)
	appendRow(nil, map[string]any{"input.shuangpin_schema": "custom"}, nil, nil)
	appendRow(map[string]any{"smart_punctuation": true, "smart_punctuation_direct_digit": false, "smart_punctuation_direct_letter": true}, map[string]any{"input.smart_punctuation": true}, nil, nil)
	appendRow(map[string]any{"smart_punctuation": true, "smart_punctuation_direct_digit": false, "smart_punctuation_direct_letter": true}, map[string]any{"input.smart_punctuation": false}, nil, nil)
	for _, value := range []string{`["script/synthetic-b","phrase_table/synthetic-a"]`, `["script/synthetic","script/synthetic"]`, `["../unsafe"]`, `["script/a/b"]`, `null`, `[1]`, `[]`, `["script/synthetic","script/synthetic","future/other"]`} {
		appendRow(nil, map[string]any{"plugins.plugin_order": value, "input.learning": false}, nil, nil)
	}
	for _, value := range []string{`["Synthetic A","合成字体"]`, `[]`, `null`, `[1]`, `{"x":1}`} {
		appendRow(nil, map[string]any{"platform.macos.candidate_fallback_fonts": value}, nil, nil)
	}
	for _, value := range []string{"#aabbcc", "#11223344", "#ABC", "native", "theme:paper"} {
		appendRow(nil, map[string]any{"platform.macos.candidate_color_text": value, "platform.macos.global_theme": value, "platform.macos.custom_candidate_skin": value}, nil, nil)
	}
	appendRow(nil, map[string]any{"platform.macos.candidate_layout": "horizontal", "platform.macos.candidate_panel_style": 1}, nil, nil)
	appendRow(nil, map[string]any{"future.remote.setting": true, "input.learning": false}, nil, nil)
	appendRow(nil, map[string]any{"future.remote.setting": true, "input.learning": false}, map[string]string{"future.remote.setting": "string"}, nil)
	return rows
}

func settingsApplyResult(t *testing.T, input, defaults json.RawMessage, host DesktopHost) any {
	t.Helper()
	var row struct {
		Local    json.RawMessage                         `json:"local"`
		Settings map[string]prefs.AccountPreferenceValue `json:"settings"`
		Fields   map[string]string                       `json:"fields"`
		Omitted  []string                                `json:"omitted"`
	}
	if err := json.Unmarshal(input, &row); err != nil {
		t.Fatal(err)
	}
	local := settingsPreferencesFromDefaults(t, row.Local, defaults)
	before, err := sjson.Marshal(local)
	if err != nil {
		t.Fatal(err)
	}
	schema := PreferenceSchema{Fields: make(map[string]PreferenceField), MaximumBytes: maxJSONBytes, UpdateMode: "replace", RevisionRequired: true}
	for key, value := range row.Settings {
		schema.Fields[key] = PreferenceField{ValueType: value.Kind().String()}
	}
	for key, value := range row.Fields {
		schema.Fields[key] = PreferenceField{ValueType: value}
	}
	for _, key := range row.Omitted {
		delete(schema.Fields, key)
	}
	cloud := Preferences{Settings: row.Settings}
	applied, err := ApplyDesktopSettingsFor(host, local, cloud, schema)
	afterInput, marshalErr := sjson.Marshal(local)
	if marshalErr != nil || !bytes.Equal(before, afterInput) {
		t.Fatal("settings application mutated caller preferences", marshalErr)
	}
	if err != nil {
		return map[string]any{"error": err.(Error).Code()}
	}
	after, err := sjson.Marshal(applied.Preferences)
	if err != nil {
		t.Fatal(err)
	}
	var original, changed map[string]json.RawMessage
	if err := json.Unmarshal(before, &original); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(after, &changed); err != nil {
		t.Fatal(err)
	}
	for key, value := range changed {
		if previous, present := original[key]; present && reflect.DeepEqual(goldenJSONValue(t, previous), goldenJSONValue(t, value)) {
			delete(changed, key)
		}
	}
	return map[string]any{"changed": changed, "skipped": applied.Skipped}
}

func assertSettingsApply(t *testing.T, inputs, outputs []json.RawMessage, defaults json.RawMessage, platform string) {
	t.Helper()
	if len(inputs) != len(outputs) {
		t.Fatal("incomplete original desktop apply recording")
	}
	for index, input := range inputs {
		actual, err := sjson.Marshal(settingsApplyResult(t, input, defaults, settingsExportHost(platform)))
		if err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(goldenJSONValue(t, actual), goldenJSONValue(t, outputs[index])) {
			t.Fatalf("%s desktop apply %d\ninput: %s\nGo: %s\nRust: %s", platform, index, input, actual, outputs[index])
		}
	}
}

func TestAccountDesktopApplyMatchesRecordedRust(t *testing.T) {
	data, err := os.ReadFile("testdata/settings-apply.json")
	if err != nil {
		t.Fatal(err)
	}
	var golden settingsExportGolden
	if err := json.Unmarshal(data, &golden); err != nil {
		t.Fatal(err)
	}
	inputs, _ := json.Marshal(golden.Inputs)
	expected, _ := json.Marshal(settingsApplyCases())
	if !reflect.DeepEqual(goldenJSONValue(t, inputs), goldenJSONValue(t, expected)) {
		t.Fatal("desktop apply corpus changed")
	}
	for _, source := range settingsApplySources {
		if accountFileHash(t, "../../"+source) != golden.Sources[source] {
			t.Fatal("original desktop apply source changed", source)
		}
	}
	for _, platform := range []string{"darwin", "linux"} {
		for _, artifact := range []string{"oracle", "services_rlib"} {
			if digest, err := hex.DecodeString(golden.Native[platform][artifact]); err != nil || len(digest) != sha256.Size {
				t.Fatal("missing original desktop apply provenance")
			}
		}
		if len(golden.Defaults[platform]) == 0 {
			t.Fatal("missing original platform preferences")
		}
		assertSettingsApply(t, golden.Inputs, golden.Outputs[platform], golden.Defaults[platform], platform)
	}
}

func TestRecordOriginalDesktopSettingsApply(t *testing.T) {
	oracle, output, library := os.Getenv("MSIME_SETTINGS_APPLY_ORACLE"), os.Getenv("MSIME_SETTINGS_APPLY_OUTPUT"), os.Getenv("MSIME_SETTINGS_APPLY_LIBRARY")
	if oracle == "" || output == "" || library == "" {
		t.Skip("explicit original desktop apply oracle, services library and output required")
	}
	golden := settingsExportGolden{Inputs: settingsApplyCases(), Outputs: make(map[string][]json.RawMessage), Sources: make(map[string]string)}
	input, err := json.Marshal(golden.Inputs)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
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
	var recording struct {
		Defaults json.RawMessage   `json:"defaults"`
		Output   []json.RawMessage `json:"output"`
	}
	if err := json.Unmarshal(data, &recording); err != nil {
		t.Fatal(err)
	}
	assertSettingsApply(t, golden.Inputs, recording.Output, recording.Defaults, runtime.GOOS)
	golden.Outputs[runtime.GOOS] = recording.Output
	golden.Defaults = map[string]json.RawMessage{runtime.GOOS: recording.Defaults}
	for _, source := range settingsApplySources {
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
	t.Logf("recorded %d original desktop apply cases", len(golden.Inputs))
}
