package cloudsync

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"msime/core/base/sjson"
	"msime/core/ioskeyboard"
	"msime/core/prefs"
)

func TestCommitPendingAppliesProgressAndClearsLease(t *testing.T) {
	root := t.TempDir()
	directory := filepath.Join(root, directoryName)
	if err := os.MkdirAll(directory, 0o700); err != nil {
		t.Fatal(err)
	}
	state := map[string]any{
		"version":            uint64(2),
		"enabled":            true,
		"account_id":         "synthetic-user",
		"state_version":      uint64(1),
		"binding_generation": uint64(1),
		"sections": map[string]any{
			"settings": map[string]any{"generation": uint64(1), "clean": uint64(0)},
		},
		"run": map[string]any{"id": "synthetic-run", "user_id": "synthetic-user", "state_version": uint64(1)},
	}
	writeJSON := func(name string, value any) {
		data, err := sjson.Marshal(value)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(directory, name), data, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	writeJSON("state.json", state)
	writeJSON("pending.json", map[string]any{
		"run_id": "synthetic-run",
		"progress": map[string]any{
			"synced": true,
			"sections": map[string]any{
				"settings": map[string]any{
					"cursor":   int64(3),
					"clean_to": uint64(1),
					"outcome":  map[string]any{"outcome": "synced"},
				},
			},
		},
	})

	status, err := CommitPending(root, "synthetic-user", "synthetic-run", time.UnixMilli(1_700_000_000_000))
	if err != nil {
		t.Fatal(err)
	}
	if status["last_synced_ms"] != uint64(1_700_000_000_000) {
		t.Fatalf("status = %#v", status)
	}
	if _, err := os.Stat(filepath.Join(directory, "pending.json")); !os.IsNotExist(err) {
		t.Fatalf("pending file still exists: %v", err)
	}
	data, err := os.ReadFile(filepath.Join(directory, "state.json"))
	if err != nil {
		t.Fatal(err)
	}
	var saved map[string]any
	if err := sjson.Unmarshal(data, &saved); err != nil {
		t.Fatal(err)
	}
	if saved["run"] != nil {
		t.Fatalf("run lease retained: %#v", saved["run"])
	}
	sections, _ := saved["sections"].(map[string]any)
	settings, _ := sections["settings"].(map[string]any)
	if numberValue(settings["cursor"]) != 3 || numberValue(settings["clean"]) != 1 {
		t.Fatalf("settings progress = %#v", settings)
	}
}

func TestCommitPendingRejectsStaleRun(t *testing.T) {
	root := t.TempDir()
	if _, err := CommitPending(root, "synthetic-user", "synthetic-run", time.UnixMilli(1_700_000_000_000)); err != ErrStaleRun {
		t.Fatalf("error = %v", err)
	}
}

func TestCommitPendingIOSAppliesSharedPreferences(t *testing.T) {
	root := t.TempDir()
	stateDirectory := filepath.Join(root, directoryName)
	preferencesDirectory := t.TempDir()
	if err := os.MkdirAll(stateDirectory, 0o700); err != nil {
		t.Fatal(err)
	}
	writeJSON := func(path string, value any) {
		data, err := sjson.Marshal(value)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, data, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	writeJSON(filepath.Join(stateDirectory, "state.json"), map[string]any{
		"version": uint64(2), "enabled": true, "account_id": "synthetic-user", "state_version": uint64(1),
		"sections": map[string]any{"settings": map[string]any{}},
		"run":      map[string]any{"id": "synthetic-run", "user_id": "synthetic-user", "state_version": uint64(1)},
	})
	writeJSON(filepath.Join(stateDirectory, "pending.json"), map[string]any{
		"run_id": "synthetic-run", "settings_revision": uint64(0),
		"settings_document": map[string]any{"revision": int64(1), "settings": map[string]any{"platform.ios.sound_enabled": false}},
		"progress":          map[string]any{"synced": true, "sections": map[string]any{}},
	})
	var saved ioskeyboard.Preferences
	if err := sjson.Unmarshal([]byte(`{"inputScheme":"shuangpin","traditionalChineseOutput":false,"soundEnabled":false,"hapticsEnabled":false,"hapticStrength":"medium","englishSuggestions":true,"candidatePaletteFollowsDesktop":false,"inlinePreedit":false,"hapticsAvailable":true,"dictionaryLearning":true,"globalTheme":"shuishan","customKeyboardSkin":null}`), &saved); err != nil {
		t.Fatal(err)
	}
	status, err := CommitPendingIOS(root, preferencesDirectory, "synthetic-user", "synthetic-run", saved, time.UnixMilli(1_700_000_000_000))
	if err != nil {
		t.Fatal(err)
	}
	if status["last_synced_ms"] != uint64(1_700_000_000_000) {
		t.Fatalf("status = %#v", status)
	}
	loaded, err := prefs.NewPreferencesStore(preferencesDirectory).Load()
	if err != nil {
		t.Fatal(err)
	}
	if loaded.Revision != 1 {
		t.Fatalf("shared preferences revision = %d", loaded.Revision)
	}
	if _, err := os.Stat(filepath.Join(stateDirectory, "pending.json")); !os.IsNotExist(err) {
		t.Fatalf("pending file still exists: %v", err)
	}
}
