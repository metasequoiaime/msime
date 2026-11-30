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

func TestAIEndpointCheckRouteUsesGoAndCanRollBack(t *testing.T) {
	if runtime.GOOS != "darwin" && runtime.GOOS != "linux" && runtime.GOOS != "windows" {
		t.Skip("desktop route test")
	}
	methodCore := wire.New(wire.Options{})
	defer methodCore.Close()
	svc.Register(methodCore, &svc.Deps{})
	method, ok := methodCore.Lookup("ai_endpoint_check")
	if !ok {
		t.Fatal("ai_endpoint_check is not registered")
	}
	fallback := wire.New(wire.Options{Platform: runtime.GOOS})
	defer fallback.Close()
	fallback.Handle(method, func(context.Context, json.RawMessage) (any, error) {
		return map[string]string{"phase2_owner": "rust"}, nil
	})
	t.Setenv(router.EnvRoute, "")
	selected, err := router.New(fallback, svc.RouterOptions(&svc.Deps{}))
	if err != nil {
		t.Fatal(err)
	}
	defer selected.Close()
	if selected.State("ai_endpoint_check") != router.Go {
		t.Fatalf("default route = %s", selected.State("ai_endpoint_check"))
	}
	raw, err := selected.Call(context.Background(), "ai_endpoint_check", []byte(`"https://api.example.test/v1"`))
	if err != nil || !json.Valid(raw) || string(raw) == `{"ok":true,"value":{"phase2_owner":"rust"}}` {
		t.Fatalf("Go response = %s, err=%v", raw, err)
	}
	t.Setenv(router.EnvRoute, "ai_endpoint_check=rust")
	rolled, err := router.New(fallback, svc.RouterOptions(&svc.Deps{}))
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
