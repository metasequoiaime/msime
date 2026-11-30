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

func TestResourcePacksUsesGoAndCanRollBack(t *testing.T) {
	fallback := wire.New(wire.Options{Platform: runtime.GOOS})
	defer fallback.Close()
	svc.Register(fallback, &svc.Deps{})
	method, ok := fallback.Lookup("resource_packs")
	if !ok {
		t.Fatal("method is not registered in fallback")
	}
	fallback.Handle(method, func(context.Context, json.RawMessage) (any, error) {
		return map[string]string{"phase2_owner": "rust"}, nil
	})
	selected, err := router.New(fallback, svc.RouterOptions(&svc.Deps{}))
	if err != nil {
		t.Fatal(err)
	}
	defer selected.Close()
	if selected.State("resource_packs") != router.Go {
		t.Fatalf("default route = %s", selected.State("resource_packs"))
	}
	raw, err := selected.Call(context.Background(), "resource_packs", []byte(`{"state_root":"relative"}`))
	if err != nil || string(raw) != `{"error":"invalid state root","ok":false}` {
		t.Fatalf("Go response = %s, err=%v", raw, err)
	}
	t.Setenv(router.EnvRoute, "resource_packs=rust")
	rolled, err := router.New(fallback, svc.RouterOptions(&svc.Deps{}))
	if err != nil {
		t.Fatal(err)
	}
	defer rolled.Close()
	if rolled.State("resource_packs") != router.Rust {
		t.Fatalf("rollback route = %s", rolled.State("resource_packs"))
	}
	raw, err = rolled.Call(context.Background(), "resource_packs", []byte(`{"state_root":"relative"}`))
	if err != nil || string(raw) != `{"ok":true,"value":{"phase2_owner":"rust"}}` {
		t.Fatalf("Rust rollback = %s, err=%v", raw, err)
	}
}
