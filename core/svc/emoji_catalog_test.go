package svc

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"msime/core/wire"
)

type emojiCatalogEngineFake struct {
	query     []byte
	resources string
}

func (f *emojiCatalogEngineFake) EmojiCatalog(query []byte, resources string) (json.RawMessage, error) {
	f.query = append([]byte(nil), query...)
	f.resources = resources
	return json.RawMessage(`{"items":[]}`), nil
}

func TestEmojiCatalogRequestUsesInjectedEngine(t *testing.T) {
	engine := &emojiCatalogEngineFake{}
	c := wire.New(wire.Options{})
	defer c.Close()
	emojiCatalogRegister(c, &Deps{EmojiCatalogEngine: engine})
	raw, err := c.Call(context.Background(), "emoji_catalog_request", []byte(`{"query":{"category":"symbols"},"resources":"/synthetic/resources"}`))
	if err != nil || string(raw) != `{"ok":true,"value":{"items":[]}}` {
		t.Fatalf("response = %s, err=%v", raw, err)
	}
	if string(engine.query) != `{"category":"symbols"}` || engine.resources != "/synthetic/resources" {
		t.Fatalf("engine received query=%s resources=%q", engine.query, engine.resources)
	}
}

func TestEmojiCatalogRequestListsPluginSymbolGroupsInGo(t *testing.T) {
	root := t.TempDir()
	pack := filepath.Join(root, "symbol_set", "arrows")
	if err := os.MkdirAll(pack, 0o700); err != nil {
		t.Fatal(err)
	}
	manifest := `schema_version = 1
kind = "symbol_set"
id = "arrows"
name = "箭头大全"
version = "1"
license = "CC0-1.0"
[[groups]]
tab = "symbols"
title = "箭头"
keywords = "jiantou"
items = ["→", "←"]
[[groups]]
tab = "kaomoji"
title = "开心"
items = ["(^_^)"]
`
	if err := os.WriteFile(filepath.Join(pack, "plugin.toml"), []byte(manifest), 0o600); err != nil {
		t.Fatal(err)
	}
	c := wire.New(wire.Options{})
	defer c.Close()
	emojiCatalogRegister(c, &Deps{})
	raw, err := c.Call(context.Background(), "emoji_catalog_request", []byte(`{"query":{"list_plugin_symbol_groups":true,"plugins":"`+root+`"},"resources":"/synthetic/resources"}`))
	if err != nil || string(raw) != `{"ok":true,"value":{"plugin_symbol_groups":[{"pack":"arrows","pack_name":"箭头大全","tab":"symbols","title":"箭头","keywords":"jiantou","items":["→","←"]},{"pack":"arrows","pack_name":"箭头大全","tab":"kaomoji","title":"开心","keywords":"","items":["(^_^)"]}]}}` {
		t.Fatalf("response = %s, err=%v", raw, err)
	}
	missing, err := c.Call(context.Background(), "emoji_catalog_request", []byte(`{"query":{"list_plugin_symbol_groups":true},"resources":"/synthetic/resources"}`))
	if err != nil || string(missing) != `{"ok":true,"value":{"plugin_symbol_groups":[]}}` {
		t.Fatalf("missing plugins response = %s, err=%v", missing, err)
	}
	relative, err := c.Call(context.Background(), "emoji_catalog_request", []byte(`{"query":{"list_plugin_symbol_groups":true,"plugins":"plugins"},"resources":"/synthetic/resources"}`))
	if err != nil || string(relative) != `{"error":"plugins path must be absolute","ok":false}` {
		t.Fatalf("relative plugins response = %s, err=%v", relative, err)
	}
	badResources, err := c.Call(context.Background(), "emoji_catalog_request", []byte(`{"query":{"list_plugin_symbol_groups":true,"plugins":"`+root+`"},"resources":"resources"}`))
	if err != nil || string(badResources) != `{"error":"resources path must be absolute","ok":false}` {
		t.Fatalf("relative resources response = %s, err=%v", badResources, err)
	}
	badPage, err := c.Call(context.Background(), "emoji_catalog_request", []byte(`{"query":{"list_plugin_symbol_groups":true,"limit":0},"resources":"/synthetic/resources"}`))
	if err != nil || string(badPage) != `{"error":"invalid emoji page","ok":false}` {
		t.Fatalf("invalid page response = %s, err=%v", badPage, err)
	}
	for _, query := range []string{"null", `{"list_plugin_symbol_groups":true,"limit":null}`} {
		invalid, err := c.Call(context.Background(), "emoji_catalog_request", []byte(`{"query":`+query+`,"resources":"/synthetic/resources"}`))
		if err != nil || string(invalid) != `{"error":"invalid emoji query document","ok":false}` {
			t.Fatalf("invalid query response = %s, err=%v", invalid, err)
		}
	}
}
