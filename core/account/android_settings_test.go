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
	"strings"
	"testing"
	"time"

	"msime/core/base/sjson"
	"msime/core/prefs"
)

var androidSettingsSources = []string{"crates/client-services/src/account/settings_sync.rs", "crates/client-core/src/preferences.rs", "tools/netx-golden/account_settings_android.rs"}

func androidSettingsCases() []json.RawMessage {
	var rows []json.RawMessage
	add := func(op string, settings, shared, feedback, fields, local any, omitted []string, library string) {
		if settings == nil {
			settings = map[string]any{}
		}
		if shared == nil {
			shared = map[string]any{}
		}
		if local == nil {
			local = map[string]any{}
		}
		row := map[string]any{"op": op, "settings": settings, "shared": shared, "feedback": feedback, "local": local, "library": library}
		if fields != nil {
			row["fields"] = fields
		}
		if omitted != nil {
			row["omitted"] = omitted
		}
		rows = append(rows, json.RawMessage(iosTestJSON(row)))
	}
	feedback := map[string]any{"soundEnabled": true, "hapticsEnabled": false, "hapticStrength": "medium"}
	for _, shared := range settingsExportCases() {
		var patch map[string]any
		if err := sjson.Unmarshal(shared, &patch); err != nil {
			panic(err)
		}
		add("export", nil, patch, nil, nil, nil, nil, "")
		add("export", nil, patch, feedback, nil, nil, nil, "")
	}
	for _, layout := range []string{"twenty_six_key", "nine_key", "handwriting", "fourteen_key", "nine_key_shuangpin", "eighteen_key"} {
		add("export", nil, map[string]any{"touch_keyboard_layout": layout}, feedback, nil, nil, nil, "")
	}
	add("export", nil, map[string]any{"touch_nine_key_sidebar_symbols": []string{"一", "合成"}, "touch_nine_key_digit_sidebar_symbols": []string{"😀"}, "touch_one_handed_side_panel": "future-panel", "plugins": map[string]any{"key_sound": map[string]any{"pack": strings.Repeat("中", 64)}}, "voice_input": map[string]any{"language": strings.Repeat("中", 16)}}, feedback, nil, nil, nil, "")
	add("export", nil, map[string]any{"plugins": map[string]any{"key_sound": map[string]any{"pack": strings.Repeat("中", 65)}}, "voice_input": map[string]any{"language": strings.Repeat("中", 17)}}, feedback, nil, nil, nil, "")
	defaults, err := ExportAndroidSettings(prefs.DefaultPreferences(), &HostKeyboardFeedback{SoundEnabled: true, HapticsEnabled: false, HapticStrength: "medium"})
	if err != nil {
		panic(err)
	}
	for _, key := range slices.Sorted(maps.Keys(defaults)) {
		value := defaults[key]
		add("apply", map[string]any{key: value}, nil, feedback, nil, nil, nil, "")
		add("apply", map[string]any{key: value}, nil, feedback, nil, nil, []string{key}, "")
		switch value.Kind() {
		case prefs.AccountPreferenceBoolean:
			flag, _ := value.Bool()
			add("apply", map[string]any{key: !flag}, nil, feedback, nil, nil, nil, "")
			add("apply", map[string]any{key: flag}, nil, feedback, map[string]string{key: "string"}, nil, nil, "")
		case prefs.AccountPreferenceInteger:
			for _, number := range []any{int64(-129), int64(-128), int64(-1), int64(0), int64(1), int64(127), int64(255), int64(256), float64(8), 1.5, 1e30} {
				add("apply", map[string]any{key: number}, nil, feedback, nil, nil, nil, "")
			}
		case prefs.AccountPreferenceString:
			add("apply", map[string]any{key: "future-value"}, nil, feedback, nil, nil, nil, "")
			add("apply", map[string]any{key: ""}, nil, feedback, nil, nil, nil, "")
			add("apply", map[string]any{key: value}, nil, feedback, map[string]string{key: "boolean"}, nil, nil, "")
		}
	}
	for _, key := range []string{"general.app_theme", "platform.android.one_handed", "platform.android.split_keyboard", "platform.android.key_popup", "platform.android.swipe_down_symbols", "platform.android.swipe_symbols_direction", "platform.android.letter_corner_hints", "platform.android.space_cursor", "platform.android.space_voice", "platform.android.key_animation", "platform.android.toolbar_phrase", "platform.android.toolbar_scheme", "platform.android.toolbar_hidden", "platform.android.handwriting_mode", "platform.android.handwriting_delay_ms", "platform.android.handwriting_show_pinyin", "platform.android.handwriting_stroke_color", "platform.android.handwriting_stroke_width", "platform.android.voice_offline_fallback", "platform.android.privacy_mode", "platform.android.developer_options", "platform.android.voice_data_contribution", "future.local.option"} {
		for _, value := range []any{true, false, int64(0), int64(1), int64(8), int64(9), int64(199), int64(200), int64(201), int64(300), int64(1500), int64(1501), float64(300), 1.5, 1e30, "future", "siji", "left", "down", "bounce", "single", "follow_skin"} {
			values := map[string]any{key: value}
			add("insert_local", map[string]any{"future.remote.setting": "preserved"}, nil, nil, nil, values, nil, "")
			add("local", values, nil, nil, nil, nil, nil, "")
		}
	}
	add("local", map[string]any{"platform.android.handwriting_delay_ms": 1, "platform.android.one_handed": "future", "general.app_theme": "future", "platform.android.key_popup": "bad", "platform.android.split_keyboard": "bad"}, nil, nil, map[string]string{"platform.android.key_popup": "boolean", "platform.android.split_keyboard": "boolean"}, nil, nil, "")
	for _, library := range []string{`[]`, `[{}]`, `[{"unknown":1,"unknown":2}]`, `{}`, `null`, `[1,"synthetic",false,null]`, `[`, `[] trailing`} {
		for _, value := range []any{library, true} {
			add("library", map[string]any{AndroidCustomKeyboardSkinsKey: value}, nil, nil, nil, nil, nil, library)
		}
		add("library", map[string]any{AndroidCustomKeyboardSkinsKey: library}, nil, nil, map[string]string{AndroidCustomKeyboardSkinsKey: "boolean"}, nil, nil, library)
	}
	for _, key := range AndroidFeedbackKeys {
		for _, value := range []any{true, false, "future", "system", "light"} {
			add("needs_feedback", map[string]any{key: value}, nil, nil, nil, nil, nil, "")
			add("needs_feedback", map[string]any{key: value}, nil, nil, nil, nil, []string{key}, "")
			add("apply", map[string]any{key: value}, nil, nil, nil, nil, nil, "")
		}
	}
	for _, skin := range []string{`[]`, `{}`, `{"unknown":1,"unknown":2}`, `{"keyShape":{"capsule":null}}`, `{"cornerRadius":100}`, `{"photo":"invalid-synthetic"}`} {
		add("apply", map[string]any{"platform.android.custom_keyboard_skin": skin}, nil, feedback, nil, nil, nil, "")
	}
	return rows
}

func androidSettingsResult(t *testing.T, input, defaults json.RawMessage) any {
	t.Helper()
	var row struct {
		Op       string                                  `json:"op"`
		Settings map[string]prefs.AccountPreferenceValue `json:"settings"`
		Shared   json.RawMessage                         `json:"shared"`
		Feedback *HostKeyboardFeedback                   `json:"feedback"`
		Fields   map[string]string                       `json:"fields"`
		Local    map[string]prefs.AccountPreferenceValue `json:"local"`
		Omitted  []string                                `json:"omitted"`
		Library  string                                  `json:"library"`
	}
	if err := json.Unmarshal(input, &row); err != nil {
		t.Fatal(err)
	}
	cloud := Preferences{Revision: 3, Settings: row.Settings}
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
	failure := func(err error) any { return map[string]any{"error": err.(Error).Code()} }
	switch row.Op {
	case "insert_local":
		settings := maps.Clone(row.Settings)
		rejected := InsertAndroidLocalSettings(settings, row.Local)
		return map[string]any{"settings": settings, "rejected": rejected}
	case "local":
		settings, skipped, err := AndroidLocalSettings(cloud, schema)
		if err != nil {
			return failure(err)
		}
		return map[string]any{"settings": settings, "skipped": skipped}
	case "library":
		settings := maps.Clone(row.Settings)
		inserted := InsertCustomKeyboardSkins(settings, row.Library)
		value, skipped, err := CustomKeyboardSkins(cloud, schema)
		var read any
		if err != nil {
			read = failure(err)
		} else if skipped {
			read = map[string]any{"present": true, "skipped": true}
		} else if value == nil {
			read = map[string]bool{"present": false}
		} else {
			read = map[string]any{"present": true, "skipped": false, "value": *value}
		}
		return map[string]any{"valid": ValidCustomKeyboardSkins(row.Library), "inserted": inserted, "settings": settings, "read": read}
	case "needs_feedback":
		return map[string]bool{"needs": NeedsHostFeedback(cloud, schema)}
	}
	local := settingsPreferencesFromDefaults(t, row.Shared, defaults)
	if row.Op == "export" {
		settings, err := ExportAndroidSettings(local, row.Feedback)
		if err != nil {
			return failure(err)
		}
		return map[string]any{"settings": settings}
	}
	before, err := sjson.Marshal(local)
	if err != nil {
		t.Fatal(err)
	}
	applied, err := ApplyAndroidSettings(local, cloud, schema, row.Feedback)
	if err != nil {
		return failure(err)
	}
	after, err := sjson.Marshal(local)
	if err != nil || !bytes.Equal(before, after) {
		t.Fatal("Android apply mutated local preferences", err)
	}
	return map[string]any{"changed": iosSharedDelta(t, before, applied.Preferences), "feedback": applied.Feedback, "skipped": applied.Skipped}
}

func assertAndroidSettings(t *testing.T, inputs, outputs []json.RawMessage, defaults json.RawMessage, platform string) {
	t.Helper()
	if len(inputs) != len(outputs) {
		t.Fatal("incomplete original Android settings corpus")
	}
	for index, input := range inputs {
		actual, err := sjson.Marshal(androidSettingsResult(t, input, defaults))
		if err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(goldenJSONValue(t, actual), goldenJSONValue(t, outputs[index])) {
			t.Fatalf("%s Android settings %d\ninput: %s\nGo: %s\nRust: %s", platform, index, input, actual, outputs[index])
		}
	}
}

func TestAccountAndroidSettingsMatchRecordedRust(t *testing.T) {
	data, err := os.ReadFile("testdata/settings-android.json")
	if err != nil {
		t.Fatal(err)
	}
	var golden settingsExportGolden
	if err := json.Unmarshal(data, &golden); err != nil {
		t.Fatal(err)
	}
	inputs, _ := json.Marshal(golden.Inputs)
	expected, _ := json.Marshal(androidSettingsCases())
	if !reflect.DeepEqual(goldenJSONValue(t, inputs), goldenJSONValue(t, expected)) {
		t.Fatal("Android settings corpus changed")
	}
	for _, source := range androidSettingsSources {
		if accountFileHash(t, "../../"+source) != golden.Sources[source] {
			t.Fatal("original Android settings source changed", source)
		}
	}
	for _, platform := range []string{"darwin", "linux"} {
		for _, artifact := range []string{"oracle", "services_rlib"} {
			if digest, err := hex.DecodeString(golden.Native[platform][artifact]); err != nil || len(digest) != sha256.Size {
				t.Fatal("missing original Android settings provenance")
			}
		}
		assertAndroidSettings(t, golden.Inputs, golden.Outputs[platform], golden.Defaults[platform], platform)
	}
}

func TestRecordOriginalAndroidSettings(t *testing.T) {
	oracle, output, library := os.Getenv("MSIME_SETTINGS_ANDROID_ORACLE"), os.Getenv("MSIME_SETTINGS_ANDROID_OUTPUT"), os.Getenv("MSIME_SETTINGS_ANDROID_LIBRARY")
	if oracle == "" || output == "" || library == "" {
		t.Skip("explicit original Android settings oracle, services library and output required")
	}
	golden := settingsExportGolden{Inputs: androidSettingsCases(), Outputs: make(map[string][]json.RawMessage), Sources: make(map[string]string)}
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
	assertAndroidSettings(t, golden.Inputs, recording.Output, recording.Defaults, runtime.GOOS)
	golden.Outputs[runtime.GOOS] = recording.Output
	golden.Defaults = map[string]json.RawMessage{runtime.GOOS: recording.Defaults}
	for _, source := range androidSettingsSources {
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
	t.Logf("recorded %d original Android settings cases", len(golden.Inputs))
}

func TestPreferenceAndroidFeedbackOwnershipAndMissingHostState(t *testing.T) {
	local := prefs.DefaultPreferences()
	feedback := HostKeyboardFeedback{SoundEnabled: false, HapticsEnabled: true, HapticStrength: "strong"}
	cloud := Preferences{Settings: map[string]prefs.AccountPreferenceValue{AndroidFeedbackKeys[0]: prefs.AccountBoolean(true)}}
	schema := PreferenceSchema{Fields: map[string]PreferenceField{AndroidFeedbackKeys[0]: {ValueType: "boolean"}}}
	applied, err := ApplyAndroidSettings(local, cloud, schema, &feedback)
	if err != nil || applied.Feedback == nil || !applied.Feedback.SoundEnabled || feedback.SoundEnabled {
		t.Fatal("Android feedback application mutated or lost host state", err)
	}
	if _, err := ApplyAndroidSettings(local, cloud, schema, nil); err != Storage {
		t.Fatal("Android accepted missing required host feedback", err)
	}
	cloud = Preferences{Settings: map[string]prefs.AccountPreferenceValue{AndroidFeedbackKeys[2]: prefs.AccountString("future-strength")}}
	schema.Fields = map[string]PreferenceField{AndroidFeedbackKeys[2]: {ValueType: "string"}}
	applied, err = ApplyAndroidSettings(local, cloud, schema, nil)
	if err != nil || applied.Feedback != nil || !slices.Equal(applied.Skipped, []string{AndroidFeedbackKeys[2]}) {
		t.Fatal("unknown feedback strength did not skip only its key", err)
	}
	applied, err = ApplyAndroidSettings(local, Preferences{Settings: map[string]prefs.AccountPreferenceValue{}}, PreferenceSchema{Fields: map[string]PreferenceField{}}, &feedback)
	if err != nil || applied.Feedback != nil {
		t.Fatal("Android feedback was written without cloud feedback fields", err)
	}
}

func TestPreferenceAndroidLocalPrivacyAndLibraryByteLimit(t *testing.T) {
	settings := make(map[string]prefs.AccountPreferenceValue)
	rejected := InsertAndroidLocalSettings(settings, map[string]prefs.AccountPreferenceValue{"platform.android.privacy_mode": prefs.AccountBoolean(true), "platform.android.developer_options": prefs.AccountBoolean(true), "platform.android.voice_data_contribution": prefs.AccountBoolean(true), "credential.synthetic": prefs.AccountString("synthetic-secret"), "platform.android.handwriting_delay_ms": prefs.AccountNumber(300)})
	if len(rejected) != 4 || len(settings) != 1 {
		t.Fatal("Android exported a local field outside the sync allowlist")
	}
	if value, ok := settings["platform.android.handwriting_delay_ms"].Integer(); !ok || value != 300 {
		t.Fatal("Android local integer normalization changed")
	}
	for _, size := range []int{MaxCustomKeyboardSkinsBytes, MaxCustomKeyboardSkinsBytes + 1} {
		library := "[" + strings.Repeat(" ", size-2) + "]"
		if ValidCustomKeyboardSkins(library) != (size <= MaxCustomKeyboardSkinsBytes) {
			t.Fatal("Android library byte limit changed", size)
		}
	}
}
