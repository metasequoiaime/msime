//go:build ios

package router_test

import (
	"context"
	"encoding/json"
	"testing"

	"msime/core/router"
	"msime/core/svc"
	"msime/core/wire"
)

func TestIOSCommunityModerationRouteUsesGoAndCanRollBack(t *testing.T) {
	fallback := wire.New(wire.Options{Platform: "ios"})
	defer fallback.Close()
	svc.Register(fallback, &svc.Deps{})
	method, ok := fallback.Lookup("community_moderation")
	if !ok {
		t.Fatal("method is not registered in fallback")
	}
	fallback.Handle(method, func(context.Context, json.RawMessage) (any, error) {
		return map[string]string{"phase2_owner": "rust"}, nil
	})
	params := []byte(`{"operation":"reasons"}`)
	t.Setenv(router.EnvRoute, "")
	selected, err := router.New(fallback, svc.RouterOptions(&svc.Deps{}))
	if err != nil {
		t.Fatal(err)
	}
	defer selected.Close()
	if selected.State("community_moderation") != router.Go {
		t.Fatalf("default route = %s", selected.State("community_moderation"))
	}
	raw, err := selected.Call(context.Background(), "community_moderation", params)
	if err != nil || string(raw) != `{"ok":true,"value":["侵权/抄袭","色情低俗","违法违规","垃圾广告","恶意插件","其他"]}` {
		t.Fatalf("Go response = %s, err=%v", raw, err)
	}
	t.Setenv(router.EnvRoute, "community_moderation=rust")
	rolled, err := router.New(fallback, svc.RouterOptions(&svc.Deps{}))
	if err != nil {
		t.Fatal(err)
	}
	defer rolled.Close()
	if rolled.State("community_moderation") != router.Rust {
		t.Fatalf("rollback route = %s", rolled.State("community_moderation"))
	}
	raw, err = rolled.Call(context.Background(), "community_moderation", params)
	if err != nil || string(raw) != `{"ok":true,"value":{"phase2_owner":"rust"}}` {
		t.Fatalf("Rust rollback = %s, err=%v", raw, err)
	}
}
