package router_test

import (
	"context"
	"encoding/json"
	"testing"

	"msime/core/router"
	"msime/core/svc"
	"msime/core/wire"
)

func TestSkinPackageCanRollBackToRust(t *testing.T) {
	fallback := wire.New(wire.Options{Platform: "linux"})
	defer fallback.Close()
	svc.Register(fallback, &svc.Deps{})
	method, ok := fallback.Lookup("skin_package")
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
	if selected.State("skin_package") != router.Go {
		t.Fatalf("default route = %s", selected.State("skin_package"))
	}
	t.Setenv(router.EnvRoute, "skin_package=rust")
	rolled, err := router.New(fallback, svc.RouterOptions(&svc.Deps{}))
	if err != nil {
		t.Fatal(err)
	}
	defer rolled.Close()
	if rolled.State("skin_package") != router.Rust {
		t.Fatalf("rollback route = %s", rolled.State("skin_package"))
	}
	raw, err := rolled.Call(context.Background(), "skin_package", []byte(`{"directory":"/synthetic","id":"basic"}`))
	if err != nil || string(raw) != `{"ok":true,"value":{"phase2_owner":"rust"}}` {
		t.Fatalf("Rust rollback = %s, err=%v", raw, err)
	}
}
