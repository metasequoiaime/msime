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

func TestIOSResourcePackAdoptRouteUsesGoAndCanRollBack(t *testing.T) {
	methodCore := wire.New(wire.Options{})
	defer methodCore.Close()
	svc.Register(methodCore, &svc.Deps{})
	method, ok := methodCore.Lookup("resource_pack_adopt")
	if !ok {
		t.Fatal("resource_pack_adopt is not registered")
	}
	fallback := wire.New(wire.Options{Platform: "ios"})
	defer fallback.Close()
	fallback.Handle(method, func(context.Context, json.RawMessage) (any, error) {
		return map[string]string{"phase2_owner": "rust"}, nil
	})
	params := []byte(`{"state_root":"relative","pack":"japanese","source":"/source"}`)
	t.Setenv(router.EnvRoute, "")
	selected, err := router.New(fallback, svc.RouterOptions(&svc.Deps{}))
	if err != nil {
		t.Fatal(err)
	}
	defer selected.Close()
	if selected.State("resource_pack_adopt") != router.Go {
		t.Fatalf("default route = %s", selected.State("resource_pack_adopt"))
	}
	raw, err := selected.Call(context.Background(), "resource_pack_adopt", params)
	if err != nil || string(raw) != `{"error":"invalid state root","ok":false}` {
		t.Fatalf("Go response = %s, err=%v", raw, err)
	}
	t.Setenv(router.EnvRoute, "resource_pack_adopt=rust")
	rolled, err := router.New(fallback, svc.RouterOptions(&svc.Deps{}))
	if err != nil {
		t.Fatal(err)
	}
	defer rolled.Close()
	if rolled.State("resource_pack_adopt") != router.Rust {
		t.Fatalf("rollback route = %s", rolled.State("resource_pack_adopt"))
	}
	raw, err = rolled.Call(context.Background(), "resource_pack_adopt", params)
	if err != nil || string(raw) != `{"ok":true,"value":{"phase2_owner":"rust"}}` {
		t.Fatalf("Rust rollback = %s, err=%v", raw, err)
	}
}
