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

func TestDebugEchoRouteUsesGoAndCanRollBack(t *testing.T) {
	methodCore := wire.New(wire.Options{})
	defer methodCore.Close()
	svc.Register(methodCore, &svc.Deps{})
	method, ok := methodCore.Lookup("debug.echo")
	if !ok {
		t.Fatal("debug.echo is not registered")
	}
	fallback := wire.New(wire.Options{Platform: runtime.GOOS})
	defer fallback.Close()
	fallback.Handle(method, func(context.Context, json.RawMessage) (any, error) {
		return map[string]string{"phase2_owner": "rust"}, nil
	})
	selected, err := router.New(fallback, svc.RouterOptions(&svc.Deps{}))
	if err != nil {
		t.Fatal(err)
	}
	defer selected.Close()
	if selected.State("debug.echo") != router.Go {
		t.Fatalf("default route = %s", selected.State("debug.echo"))
	}
	raw, err := selected.Call(context.Background(), "debug.echo", []byte(`{"a":1}`))
	if err != nil || string(raw) != `{"ok":true,"value":{"a":1}}` {
		t.Fatalf("Go route raw=%s err=%v", raw, err)
	}
	t.Setenv(router.EnvRoute, "debug.echo=rust")
	rolled, err := router.New(fallback, svc.RouterOptions(&svc.Deps{}))
	if err != nil {
		t.Fatal(err)
	}
	defer rolled.Close()
	if rolled.State("debug.echo") != router.Rust {
		t.Fatalf("rollback route = %s", rolled.State("debug.echo"))
	}
	raw, err = rolled.Call(context.Background(), "debug.echo", []byte(`{"a":1}`))
	if err != nil || string(raw) != `{"ok":true,"value":{"phase2_owner":"rust"}}` {
		t.Fatalf("Rust route raw=%s err=%v", raw, err)
	}
}
