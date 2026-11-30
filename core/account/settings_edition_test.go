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
	"testing"
	"time"

	"msime/core/base/sjson"
	"msime/core/edition"
	"msime/core/prefs"
)

type editionSettingsInput struct {
	Op       string                                  `json:"op"`
	Edition  *string                                 `json:"edition"`
	Settings map[string]prefs.AccountPreferenceValue `json:"settings"`
}

type editionSettingsGolden struct {
	Inputs  []editionSettingsInput       `json:"inputs"`
	Output  []json.RawMessage            `json:"output"`
	Sources map[string]string            `json:"sources"`
	Native  map[string]map[string]string `json:"native"`
}

var editionSettingsSources = []string{"crates/client-core/src/edition.rs", "shared/contracts/editions.json", "tools/netx-golden/account_settings.rs"}

func editionSettingsCases() []editionSettingsInput {
	var products []*string
	for _, product := range edition.All() {
		id := product.ID
		products = append(products, &id)
	}
	unknown := "unknown-synthetic-edition"
	products = append(products, nil, &unknown)
	var values []prefs.AccountPreferenceValue
	for _, scheme := range edition.InputSchemeIDs {
		values = append(values, prefs.AccountString(scheme))
	}
	values = append(values, prefs.AccountString("future-scheme"), prefs.AccountBoolean(true), prefs.AccountInteger(3))
	var rows []editionSettingsInput
	for _, product := range products {
		for _, op := range []string{"upload", "download"} {
			for index := 0; index <= len(values); index++ {
				settings := map[string]prefs.AccountPreferenceValue{"platform.ios.nine_key": prefs.AccountBoolean(true), "platform.ios.keyboard_layout": prefs.AccountString("nine_key"), "platform.android.keyboard_layout": prefs.AccountString("nine_key"), "platform.harmony.keyboard_layout": prefs.AccountString("nine_key"), "input.shuangpin_schema": prefs.AccountString("xiaohe"), "input.wubi_schema": prefs.AccountString("wubi98"), "future.remote.setting": prefs.AccountString("preserved")}
				if index < len(values) {
					settings["input.schema"] = values[index]
				}
				rows = append(rows, editionSettingsInput{Op: op, Edition: product, Settings: settings})
			}
		}
	}
	return rows
}

func editionSettingsResult(row editionSettingsInput) any {
	settings := maps.Clone(row.Settings)
	var product *edition.Edition
	if row.Edition != nil {
		product = edition.ByID(*row.Edition)
	}
	if row.Op == "upload" {
		FilterUploadedSettings(product, settings)
	} else {
		FilterDownloadedSettings(product, settings)
	}
	return map[string]any{"settings": settings}
}

func TestAccountSettingsEditionFilterMatchesRecordedRust(t *testing.T) {
	data, err := os.ReadFile("testdata/settings-edition.json")
	if err != nil {
		t.Fatal(err)
	}
	var golden editionSettingsGolden
	if err := json.Unmarshal(data, &golden); err != nil {
		t.Fatal(err)
	}
	inputs, _ := sjson.Marshal(golden.Inputs)
	expected, _ := sjson.Marshal(editionSettingsCases())
	if !reflect.DeepEqual(goldenJSONValue(t, inputs), goldenJSONValue(t, expected)) || len(golden.Output) != len(golden.Inputs) {
		t.Fatal("original edition settings corpus changed or incomplete")
	}
	for _, source := range editionSettingsSources {
		if accountFileHash(t, "../../"+source) != golden.Sources[source] {
			t.Fatal("original settings source changed", source)
		}
	}
	for _, platform := range []string{"darwin", "linux"} {
		for _, artifact := range []string{"oracle", "core_rlib"} {
			if digest, err := hex.DecodeString(golden.Native[platform][artifact]); err != nil || len(digest) != sha256.Size {
				t.Fatal("missing original edition native provenance")
			}
		}
	}
	for i, row := range golden.Inputs {
		actual, err := sjson.Marshal(editionSettingsResult(row))
		if err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(goldenJSONValue(t, actual), goldenJSONValue(t, golden.Output[i])) {
			t.Fatalf("edition filter case %d\nGo: %s\nRust: %s", i, actual, golden.Output[i])
		}
	}
}

func TestRecordOriginalSettingsEditionFilter(t *testing.T) {
	oracle, output, library := os.Getenv("MSIME_SETTINGS_ORACLE"), os.Getenv("MSIME_SETTINGS_OUTPUT"), os.Getenv("MSIME_SETTINGS_LIBRARY")
	if oracle == "" || output == "" || library == "" {
		t.Skip("explicit original settings oracle, core library and output required")
	}
	golden := editionSettingsGolden{Inputs: editionSettingsCases(), Sources: make(map[string]string)}
	input, err := sjson.Marshal(golden.Inputs)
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
		t.Fatal("incomplete original settings recording")
	}
	for i, row := range golden.Inputs {
		actual, err := sjson.Marshal(editionSettingsResult(row))
		if err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(goldenJSONValue(t, actual), goldenJSONValue(t, golden.Output[i])) {
			t.Fatalf("edition filter case %d\nGo: %s\nRust: %s", i, actual, golden.Output[i])
		}
	}
	for _, source := range editionSettingsSources {
		golden.Sources[source] = accountFileHash(t, "../../"+source)
	}
	golden.Native = map[string]map[string]string{runtime.GOOS: {"oracle": accountFileHash(t, oracle), "core_rlib": accountFileHash(t, library)}}
	data, err = json.MarshalIndent(golden, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(output, append(data, '\n'), 0600); err != nil {
		t.Fatal(err)
	}
	t.Logf("recorded %d original edition filter cases", len(golden.Inputs))
}

func TestPreferenceEditionFilterIsIdempotentAndDoesNotChangeEdition(t *testing.T) {
	for _, row := range editionSettingsCases() {
		var product *edition.Edition
		if row.Edition != nil {
			product = edition.ByID(*row.Edition)
		}
		var schemes []string
		if product != nil {
			schemes = append([]string(nil), product.InputSchemes...)
		}
		settings := maps.Clone(row.Settings)
		filter := FilterDownloadedSettings
		if row.Op == "upload" {
			filter = FilterUploadedSettings
		}
		filter(product, settings)
		once := maps.Clone(settings)
		filter(product, settings)
		if !reflect.DeepEqual(once, settings) {
			t.Fatal("edition filter is not idempotent")
		}
		if product != nil && !reflect.DeepEqual(schemes, product.InputSchemes) {
			t.Fatal("edition filter changed the shared product table")
		}
		if text, _ := settings["future.remote.setting"].Text(); text != "preserved" {
			t.Fatal("edition filter lost unrelated fields")
		}
	}
}
