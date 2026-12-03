//go:build darwin || (linux && !android) || windows || ios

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

func TestDoubaoAuthHeadersRouteUsesGoAndCanRollBack(t *testing.T) {
	methodCore := wire.New(wire.Options{})
	defer methodCore.Close()
	svc.Register(methodCore, &svc.Deps{})
	method, ok := methodCore.Lookup("doubao_auth_headers")
	if !ok {
		t.Fatal("doubao_auth_headers is not registered")
	}
	fallback := wire.New(wire.Options{Platform: runtime.GOOS})
	defer fallback.Close()
	fallback.Handle(method, func(context.Context, json.RawMessage) (any, error) {
		return map[string]string{"phase2_owner": "rust"}, nil
	})
	params := []byte(`{"auth_mode":"api_key","token":"密钥","resource_id":"fixture-resource"}`)
	t.Setenv(router.EnvRoute, "")
	selected, err := router.New(fallback, svc.RouterOptions(&svc.Deps{}))
	if err != nil {
		t.Fatal(err)
	}
	defer selected.Close()
	if selected.State("doubao_auth_headers") != router.Go {
		t.Fatalf("default route = %s", selected.State("doubao_auth_headers"))
	}
	raw, err := selected.Call(context.Background(), "doubao_auth_headers", params)
	if err != nil || string(raw) != `{"error":"invalid Doubao authentication configuration","ok":false}` {
		t.Fatalf("Go response = %s, err=%v", raw, err)
	}
	t.Setenv(router.EnvRoute, "doubao_auth_headers=rust")
	rolled, err := router.New(fallback, svc.RouterOptions(&svc.Deps{}))
	if err != nil {
		t.Fatal(err)
	}
	defer rolled.Close()
	if rolled.State("doubao_auth_headers") != router.Rust {
		t.Fatalf("rollback route = %s", rolled.State("doubao_auth_headers"))
	}
	raw, err = rolled.Call(context.Background(), "doubao_auth_headers", params)
	if err != nil || string(raw) != `{"ok":true,"value":{"phase2_owner":"rust"}}` {
		t.Fatalf("Rust rollback = %s, err=%v", raw, err)
	}
}
