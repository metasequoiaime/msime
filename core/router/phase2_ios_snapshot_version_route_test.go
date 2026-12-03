//go:build ios

package router_test

import (
	"context"
	"encoding/json"
	"testing"

	"msime/core/router"
	"msime/core/svc"
	"msime/core/wire"
)

func TestIOSSnapshotVersionRouteUsesGoAndCanRollBack(t *testing.T) {
	fallback := wire.New(wire.Options{Platform: "ios"})
	defer fallback.Close()
	svc.Register(fallback, &svc.Deps{})
	method, ok := fallback.Lookup("snapshot_version")
	if !ok {
		t.Fatal("method is not registered in fallback")
	}
	fallback.Handle(method, func(context.Context, json.RawMessage) (any, error) {
		return map[string]string{"phase2_owner": "rust"}, nil
	})
	params := []byte(`{}`)
	t.Setenv(router.EnvRoute, "")
	selected, err := router.New(fallback, svc.RouterOptions(&svc.Deps{}))
	if err != nil {
		t.Fatal(err)
	}
	defer selected.Close()
	if selected.State("snapshot_version") != router.Go {
		t.Fatalf("default route = %s", selected.State("snapshot_version"))
	}
	raw, err := selected.Call(context.Background(), "snapshot_version", params)
	if err != nil || string(raw) != `{"error":"snapshot version unavailable","ok":false}` {
		t.Fatalf("Go response = %s, err=%v", raw, err)
	}
	t.Setenv(router.EnvRoute, "snapshot_version=rust")
	rolled, err := router.New(fallback, svc.RouterOptions(&svc.Deps{}))
	if err != nil {
		t.Fatal(err)
	}
	defer rolled.Close()
	if rolled.State("snapshot_version") != router.Rust {
		t.Fatalf("rollback route = %s", rolled.State("snapshot_version"))
	}
	raw, err = rolled.Call(context.Background(), "snapshot_version", params)
	if err != nil || string(raw) != `{"ok":true,"value":{"phase2_owner":"rust"}}` {
		t.Fatalf("Rust rollback = %s, err=%v", raw, err)
	}
}
