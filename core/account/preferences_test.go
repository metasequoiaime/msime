package account

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"math"
	"os"
	"os/exec"
	"reflect"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"

	"msime/core/base/serde"
	"msime/core/base/sjson"
	"msime/core/prefs"
)

const syntheticPreferenceSchema = `{"fields":{"input.enabled":{"type":"boolean"},"input.limit":{"type":"integer"},"input.scale":{"type":"number"},"input.name":{"type":"string"}},"maximum_bytes":1048576,"update_mode":"replace","revision_required":true}`
const syntheticPreferences = `{"revision":3,"settings":{"input.enabled":true,"input.limit":8,"input.scale":1.0,"input.name":"合成值","platform.future.unknown":"preserved"}}`

type preferencesInput struct {
	Op        string `json:"op"`
	Body      string `json:"body"`
	Replacing string `json:"replacing,omitempty"`
	Schema    string `json:"schema,omitempty"`
}

type preferencesGolden struct {
	Inputs  []preferencesInput           `json:"inputs"`
	Output  []json.RawMessage            `json:"output"`
	Sources map[string]string            `json:"sources"`
	Native  map[string]map[string]string `json:"native"`
}

var preferencesSources = []string{"crates/client-services/src/account.rs", "crates/client-services/src/account/validate.rs", "crates/client-services/src/account/page.rs", "crates/client-core/src/preferences.rs", "tools/netx-golden/account_preferences.rs"}

func preferenceCases() []preferencesInput {
	var rows []preferencesInput
	for _, body := range []string{syntheticPreferences, `{"revision":0,"settings":{}}`, `[3,{"input.scale":1.0}]`, `{"revision":-1,"settings":{}}`, `{"revision":3,"revision":4,"settings":{}}`, `{"revision":3,"settings":{},"settings":{}}`, `{"revision":3,"settings":{"input.enabled":false,"input.enabled":true}}`, `{"revision":3,"settings":{"input.enabled":{},"input.enabled":true}}`, `{"revision":3,"settings":{"input.enabled":true,"input.enabled":{}}}`, `{"revision":3,"settings":{"x":null}}`, `{"revision":3,"settings":{"x":[]}}`, `{"revision":3,"settings":{"x":{}}}`, `{"revision":3,"settings":{"x":18446744073709551615}}`, `{"revision":3,"settings":{"x":-0,"y":1.0}}`, `{"revision":3,"settings":{"":true}}`, `{"revision":3,"settings":{"Upper.Key":true}}`, `{"revision":3,"settings":{"bad key":true}}`, `{"revision":3,"settings":{"` + strings.Repeat("x", 129) + `":true}}`, `{"revision":3,"settings":{"x":"\n"}}`, `{"revision":3,"settings":{},"unknown":1,"unknown":2}`, `{"revision":3,"settings":null}`, `{"settings":{}}`} {
		rows = append(rows, preferencesInput{Op: "preferences", Body: body})
	}
	for _, body := range []string{syntheticPreferenceSchema, strings.NewReplacer("maximum_bytes", "maximumBytes", "update_mode", "updateMode", "revision_required", "revisionRequired").Replace(syntheticPreferenceSchema), strings.Replace(syntheticPreferenceSchema, `"maximum_bytes":1048576`, `"maximum_bytes":1048576,"maximumBytes":1048576`, 1), strings.Replace(syntheticPreferenceSchema, "1048576", "0", 1), strings.Replace(syntheticPreferenceSchema, "1048576", "1048577", 1), strings.Replace(syntheticPreferenceSchema, "1048576", "18446744073709551615", 1), strings.Replace(syntheticPreferenceSchema, "1048576", "1.0", 1), strings.Replace(syntheticPreferenceSchema, "replace", "merge", 1), strings.Replace(syntheticPreferenceSchema, "true", "false", 1), strings.Replace(syntheticPreferenceSchema, "boolean", "object", 1), `[{"x":{"type":"boolean"}},1048576,"replace",true]`, `{"fields":{},"maximum_bytes":1,"update_mode":"replace","revision_required":true}`} {
		rows = append(rows, preferencesInput{Op: "schema", Body: body})
	}
	for _, replacing := range []string{`{}`, `{"input.enabled":false}`, `{"input.scale":8}`, `{"input.limit":1.0}`, `{"input.limit":false}`, `{"input.name":""}`, `{"input.unknown":true}`, `{"input.name":"\n"}`, `{"input.name":null}`} {
		rows = append(rows, preferencesInput{Op: "merge", Body: syntheticPreferences, Replacing: replacing, Schema: syntheticPreferenceSchema})
	}
	for _, limit := range []int{1, 2, 199, 200, 1048576} {
		rows = append(rows, preferencesInput{Op: "merge", Body: syntheticPreferences, Replacing: `{"input.name":"<>&中😀"}`, Schema: strings.Replace(syntheticPreferenceSchema, "1048576", strconv.Itoa(limit), 1)})
	}
	for _, count := range []int{512, 513} {
		settings := make(map[string]prefs.AccountPreferenceValue, count)
		for i := range count {
			settings["key."+strconv.Itoa(i)] = prefs.AccountBoolean(true)
		}
		body, err := sjson.Marshal(Preferences{Revision: 3, Settings: settings})
		if err != nil {
			panic(err)
		}
		rows = append(rows, preferencesInput{Op: "preferences", Body: string(body)})
	}
	for _, body := range []string{syntheticPreferenceSchema, strings.NewReplacer("maximum_bytes", "maximumBytes", "update_mode", "updateMode", "revision_required", "revisionRequired").Replace(syntheticPreferenceSchema), `{"fields":{},"maximum_bytes":0,"update_mode":"","revision_required":false}`} {
		rows = append(rows, preferencesInput{Op: "schema_page", Body: body})
	}
	return rows
}

func preferenceResult(row preferencesInput) any {
	decodeError := func() any { return map[string]bool{"decode_error": true} }
	result := func(value any, err error) any {
		if err != nil {
			return map[string]any{"error": err.(Error).Code()}
		}
		return map[string]any{"value": value}
	}
	if row.Op == "schema" || row.Op == "schema_page" {
		var value PreferenceSchema
		if serde.Parse([]byte(row.Body), &value) != nil {
			return decodeError()
		}
		if row.Op == "schema_page" {
			return result(PreferenceSchemaForPage(value), nil)
		}
		return result(value, ValidatePreferenceSchema(value))
	}
	var base Preferences
	if serde.Parse([]byte(row.Body), &base) != nil {
		return decodeError()
	}
	if row.Op == "preferences" {
		return result(base, ValidatePreferences(base))
	}
	var replacing map[string]prefs.AccountPreferenceValue
	var schema PreferenceSchema
	if serde.Parse([]byte(row.Replacing), &replacing) != nil || serde.Parse([]byte(row.Schema), &schema) != nil {
		return decodeError()
	}
	merged, err := MergePreferences(base, replacing, schema)
	return result(merged, err)
}

func TestAccountPreferencesMatchRecordedRust(t *testing.T) {
	data, err := os.ReadFile("testdata/preferences.json")
	if err != nil {
		t.Fatal(err)
	}
	var golden preferencesGolden
	if err := json.Unmarshal(data, &golden); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(golden.Inputs, preferenceCases()) || len(golden.Output) != len(golden.Inputs) {
		t.Fatal("original preference corpus changed or incomplete")
	}
	for _, source := range preferencesSources {
		if accountFileHash(t, "../../"+source) != golden.Sources[source] {
			t.Fatal("original preference source changed", source)
		}
	}
	for _, platform := range []string{"darwin", "linux"} {
		for _, artifact := range []string{"oracle", "services_rlib"} {
			if digest, err := hex.DecodeString(golden.Native[platform][artifact]); err != nil || len(digest) != sha256.Size {
				t.Fatal("missing native preferences provenance")
			}
		}
	}
	for i, row := range golden.Inputs {
		actual, err := sjson.Marshal(preferenceResult(row))
		if err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(goldenJSONValue(t, actual), goldenJSONValue(t, golden.Output[i])) {
			t.Fatalf("preferences case %d\nGo: %s\nRust: %s", i, actual, golden.Output[i])
		}
	}
}

func TestRecordOriginalAccountPreferences(t *testing.T) {
	oracle, output, library := os.Getenv("MSIME_PREFERENCES_ORACLE"), os.Getenv("MSIME_PREFERENCES_OUTPUT"), os.Getenv("MSIME_PREFERENCES_LIBRARY")
	if oracle == "" || output == "" || library == "" {
		t.Skip("explicit original preferences oracle, library and output required")
	}
	golden := preferencesGolden{Inputs: preferenceCases(), Sources: make(map[string]string)}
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
		t.Fatal(err)
	}
	if err := json.Unmarshal(data, &golden.Output); err != nil {
		t.Fatal(err)
	}
	if len(golden.Output) != len(golden.Inputs) {
		t.Fatal("incomplete preferences recording")
	}
	for i, row := range golden.Inputs {
		actual, err := sjson.Marshal(preferenceResult(row))
		if err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(goldenJSONValue(t, actual), goldenJSONValue(t, golden.Output[i])) {
			t.Fatalf("preferences case %d\nGo: %s\nRust: %s", i, actual, golden.Output[i])
		}
	}
	for _, source := range preferencesSources {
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
	t.Logf("recorded %d original preferences cases", len(golden.Inputs))
}

func TestPreferenceMergePreservesUnknownValuesAndDoesNotMutateInputs(t *testing.T) {
	var schema PreferenceSchema
	if err := serde.Parse([]byte(syntheticPreferenceSchema), &schema); err != nil {
		t.Fatal(err)
	}
	base := Preferences{Revision: 7, Settings: map[string]prefs.AccountPreferenceValue{"future.remote": prefs.AccountString("synthetic"), "input.limit": prefs.AccountInteger(2)}}
	replacing := map[string]prefs.AccountPreferenceValue{"input.limit": prefs.AccountInteger(8)}
	merged, err := MergePreferences(base, replacing, schema)
	if err != nil || merged.Revision != 7 || !reflect.DeepEqual(merged.Settings["future.remote"], base.Settings["future.remote"]) {
		t.Fatal("merge lost foreign settings or revision", err)
	}
	merged.Settings["input.limit"] = prefs.AccountInteger(9)
	if value, _ := base.Settings["input.limit"].Integer(); value != 2 {
		t.Fatal("merge mutated base map")
	}
	if value, _ := replacing["input.limit"].Integer(); value != 8 {
		t.Fatal("merge mutated replacement map")
	}
	for _, number := range []float64{math.NaN(), math.Inf(1), math.Inf(-1)} {
		if ValidatePreferences(Preferences{Revision: 0, Settings: map[string]prefs.AccountPreferenceValue{"x": prefs.AccountNumber(number)}}) != Unavailable {
			t.Fatal("nonfinite preference accepted")
		}
	}
}
