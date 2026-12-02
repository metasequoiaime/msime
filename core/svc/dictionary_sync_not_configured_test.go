package svc

import (
	"context"
	"encoding/json"
	"testing"
)

func TestDictionarySyncNotConfiguredActionsDoNotUseRust(t *testing.T) {
	for _, operation := range []string{"status", "devices", "approve", "reject", "remove", "reset", "restart"} {
		t.Run(operation, func(t *testing.T) {
			action := map[string]any{"operation": operation}
			if operation == "approve" || operation == "reject" || operation == "remove" {
				action["device_id"] = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
			}
			params, err := json.Marshal(map[string]any{
				"host_options":      dictionaryTestOptions(t),
				"account_directory": "/synthetic/account",
				"action":            action,
			})
			if err != nil {
				t.Fatal(err)
			}
			fallback := &remainingRustFake{}
			raw := dictionarySyncBoundary(&Request{Ctx: context.Background(), Method: "dictionary_sync", Params: params}, &Deps{Rust: fallback})
			if string(raw) != `{"error":"dictionary_sync_not_configured","ok":false}` || fallback.called("dictionary_sync") {
				t.Fatalf("operation=%s response=%s rust=%v", operation, raw, fallback.called("dictionary_sync"))
			}
		})
	}
}

func TestDictionarySyncNotConfiguredRunDoesNotUseRust(t *testing.T) {
	params, err := json.Marshal(map[string]any{
		"host_options":      dictionaryTestOptions(t),
		"account_directory": "/synthetic/account",
		"action":            map[string]any{"operation": "run", "trigger": "periodic"},
	})
	if err != nil {
		t.Fatal(err)
	}
	fallback := &remainingRustFake{}
	raw := dictionarySyncBoundary(&Request{Ctx: context.Background(), Method: "dictionary_sync", Params: params}, &Deps{Rust: fallback})
	if string(raw) != `{"error":"dictionary_sync_not_configured","ok":false}` || fallback.called("dictionary_sync") {
		t.Fatalf("run response=%s rust=%v", raw, fallback.called("dictionary_sync"))
	}
}
