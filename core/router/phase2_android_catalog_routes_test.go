//go:build android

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

func TestAndroidCatalogRoutesUseGoAndCanRollBack(t *testing.T) {
	methods := []string{"ai_provider_catalog", "voice_provider_catalog"}
	methodCore := wire.New(wire.Options{})
	defer methodCore.Close()
	svc.Register(methodCore, &svc.Deps{})
	fallback := wire.New(wire.Options{Platform: "android"})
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
			t.Fatalf("%s default route = %s", name, selected.State(name))
		}
		raw, err := selected.Call(context.Background(), name, []byte(`null`))
		if err != nil || bytes.Contains(raw, []byte(`"phase2_owner"`)) {
			t.Fatalf("%s Go response = %s, err=%v", name, raw, err)
		}
	}
	t.Setenv(router.EnvRoute, "ai_provider_catalog=rust")
	rolled, err := router.New(fallback, svc.RouterOptions(&svc.Deps{}))
	if err != nil {
		t.Fatal(err)
	}
	defer rolled.Close()
	if rolled.State("ai_provider_catalog") != router.Rust || rolled.State("voice_provider_catalog") != router.Go {
		t.Fatalf("individual rollback changed routes: ai=%s voice=%s", rolled.State("ai_provider_catalog"), rolled.State("voice_provider_catalog"))
	}
	raw, err := rolled.Call(context.Background(), "ai_provider_catalog", []byte(`null`))
	if err != nil || string(raw) != `{"ok":true,"value":{"phase2_owner":"rust"}}` {
		t.Fatalf("Rust rollback = %s, err=%v", raw, err)
	}
}
