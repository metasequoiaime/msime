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

func TestAndroidImportSettingsRouteUsesGoAndCanRollBack(t *testing.T) {
	methodCore := wire.New(wire.Options{})
	defer methodCore.Close()
	svc.Register(methodCore, &svc.Deps{})
	method, ok := methodCore.Lookup("import_settings")
	if !ok {
		t.Fatal("import_settings is not registered")
	}
	fallback := wire.New(wire.Options{Platform: "android"})
	defer fallback.Close()
	fallback.Handle(method, func(context.Context, json.RawMessage) (any, error) {
		return map[string]string{"phase2_owner": "rust"}, nil
	})
	params := []byte(`{"directory":"relative","expected_revision":0,"document":"{}"}`)
	t.Setenv(router.EnvRoute, "")
	selected, err := router.New(fallback, svc.RouterOptions(&svc.Deps{}))
	if err != nil {
		t.Fatal(err)
	}
	defer selected.Close()
	if selected.State("import_settings") != router.Go {
		t.Fatalf("default route = %s", selected.State("import_settings"))
	}
	raw, err := selected.Call(context.Background(), "import_settings", params)
	if err != nil || string(raw) != `{"error":"preferences directory must be absolute","ok":false}` {
		t.Fatalf("Go response = %s, err=%v", raw, err)
	}

	t.Setenv(router.EnvRoute, "import_settings=rust")
	rolled, err := router.New(fallback, svc.RouterOptions(&svc.Deps{}))
	if err != nil {
		t.Fatal(err)
	}
	defer rolled.Close()
	if rolled.State("import_settings") != router.Rust {
		t.Fatalf("rollback route = %s", rolled.State("import_settings"))
	}
	raw, err = rolled.Call(context.Background(), "import_settings", params)
	if err != nil || string(raw) != `{"ok":true,"value":{"phase2_owner":"rust"}}` {
		t.Fatalf("Rust rollback = %s, err=%v", raw, err)
	}
}
