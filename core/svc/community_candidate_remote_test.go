package svc

import (
	"context"
	"testing"

	"msime/core/base/sjson"
	"msime/core/netx"
	"msime/core/wire"
)

func TestCommunityCandidateOperationsUseGoValidationAndAuthentication(t *testing.T) {
	directory := t.TempDir()
	network := netx.NewService(netx.Options{})
	defer network.Close()
	core := wire.New(wire.Options{})
	defer core.Close()
	rustRouteBoundariesRegister(core, &Deps{Rust: skinResourcesRustMustNotRun{}, Network: network})
	id := "aaaabbbb-1234-4321-aaaa-123456789abc"
	for _, tc := range []struct {
		action map[string]any
		root   bool
		code   string
	}{
		{map[string]any{"operation": "candidate_skin_list", "offset": 0, "search": "", "mine": true}, false, "community_unauthorized"},
		{map[string]any{"operation": "candidate_skin_list", "offset": 1000001, "search": "", "mine": false}, false, "community_invalid"},
		{map[string]any{"operation": "candidate_skin_detail", "id": "invalid"}, false, "community_invalid"},
		{map[string]any{"operation": "candidate_skin_preview", "id": "00000000-0000-0000-0000-000000000000"}, false, "community_invalid"},
		{map[string]any{"operation": "candidate_skin_rate", "id": id, "stars": 6}, false, "community_invalid"},
		{map[string]any{"operation": "candidate_skin_set_category", "id": id, "category": "minimal"}, false, "community_unauthorized"},
		{map[string]any{"operation": "candidate_skin_set_visibility", "id": id, "visibility": "other"}, false, "community_invalid"},
		{map[string]any{"operation": "candidate_skin_install", "id": id, "replace": false}, true, "community_unauthorized"},
		{map[string]any{"operation": "candidate_skin_unpublish", "id": id}, false, "community_invalid"},
		{map[string]any{"operation": "candidate_skin_publish", "id": id, "skin_id": "synthetic", "name": "Synthetic", "description": ""}, true, "candidate_skin_package"},
		{map[string]any{"operation": "candidate_skin_sync"}, false, "community_invalid"},
		{map[string]any{"operation": "candidate_skin_sync", "replace": true}, true, "community_invalid"},
		{map[string]any{"operation": "candidate_skin_sync"}, true, "community_unauthorized"},
	} {
		body := map[string]any{"directory": directory, "action": tc.action}
		if tc.root {
			body["skins_directory"] = directory
		}
		payload, err := sjson.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
		raw, err := core.Call(context.Background(), "community", payload)
		if err != nil || string(raw) != string(Err(tc.code, nil)) {
			t.Fatalf("%v: %s, %v", tc.action, raw, err)
		}
	}
}
