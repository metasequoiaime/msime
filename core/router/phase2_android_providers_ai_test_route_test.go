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

func TestAndroidProvidersAITestRouteUsesGoAndCanRollBack(t *testing.T) {
	methodCore := wire.New(wire.Options{})
	defer methodCore.Close()
	deps := &svc.Deps{}
	svc.Register(methodCore, deps)
	method, ok := methodCore.Lookup("providers.ai_test")
	if !ok {
		t.Fatal("providers.ai_test is not registered")
	}
	fallback := wire.New(wire.Options{Platform: "android"})
	defer fallback.Close()
	fallback.Handle(method, func(context.Context, json.RawMessage) (any, error) {
		return map[string]string{"phase2_owner": "rust"}, nil
	})
	params := []byte(`["openai","http://public.example.test/v1/chat/completions","synthetic","","","synthetic",null,null]`)
	t.Setenv(router.EnvRoute, "")
	selected, err := router.New(fallback, svc.RouterOptions(deps))
	if err != nil {
		t.Fatal(err)
	}
	defer selected.Close()
	if selected.State("providers.ai_test") != router.Go {
		t.Fatalf("default route = %s", selected.State("providers.ai_test"))
	}
	raw, err := selected.Call(context.Background(), "providers.ai_test", params)
	if err == nil || string(raw) == `{"ok":true,"value":{"phase2_owner":"rust"}}` {
		t.Fatalf("Go response = %s, err=%v", raw, err)
	}
	t.Setenv(router.EnvRoute, "providers.ai_test=rust")
	rolled, err := router.New(fallback, svc.RouterOptions(deps))
	if err != nil {
		t.Fatal(err)
	}
	defer rolled.Close()
	if rolled.State("providers.ai_test") != router.Rust {
		t.Fatalf("rollback route = %s", rolled.State("providers.ai_test"))
	}
	raw, err = rolled.Call(context.Background(), "providers.ai_test", params)
	if err != nil || string(raw) != `{"ok":true,"value":{"phase2_owner":"rust"}}` {
		t.Fatalf("Rust rollback = %s, err=%v", raw, err)
	}
}
