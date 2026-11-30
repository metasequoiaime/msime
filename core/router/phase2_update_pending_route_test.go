//go:build linux && !android

package router_test

import (
	"context"
	"encoding/json"
	"testing"

	"msime/core/router"
	"msime/core/svc"
	"msime/core/wire"
)

func TestUpdatePendingRouteUsesGoAndCanRollBack(t *testing.T) {
	methodCore := wire.New(wire.Options{})
	defer methodCore.Close()
	svc.Register(methodCore, &svc.Deps{})
	method, ok := methodCore.Lookup("update_pending")
	if !ok {
		t.Fatal("update_pending is not registered")
	}
	fallback := wire.New(wire.Options{Platform: "linux"})
	defer fallback.Close()
	fallback.Handle(method, func(context.Context, json.RawMessage) (any, error) {
		return map[string]string{"phase2_owner": "rust"}, nil
	})
	request := []byte(`{"directory":"/missing/synthetic","platform":"linux","current_version":"1.2.3"}`)
	t.Setenv(router.EnvRoute, "")
	selected, err := router.New(fallback, svc.RouterOptions(&svc.Deps{}))
	if err != nil {
		t.Fatal(err)
	}
	defer selected.Close()
	if selected.State("update_pending") != router.Go {
		t.Fatalf("default route = %s", selected.State("update_pending"))
	}
	raw, err := selected.Call(context.Background(), "update_pending", request)
	if err != nil || string(raw) != `{"ok":true,"value":null}` {
		t.Fatalf("Go response = %s, err=%v", raw, err)
	}
	t.Setenv(router.EnvRoute, "update_pending=rust")
	rolled, err := router.New(fallback, svc.RouterOptions(&svc.Deps{}))
	if err != nil {
		t.Fatal(err)
	}
	defer rolled.Close()
	if rolled.State("update_pending") != router.Rust {
		t.Fatalf("rollback route = %s", rolled.State("update_pending"))
	}
	raw, err = rolled.Call(context.Background(), "update_pending", request)
	if err != nil || string(raw) != `{"ok":true,"value":{"phase2_owner":"rust"}}` {
		t.Fatalf("Rust rollback = %s, err=%v", raw, err)
	}
}
