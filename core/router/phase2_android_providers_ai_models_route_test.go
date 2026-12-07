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

func TestAndroidProvidersAIModelsRouteUsesGoAndCanRollBack(t *testing.T) {
	methodCore := wire.New(wire.Options{})
	defer methodCore.Close()
	deps := &svc.Deps{}
	svc.Register(methodCore, deps)
	method, ok := methodCore.Lookup("providers.ai_models")
	if !ok {
		t.Fatal("providers.ai_models is not registered")
	}
	fallback := wire.New(wire.Options{Platform: "android"})
	defer fallback.Close()
	fallback.Handle(method, func(context.Context, json.RawMessage) (any, error) {
		return map[string]string{"phase2_owner": "rust"}, nil
	})
	params := []byte(`["openai","http://public.example.test/v1/models",null,null]`)
	t.Setenv(router.EnvRoute, "")
	selected, err := router.New(fallback, svc.RouterOptions(deps))
	if err != nil {
		t.Fatal(err)
	}
	defer selected.Close()
	if selected.State("providers.ai_models") != router.Go {
		t.Fatalf("default route = %s", selected.State("providers.ai_models"))
	}
	raw, err := selected.Call(context.Background(), "providers.ai_models", params)
	if err == nil || string(raw) == `{"ok":true,"value":{"phase2_owner":"rust"}}` {
		t.Fatalf("Go response = %s, err=%v", raw, err)
	}
	t.Setenv(router.EnvRoute, "providers.ai_models=rust")
	rolled, err := router.New(fallback, svc.RouterOptions(deps))
	if err != nil {
		t.Fatal(err)
	}
	defer rolled.Close()
	if rolled.State("providers.ai_models") != router.Rust {
		t.Fatalf("rollback route = %s", rolled.State("providers.ai_models"))
	}
	raw, err = rolled.Call(context.Background(), "providers.ai_models", params)
	if err != nil || string(raw) != `{"ok":true,"value":{"phase2_owner":"rust"}}` {
		t.Fatalf("Rust rollback = %s, err=%v", raw, err)
	}
}
