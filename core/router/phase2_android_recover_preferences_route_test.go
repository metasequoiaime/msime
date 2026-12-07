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

func TestAndroidRecoverPreferencesRouteUsesGoAndCanRollBack(t *testing.T) {
	methodCore := wire.New(wire.Options{})
	defer methodCore.Close()
	svc.Register(methodCore, &svc.Deps{})
	method, ok := methodCore.Lookup("recover_preferences")
	if !ok {
		t.Fatal("recover_preferences is not registered")
	}
	fallback := wire.New(wire.Options{Platform: "android"})
	defer fallback.Close()
	fallback.Handle(method, func(context.Context, json.RawMessage) (any, error) {
		return map[string]string{"phase2_owner": "rust"}, nil
	})
	params := []byte(`"relative"`)
	t.Setenv(router.EnvRoute, "")
	selected, err := router.New(fallback, svc.RouterOptions(&svc.Deps{}))
	if err != nil {
		t.Fatal(err)
	}
	defer selected.Close()
	if selected.State("recover_preferences") != router.Go {
		t.Fatalf("default route = %s", selected.State("recover_preferences"))
	}
	raw, err := selected.Call(context.Background(), "recover_preferences", params)
	if err != nil || string(raw) != `{"error":"preferences directory must be absolute","ok":false}` {
		t.Fatalf("Go response = %s, err=%v", raw, err)
	}

	t.Setenv(router.EnvRoute, "recover_preferences=rust")
	rolled, err := router.New(fallback, svc.RouterOptions(&svc.Deps{}))
	if err != nil {
		t.Fatal(err)
	}
	defer rolled.Close()
	if rolled.State("recover_preferences") != router.Rust {
		t.Fatalf("rollback route = %s", rolled.State("recover_preferences"))
	}
	raw, err = rolled.Call(context.Background(), "recover_preferences", params)
	if err != nil || string(raw) != `{"ok":true,"value":{"phase2_owner":"rust"}}` {
		t.Fatalf("Rust rollback = %s, err=%v", raw, err)
	}
}
