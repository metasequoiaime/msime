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

func TestNoticesRouteUsesGoAndCanRollBack(t *testing.T) {
	methodCore := wire.New(wire.Options{})
	defer methodCore.Close()
	svc.Register(methodCore, &svc.Deps{})
	method, ok := methodCore.Lookup("notices")
	if !ok {
		t.Fatal("notices is not registered")
	}
	fallback := wire.New(wire.Options{Platform: runtime.GOOS})
	defer fallback.Close()
	fallback.Handle(method, func(context.Context, json.RawMessage) (any, error) {
		return map[string]string{"phase2_owner": "rust"}, nil
	})
	params := []byte(`{"directory":"relative","platform":"windows"}`)
	t.Setenv(router.EnvRoute, "")
	selected, err := router.New(fallback, svc.RouterOptions(&svc.Deps{}))
	if err != nil {
		t.Fatal(err)
	}
	defer selected.Close()
	if selected.State("notices") != router.Go {
		t.Fatalf("default route = %s", selected.State("notices"))
	}
	raw, err := selected.Call(context.Background(), "notices", params)
	if err != nil || string(raw) != `{"error":"invalid notice input","ok":false}` {
		t.Fatalf("Go response = %s, err=%v", raw, err)
	}
	t.Setenv(router.EnvRoute, "notices=rust")
	rolled, err := router.New(fallback, svc.RouterOptions(&svc.Deps{}))
	if err != nil {
		t.Fatal(err)
	}
	defer rolled.Close()
	if rolled.State("notices") != router.Rust {
		t.Fatalf("rollback route = %s", rolled.State("notices"))
	}
	raw, err = rolled.Call(context.Background(), "notices", params)
	if err != nil || string(raw) != `{"ok":true,"value":{"phase2_owner":"rust"}}` {
		t.Fatalf("Rust rollback = %s, err=%v", raw, err)
	}
}
