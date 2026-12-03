//go:build ios || ohos

package router_test

import (
	"bytes"
	"context"
	"encoding/json"
	"testing"

	"msime/core/router"
	"msime/core/svc"
	"msime/core/wire"
)

func TestMobileWorldClockRouteUsesGoAndCanRollBack(t *testing.T) {
	methodCore := wire.New(wire.Options{})
	defer methodCore.Close()
	svc.Register(methodCore, &svc.Deps{})
	method, ok := methodCore.Lookup("world_clock")
	if !ok {
		t.Fatal("world_clock is not registered")
	}
	fallback := wire.New(wire.Options{Platform: "mobile"})
	defer fallback.Close()
	fallback.Handle(method, func(context.Context, json.RawMessage) (any, error) {
		return map[string]string{"phase2_owner": "rust"}, nil
	})
	params := []byte(`{"operation":"catalog"}`)
	t.Setenv(router.EnvRoute, "")
	selected, err := router.New(fallback, svc.RouterOptions(&svc.Deps{}))
	if err != nil {
		t.Fatal(err)
	}
	defer selected.Close()
	if selected.State("world_clock") != router.Go {
		t.Fatalf("default route = %s", selected.State("world_clock"))
	}
	raw, err := selected.Call(context.Background(), "world_clock", params)
	if err != nil || !json.Valid(raw) || bytes.Contains(raw, []byte(`"phase2_owner"`)) {
		t.Fatalf("Go response = %s, err=%v", raw, err)
	}
	t.Setenv(router.EnvRoute, "world_clock=rust")
	rolled, err := router.New(fallback, svc.RouterOptions(&svc.Deps{}))
	if err != nil {
		t.Fatal(err)
	}
	defer rolled.Close()
	raw, err = rolled.Call(context.Background(), "world_clock", params)
	if err != nil || string(raw) != `{"ok":true,"value":{"phase2_owner":"rust"}}` {
		t.Fatalf("Rust rollback = %s, err=%v", raw, err)
	}
}
