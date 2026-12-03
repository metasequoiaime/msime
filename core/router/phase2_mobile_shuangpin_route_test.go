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

func TestMobileShuangpinRoutesUseGoAndCanRollBack(t *testing.T) {
	methods := map[string][]byte{
		"nine_key_shuangpin_layout": []byte(`{"profile":"migala3"}`),
		"shuangpin_key_hints":       []byte(`"xiaohe"`),
		"shuangpin_zero_initials":   []byte(`"xiaohe"`),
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

	t.Setenv(router.EnvRoute, "nine_key_shuangpin_layout=rust")
	rolled, err := router.New(fallback, svc.RouterOptions(&svc.Deps{}))
	if err != nil {
		t.Fatal(err)
	}
	defer rolled.Close()
	if rolled.State("nine_key_shuangpin_layout") != router.Rust || rolled.State("shuangpin_key_hints") != router.Go {
		t.Fatalf("rollback changed routes: nine=%s hints=%s", rolled.State("nine_key_shuangpin_layout"), rolled.State("shuangpin_key_hints"))
	}
	raw, err := rolled.Call(context.Background(), "nine_key_shuangpin_layout", methods["nine_key_shuangpin_layout"])
	if err != nil || string(raw) != `{"ok":true,"value":{"phase2_owner":"rust"}}` {
		t.Fatalf("Rust rollback = %s, err=%v", raw, err)
	}
}
