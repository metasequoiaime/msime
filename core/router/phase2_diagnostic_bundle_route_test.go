package router_test

import (
	"context"
	"encoding/json"
	"testing"

	"msime/core/router"
	"msime/core/svc"
	"msime/core/wire"
)

func TestDiagnosticBundleUsesGoAndCanRollBack(t *testing.T) {
	fallback := wire.New(wire.Options{Platform: "linux"})
	defer fallback.Close()
	svc.Register(fallback, &svc.Deps{})
	method, ok := fallback.Lookup("diagnostic_bundle")
	if !ok {
		t.Fatal("method is not registered in fallback")
	}
	fallback.Handle(method, func(context.Context, json.RawMessage) (any, error) {
		return map[string]string{"phase2_owner": "rust"}, nil
	})

	selected, err := router.New(fallback, svc.RouterOptions(&svc.Deps{}))
	if err != nil {
		t.Fatal(err)
	}
	defer selected.Close()
	if selected.State("diagnostic_bundle") != router.Go {
		t.Fatalf("default route = %s", selected.State("diagnostic_bundle"))
	}
	raw, err := selected.Call(context.Background(), "diagnostic_bundle", []byte(`{"state_root":"relative"}`))
	if err != nil || string(raw) != `{"error":"diagnostics_invalid","ok":false}` {
		t.Fatalf("Go route = %s, err=%v", raw, err)
	}

	t.Setenv(router.EnvRoute, "diagnostic_bundle=rust")
	rolled, err := router.New(fallback, svc.RouterOptions(&svc.Deps{}))
	if err != nil {
		t.Fatal(err)
	}
	defer rolled.Close()
	if rolled.State("diagnostic_bundle") != router.Rust {
		t.Fatalf("rollback route = %s", rolled.State("diagnostic_bundle"))
	}
	raw, err = rolled.Call(context.Background(), "diagnostic_bundle", []byte(`{"state_root":"relative"}`))
	if err != nil || string(raw) != `{"ok":true,"value":{"phase2_owner":"rust"}}` {
		t.Fatalf("Rust rollback = %s, err=%v", raw, err)
	}
}
