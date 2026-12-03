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

func TestMobileChineseConversionRoutesUseGoAndCanRollBack(t *testing.T) {
	methods := map[string][]byte{
		"simplified_to_traditional": []byte(`"汉字"`),
		"convert_to_traditional":    []byte(`{"text":"软件","variant":2}`),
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
		raw, err := selected.Call(context.Background(), name, params)
		if err != nil || !json.Valid(raw) || bytes.Contains(raw, []byte(`"phase2_owner"`)) {
			t.Fatalf("%s Go response = %s, err=%v", name, raw, err)
		}
	}

	t.Setenv(router.EnvRoute, "convert_to_traditional=rust")
	rolled, err := router.New(fallback, svc.RouterOptions(&svc.Deps{}))
	if err != nil {
		t.Fatal(err)
	}
	defer rolled.Close()
	if rolled.State("convert_to_traditional") != router.Rust || rolled.State("simplified_to_traditional") != router.Go {
		t.Fatalf("rollback changed routes: convert=%s simplified=%s", rolled.State("convert_to_traditional"), rolled.State("simplified_to_traditional"))
	}
	raw, err := rolled.Call(context.Background(), "convert_to_traditional", methods["convert_to_traditional"])
	if err != nil || string(raw) != `{"ok":true,"value":{"phase2_owner":"rust"}}` {
		t.Fatalf("Rust rollback = %s, err=%v", raw, err)
	}
}
