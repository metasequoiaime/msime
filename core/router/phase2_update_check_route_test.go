//go:build linux && !android

package router_test

import (
	"context"
	"encoding/json"
	"testing"

	"msime/core/router"
	"msime/core/svc"
	"msime/core/wire"
)

func TestUpdateCheckRouteUsesGoAndCanRollBackBeforeNetwork(t *testing.T) {
	methodCore := wire.New(wire.Options{})
	defer methodCore.Close()
	svc.Register(methodCore, &svc.Deps{})
	method, ok := methodCore.Lookup("update_check")
	if !ok {
		t.Fatal("update_check is not registered")
	}
	fallback := wire.New(wire.Options{Platform: "linux"})
	defer fallback.Close()
	fallback.Handle(method, func(context.Context, json.RawMessage) (any, error) {
		return map[string]string{"phase2_owner": "rust"}, nil
	})
	request := []byte(`{"platform":"linux","current_version":"invalid"}`)
	t.Setenv(router.EnvRoute, "")
	selected, err := router.New(fallback, svc.RouterOptions(&svc.Deps{}))
	if err != nil {
		t.Fatal(err)
	}
	defer selected.Close()
	if selected.State("update_check") != router.Go {
		t.Fatalf("default route = %s", selected.State("update_check"))
	}
	raw, err := selected.Call(context.Background(), "update_check", request)
	if err != nil || string(raw) != `{"error":"update_check_invalid","ok":false}` {
		t.Fatalf("Go response = %s, err=%v", raw, err)
	}
	t.Setenv(router.EnvRoute, "update_check=rust")
	rolled, err := router.New(fallback, svc.RouterOptions(&svc.Deps{}))
	if err != nil {
		t.Fatal(err)
	}
	defer rolled.Close()
	if rolled.State("update_check") != router.Rust {
		t.Fatalf("rollback route = %s", rolled.State("update_check"))
	}
	raw, err = rolled.Call(context.Background(), "update_check", request)
	if err != nil || string(raw) != `{"ok":true,"value":{"phase2_owner":"rust"}}` {
		t.Fatalf("Rust rollback = %s, err=%v", raw, err)
	}
}
