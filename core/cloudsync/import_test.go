package cloudsync

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
	"uuid"

	"msime/core/base/sjson"
	"msime/core/dictionary/snapshot"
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

func TestImportAndroidLegacyMigratesProgressAndHonorsSnapshotActivation(t *testing.T) {
	root := t.TempDir()
	queue := t.TempDir()
	requestID := uuid.New()
	version := "local-v1:legacy:0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
	state, err := sjson.Marshal(snapshot.State{Version: 1, LocalVersion: &version, Request: &snapshot.Request{ID: requestID, AccountID: "account-synthetic", CloudRevision: 4, ExpectedLocalVersion: version, FileSHA256: strings.Repeat("a", 64), Status: snapshot.StatusQueued}})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(queue, "state.json"), state, 0o600); err != nil {
		t.Fatal(err)
	}
	sync := map[string]any{"enabled": true, "account_id": "account-synthetic", "login_kind": "google", "binding_generation": uint64(6), "cursor_dictionary": "40", "gen_dictionary": uint64(2), "clean_dictionary": uint64(1), "phrases_unheld": []any{"合成", "合成"}, "last_synced_at": uint64(1_700_000_000_000)}
	status := map[string]any{"binding_generation": uint64(6), "last_attempt": uint64(1_700_000_100_000), "prompted_at": uint64(1_700_000_050_000), "skins_trimmed": true}
	value, err := ImportAndroidLegacy(root, sync, status, queue, time.UnixMilli(1_700_000_200_000))
	if err != nil || value["imported"] != true {
		t.Fatalf("value=%v err=%v", value, err)
	}
	statusValue := value["status"].(map[string]any)
	if statusValue["enabled"] != true || statusValue["account_id"] != "account-synthetic" || statusValue["last_attempt_ms"] != uint64(1_700_000_100_000) {
		t.Fatalf("status=%v", statusValue)
	}
	data, err := os.ReadFile(filepath.Join(root, directoryName, "state.json"))
	if err != nil {
		t.Fatal(err)
	}
	var stored map[string]any
	if err := json.Unmarshal(data, &stored); err != nil {
		t.Fatal(err)
	}
	dictionary := stored["sections"].(map[string]any)["dictionary"].(map[string]any)
	if dictionary["cursor"] != float64(40) || dictionary["activation"] != requestID.String() {
		t.Fatalf("dictionary=%v", dictionary)
	}
}
