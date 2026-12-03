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

func TestIOSResourcePackInstallRouteUsesGoAndCanRollBack(t *testing.T) {
	methodCore := wire.New(wire.Options{})
	defer methodCore.Close()
	svc.Register(methodCore, &svc.Deps{})
	method, ok := methodCore.Lookup("resource_pack_install")
	if !ok {
		t.Fatal("resource_pack_install is not registered")
	}
	fallback := wire.New(wire.Options{Platform: "ios"})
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
	if selected.State("resource_pack_install") != router.Go {
		t.Fatalf("default route = %s", selected.State("resource_pack_install"))
	}
	raw, err := selected.Call(context.Background(), "job.start", []byte(`{"method":"resource_pack_install","params":{"state_root":"relative","pack":"wubi"}}`))
	if err != nil || !json.Valid(raw) {
		t.Fatalf("Go job start = %s, err=%v", raw, err)
	}
	if string(raw) == `{"ok":true,"value":{"phase2_owner":"rust"}}` {
		t.Fatalf("job start unexpectedly used Rust: %s", raw)
	}

	t.Setenv(router.EnvRoute, "resource_pack_install=rust")
	rolled, err := router.New(fallback, svc.RouterOptions(&svc.Deps{}))
	if err != nil {
		t.Fatal(err)
	}
	defer rolled.Close()
	if rolled.State("resource_pack_install") != router.Rust {
		t.Fatalf("rollback route = %s", rolled.State("resource_pack_install"))
	}
}
