//go:build android || darwin || (linux && !android) || windows

package router_test

import (
	"context"
	"encoding/json"
	"testing"

	"msime/core/router"
	"msime/core/svc"
	"msime/core/wire"
)

func TestShuangpinHintRoutesUseGoAndCanRollBack(t *testing.T) {
	methodCore := wire.New(wire.Options{})
	defer methodCore.Close()
	svc.Register(methodCore, &svc.Deps{})
	method, ok := methodCore.Lookup("shuangpin_key_hints")
	if !ok {
		t.Fatal("shuangpin_key_hints is not registered")
	}
	fallback := wire.New(wire.Options{Platform: "synthetic"})
	defer fallback.Close()
	fallback.Handle(method, func(context.Context, json.RawMessage) (any, error) { return "rust", nil })
	t.Setenv(router.EnvRoute, "")
	selected, err := router.New(fallback, svc.RouterOptions(&svc.Deps{}))
	if err != nil {
		t.Fatal(err)
	}
	defer selected.Close()
	if selected.State("shuangpin_key_hints") != router.Go {
		t.Fatalf("default route = %s", selected.State("shuangpin_key_hints"))
	}
	raw, err := selected.Call(context.Background(), "shuangpin_key_hints", []byte(`"xiaohe"`))
	if err != nil || !json.Valid(raw) || string(raw) == `{"ok":true,"value":"rust"}` {
		t.Fatalf("Go response = %s, err=%v", raw, err)
	}
	t.Setenv(router.EnvRoute, "shuangpin_key_hints=rust")
	rolled, err := router.New(fallback, svc.RouterOptions(&svc.Deps{}))
	if err != nil {
		t.Fatal(err)
	}
	defer rolled.Close()
	if rolled.State("shuangpin_key_hints") != router.Rust {
		t.Fatalf("rollback route = %s", rolled.State("shuangpin_key_hints"))
	}
	raw, err = rolled.Call(context.Background(), "shuangpin_key_hints", []byte(`"xiaohe"`))
	if err != nil || string(raw) != `{"ok":true,"value":"rust"}` {
		t.Fatalf("Rust rollback = %s, err=%v", raw, err)
	}
}
