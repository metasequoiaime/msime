//go:build ohos

package router_test

import (
	"context"
	"encoding/json"
	"testing"

	"msime/core/router"
	"msime/core/svc"
	"msime/core/wire"
)

func TestHarmonyCustomTranslationPlanRouteUsesGoAndCanRollBack(t *testing.T) {
	route := router.Generated()["custom_translation_plan"]
	if route.On("ohos") != router.Go || route.On("ios") != router.Rust {
		t.Fatalf("mobile routes = ohos:%s ios:%s", route.On("ohos"), route.On("ios"))
	}

	methodCore := wire.New(wire.Options{})
	defer methodCore.Close()
	svc.Register(methodCore, &svc.Deps{})
	method, ok := methodCore.Lookup("custom_translation_plan")
	if !ok {
		t.Fatal("custom_translation_plan is not registered")
	}
	newFallback := func() *wire.Core {
		fallback := wire.New(wire.Options{Platform: "ohos"})
		fallback.Handle(method, func(context.Context, json.RawMessage) (any, error) {
			return map[string]string{"phase2_owner": "rust"}, nil
		})
		return fallback
	}
	params := []byte(`{"target_language":"zh","candidates":[]}`)

	t.Setenv(router.EnvRoute, "")
	selected, err := router.New(newFallback(), svc.RouterOptions(&svc.Deps{}))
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
	rolled, err := router.New(newFallback(), svc.RouterOptions(&svc.Deps{}))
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
