package svc

import (
	"context"
	"encoding/json"
	"testing"

	dictionarysync "msime/core/dictionary/sync"
	"msime/core/prefs"
)

func TestDictionarySyncLocalChangeUsesGoStateAndEngine(t *testing.T) {
	directory := t.TempDir()
	options := dictionaryTestOptions(t)
	preferences := prefs.DefaultPreferences()
	preferences.DictionarySyncWebDav.URL = "https://dav.example.test/dav"
	preferences.DictionarySyncWebDav.Username = "synthetic@example.test"
	preferences.DictionarySyncWebDav.Password = "synthetic-password"
	options["preferences"] = preferences
	inner := []byte(`{"format":1,"device":"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa","clock":0,"ledger":null,"outbox":[],"applied":[],"unappliable":[],"acked":0,"retire":[],"keys":[],"guard":null,"cleanup":[],"last_event_at":0,"skew":false,"schedule":{}}`)
	space := dictionarysync.ConfigSpaceID(preferences.DictionarySyncWebDav.URL, preferences.DictionarySyncWebDav.Username)
	if err := dictionarysync.WriteStoredState(directory, preferences.DictionarySyncWebDav.URL, space, inner); err != nil {
		t.Fatal(err)
	}
	fallback := &remainingRustFake{}
	params, err := json.Marshal(map[string]any{
		"host_options":      options,
		"account_directory": directory,
		"action":            map[string]any{"operation": "run", "trigger": "local_change"},
	})
	if err != nil {
		t.Fatal(err)
	}
	fakeEngine := &dictionarySyncEngineFake{entries: []PersonalDictionaryEntry{{Kind: "quick", Key: "q1", Value: "本机", Weight: 1}}}
	raw := dictionarySyncBoundary(&Request{Ctx: context.Background(), Method: "dictionary_sync", Params: params}, &Deps{PersonalDictionaryEngine: fakeEngine, Rust: fallback})
	var envelope map[string]any
	if err := json.Unmarshal(raw, &envelope); err != nil || envelope["ok"] != true || fallback.called("dictionary_sync") {
		t.Fatalf("response=%s fallback=%v err=%v", raw, fallback.called("dictionary_sync"), err)
	}
	value := envelope["value"].(map[string]any)
	if value["network"] != false || value["report"].(map[string]any)["captured"] != float64(1) {
		t.Fatalf("value=%#v", value)
	}
}

func TestDictionarySyncLocalChangeWithoutEngineDoesNotUseRustFallback(t *testing.T) {
	directory := t.TempDir()
	options := dictionaryTestOptions(t)
	preferences := prefs.DefaultPreferences()
	preferences.DictionarySyncWebDav.URL = "https://dav.example.test/dav"
	preferences.DictionarySyncWebDav.Username = "synthetic@example.test"
	preferences.DictionarySyncWebDav.Password = "synthetic-password"
	options["preferences"] = preferences
	params, err := json.Marshal(map[string]any{
		"host_options":      options,
		"account_directory": directory,
		"action":            map[string]any{"operation": "run", "trigger": "local_change"},
	})
	if err != nil {
		t.Fatal(err)
	}
	fallback := &remainingRustFake{}
	raw := dictionarySyncBoundary(&Request{Ctx: context.Background(), Method: "dictionary_sync", Params: params}, &Deps{Rust: fallback})
	if string(raw) != `{"error":"dictionary_sync_unavailable","ok":false}` || fallback.called("dictionary_sync") {
		t.Fatalf("response=%s fallback=%v", raw, fallback.called("dictionary_sync"))
	}
}

func TestDictionarySyncLocalChangeReportsMalformedStateInGo(t *testing.T) {
	directory := t.TempDir()
	options := dictionaryTestOptions(t)
	preferences := prefs.DefaultPreferences()
	preferences.DictionarySyncWebDav.URL = "https://dav.example.test/dav"
	preferences.DictionarySyncWebDav.Username = "synthetic@example.test"
	preferences.DictionarySyncWebDav.Password = "synthetic-password"
	options["preferences"] = preferences
	space := dictionarysync.ConfigSpaceID(preferences.DictionarySyncWebDav.URL, preferences.DictionarySyncWebDav.Username)
	if err := dictionarysync.WriteStoredState(directory, preferences.DictionarySyncWebDav.URL, space, []byte(`{"format":1,"broken":true}`)); err != nil {
		t.Fatal(err)
	}
	params, err := json.Marshal(map[string]any{
		"host_options":      options,
		"account_directory": directory,
		"action":            map[string]any{"operation": "run", "trigger": "local_change"},
	})
	if err != nil {
		t.Fatal(err)
	}
	fallback := &remainingRustFake{}
	fakeEngine := &dictionarySyncEngineFake{}
	raw := dictionarySyncBoundary(&Request{Ctx: context.Background(), Method: "dictionary_sync", Params: params}, &Deps{PersonalDictionaryEngine: fakeEngine, Rust: fallback})
	if string(raw) != `{"error":"dictionary_sync_storage","ok":false}` || fallback.called("dictionary_sync") {
		t.Fatalf("response=%s fallback=%v", raw, fallback.called("dictionary_sync"))
	}
}

func TestDictionarySyncNetworkRunWithoutDependenciesDoesNotUseRustFallback(t *testing.T) {
	directory := t.TempDir()
	options := dictionaryTestOptions(t)
	preferences := prefs.DefaultPreferences()
	preferences.DictionarySyncWebDav.URL = "https://dav.example.test/dav"
	preferences.DictionarySyncWebDav.Username = "synthetic@example.test"
	preferences.DictionarySyncWebDav.Password = "synthetic-password"
	options["preferences"] = preferences
	params, err := json.Marshal(map[string]any{
		"host_options":      options,
		"account_directory": directory,
		"action":            map[string]any{"operation": "run", "trigger": "periodic"},
	})
	if err != nil {
		t.Fatal(err)
	}
	fallback := &remainingRustFake{}
	raw := dictionarySyncBoundary(&Request{Ctx: context.Background(), Method: "dictionary_sync", Params: params}, &Deps{Rust: fallback})
	if string(raw) != `{"error":"dictionary_sync_unavailable","ok":false}` || fallback.called("dictionary_sync") {
		t.Fatalf("response=%s fallback=%v", raw, fallback.called("dictionary_sync"))
	}
}
