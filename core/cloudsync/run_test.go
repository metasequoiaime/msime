package cloudsync

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"msime/core/base/sjson"
)

func writeCloudSyncTestState(directory string, state map[string]any) error {
	if err := os.MkdirAll(directory, 0o700); err != nil {
		return err
	}
	data, err := sjson.Marshal(state)
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(directory, "state.json"), data, 0o600)
}

func readCloudSyncTestState(directory string) (map[string]any, error) {
	data, err := os.ReadFile(filepath.Join(directory, "state.json"))
	if err != nil {
		return nil, err
	}
	var state map[string]any
	if err := sjson.Unmarshal(data, &state); err != nil {
		return nil, err
	}
	return state, nil
}

func TestBeginRunWritesLeaseAndUsesPendingChoice(t *testing.T) {
	root := t.TempDir()
	stateDir := filepath.Join(root, directoryName)
	if err := writeCloudSyncTestState(stateDir, map[string]any{
		"version":        uint64(2),
		"enabled":        true,
		"account_id":     "synthetic-user",
		"state_version":  uint64(4),
		"pending_choice": "merge",
	}); err != nil {
		t.Fatal(err)
	}
	id, err := BeginRun(root, "synthetic-user", "", time.UnixMilli(1_700_000_000_000))
	if err != nil {
		t.Fatal(err)
	}
	data, err := readCloudSyncTestState(stateDir)
	if err != nil {
		t.Fatal(err)
	}
	run, _ := data["run"].(map[string]any)
	if run["id"] != id || run["choice"] != "merge" || numberValue(run["state_version"]) != 5 {
		t.Fatalf("run = %#v", run)
	}
	if numberValue(data["last_attempt_ms"]) != 1_700_000_000_000 {
		t.Fatalf("last attempt = %#v", data["last_attempt_ms"])
	}
}

func TestBeginRunRejectsAnActiveLease(t *testing.T) {
	root := t.TempDir()
	stateDir := filepath.Join(root, directoryName)
	if err := writeCloudSyncTestState(stateDir, map[string]any{
		"version":    uint64(2),
		"enabled":    true,
		"account_id": "synthetic-user",
		"run": map[string]any{
			"id":         "synthetic-run",
			"started_ms": uint64(1_700_000_000_000),
		},
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := BeginRun(root, "synthetic-user", "", time.UnixMilli(1_700_000_001_000)); err != ErrRunBusy {
		t.Fatalf("error = %v", err)
	}
}

func TestReleaseRunClearsMatchingLease(t *testing.T) {
	root := t.TempDir()
	stateDir := filepath.Join(root, directoryName)
	if err := writeCloudSyncTestState(stateDir, map[string]any{
		"version":       uint64(2),
		"enabled":       true,
		"account_id":    "synthetic-user",
		"state_version": uint64(3),
		"run": map[string]any{
			"id":         "synthetic-run",
			"user_id":    "synthetic-user",
			"started_ms": uint64(1_700_000_000_000),
		},
	}); err != nil {
		t.Fatal(err)
	}
	if err := ReleaseRun(root, "synthetic-user", "synthetic-run"); err != nil {
		t.Fatal(err)
	}
	state, err := readCloudSyncTestState(stateDir)
	if err != nil {
		t.Fatal(err)
	}
	if state["run"] != nil || numberValue(state["state_version"]) != 4 {
		t.Fatalf("state = %#v", state)
	}
}

func TestInjectRunLeasePreservesNativeEnvelope(t *testing.T) {
	request := []byte(`{"state_directory":"/synthetic/state","action":{"operation":"run","trigger":"manual","capabilities":{"settings":true},"host_inputs":{"settings_locked":false}}}`)
	data, err := InjectRunLease(request, "synthetic-run")
	if err != nil {
		t.Fatal(err)
	}
	var envelope map[string]any
	if err := sjson.Unmarshal(data, &envelope); err != nil {
		t.Fatal(err)
	}
	action, _ := envelope["action"].(map[string]any)
	if action["go_lease_id"] != "synthetic-run" || action["trigger"] != "manual" {
		t.Fatalf("action = %#v", action)
	}
}
