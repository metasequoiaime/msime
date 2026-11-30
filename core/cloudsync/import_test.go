package cloudsync

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestImportIOSLegacyMigratesProgressAndClosesImport(t *testing.T) {
	root := t.TempDir()
	record := map[string]any{
		"version":     uint64(1),
		"enabled":     true,
		"accountID":   "account-synthetic",
		"sessionID":   "ignored-session",
		"cursors":     map[string]any{"settings": "12", "phrases": ""},
		"generations": map[string]any{"settings": uint64(3), "phrases": uint64(1)},
		"cleans":      map[string]any{"settings": uint64(2), "phrases": uint64(1)},
		"unheldPhrases": []any{
			"合成常用语",
			"合成常用语",
			"另一条",
		},
		"lastAttempt": "2026-11-21T01:02:03Z",
	}

	value, err := ImportIOSLegacy(root, record, time.UnixMilli(1_700_000_000_000))
	if err != nil || value["imported"] != true {
		t.Fatalf("value=%v err=%v", value, err)
	}
	status, ok := value["status"].(map[string]any)
	if !ok || status["account_id"] != "account-synthetic" || status["enabled"] != true {
		t.Fatalf("status=%v", value["status"])
	}
	sections := status["sections"].(map[string]any)
	settings := sections["settings"].(map[string]any)
	if numberValue(settings["cursor"]) != 12 || settings["dirty"] != true {
		t.Fatalf("settings=%v", settings)
	}
	phrases := sections["phrases"].(map[string]any)
	if phrases["cursor"] != nil || phrases["dirty"] != false {
		t.Fatalf("phrases=%v", phrases)
	}
	if status["unheld_phrases"] != 2 {
		t.Fatalf("unheld=%v", status["unheld_phrases"])
	}

	again, err := ImportIOSLegacy(root, record, time.UnixMilli(1_700_000_000_000))
	if err != nil || again["imported"] != false {
		t.Fatalf("second import value=%v err=%v", again, err)
	}
}

func TestImportIOSLegacyHonorsAcceptanceConditions(t *testing.T) {
	root := t.TempDir()
	directory := filepath.Join(root, directoryName)
	if err := os.MkdirAll(directory, 0o700); err != nil {
		t.Fatal(err)
	}
	initial := `{"version":2,"enabled":false,"account_id":"account-synthetic","sections":{"settings":{"cursor":null}}}`
	if err := os.WriteFile(filepath.Join(directory, "state.json"), []byte(initial), 0o600); err != nil {
		t.Fatal(err)
	}
	record := map[string]any{"version": uint64(1), "enabled": true, "accountID": "account-synthetic"}
	value, err := ImportIOSLegacy(root, record, time.UnixMilli(1_700_000_000_000))
	if err != nil || value["imported"] != true {
		t.Fatalf("null cursor should be accepted value=%v err=%v", value, err)
	}

	withProgress := t.TempDir()
	progressDirectory := filepath.Join(withProgress, directoryName)
	if err := os.MkdirAll(progressDirectory, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(progressDirectory, "state.json"), []byte(`{"version":2,"enabled":false,"sections":{"settings":{"cursor":7}}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	value, err = ImportIOSLegacy(withProgress, record, time.UnixMilli(1_700_000_000_000))
	if err != nil || value["imported"] != false {
		t.Fatalf("existing cursor should refuse import value=%v err=%v", value, err)
	}

	malformed := map[string]any{"version": uint64(1), "enabled": "true", "accountID": "account-synthetic"}
	value, err = ImportIOSLegacy(root, malformed, time.UnixMilli(1_700_000_000_000))
	if err != nil || value["imported"] != false {
		t.Fatalf("malformed value=%v err=%v", value, err)
	}
	data, err := os.ReadFile(filepath.Join(directory, "state.json"))
	if err != nil {
		t.Fatal(err)
	}
	var state map[string]any
	if err := json.Unmarshal(data, &state); err != nil {
		t.Fatal(err)
	}
	if state["account_id"] != "account-synthetic" || state["import_closed"] != true {
		t.Fatalf("state changed by rejected import: %s", data)
	}
}
