package plugins

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"msime/core/base/serde"
)

func TestAuthoredFilesMatchRustGolden(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("testdata", "authored-manifests-rust.json"))
	if err != nil {
		t.Fatal(err)
	}
	var cases []struct {
		Pack  json.RawMessage   `json:"pack"`
		Files map[string]string `json:"files"`
	}
	if err := json.Unmarshal(data, &cases); err != nil {
		t.Fatal(err)
	}
	for i, tc := range cases {
		var pack AuthoredPack
		if err := serde.Parse(tc.Pack, &pack); err != nil {
			t.Fatal(err)
		}
		if err := CheckAuthored(&pack); err != nil {
			t.Fatal(err)
		}
		files, err := RenderAuthored(&pack, *pack.ID)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := CheckAuthoredFiles(files); err != nil {
			t.Fatal(err)
		}
		actual := make(map[string]string, len(files))
		for name, data := range files {
			actual[name] = string(data)
		}
		if !reflect.DeepEqual(actual, tc.Files) {
			t.Errorf("case %d: Go=%#v Rust=%#v", i, actual, tc.Files)
		}
	}
}
