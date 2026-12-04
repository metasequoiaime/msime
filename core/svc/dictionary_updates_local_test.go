package svc

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"msime/core/base/sjson"
	"msime/core/base/storage"
)

func dictionaryUpdatesTestParams(t *testing.T, directory string, command map[string]any) []byte {
	t.Helper()
	options := dictionaryTestOptions(t)
	options["preferences_directory"] = directory
	return dictionaryTestJSON(t, map[string]any{
		"options": options,
		"action":  command,
	})
}

func TestDictionaryUpdatesStatusDefaultsToBundledVersionAndEnabled(t *testing.T) {
	directory := t.TempDir()
	rust := &dictionaryLearningCountRustFake{}
	raw := dictionaryAction(context.Background(), &Deps{Rust: rust}, dictionaryUpdatesTestParams(t, directory, map[string]any{
		"operation": "updates",
		"command":   "status",
	}))
	var envelope struct {
		OK    bool                   `json:"ok"`
		Value dictionaryUpdateStatus `json:"value"`
	}
	if err := json.Unmarshal(raw, &envelope); err != nil || !envelope.OK || !envelope.Value.Enabled || envelope.Value.Version != "随应用安装" || rust.called {
		t.Fatalf("response=%s err=%v rust=%v", raw, err, rust.called)
	}
}

func TestDictionaryUpdatesConfigurePersistsEnabled(t *testing.T) {
	directory := t.TempDir()
	for _, enabled := range []bool{false, true} {
		raw := dictionaryAction(context.Background(), &Deps{}, dictionaryUpdatesTestParams(t, directory, map[string]any{
			"operation": "updates",
			"command":   "configure",
			"enabled":   enabled,
		}))
		var envelope struct {
			OK    bool                   `json:"ok"`
			Value dictionaryUpdateStatus `json:"value"`
		}
		if err := json.Unmarshal(raw, &envelope); err != nil || !envelope.OK || envelope.Value.Enabled != enabled {
			t.Fatalf("enabled=%v response=%s err=%v", enabled, raw, err)
		}
	}
	data, err := os.ReadFile(filepath.Join(directory, "dictionary-updates", "config.json"))
	if err != nil || string(data) != `{"enabled":true}` {
		t.Fatalf("config=%q err=%v", data, err)
	}
}

func TestDictionaryUpdatesRejectsRelativePreferencesDirectory(t *testing.T) {
	options := dictionaryTestOptions(t)
	options["preferences_directory"] = "relative"
	params := dictionaryTestJSON(t, map[string]any{
		"options": options,
		"action":  map[string]any{"operation": "updates", "command": "status"},
	})
	raw := dictionaryAction(context.Background(), &Deps{}, params)
	if string(raw) != `{"error":"dictionary_update_invalid","ok":false}` {
		t.Fatalf("response=%s", raw)
	}
}

func TestDictionaryUpdatesRejectsSymlinkedState(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows CI may not permit creating symbolic links")
	}
	parent := t.TempDir()
	target := t.TempDir()
	link := filepath.Join(parent, "dictionary-updates")
	if err := os.Symlink(target, link); err != nil {
		t.Fatal(err)
	}
	raw := dictionaryAction(context.Background(), &Deps{}, dictionaryUpdatesTestParams(t, parent, map[string]any{
		"operation": "updates",
		"command":   "configure",
		"enabled":   true,
	}))
	if string(raw) != `{"error":"dictionary_update_storage","ok":false}` {
		t.Fatalf("response=%s", raw)
	}
}

func TestDictionaryUpdatesCheckWithoutNetworkReportsGoError(t *testing.T) {
	rust := &dictionaryLearningCountRustRustFake{}
	raw := dictionaryAction(context.Background(), &Deps{Rust: rust}, dictionaryUpdatesTestParams(t, t.TempDir(), map[string]any{
		"operation": "updates",
		"command":   "check",
	}))
	if rust.called || string(raw) != `{"error":"dictionary_update_network","ok":false}` {
		t.Fatalf("response=%s rust=%v", raw, rust.called)
	}
}

func TestDictionaryUpdatesRollbackUsesGoRoute(t *testing.T) {
	fallback := &dictionaryLearningCountRustRustFake{}
	raw := dictionaryAction(context.Background(), &Deps{Rust: fallback}, dictionaryUpdatesTestParams(t, t.TempDir(), map[string]any{
		"operation": "updates",
		"command":   "rollback",
	}))
	if string(raw) != `{"error":"dictionary_update_invalid","ok":false}` || fallback.called {
		t.Fatalf("response=%s rust=%v", raw, fallback.called)
	}
}

func TestDictionaryUpdatesAutomaticSkipsWhenDisabledOrRecentlyChecked(t *testing.T) {
	for _, tc := range []struct {
		name      string
		checkedAt uint64
		enabled   bool
	}{
		{name: "disabled", checkedAt: 0, enabled: false},
		{name: "recent", checkedAt: uint64(time.Now().Unix()), enabled: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			directory := t.TempDir()
			root := filepath.Join(directory, "dictionary-updates")
			if _, err := storage.CreateDirectoryAndCheck(root); err != nil {
				t.Fatal(err)
			}
			status := dictionaryUpdateStatus{Enabled: tc.enabled, Version: "随应用安装", CheckedAt: tc.checkedAt}
			if err := dictionaryWriteUpdateStatus(root, status); err != nil {
				t.Fatal(err)
			}
			config, err := sjson.Marshal(dictionaryUpdateConfig{Enabled: tc.enabled})
			if err != nil || storage.ReplacePrivateFile(filepath.Join(root, "config.json"), config) != nil {
				t.Fatalf("config err=%v", err)
			}
			fallback := &dictionaryLearningCountRustRustFake{}
			raw := dictionaryAction(context.Background(), &Deps{Rust: fallback}, dictionaryUpdatesTestParams(t, directory, map[string]any{
				"operation": "updates",
				"command":   "automatic",
			}))
			if fallback.called || !strings.Contains(string(raw), `"version":"随应用安装"`) {
				t.Fatalf("response=%s rust=%v", raw, fallback.called)
			}
		})
	}
}

type dictionaryLearningCountRustRustFake struct{ called bool }

func (f *dictionaryLearningCountRustRustFake) Call(context.Context, string, []byte) ([]byte, error) {
	f.called = true
	return []byte(`{"ok":true,"value":{"from":"rust"}}`), nil
}
