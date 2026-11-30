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

func TestLanguageCycleRouteUsesGoAndCanRollBack(t *testing.T) {
	methodCore := wire.New(wire.Options{})
	defer methodCore.Close()
	svc.Register(methodCore, &svc.Deps{})
	method, ok := methodCore.Lookup("language_cycle")
	if !ok {
		t.Fatal("language_cycle is not registered")
	}
	fallback := wire.New(wire.Options{Platform: runtime.GOOS})
	defer fallback.Close()
	fallback.Handle(method, func(context.Context, json.RawMessage) (any, error) {
		return map[string]string{"phase2_owner": "rust"}, nil
	})
	params := []byte(`{"enabled":true,"mode":3,"scheme":0,"last_chinese_scheme":-1,"has_composition":false}`)
	t.Setenv(router.EnvRoute, "")
	selected, err := router.New(fallback, svc.RouterOptions(&svc.Deps{}))
	if err != nil {
		t.Fatal(err)
	}
	defer selected.Close()
	if selected.State("language_cycle") != router.Go {
		t.Fatalf("default route = %s", selected.State("language_cycle"))
	}
	raw, err := selected.Call(context.Background(), "language_cycle", params)
	if err != nil || string(raw) != `{"error":"invalid_language_cycle_mode","ok":false}` {
		t.Fatalf("Go response = %s, err=%v", raw, err)
	}
	t.Setenv(router.EnvRoute, "language_cycle=rust")
	rolled, err := router.New(fallback, svc.RouterOptions(&svc.Deps{}))
	if err != nil {
		t.Fatal(err)
	}
	defer rolled.Close()
	if rolled.State("language_cycle") != router.Rust {
		t.Fatalf("rollback route = %s", rolled.State("language_cycle"))
	}
	raw, err = rolled.Call(context.Background(), "language_cycle", params)
	if err != nil || string(raw) != `{"ok":true,"value":{"phase2_owner":"rust"}}` {
		t.Fatalf("Rust rollback = %s, err=%v", raw, err)
	}
}
