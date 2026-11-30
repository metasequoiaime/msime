//go:build darwin || (linux && !android) || windows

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

func TestAiSkinPlanRouteUsesGoAndCanRollBack(t *testing.T) {
	methodCore := wire.New(wire.Options{})
	defer methodCore.Close()
	svc.Register(methodCore, &svc.Deps{})
	method, ok := methodCore.Lookup("ai_skin_plan")
	if !ok {
		t.Fatal("ai_skin_plan is not registered")
	}
	fallback := wire.New(wire.Options{Platform: runtime.GOOS})
	defer fallback.Close()
	fallback.Handle(method, func(context.Context, json.RawMessage) (any, error) {
		return map[string]string{"phase2_owner": "rust"}, nil
	})
	params := []byte(`{"operation":"compose","prompt":"","model":"fast"}`)
	t.Setenv(router.EnvRoute, "")
	selected, err := router.New(fallback, svc.RouterOptions(&svc.Deps{}))
	if err != nil {
		t.Fatal(err)
	}
	defer selected.Close()
	if selected.State("ai_skin_plan") != router.Go {
		t.Fatalf("default route = %s", selected.State("ai_skin_plan"))
	}
	raw, err := selected.Call(context.Background(), "ai_skin_plan", params)
	if err != nil || string(raw) != `{"error":"ai_skin_invalid","ok":false}` {
		t.Fatalf("Go response = %s, err=%v", raw, err)
	}
	t.Setenv(router.EnvRoute, "ai_skin_plan=rust")
	rolled, err := router.New(fallback, svc.RouterOptions(&svc.Deps{}))
	if err != nil {
		t.Fatal(err)
	}
	defer rolled.Close()
	if rolled.State("ai_skin_plan") != router.Rust {
		t.Fatalf("rollback route = %s", rolled.State("ai_skin_plan"))
	}
	raw, err = rolled.Call(context.Background(), "ai_skin_plan", params)
	if err != nil || string(raw) != `{"ok":true,"value":{"phase2_owner":"rust"}}` {
		t.Fatalf("Rust rollback = %s, err=%v", raw, err)
	}
}
