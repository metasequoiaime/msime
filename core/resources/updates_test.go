package resources

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"msime/core/base/sjson"
	"msime/core/base/storage"
)

func TestRollbackDictionaryUpdateSwapsValidatedSelections(t *testing.T) {
	state := t.TempDir()
	baseline := ResourceSet{
		SourceCommit: strings.Repeat("a", 40),
		Artifacts: []Artifact{{
			Name:   "synthetic.db",
			URL:    "https://example.com/synthetic.db",
			SHA256: strings.Repeat("b", 64),
			Size:   1,
		}},
	}
	generation, err := baseline.Generation()
	if err != nil {
		t.Fatal(err)
	}
	selection := func(version string) *languagedictsSelection {
		return &languagedictsSelection{
			BaselineGeneration: &generation,
			Version:            &version,
			Desktop:            &baseline,
			BundledResources:   stringPointer(filepath.Join(state, "bundled")),
		}
	}
	active := selection("dict-v1.0.0")
	previous := selection("dict-v1.1.0")
	installed := languagedictsInstalled{Active: active, Previous: previous}
	folder := filepath.Join(state, languagedictsUpdatesDirectory)
	if _, err := storage.CreateDirectoryAndCheck(folder); err != nil {
		t.Fatal(err)
	}
	data, err := sjson.Marshal(installed)
	if err != nil {
		t.Fatal(err)
	}
	if err := storage.ReplacePrivateFile(filepath.Join(folder, languagedictsInstalledFile), data); err != nil {
		t.Fatal(err)
	}
	result, err := RollbackDictionaryUpdate(state, baseline)
	if err != nil {
		t.Fatal(err)
	}
	if !result.HasActive || result.ActiveVersion != "dict-v1.1.0" {
		t.Fatalf("result=%+v", result)
	}
	got, ok := languagedictsReadInstalled(state)
	if !ok || got.Active == nil || got.Active.Version == nil || *got.Active.Version != "dict-v1.1.0" || got.Previous == nil || got.Previous.Version == nil || *got.Previous.Version != "dict-v1.0.0" {
		t.Fatalf("installed=%+v ok=%v", got, ok)
	}
	config, err := os.ReadFile(filepath.Join(folder, "config.json"))
	if err != nil || string(config) != `{"enabled":false}` {
		t.Fatalf("config=%q err=%v", config, err)
	}
}

func stringPointer(value string) *string { return &value }
