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

func TestSnapshotRestoreRouteUsesGoAndCanRollBack(t *testing.T) {
	methodCore := wire.New(wire.Options{})
	defer methodCore.Close()
	svc.Register(methodCore, &svc.Deps{})
	method, ok := methodCore.Lookup("snapshot_restore")
	if !ok {
		t.Fatal("snapshot_restore is not registered")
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
	if selected.State("snapshot_restore") != router.Go {
		t.Fatalf("default route = %s", selected.State("snapshot_restore"))
	}
	params := []byte(`{"request":{},"path":"/synthetic/snapshot.ndjson"}`)
	raw, err := selected.Call(context.Background(), "snapshot_restore", params)
	if err != nil || string(raw) != `{"error":"account_invalid","ok":false}` {
		t.Fatalf("Go route raw=%s err=%v", raw, err)
	}
	t.Setenv(router.EnvRoute, "snapshot_restore=rust")
	rolled, err := router.New(fallback, svc.RouterOptions(&svc.Deps{}))
	if err != nil {
		t.Fatal(err)
	}
	defer rolled.Close()
	if rolled.State("snapshot_restore") != router.Rust {
		t.Fatalf("rollback route = %s", rolled.State("snapshot_restore"))
	}
	raw, err = rolled.Call(context.Background(), "snapshot_restore", params)
	if err != nil || string(raw) != `{"ok":true,"value":{"phase2_owner":"rust"}}` {
		t.Fatalf("Rust route raw=%s err=%v", raw, err)
	}
}
