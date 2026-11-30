//go:build android

package router_test

import (
	"context"
	"encoding/json"
	"testing"

	"msime/core/router"
	"msime/core/svc"
	"msime/core/wire"
)

func TestAndroidLayoutMigrationRouteUsesGoAndCanRollBack(t *testing.T) {
	methodCore := wire.New(wire.Options{})
	defer methodCore.Close()
	svc.Register(methodCore, &svc.Deps{})
	method, ok := methodCore.Lookup("migrate_android_key_layout")
	if !ok {
		t.Fatal("migrate_android_key_layout is not registered")
	}
	fallback := wire.New(wire.Options{Platform: "android"})
	defer fallback.Close()
	fallback.Handle(method, func(context.Context, json.RawMessage) (any, error) {
		return map[string]string{"phase2_owner": "rust"}, nil
	})
	request := []byte(`{"directory":"relative","revision":1,"long_space":true,"number_row":false}`)
	t.Setenv(router.EnvRoute, "")
	selected, err := router.New(fallback, svc.RouterOptions(&svc.Deps{}))
	if err != nil {
		t.Fatal(err)
	}
	defer selected.Close()
	if selected.State("migrate_android_key_layout") != router.Go {
		t.Fatalf("default route = %s", selected.State("migrate_android_key_layout"))
	}
	raw, err := selected.Call(context.Background(), "migrate_android_key_layout", request)
	if err != nil || string(raw) != `{"error":"preferences directory must be absolute","ok":false}` {
		t.Fatalf("Go response = %s, err=%v", raw, err)
	}
	t.Setenv(router.EnvRoute, "migrate_android_key_layout=rust")
	rolled, err := router.New(fallback, svc.RouterOptions(&svc.Deps{}))
	if err != nil {
		t.Fatal(err)
	}
	defer rolled.Close()
	if rolled.State("migrate_android_key_layout") != router.Rust {
		t.Fatalf("rollback route = %s", rolled.State("migrate_android_key_layout"))
	}
	raw, err = rolled.Call(context.Background(), "migrate_android_key_layout", request)
	if err != nil || string(raw) != `{"ok":true,"value":{"phase2_owner":"rust"}}` {
		t.Fatalf("Rust rollback = %s, err=%v", raw, err)
	}
}
