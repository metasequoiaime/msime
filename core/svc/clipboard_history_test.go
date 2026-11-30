package svc

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"msime/core/prefs"
)

func clipboardHistoryTestCall(t *testing.T, method string, params any) map[string]any {
	t.Helper()
	data, err := json.Marshal(params)
	if err != nil {
		t.Fatal(err)
	}
	var envelope map[string]any
	var raw []byte
	switch method {
	case "capture_clipboard_history":
		raw = captureClipboardHistory(&Request{Method: method, Params: data})
	case "load_clipboard_history":
		raw = loadClipboardHistory(&Request{Method: method, Params: data})
	case "remove_clipboard_history":
		raw = removeClipboardHistory(&Request{Method: method, Params: data})
	default:
		t.Fatalf("unknown test method %s", method)
	}
	if err := json.Unmarshal(raw, &envelope); err != nil {
		t.Fatal(err)
	}
	return envelope
}

func TestClipboardHistoryFFIHandlersUseSharedPreferencesAndStore(t *testing.T) {
	directory := t.TempDir()
	if got := clipboardHistoryTestCall(t, "capture_clipboard_history", map[string]string{"directory": directory, "text": "synthetic before enabled"}); got["ok"] != true || got["value"].(map[string]any)["captured"] != false {
		t.Fatalf("capture while disabled = %#v", got)
	}
	store := prefs.NewPreferencesStore(directory)
	snapshot, err := store.Load()
	if err != nil {
		t.Fatal(err)
	}
	preferences := snapshot.Preferences
	preferences.ClipboardHistory = true
	if _, err := store.Save(snapshot.Revision, preferences); err != nil {
		t.Fatal(err)
	}
	if got := clipboardHistoryTestCall(t, "capture_clipboard_history", map[string]string{"directory": directory, "text": "synthetic captured"}); got["ok"] != true || got["value"].(map[string]any)["captured"] != true {
		t.Fatalf("capture = %#v", got)
	}
	loaded := clipboardHistoryTestCall(t, "load_clipboard_history", directory)
	if loaded["ok"] != true {
		t.Fatalf("load = %#v", loaded)
	}
	value := loaded["value"].(map[string]any)
	if value["enabled"] != true || len(value["entries"].([]any)) != 1 || value["entries"].([]any)[0] != "synthetic captured" {
		t.Fatalf("loaded history = %#v", loaded)
	}
	removed := clipboardHistoryTestCall(t, "remove_clipboard_history", map[string]string{"directory": directory, "text": "synthetic captured"})
	if removed["ok"] != true || removed["value"].(map[string]any)["removed"] != true {
		t.Fatalf("remove = %#v", removed)
	}
	loaded = clipboardHistoryTestCall(t, "load_clipboard_history", directory)
	if len(loaded["value"].(map[string]any)["entries"].([]any)) != 0 {
		t.Fatalf("removed history = %#v", loaded)
	}
}

func TestClipboardHistoryFFIHandlersKeepLegacyAndDisabledBoundaries(t *testing.T) {
	directory := t.TempDir()
	store := prefs.NewPreferencesStore(directory)
	snapshot, err := store.Load()
	if err != nil {
		t.Fatal(err)
	}
	preferences := snapshot.Preferences
	preferences.ClipboardHistory = true
	if _, err := store.Save(snapshot.Revision, preferences); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(directory, "clipboard_history.json")
	if err := os.WriteFile(path, []byte(`["synthetic legacy","synthetic legacy","synthetic second"]`), 0o600); err != nil {
		t.Fatal(err)
	}
	loaded := clipboardHistoryTestCall(t, "load_clipboard_history", directory)
	entries := loaded["value"].(map[string]any)["entries"].([]any)
	if len(entries) != 2 || entries[0] != "synthetic legacy" || entries[1] != "synthetic second" {
		t.Fatalf("legacy history = %#v", loaded)
	}
	preferences.ClipboardHistory = false
	current, err := store.Load()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.Save(current.Revision, preferences); err != nil {
		t.Fatal(err)
	}
	loaded = clipboardHistoryTestCall(t, "load_clipboard_history", directory)
	if loaded["value"].(map[string]any)["enabled"] != false || len(loaded["value"].(map[string]any)["entries"].([]any)) != 0 {
		t.Fatalf("disabled load = %#v", loaded)
	}
	removed := clipboardHistoryTestCall(t, "remove_clipboard_history", map[string]string{"directory": directory, "text": "synthetic legacy"})
	if removed["ok"] != false || removed["error"] != "clipboard history disabled" {
		t.Fatalf("disabled remove = %#v", removed)
	}
	for _, test := range []struct {
		name   string
		method string
		params any
		error  string
	}{
		{name: "capture unknown field", method: "capture_clipboard_history", params: map[string]any{"directory": directory, "text": "synthetic", "extra": true}, error: "invalid history capture document"},
		{name: "remove empty", method: "remove_clipboard_history", params: map[string]string{"directory": directory, "text": ""}, error: "invalid history entry"},
		{name: "load relative", method: "load_clipboard_history", params: "relative", error: "history directory must be absolute"},
	} {
		t.Run(test.name, func(t *testing.T) {
			got := clipboardHistoryTestCall(t, test.method, test.params)
			if got["ok"] != false || got["error"] != test.error {
				t.Fatalf("response = %#v", got)
			}
		})
	}
}
