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

func TestIOSCommunityResourceRouteUsesGoAndCanRollBack(t *testing.T) {
	fallback := wire.New(wire.Options{Platform: "ios"})
	defer fallback.Close()
	svc.Register(fallback, &svc.Deps{})
	method, ok := fallback.Lookup("community_resource_library")
	if !ok {
		t.Fatal("method is not registered in fallback")
	}
	fallback.Handle(method, func(context.Context, json.RawMessage) (any, error) {
		return map[string]string{"phase2_owner": "rust"}, nil
	})
	params := []byte(`{"file":"relative","action":{"operation":"load"}}`)
	t.Setenv(router.EnvRoute, "")
	selected, err := router.New(fallback, svc.RouterOptions(&svc.Deps{}))
	if err != nil {
		t.Fatal(err)
	}
	defer selected.Close()
	if selected.State("community_resource_library") != router.Go {
		t.Fatalf("default route = %s", selected.State("community_resource_library"))
	}
	raw, err := selected.Call(context.Background(), "community_resource_library", params)
	if err != nil || string(raw) != `{"error":"community_storage","ok":false}` {
		t.Fatalf("Go response = %s, err=%v", raw, err)
	}
	t.Setenv(router.EnvRoute, "community_resource_library=rust")
	rolled, err := router.New(fallback, svc.RouterOptions(&svc.Deps{}))
	if err != nil {
		t.Fatal(err)
	}
	defer rolled.Close()
	if rolled.State("community_resource_library") != router.Rust {
		t.Fatalf("rollback route = %s", rolled.State("community_resource_library"))
	}
	raw, err = rolled.Call(context.Background(), "community_resource_library", params)
	if err != nil || string(raw) != `{"ok":true,"value":{"phase2_owner":"rust"}}` {
		t.Fatalf("Rust rollback = %s, err=%v", raw, err)
	}
}
