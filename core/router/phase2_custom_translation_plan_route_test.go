//go:build darwin || (linux && !android) || windows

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

func TestCustomTranslationPlanRouteUsesGoAndCanRollBack(t *testing.T) {
	methodCore := wire.New(wire.Options{})
	defer methodCore.Close()
	svc.Register(methodCore, &svc.Deps{})
	method, ok := methodCore.Lookup("custom_translation_plan")
	if !ok {
		t.Fatal("custom_translation_plan is not registered")
	}
	fallback := wire.New(wire.Options{Platform: runtime.GOOS})
	defer fallback.Close()
	fallback.Handle(method, func(context.Context, json.RawMessage) (any, error) {
		return map[string]string{"phase2_owner": "rust"}, nil
	})
	params := []byte(`{"target_language":"zh","candidates":[]}`)
	t.Setenv(router.EnvRoute, "")
	selected, err := router.New(fallback, svc.RouterOptions(&svc.Deps{}))
	if err != nil {
		t.Fatal(err)
	}
	defer selected.Close()
	if selected.State("custom_translation_plan") != router.Go {
		t.Fatalf("default route = %s", selected.State("custom_translation_plan"))
	}
	raw, err := selected.Call(context.Background(), "custom_translation_plan", params)
	if err != nil || string(raw) != `{"error":"invalid translation plan parameters","ok":false}` {
		t.Fatalf("Go response = %s, err=%v", raw, err)
	}
	t.Setenv(router.EnvRoute, "custom_translation_plan=rust")
	rolled, err := router.New(fallback, svc.RouterOptions(&svc.Deps{}))
	if err != nil {
		t.Fatal(err)
	}
	defer rolled.Close()
	if rolled.State("custom_translation_plan") != router.Rust {
		t.Fatalf("rollback route = %s", rolled.State("custom_translation_plan"))
	}
	raw, err = rolled.Call(context.Background(), "custom_translation_plan", params)
	if err != nil || string(raw) != `{"ok":true,"value":{"phase2_owner":"rust"}}` {
		t.Fatalf("Rust rollback = %s, err=%v", raw, err)
	}
}
