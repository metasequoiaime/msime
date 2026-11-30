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

func TestCommunitySkinInstallRouteUsesGoAndCanRollBack(t *testing.T) {
	methodCore := wire.New(wire.Options{})
	defer methodCore.Close()
	svc.Register(methodCore, &svc.Deps{})
	method, ok := methodCore.Lookup("community_skin_install")
	if !ok {
		t.Fatal("community_skin_install is not registered")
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
	if runtime.GOOS == "android" || runtime.GOOS == "darwin" || runtime.GOOS == "linux" || runtime.GOOS == "windows" {
		if selected.State("community_skin_install") != router.Go {
			t.Fatalf("default route = %s", selected.State("community_skin_install"))
		}
		raw, err := selected.Call(context.Background(), "community_skin_install", []byte(`{"directory":"/state","id":"bad"}`))
		if err != nil || string(raw) != `{"error":"community_invalid","ok":false}` {
			t.Fatalf("Go response = %s, err=%v", raw, err)
		}
	}
	t.Setenv(router.EnvRoute, "community_skin_install=rust")
	rolled, err := router.New(fallback, svc.RouterOptions(&svc.Deps{}))
	if err != nil {
		t.Fatal(err)
	}
	defer rolled.Close()
	if rolled.State("community_skin_install") != router.Rust {
		t.Fatalf("rollback route = %s", rolled.State("community_skin_install"))
	}
	raw, err := rolled.Call(context.Background(), "community_skin_install", []byte(`{"directory":"/state","id":"bad"}`))
	if err != nil || string(raw) != `{"ok":true,"value":{"phase2_owner":"rust"}}` {
		t.Fatalf("Rust rollback = %s, err=%v", raw, err)
	}
}
