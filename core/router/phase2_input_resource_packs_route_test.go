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

func TestInputResourcePacksUsesGoOnDesktopAndCanRollBack(t *testing.T) {
	fallback := wire.New(wire.Options{Platform: runtime.GOOS})
	defer fallback.Close()
	svc.Register(fallback, &svc.Deps{})
	method, ok := fallback.Lookup("input.resource_packs")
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
	if runtime.GOOS == "darwin" || runtime.GOOS == "linux" {
		if selected.State("input.resource_packs") != router.Go {
			t.Fatalf("default route = %s", selected.State("input.resource_packs"))
		}
		raw, err := selected.Call(context.Background(), "input.resource_packs", []byte(`{"state_root":"relative"}`))
		if err != nil || !containsRouteError(raw, "input.resource_packs") {
			t.Fatalf("Go response = %s, err=%v", raw, err)
		}
	}
	t.Setenv(router.EnvRoute, "input.resource_packs=rust")
	rolled, err := router.New(fallback, svc.RouterOptions(&svc.Deps{}))
	if err != nil {
		t.Fatal(err)
	}
	defer rolled.Close()
	if rolled.State("input.resource_packs") != router.Rust {
		t.Fatalf("rollback route = %s", rolled.State("input.resource_packs"))
	}
	raw, err := rolled.Call(context.Background(), "input.resource_packs", []byte(`{"state_root":"relative"}`))
	if err != nil || string(raw) != `{"ok":true,"value":{"phase2_owner":"rust"}}` {
		t.Fatalf("Rust rollback = %s, err=%v", raw, err)
	}
}

func containsRouteError(raw []byte, method string) bool {
	return string(raw) == `{"detail":"state_root must be an absolute directory","error":"dispatch_invalid_params","method":"`+method+`","ok":false}`
}
