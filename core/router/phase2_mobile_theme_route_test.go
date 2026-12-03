//go:build ios || ohos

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

func TestMobileThemeRoutesUseGoAndCanRollBack(t *testing.T) {
	methods := map[string]string{
		"theme_catalog":     `null`,
		"app_theme_catalog": `null`,
		"resolve_app_theme": `{"app_theme":"siji","month":10,"dark":true}`,
		"resolve_theme":     `{"global_theme":"ink","dark":true,"layout":"horizontal"}`,
	}
	methodCore := wire.New(wire.Options{})
	defer methodCore.Close()
	svc.Register(methodCore, &svc.Deps{})
	fallback := wire.New(wire.Options{Platform: "mobile"})
	defer fallback.Close()
	for name := range methods {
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
	for name, params := range methods {
		if selected.State(name) != router.Go {
			t.Fatalf("%s default route = %s", name, selected.State(name))
		}
		raw, err := selected.Call(context.Background(), name, []byte(params))
		if err != nil || !json.Valid(raw) || bytes.Contains(raw, []byte(`"phase2_owner"`)) {
			t.Fatalf("%s Go response = %s, err=%v", name, raw, err)
		}
	}

	t.Setenv(router.EnvRoute, "resolve_theme=rust")
	rolled, err := router.New(fallback, svc.RouterOptions(&svc.Deps{}))
	if err != nil {
		t.Fatal(err)
	}
	defer rolled.Close()
	if rolled.State("resolve_theme") != router.Rust || rolled.State("theme_catalog") != router.Go {
		t.Fatalf("rollback changed routes: resolve=%s catalog=%s", rolled.State("resolve_theme"), rolled.State("theme_catalog"))
	}
	raw, err := rolled.Call(context.Background(), "resolve_theme", []byte(methods["resolve_theme"]))
	if err != nil || string(raw) != `{"ok":true,"value":{"phase2_owner":"rust"}}` {
		t.Fatalf("Rust rollback = %s, err=%v", raw, err)
	}
}
