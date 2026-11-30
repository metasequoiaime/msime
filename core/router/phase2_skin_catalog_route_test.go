package router_test

import (
	"context"
	"encoding/json"
	"testing"

	"msime/core/router"
	"msime/core/svc"
	"msime/core/wire"
)

func TestSkinCatalogCanRollBackToRust(t *testing.T) {
	fallback := wire.New(wire.Options{Platform: "linux"})
	defer fallback.Close()
	svc.Register(fallback, &svc.Deps{})
	method, ok := fallback.Lookup("skin_catalog")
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
	if selected.State("skin_catalog") != router.Go {
		t.Fatalf("default route = %s", selected.State("skin_catalog"))
	}
	t.Setenv(router.EnvRoute, "skin_catalog=rust")
	rolled, err := router.New(fallback, svc.RouterOptions(&svc.Deps{}))
	if err != nil {
		t.Fatal(err)
	}
	defer rolled.Close()
	if rolled.State("skin_catalog") != router.Rust {
		t.Fatalf("rollback route = %s", rolled.State("skin_catalog"))
	}
	raw, err := rolled.Call(context.Background(), "skin_catalog", []byte(`"/synthetic"`))
	if err != nil || string(raw) != `{"ok":true,"value":{"phase2_owner":"rust"}}` {
		t.Fatalf("Rust rollback = %s, err=%v", raw, err)
	}
}
