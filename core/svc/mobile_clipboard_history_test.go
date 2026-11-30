package svc

import (
	"encoding/json"
	"testing"

	"msime/core/clipboard/history"
	"msime/core/prefs"
)

func mobileClipboardHistoryTestCall(t *testing.T, directory string, preferencesDirectory string, action map[string]any) map[string]any {
	t.Helper()
	request := map[string]any{"directory": directory, "action": action}
	if preferencesDirectory != "" {
		request["preferences_directory"] = preferencesDirectory
	}
	params, err := json.Marshal(request)
	if err != nil {
		t.Fatal(err)
	}
	var envelope map[string]any
	if err := json.Unmarshal(mobileClipboardHistory(&Request{Method: "mobile_clipboard_history", Params: params}), &envelope); err != nil {
		t.Fatal(err)
	}
	return envelope
}

func TestMobileClipboardHistoryActionsUseTheSharedGoStore(t *testing.T) {
	directory := t.TempDir()
	loaded := mobileClipboardHistoryTestCall(t, directory, "", map[string]any{"operation": "load"})
	value := loaded["value"].(map[string]any)
	if value["limit"] != float64(history.DefaultLimit) || len(value["entries"].([]any)) != 0 {
		t.Fatalf("initial load = %#v", loaded)
	}

	for _, text := range []string{"synthetic older", "synthetic current"} {
		captured := mobileClipboardHistoryTestCall(t, directory, "", map[string]any{"operation": "capture", "text": text})
		if captured["ok"] != true || captured["value"].(map[string]any)["captured"] != true {
			t.Fatalf("capture %q = %#v", text, captured)
		}
	}
	pinned := mobileClipboardHistoryTestCall(t, directory, "", map[string]any{"operation": "set_pinned", "text": "synthetic older", "pinned": true})
	if pinned["ok"] != true || pinned["value"].(map[string]any)["updated"] != true {
		t.Fatalf("pin = %#v", pinned)
	}
	loaded = mobileClipboardHistoryTestCall(t, directory, "", map[string]any{"operation": "load"})
	entries := loaded["value"].(map[string]any)["entries"].([]any)
	if entries[0].(map[string]any)["text"] != "synthetic older" {
		t.Fatalf("pinned order = %#v", entries)
	}
	exported := mobileClipboardHistoryTestCall(t, directory, "", map[string]any{"operation": "export_text"})
	if exported["value"].(map[string]any)["count"] != float64(2) {
		t.Fatalf("export = %#v", exported)
	}

	category := mobileClipboardHistoryTestCall(t, directory, "", map[string]any{"operation": "add_category", "name": "合成分类"})
	if category["ok"] != true {
		t.Fatalf("add category = %#v", category)
	}
	catalog := mobileClipboardHistoryTestCall(t, directory, "", map[string]any{"operation": "categories"})["value"].(map[string]any)
	id := catalog["categories"].([]any)[0].(map[string]any)["id"].(string)
	setCategory := mobileClipboardHistoryTestCall(t, directory, "", map[string]any{"operation": "set_category", "text": "synthetic older", "id": id})
	if setCategory["ok"] != true || setCategory["value"].(map[string]any)["updated"] != true {
		t.Fatalf("set category = %#v", setCategory)
	}

	replaced := mobileClipboardHistoryTestCall(t, directory, "", map[string]any{"operation": "replace", "text": "synthetic current", "replacement": "synthetic newer"})
	if replaced["ok"] != true || replaced["value"].(map[string]any)["replaced"] != true {
		t.Fatalf("replace = %#v", replaced)
	}
	removed := mobileClipboardHistoryTestCall(t, directory, "", map[string]any{"operation": "remove_many", "texts": []string{"synthetic older"}})
	if removed["ok"] != true || len(removed["value"].(map[string]any)["removed"].([]any)) != 1 {
		t.Fatalf("remove many = %#v", removed)
	}
	restored := mobileClipboardHistoryTestCall(t, directory, "", map[string]any{"operation": "restore_many", "entries": removed["value"].(map[string]any)["removed"]})
	if restored["ok"] != true || restored["value"].(map[string]any)["restored"] != true {
		t.Fatalf("restore many = %#v", restored)
	}
	cleared := mobileClipboardHistoryTestCall(t, directory, "", map[string]any{"operation": "clear"})
	if cleared["ok"] != true || cleared["value"].(map[string]any)["cleared"] != true {
		t.Fatalf("clear = %#v", cleared)
	}
}

func TestMobileClipboardHistoryUsesSeparatePreferenceCapacityAndRetention(t *testing.T) {
	root := t.TempDir()
	state := root + "/preferences"
	store := prefs.NewPreferencesStore(state)
	snapshot, err := store.Load()
	if err != nil {
		t.Fatal(err)
	}
	preferences := snapshot.Preferences
	preferences.ClipboardHistoryLimit = 100
	if _, err := store.Save(snapshot.Revision, preferences); err != nil {
		t.Fatal(err)
	}
	for index := 0; index < 3; index++ {
		result := mobileClipboardHistoryTestCall(t, root, state, map[string]any{"operation": "capture", "text": "synthetic-" + string(rune('a'+index))})
		if result["ok"] != true {
			t.Fatalf("capture = %#v", result)
		}
	}
	loaded := mobileClipboardHistoryTestCall(t, root, state, map[string]any{"operation": "load"})
	if loaded["value"].(map[string]any)["limit"] != float64(100) {
		t.Fatalf("separate limit = %#v", loaded)
	}

	disabled := preferences
	disabled.ClipboardHistory = false
	current, err := store.Load()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.Save(current.Revision, disabled); err != nil {
		t.Fatal(err)
	}
	retained := mobileClipboardHistoryTestCall(t, root, state, map[string]any{"operation": "clear_if_disabled"})
	if retained["ok"] != true || retained["value"].(map[string]any)["cleared"] != true {
		t.Fatalf("clear if disabled = %#v", retained)
	}
}

func TestMobileClipboardHistoryRejectsMalformedActionsAndDirectories(t *testing.T) {
	for _, test := range []struct {
		name      string
		directory string
		action    map[string]any
		error     string
	}{
		{name: "relative", directory: "relative", action: map[string]any{"operation": "load"}, error: "invalid mobile clipboard directory"},
		{name: "unknown request member", directory: t.TempDir(), action: map[string]any{"operation": "load", "extra": true}, error: "invalid mobile clipboard request document"},
		{name: "missing action member", directory: t.TempDir(), action: map[string]any{}, error: "invalid mobile clipboard request document"},
		{name: "missing text", directory: t.TempDir(), action: map[string]any{"operation": "capture"}, error: "invalid mobile clipboard request document"},
	} {
		t.Run(test.name, func(t *testing.T) {
			got := mobileClipboardHistoryTestCall(t, test.directory, "", test.action)
			if got["ok"] == true || got["error"] != test.error {
				t.Fatalf("response = %#v", got)
			}
		})
	}
}
