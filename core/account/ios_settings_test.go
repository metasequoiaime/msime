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
	"strings"
	"testing"
	"time"

	"msime/core/base/serde"
	"msime/core/base/sjson"
	"msime/core/ioskeyboard"
	"msime/core/prefs"
)

var iosSettingsSources = []string{"crates/client-core/src/ios_keyboard.rs", "crates/client-services/src/account/ios_settings.rs", "crates/client-services/src/account/settings_sync.rs", "crates/client-core/src/preferences.rs", "tools/netx-golden/account_settings_ios.rs"}

func iosSyntheticNative() map[string]any {
	return map[string]any{"inputScheme": "quanpin", "traditionalChineseOutput": false, "soundEnabled": true, "hapticsEnabled": true, "hapticStrength": "medium", "englishSuggestions": true, "candidatePaletteFollowsDesktop": false, "inlinePreedit": false, "hapticsAvailable": true, "dictionaryLearning": true, "globalTheme": "system", "customKeyboardSkin": nil}
}

func iosTestJSON(value any) string {
	data, err := sjson.Marshal(value)
	if err != nil {
		panic(err)
	}
	return string(data)
}

func iosSettingsCases() []json.RawMessage {
	var rows []json.RawMessage
	add := func(op, native string, shared, settings any, actual string) {
		if shared == nil {
			shared = map[string]any{}
		}
		if settings == nil {
			settings = map[string]any{}
		}
		row := map[string]any{"op": op, "native": native, "shared": shared, "cloud": iosTestJSON(map[string]any{"revision": 3, "settings": settings})}
		if actual != "" {
			row["actual"] = actual
		}
		rows = append(rows, json.RawMessage(iosTestJSON(row)))
	}
	schemes := []string{"quanpin", "nineKey", "shuangpin", "ziranma", "microsoft", "shoudao", "wubi", "japaneseNineKey", "japanese", "korean", "handwriting", "cantonese", "zhuyin", "vietnamese", "tibetan", "stroke", "fourteenKey", "nineKeyShuangpin", "eighteenKey"}
	base := iosSyntheticNative()
	var sequence []any
	for _, key := range []string{"inputScheme", "traditionalChineseOutput", "soundEnabled", "hapticsEnabled", "hapticStrength", "englishSuggestions", "candidatePaletteFollowsDesktop", "inlinePreedit", "hapticsAvailable", "tabletFullKeys", "tabletSplitKeyboard", "dictionaryLearning", "globalTheme", "customKeyboardSkin"} {
		sequence = append(sequence, base[key])
	}
	add("native", iosTestJSON(sequence), nil, nil, "")
	add("native", iosTestJSON(sequence[:len(sequence)-1]), nil, nil, "")
	add("native", iosTestJSON(append(sequence, "extra-synthetic")), nil, nil, "")
	add("export", iosTestJSON(base), map[string]any{"learning": false, "custom_theme": map[string]any{"keyboard": map[string]any{"cornerRadius": 7, "keyOpacity": 0.7}}}, nil, "")
	for _, scheme := range append(append([]string(nil), schemes...), "future-scheme", "cantoneseShuangpin", "") {
		native := maps.Clone(base)
		native["inputScheme"] = scheme
		add("native", iosTestJSON(native), nil, nil, "")
		add("export", iosTestJSON(native), nil, nil, "")
		if scheme == "wubi" {
			for _, profile := range []string{"wubi98", "wubixsj"} {
				add("export", iosTestJSON(native), map[string]any{"wubi_profile": profile}, nil, "")
			}
		}
	}
	for _, key := range []string{"inputScheme", "traditionalChineseOutput", "soundEnabled", "hapticsEnabled", "hapticStrength", "englishSuggestions", "candidatePaletteFollowsDesktop", "inlinePreedit", "hapticsAvailable", "dictionaryLearning", "globalTheme"} {
		native := maps.Clone(base)
		delete(native, key)
		add("native", iosTestJSON(native), nil, nil, "")
		native = maps.Clone(base)
		native[key] = nil
		add("native", iosTestJSON(native), nil, nil, "")
	}
	for _, key := range []string{"tabletFullKeys", "tabletSplitKeyboard", "customKeyboardSkin"} {
		for _, value := range []any{nil, false, true, "", 3} {
			native := maps.Clone(base)
			native[key] = value
			add("native", iosTestJSON(native), nil, nil, "")
		}
	}
	for _, value := range []string{"light", "medium", "strong", "system", "future", ""} {
		native := maps.Clone(base)
		native["hapticStrength"] = value
		add("native", iosTestJSON(native), nil, nil, "")
	}
	for _, value := range []string{"system", "native", "shuishan", "light", "paper", "night", "ink", "custom", "future", ""} {
		native := maps.Clone(base)
		native["globalTheme"] = value
		add("native", iosTestJSON(native), nil, nil, "")
		add("export", iosTestJSON(native), nil, nil, "")
	}
	for _, skin := range []string{`{}`, `{"cornerRadius":100,"background":4294967295,"pattern":9}`, `{"unknown":1,"unknown":2}`, `{"cornerRadius":1,"cornerRadius":2}`, `{"photo":null}`, `{"cornerRadius":null}`, `{"keyShape":"future"}`, `[]`, `null`, `3`, `{"cornerRadius":2.5}`, `{"photo":"not-base64"}`, `{"keyShape":{"capsule":null},"keyMaterial":{"glass":null}}`, `{"keyShape":{"capsule":false}}`, `{"keyShape":{"capsule":null,"rounded":null}}`} {
		native := maps.Clone(base)
		native["customKeyboardSkin"] = skin
		add("native", iosTestJSON(native), nil, nil, "")
		add("export", iosTestJSON(native), nil, nil, "")
		add("plan", iosTestJSON(base), nil, map[string]any{"platform.ios.custom_keyboard_skin": skin}, "")
	}
	add("native", strings.Replace(iosTestJSON(base), `"soundEnabled":true`, `"soundEnabled":true,"soundEnabled":false`, 1), nil, nil, "")
	add("native", strings.TrimSuffix(iosTestJSON(base), "}")+`,"unknown":1,"unknown":2}`, nil, nil, "")
	for _, scheme := range []string{"quanpin", "shuangpin", "wubi", "japanese", "korean", "cantonese", "future-scheme"} {
		for _, layout := range []string{"missing", "twenty_six_key", "nine_key", "fourteen_key", "eighteen_key", "nine_key_shuangpin", "handwriting", "future-layout"} {
			for _, nine := range []any{nil, false, true} {
				settings := map[string]any{"input.schema": scheme}
				if layout != "missing" {
					settings["platform.ios.keyboard_layout"] = layout
				}
				if nine != nil {
					settings["platform.ios.nine_key"] = nine
				}
				add("plan", iosTestJSON(base), nil, settings, "")
			}
		}
	}
	for _, scheme := range schemes {
		native := maps.Clone(base)
		native["inputScheme"] = scheme
		add("plan", iosTestJSON(native), nil, map[string]any{"input.schema": "quanpin", "input.character_set": "traditional"}, "")
		add("plan", iosTestJSON(native), nil, map[string]any{"input.schema": "quanpin", "platform.ios.keyboard_layout": "twenty_six_key"}, "")
	}
	for _, key := range []string{"input.schema", "input.character_set", "input.wubi_schema", "input.frequency_mode", "input.frequency_trigger_count", "input.frequency_linear_step", "platform.ios.nine_key", "platform.ios.keyboard_layout", "platform.ios.sound_enabled", "platform.ios.haptics_enabled", "platform.ios.haptic_strength", "platform.ios.dictionary_learning", "platform.ios.global_theme", "platform.ios.custom_theme_base"} {
		for _, value := range []any{"future-value", "", true, false, int64(0), int64(1), int64(255), int64(256), int64(-1), 1.5, float64(8), 1e30} {
			add("plan", iosTestJSON(base), nil, map[string]any{key: value}, "")
		}
	}
	for _, profile := range []string{"xiaohe", "ziranma", "microsoft", "shoudao", "custom", "smart_abc", "future"} {
		add("plan", iosTestJSON(base), nil, map[string]any{"input.schema": "shuangpin", "input.shuangpin_schema": profile}, "")
	}
	for _, profile := range []string{"romaji", "kana", "future"} {
		add("plan", iosTestJSON(base), nil, map[string]any{"input.schema": "japanese", "input.japanese_schema": profile}, "")
	}
	for _, scheme := range prefs.AllTouchKeyboardSchemes {
		shared := map[string]any{"touch_keyboard_schemes": map[string]any{"enabled": []string{scheme.String()}, "selected": scheme.String()}}
		add("plan", iosTestJSON(base), shared, map[string]any{"input.schema": "wubi"}, "")
	}
	for _, profile := range []string{"wubi86", "wubi98", "wubixsj", "future"} {
		add("plan", iosTestJSON(base), map[string]any{"wubi_profile": "wubixsj"}, map[string]any{"input.wubi_schema": profile}, "")
	}
	actual := maps.Clone(base)
	actual["inputScheme"] = "japaneseNineKey"
	actual["traditionalChineseOutput"] = true
	actual["dictionaryLearning"] = false
	actual["globalTheme"] = "paper"
	add("plan", iosTestJSON(base), nil, map[string]any{"input.schema": "wubi", "input.character_set": "simplified", "platform.ios.dictionary_learning": true, "platform.ios.global_theme": "night"}, iosTestJSON(actual))
	add("plan", iosTestJSON(base), nil, map[string]any{"input.schema": "wubi", "input.frequency_trigger_count": 0}, "")
	actual["inputScheme"] = "invalid-synthetic"
	add("plan", iosTestJSON(base), nil, map[string]any{"input.schema": "wubi"}, iosTestJSON(actual))
	add("plan", iosTestJSON(base), nil, map[string]any{"future.remote.setting": true}, "")
	return rows
}

func iosSharedDelta(t *testing.T, before []byte, shared prefs.Preferences) any {
	t.Helper()
	after, err := sjson.Marshal(shared)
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
	return changed
}

func iosSettingsResult(t *testing.T, input, defaults json.RawMessage) any {
	t.Helper()
	var row struct {
		Op     string          `json:"op"`
		Native string          `json:"native"`
		Shared json.RawMessage `json:"shared"`
		Cloud  string          `json:"cloud"`
		Actual *string         `json:"actual"`
	}
	if err := json.Unmarshal(input, &row); err != nil {
		t.Fatal(err)
	}
	var native ioskeyboard.Preferences
	if serde.Parse([]byte(row.Native), &native) != nil {
		return map[string]bool{"decode_error": true}
	}
	if row.Op == "native" {
		return map[string]any{"valid": native.IsValid(), "value": native}
	}
	shared := settingsPreferencesFromDefaults(t, row.Shared, defaults)
	before, err := sjson.Marshal(shared)
	if err != nil {
		t.Fatal(err)
	}
	if row.Op == "export" {
		settings, err := LocalIOSAccountPreferences(native, shared, shared.CustomTheme.Keyboard)
		if err != nil {
			return map[string]any{"error": err.(Error).Code()}
		}
		return map[string]any{"settings": settings}
	}
	var cloud Preferences
	if serde.Parse([]byte(row.Cloud), &cloud) != nil {
		return map[string]bool{"decode_error": true}
	}
	plan, err := IOSPreferencePlanFromCloud(cloud)
	if err != nil {
		return map[string]any{"error": err.(Error).Code()}
	}
	requested, err := plan.RequestedNative(native)
	if err != nil {
		return map[string]any{"error": err.(Error).Code()}
	}
	actual := requested
	if row.Actual != nil && serde.Parse([]byte(*row.Actual), &actual) != nil {
		return map[string]bool{"decode_error": true}
	}
	if err := plan.ApplyShared(actual, &shared); err != nil {
		return map[string]any{"error": err.(Error).Code(), "shared_after_error": iosSharedDelta(t, before, shared)}
	}
	return map[string]any{"native": requested, "shared": iosSharedDelta(t, before, shared)}
}

func assertIOSSettings(t *testing.T, inputs, outputs []json.RawMessage, defaults json.RawMessage, platform string) {
	t.Helper()
	if len(inputs) != len(outputs) {
		t.Fatal("incomplete original iOS settings corpus")
	}
	for index, input := range inputs {
		actual, err := sjson.Marshal(iosSettingsResult(t, input, defaults))
		if err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(goldenJSONValue(t, actual), goldenJSONValue(t, outputs[index])) {
			t.Fatalf("%s iOS settings %d\ninput: %s\nGo: %s\nRust: %s", platform, index, input, actual, outputs[index])
		}
	}
}

func TestAccountIOSSettingsMatchRecordedRust(t *testing.T) {
	data, err := os.ReadFile("testdata/settings-ios.json")
	if err != nil {
		t.Fatal(err)
	}
	var golden settingsExportGolden
	if err := json.Unmarshal(data, &golden); err != nil {
		t.Fatal(err)
	}
	inputs, _ := json.Marshal(golden.Inputs)
	expected, _ := json.Marshal(iosSettingsCases())
	if !reflect.DeepEqual(goldenJSONValue(t, inputs), goldenJSONValue(t, expected)) {
		t.Fatal("iOS settings corpus changed")
	}
	for _, source := range iosSettingsSources {
		if accountFileHash(t, "../../"+source) != golden.Sources[source] {
			t.Fatal("original iOS settings source changed", source)
		}
	}
	for _, platform := range []string{"darwin", "linux"} {
		for _, artifact := range []string{"oracle", "services_rlib"} {
			if digest, err := hex.DecodeString(golden.Native[platform][artifact]); err != nil || len(digest) != sha256.Size {
				t.Fatal("missing original iOS settings provenance")
			}
		}
		assertIOSSettings(t, golden.Inputs, golden.Outputs[platform], golden.Defaults[platform], platform)
	}
}

func TestRecordOriginalIOSSettings(t *testing.T) {
	oracle, output, library := os.Getenv("MSIME_SETTINGS_IOS_ORACLE"), os.Getenv("MSIME_SETTINGS_IOS_OUTPUT"), os.Getenv("MSIME_SETTINGS_IOS_LIBRARY")
	if oracle == "" || output == "" || library == "" {
		t.Skip("explicit original iOS settings oracle, services library and output required")
	}
	golden := settingsExportGolden{Inputs: iosSettingsCases(), Outputs: make(map[string][]json.RawMessage), Sources: make(map[string]string)}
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
	assertIOSSettings(t, golden.Inputs, recording.Output, recording.Defaults, runtime.GOOS)
	golden.Outputs[runtime.GOOS] = recording.Output
	golden.Defaults = map[string]json.RawMessage{runtime.GOOS: recording.Defaults}
	for _, source := range iosSettingsSources {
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
	t.Logf("recorded %d original iOS settings cases", len(golden.Inputs))
}

func TestPreferenceIOSNativeSkinByteLimitAndObjectContract(t *testing.T) {
	var native ioskeyboard.Preferences
	if err := serde.Parse([]byte(iosTestJSON(iosSyntheticNative())), &native); err != nil {
		t.Fatal(err)
	}
	for _, size := range []int{ioskeyboard.MaxCustomKeyboardSkinBytes, ioskeyboard.MaxCustomKeyboardSkinBytes + 1} {
		skin := strings.Repeat(" ", size-2) + "{}"
		native.CustomKeyboardSkin = &skin
		if native.IsValid() != (size <= ioskeyboard.MaxCustomKeyboardSkinBytes) {
			t.Fatal("iOS native skin byte boundary changed", size)
		}
	}
	for _, skin := range []string{`{"x":1,"x":2}`, `{"x":null}`, `{}`, `[]`, `null`, `{"x":1} trailing`} {
		native.CustomKeyboardSkin = &skin
		want := strings.HasPrefix(skin, "{") && !strings.HasSuffix(skin, "trailing")
		if native.IsValid() != want {
			t.Fatal("iOS native JSON object contract changed", skin)
		}
	}
}

func TestPreferenceIOSPlanAndNativeResultsOwnMutableOptions(t *testing.T) {
	plan, err := IOSPreferencePlanFromCloud(Preferences{Settings: map[string]prefs.AccountPreferenceValue{"platform.ios.custom_keyboard_skin": prefs.AccountString(`{"keyOpacity":0.7,"gradientHorizontal":true}`)}})
	if err != nil {
		t.Fatal(err)
	}
	var native ioskeyboard.Preferences
	if err := serde.Parse([]byte(iosTestJSON(iosSyntheticNative())), &native); err != nil {
		t.Fatal(err)
	}
	fullKeys, split := true, false
	native.TabletFullKeys, native.TabletSplitKeyboard = &fullKeys, &split
	requested, err := plan.RequestedNative(native)
	if err != nil {
		t.Fatal(err)
	}
	*requested.TabletFullKeys = false
	*requested.TabletSplitKeyboard = true
	if !*native.TabletFullKeys || *native.TabletSplitKeyboard {
		t.Fatal("requested iOS preferences share native mutable options")
	}
	shared := prefs.DefaultPreferences()
	if err := plan.ApplyShared(native, &shared); err != nil {
		t.Fatal(err)
	}
	*shared.CustomTheme.Keyboard.KeyOpacity = 0.4
	*shared.CustomTheme.Keyboard.GradientHorizontal = false
	again := prefs.DefaultPreferences()
	if err := plan.ApplyShared(native, &again); err != nil {
		t.Fatal(err)
	}
	if *again.CustomTheme.Keyboard.KeyOpacity != 0.7 || !*again.CustomTheme.Keyboard.GradientHorizontal {
		t.Fatal("reusing iOS plan observed mutation of an earlier result")
	}
}
