package svc

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"msime/core/base/sjson"
	"msime/core/netx"
	"msime/core/wire"
)

func TestCommunityPluginRoutesValidateAndRequireAccount(t *testing.T) {
	network := netx.NewService(netx.Options{})
	defer network.Close()
	core := wire.New(wire.Options{})
	defer core.Close()
	rustRouteBoundariesRegister(core, &Deps{Rust: skinResourcesRustMustNotRun{}, Network: network})

	directory := t.TempDir()
	id := "d0000000-0000-4000-8000-000000000001"
	for _, tc := range []struct {
		action map[string]any
		code   string
	}{
		{map[string]any{"operation": "plugin_list", "offset": 0, "search": "", "mine": true}, "community_unauthorized"},
		{map[string]any{"operation": "plugin_list", "offset": 100001, "search": ""}, "community_invalid"},
		{map[string]any{"operation": "plugin_list", "offset": 0, "search": "", "kind": "future"}, "community_invalid"},
		{map[string]any{"operation": "plugin_list", "offset": 0, "search": "", "kind": "effect", "mine": "true"}, "community_invalid"},
		{map[string]any{"operation": "plugin_detail", "id": "invalid"}, "community_invalid"},
		{map[string]any{"operation": "plugin_rate", "id": id, "stars": 6}, "community_invalid"},
		{map[string]any{"operation": "plugin_rate", "id": id, "stars": 5}, "community_unauthorized"},
		{map[string]any{"operation": "plugin_delete", "id": id}, "community_unauthorized"},
		{map[string]any{"operation": "plugin_delete", "id": id, "kind": "effect"}, "community_invalid"},
	} {
		payload, err := sjson.Marshal(map[string]any{"directory": directory, "action": tc.action})
		if err != nil {
			t.Fatal(err)
		}
		value, err := core.Call(context.Background(), "community", payload)
		if err != nil || string(value) != string(Err(tc.code, nil)) {
			t.Fatalf("plugin action %v: %s, err=%v", tc.action, value, err)
		}
	}
}

func TestPluginsRemoveDeletesOnlyUserShadowOfOfficialPhraseTable(t *testing.T) {
	core := wire.New(wire.Options{})
	defer core.Close()
	pluginsRegister(core, &Deps{Rust: skinResourcesRustMustNotRun{}})
	state := t.TempDir()
	shadow := filepath.Join(state, "plugins", "phrase_table", "latex-symbols")
	if err := os.MkdirAll(shadow, 0700); err != nil {
		t.Fatal(err)
	}
	value, err := core.Call(context.Background(), "plugins", pluginsRemoveRequest(t, state, "phrase_table", "latex-symbols"))
	if err != nil || string(value) != string(OK(nil)) {
		t.Fatalf("official phrase table shadow deletion: %s, err=%v", value, err)
	}
	if _, err := os.Stat(shadow); !os.IsNotExist(err) {
		t.Fatalf("user shadow still exists: %v", err)
	}
}
