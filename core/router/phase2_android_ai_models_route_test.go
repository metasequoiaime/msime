//go:build android

package router_test

import (
	"context"
	"encoding/json"
	"testing"

	"msime/core/router"
	"msime/core/svc"
	"msime/core/wire"
)

func TestAndroidAIModelsRouteUsesGoAndCanRollBack(t *testing.T) {
	methodCore := wire.New(wire.Options{})
	defer methodCore.Close()
	deps := &svc.Deps{}
	svc.Register(methodCore, deps)
	method, ok := methodCore.Lookup("ai_models")
	if !ok {
		t.Fatal("ai_models is not registered")
	}
	fallback := wire.New(wire.Options{Platform: "android"})
	defer fallback.Close()
	fallback.Handle(method, func(context.Context, json.RawMessage) (any, error) {
		return map[string]string{"phase2_owner": "rust"}, nil
	})
	params := []byte(`{"endpoint":"bad","token":""}`)
	t.Setenv(router.EnvRoute, "")
	selected, err := router.New(fallback, svc.RouterOptions(deps))
	if err != nil {
		t.Fatal(err)
	}
	defer selected.Close()
	if selected.State("ai_models") != router.Go {
		t.Fatalf("default route = %s", selected.State("ai_models"))
	}
	raw, err := selected.Call(context.Background(), "ai_models", params)
	if err != nil || string(raw) != `{"error":"ai_invalid","ok":false}` {
		t.Fatalf("Go response = %s, err=%v", raw, err)
	}
	t.Setenv(router.EnvRoute, "ai_models=rust")
	rolled, err := router.New(fallback, svc.RouterOptions(deps))
	if err != nil {
		t.Fatal(err)
	}
	defer rolled.Close()
	if rolled.State("ai_models") != router.Rust {
		t.Fatalf("rollback route = %s", rolled.State("ai_models"))
	}
	raw, err = rolled.Call(context.Background(), "ai_models", params)
	if err != nil || string(raw) != `{"ok":true,"value":{"phase2_owner":"rust"}}` {
		t.Fatalf("Rust rollback = %s, err=%v", raw, err)
	}
}
