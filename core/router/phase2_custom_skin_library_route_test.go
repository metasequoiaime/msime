package router_test

import (
	"context"
	"encoding/json"
	"testing"

	"msime/core/router"
	"msime/core/svc"
	"msime/core/wire"
)

func TestCustomSkinLibraryUsesGoAndCanRollBack(t *testing.T) {
	fallback := wire.New(wire.Options{Platform: "linux"})
	defer fallback.Close()
	svc.Register(fallback, &svc.Deps{})
	method, ok := fallback.Lookup("custom_skin_library")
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
	if selected.State("custom_skin_library") != router.Go {
		t.Fatalf("default route = %s", selected.State("custom_skin_library"))
	}
	goResponse, err := selected.Call(context.Background(), "custom_skin_library", []byte(`{"directory":"`+t.TempDir()+`"}`))
	if err != nil || string(goResponse) != `{"ok":true,"value":[]}` {
		t.Fatalf("Go route = %s, err=%v", goResponse, err)
	}

	t.Setenv(router.EnvRoute, "custom_skin_library=rust")
	rolled, err := router.New(fallback, svc.RouterOptions(&svc.Deps{}))
	if err != nil {
		t.Fatal(err)
	}
	defer rolled.Close()
	if rolled.State("custom_skin_library") != router.Rust {
		t.Fatalf("rollback route = %s", rolled.State("custom_skin_library"))
	}
	raw, err := rolled.Call(context.Background(), "custom_skin_library", []byte(`{"directory":"/synthetic"}`))
	if err != nil || string(raw) != `{"ok":true,"value":{"phase2_owner":"rust"}}` {
		t.Fatalf("Rust rollback = %s, err=%v", raw, err)
	}
}
