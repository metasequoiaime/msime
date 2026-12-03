//go:build ios || ohos

package router_test

import (
	"context"
	"encoding/json"
	"testing"

	"msime/core/router"
	"msime/core/svc"
	"msime/core/wire"
)

func TestIOSAndHarmonyAIEndpointRouteUsesGoAndCanRollBack(t *testing.T) {
	for _, goos := range []string{"ios", "ohos"} {
		if router.Generated()["ai_endpoint_check"].On(goos) != router.Go {
			t.Fatalf("ai_endpoint_check on %s = %s", goos, router.Generated()["ai_endpoint_check"].On(goos))
		}
	}

	methodCore := wire.New(wire.Options{})
	defer methodCore.Close()
	svc.Register(methodCore, &svc.Deps{})
	method, ok := methodCore.Lookup("ai_endpoint_check")
	if !ok {
		t.Fatal("ai_endpoint_check is not registered")
	}
	newFallback := func() *wire.Core {
		fallback := wire.New(wire.Options{Platform: "mobile"})
		fallback.Handle(method, func(context.Context, json.RawMessage) (any, error) {
			return map[string]string{"phase2_owner": "rust"}, nil
		})
		return fallback
	}

	t.Setenv(router.EnvRoute, "")
	selected, err := router.New(newFallback(), svc.RouterOptions(&svc.Deps{}))
	if err != nil {
		t.Fatal(err)
	}
	defer selected.Close()
	if selected.State("ai_endpoint_check") != router.Go {
		t.Fatalf("default route = %s", selected.State("ai_endpoint_check"))
	}
	raw, err := selected.Call(context.Background(), "ai_endpoint_check", []byte(`"https://api.example.test/v1"`))
	if err != nil || string(raw) != `{"ok":true,"value":{"hint":"","origin":"https://api.example.test:443","problem":null}}` {
		t.Fatalf("Go response = %s, err=%v", raw, err)
	}

	t.Setenv(router.EnvRoute, "ai_endpoint_check=rust")
	rolled, err := router.New(newFallback(), svc.RouterOptions(&svc.Deps{}))
	if err != nil {
		t.Fatal(err)
	}
	defer rolled.Close()
	if rolled.State("ai_endpoint_check") != router.Rust {
		t.Fatalf("rollback route = %s", rolled.State("ai_endpoint_check"))
	}
	raw, err = rolled.Call(context.Background(), "ai_endpoint_check", []byte(`"https://api.example.test/v1"`))
	if err != nil || string(raw) != `{"ok":true,"value":{"phase2_owner":"rust"}}` {
		t.Fatalf("Rust rollback = %s, err=%v", raw, err)
	}
}
