package svc

import (
	"context"
	"testing"

	"msime/core/base/sjson"
	"msime/core/netx"
	"msime/core/wire"
)

func TestCommunityResourceRoutesValidateAndRequireAccount(t *testing.T) {
	network := netx.NewService(netx.Options{})
	defer network.Close()
	core := wire.New(wire.Options{})
	defer core.Close()
	rustRouteBoundariesRegister(core, &Deps{Rust: skinResourcesRustMustNotRun{}, Network: network})

	directory := t.TempDir()
	id := "c0000000-0000-4000-8000-000000000001"
	for _, tc := range []struct {
		action map[string]any
		code   string
	}{
		{map[string]any{"operation": "resource_list", "kind": "dictionary", "scope": "saved", "offset": 0, "search": ""}, "community_unauthorized"},
		{map[string]any{"operation": "resource_list", "kind": "reply", "scope": "unknown", "offset": 0, "search": ""}, "community_invalid"},
		{map[string]any{"operation": "resource_list", "kind": "unknown", "scope": "", "offset": 0, "search": ""}, "community_invalid"},
		{map[string]any{"operation": "resource_detail", "id": "invalid"}, "community_invalid"},
		{map[string]any{"operation": "resource_apply", "id": id, "resource_revision": 2}, "community_unauthorized"},
		{map[string]any{"operation": "resource_apply", "id": id}, "community_invalid"},
		{map[string]any{"operation": "resource_publish", "id": id, "kind": "reply", "name": "Synthetic", "description": "", "content": map[string]any{"prompt": "example"}, "revision": 0}, "community_unauthorized"},
		{map[string]any{"operation": "resource_publish", "id": id, "kind": "dictionary", "name": "Synthetic", "description": "", "content": map[string]any{"entries": []any{map[string]any{"kind": "unknown", "code": "a", "word": "example", "weight": 1}}}, "revision": 0}, "community_invalid"},
		{map[string]any{"operation": "resource_save", "id": id, "saved": false}, "community_unauthorized"},
		{map[string]any{"operation": "resource_rate", "id": id, "stars": 5}, "community_unauthorized"},
		{map[string]any{"operation": "resource_unpublish", "id": id}, "community_unauthorized"},
	} {
		payload, err := sjson.Marshal(map[string]any{"directory": directory, "action": tc.action})
		if err != nil {
			t.Fatal(err)
		}
		value, err := core.Call(context.Background(), "community", payload)
		if err != nil || string(value) != string(Err(tc.code, nil)) {
			t.Fatalf("resource action %v: %s, err=%v", tc.action, value, err)
		}
	}
}
