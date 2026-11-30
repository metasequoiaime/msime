package svc

import (
	"encoding/json"
	"testing"

	"msime/core/prefs"
)

func desktopClipboardHistoryTestCall(t *testing.T, directory string, action any) map[string]any {
	t.Helper()
	params, err := json.Marshal(map[string]any{"directory": directory, "action": action})
	if err != nil {
		t.Fatal(err)
	}
	var envelope map[string]any
	if err := json.Unmarshal(desktopClipboardHistory(&Request{Method: "desktop_clipboard_history", Params: params}), &envelope); err != nil {
		t.Fatal(err)
	}
	return envelope
}

func TestDesktopClipboardHistoryHandlerListsPinsRemovesAndClears(t *testing.T) {
	directory := t.TempDir()
	store := prefs.NewPreferencesStore(directory)
	snapshot, err := store.Load()
	if err != nil {
		t.Fatal(err)
	}
	snapshot.Preferences.ClipboardHistory = true
	if _, err := store.Save(snapshot.Revision, snapshot.Preferences); err != nil {
		t.Fatal(err)
	}
	for _, value := range []string{"合成第一条", "合成第二条"} {
		if captured, err := store.CaptureClipboardText(value); err != nil || !captured {
			t.Fatalf("capture %q = %v, %v", value, captured, err)
		}
	}
	listed := desktopClipboardHistoryTestCall(t, directory, map[string]any{"operation": "list"})
	if listed["ok"] != true || len(listed["value"].(map[string]any)["entries"].([]any)) != 2 {
		t.Fatalf("list = %#v", listed)
	}
	pinned := desktopClipboardHistoryTestCall(t, directory, map[string]any{"operation": "set_pinned", "text": "合成第一条", "pinned": true})
	entries := pinned["value"].(map[string]any)["entries"].([]any)
	if pinned["ok"] != true || entries[0].(map[string]any)["text"] != "合成第一条" || entries[0].(map[string]any)["pinned"] != true {
		t.Fatalf("pin = %#v", pinned)
	}
	removed := desktopClipboardHistoryTestCall(t, directory, map[string]any{"operation": "remove", "text": "合成第二条"})
	if removed["ok"] != true || len(removed["value"].(map[string]any)["entries"].([]any)) != 1 {
		t.Fatalf("remove = %#v", removed)
	}
	cleared := desktopClipboardHistoryTestCall(t, directory, map[string]any{"operation": "clear"})
	if cleared["ok"] != true || len(cleared["value"].(map[string]any)["entries"].([]any)) != 0 {
		t.Fatalf("clear = %#v", cleared)
	}
}

func TestDesktopClipboardHistoryHandlerPreservesDisabledAndInvalidBoundaries(t *testing.T) {
	directory := t.TempDir()
	store := prefs.NewPreferencesStore(directory)
	snapshot, err := store.Load()
	if err != nil {
		t.Fatal(err)
	}
	if got := desktopClipboardHistoryTestCall(t, directory, map[string]any{"operation": "sync"}); got["error"] != "clipboard_history_disabled" {
		t.Fatalf("disabled sync = %#v", got)
	}
	snapshot.Preferences.ClipboardHistory = true
	if _, err := store.Save(snapshot.Revision, snapshot.Preferences); err != nil {
		t.Fatal(err)
	}
	if got := desktopClipboardHistoryTestCall(t, directory, map[string]any{"operation": "sync"}); got["error"] != "clipboard_history_unavailable" {
		t.Fatalf("desktop sync = %#v", got)
	}
	for _, action := range []any{
		map[string]any{"operation": "unknown"},
		map[string]any{"operation": "remove", "text": ""},
		map[string]any{"operation": "list", "extra": true},
	} {
		if got := desktopClipboardHistoryTestCall(t, directory, action); got["error"] != "clipboard_history_invalid" {
			t.Fatalf("invalid action %#v -> %#v", action, got)
		}
	}
}
