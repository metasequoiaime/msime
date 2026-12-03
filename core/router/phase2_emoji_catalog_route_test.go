//go:build darwin || (linux && !android) || windows || ios

package router_test

import (
	"context"
	"encoding/json"
	"runtime"
	"testing"

	"msime/core/router"
	"msime/core/svc"
	"msime/core/wire"
)

type emojiCatalogRouteEngine struct{}

func (emojiCatalogRouteEngine) EmojiCatalog([]byte, string) (json.RawMessage, error) {
	return json.RawMessage(`{"items":[]}`), nil
}

func TestEmojiCatalogRouteUsesEngineAndCanRollBack(t *testing.T) {
	methodCore := wire.New(wire.Options{})
	defer methodCore.Close()
	deps := &svc.Deps{EmojiCatalogEngine: emojiCatalogRouteEngine{}}
	svc.Register(methodCore, deps)
	method, ok := methodCore.Lookup("emoji_catalog_request")
	if !ok {
		t.Fatal("emoji_catalog_request is not registered")
	}
	fallback := wire.New(wire.Options{Platform: runtime.GOOS})
	defer fallback.Close()
	fallback.Handle(method, func(context.Context, json.RawMessage) (any, error) {
		return map[string]string{"phase2_owner": "rust"}, nil
	})
	params := []byte(`{"query":{"search":"","category":"","limit":48},"resources":"/synthetic/resources"}`)
	t.Setenv(router.EnvRoute, "")
	selected, err := router.New(fallback, svc.RouterOptions(deps))
	if err != nil {
		t.Fatal(err)
	}
	defer selected.Close()
	if selected.State("emoji_catalog_request") != router.Go {
		t.Fatalf("default route = %s", selected.State("emoji_catalog_request"))
	}
	raw, err := selected.Call(context.Background(), "emoji_catalog_request", params)
	if err != nil || string(raw) != `{"ok":true,"value":{"items":[]}}` {
		t.Fatalf("Go response = %s, err=%v", raw, err)
	}
	t.Setenv(router.EnvRoute, "emoji_catalog_request=rust")
	rolled, err := router.New(fallback, svc.RouterOptions(deps))
	if err != nil {
		t.Fatal(err)
	}
	defer rolled.Close()
	if rolled.State("emoji_catalog_request") != router.Rust {
		t.Fatalf("rollback route = %s", rolled.State("emoji_catalog_request"))
	}
	raw, err = rolled.Call(context.Background(), "emoji_catalog_request", params)
	if err != nil || string(raw) != `{"ok":true,"value":{"phase2_owner":"rust"}}` {
		t.Fatalf("Rust rollback = %s, err=%v", raw, err)
	}
}
