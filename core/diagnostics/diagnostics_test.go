package diagnostics

import (
	"archive/zip"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"msime/core/base/sjson"
	"msime/core/prefs"
)

func TestBuildFiltersInputAndPerformanceRecords(t *testing.T) {
	root := t.TempDir()
	input := filepath.Join(root, "input.ndjson")
	if err := os.WriteFile(input, []byte(strings.Join([]string{
		`{"t_ms":1,"kind":"key_down"}`,
		`{"t_ms":2,"kind":"key_down","text":"secret"}`,
		`{"t_ms":3,"kind":"engine_call","duration_ms":4}`,
	}, "\n")+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	value, err := Build(Request{StateRoot: root, Include: Include{InputEvents: true, PerformanceLogs: true}, Sources: Sources{InputEvents: &input, PerformanceLogs: &input}})
	if err != nil {
		t.Fatal(err)
	}
	counts := value["counts"].(map[string]any)
	inputCount := counts["input_events"].(map[string]any)
	if inputCount["kept"] != 2 || inputCount["dropped"] != 1 {
		t.Fatalf("input counts = %#v", inputCount)
	}
	performanceCount := counts["performance_logs"].(map[string]any)
	if performanceCount["kept"] != 1 || performanceCount["dropped"] != 2 {
		t.Fatalf("performance counts = %#v", performanceCount)
	}
	sections := value["sections"].(map[string]any)
	if len(sections["input_events"].([]map[string]any)) != 2 {
		t.Fatalf("input events = %#v", sections["input_events"])
	}
}

func TestBuildRedactsConfigurationAndWritesZip(t *testing.T) {
	root := t.TempDir()
	store := filepath.Join(root, "prefs")
	if err := os.MkdirAll(store, 0o700); err != nil {
		t.Fatal(err)
	}
	preferencesStore := prefs.NewPreferencesStore(store)
	snapshot, err := preferencesStore.WriteFirstDocument()
	if err != nil {
		t.Fatal(err)
	}
	snapshot.Preferences.AiAssistant.Token = "synthetic-secret"
	if _, err := preferencesStore.Save(snapshot.Revision, snapshot.Preferences); err != nil {
		t.Fatal(err)
	}
	destination := filepath.Join(root, "diagnostics.zip")
	value, err := Build(Request{StateRoot: store, Include: Include{ConfigSnapshot: true}, Destination: &destination})
	if err != nil {
		t.Fatal(err)
	}
	if value["path"] != destination || value["bytes"].(uint64) == 0 {
		t.Fatalf("result = %#v", value)
	}
	archive, err := zip.OpenReader(destination)
	if err != nil {
		t.Fatal(err)
	}
	defer archive.Close()
	for _, entry := range archive.File {
		if entry.Name != "config_snapshot.json" {
			continue
		}
		reader, err := entry.Open()
		if err != nil {
			t.Fatal(err)
		}
		var document map[string]any
		data, err := io.ReadAll(reader)
		if err != nil {
			t.Fatal(err)
		}
		_ = reader.Close()
		if err := sjson.Unmarshal(data, &document); err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(data), "synthetic-secret") {
			t.Fatalf("secret leaked: %s", data)
		}
		return
	}
	t.Fatal("config snapshot entry missing")
}
