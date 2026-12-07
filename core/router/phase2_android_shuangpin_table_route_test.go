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

func TestAndroidShuangpinTableRoutesUseGoAndCanRollBack(t *testing.T) {
	methodCore := wire.New(wire.Options{})
	defer methodCore.Close()
	svc.Register(methodCore, &svc.Deps{})
	builtin, ok := methodCore.Lookup("settings.builtin_shuangpin_table")
	if !ok {
		t.Fatal("settings.builtin_shuangpin_table is not registered")
	}
	validate, ok := methodCore.Lookup("settings.validate_shuangpin_custom_profile")
	if !ok {
		t.Fatal("settings.validate_shuangpin_custom_profile is not registered")
	}
	fallback := wire.New(wire.Options{Platform: "android"})
	defer fallback.Close()
	fallback.Handle(builtin, func(context.Context, json.RawMessage) (any, error) {
		return map[string]string{"phase2_owner": "rust"}, nil
	})
	fallback.Handle(validate, func(context.Context, json.RawMessage) (any, error) {
		return map[string]string{"phase2_owner": "rust"}, nil
	})
	params := []byte(`{"name":"xiaohe"}`)
	t.Setenv(router.EnvRoute, "")
	selected, err := router.New(fallback, svc.RouterOptions(&svc.Deps{}))
	if err != nil {
		t.Fatal(err)
	}
	defer selected.Close()
	for _, method := range []string{"settings.builtin_shuangpin_table", "settings.validate_shuangpin_custom_profile"} {
		if selected.State(method) != router.Go {
			t.Fatalf("%s default route = %s", method, selected.State(method))
		}
	}
	raw, err := selected.Call(context.Background(), "settings.builtin_shuangpin_table", params)
	if err != nil || string(raw) == `{"error":"dispatch_unavailable","ok":false}` {
		t.Fatalf("Go response = %s, err=%v", raw, err)
	}
	t.Setenv(router.EnvRoute, "settings.builtin_shuangpin_table=rust,settings.validate_shuangpin_custom_profile=rust")
	rolled, err := router.New(fallback, svc.RouterOptions(&svc.Deps{}))
	if err != nil {
		t.Fatal(err)
	}
	defer rolled.Close()
	for _, method := range []string{"settings.builtin_shuangpin_table", "settings.validate_shuangpin_custom_profile"} {
		if rolled.State(method) != router.Rust {
			t.Fatalf("%s rollback route = %s", method, rolled.State(method))
		}
	}
	raw, err = rolled.Call(context.Background(), "settings.builtin_shuangpin_table", params)
	if err != nil || string(raw) != `{"ok":true,"value":{"phase2_owner":"rust"}}` {
		t.Fatalf("Rust rollback = %s, err=%v", raw, err)
	}
}
