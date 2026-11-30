//go:build ios

package router_test

import (
	"bytes"
	"context"
	"encoding/json"
	"testing"

	"msime/core/router"
	"msime/core/svc"
	"msime/core/wire"
)

func TestIOSAccountSettingsRoutesUseGoAndCanRollBack(t *testing.T) {
	methods := []string{"account_ios_settings_export", "account_ios_settings_apply"}
	methodCore := wire.New(wire.Options{})
	defer methodCore.Close()
	svc.Register(methodCore, &svc.Deps{})
	fallback := wire.New(wire.Options{Platform: "ios"})
	defer fallback.Close()
	for _, name := range methods {
		method, ok := methodCore.Lookup(name)
		if !ok {
			t.Fatal(name, "is not registered")
		}
		fallback.Handle(method, func(context.Context, json.RawMessage) (any, error) {
			return map[string]string{"phase2_owner": "rust"}, nil
		})
	}
	t.Setenv(router.EnvRoute, "")
	selected, err := router.New(fallback, svc.RouterOptions(&svc.Deps{}))
	if err != nil {
		t.Fatal(err)
	}
	defer selected.Close()
	for _, name := range methods {
		if selected.State(name) != router.Go {
			t.Fatalf("%s route = %s", name, selected.State(name))
		}
		raw, err := selected.Call(context.Background(), name, []byte(`{}`))
		if err != nil || bytes.Contains(raw, []byte(`phase2_owner`)) {
			t.Fatalf("%s Go response = %s, err=%v", name, raw, err)
		}
	}
	t.Setenv(router.EnvRoute, "account_ios_settings_export=rust")
	rolled, err := router.New(fallback, svc.RouterOptions(&svc.Deps{}))
	if err != nil {
		t.Fatal(err)
	}
	defer rolled.Close()
	if rolled.State("account_ios_settings_export") != router.Rust || rolled.State("account_ios_settings_apply") != router.Go {
		t.Fatalf("rollback changed routes: export=%s apply=%s", rolled.State("account_ios_settings_export"), rolled.State("account_ios_settings_apply"))
	}
	raw, err := rolled.Call(context.Background(), "account_ios_settings_export", []byte(`{}`))
	if err != nil || string(raw) != `{"ok":true,"value":{"phase2_owner":"rust"}}` {
		t.Fatalf("Rust rollback = %s, err=%v", raw, err)
	}
}
