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

func TestAndroidAccountChatRoutesUseGoAndCanRollBack(t *testing.T) {
	methodCore := wire.New(wire.Options{})
	defer methodCore.Close()
	svc.Register(methodCore, &svc.Deps{})
	fallback := wire.New(wire.Options{Platform: "android"})
	defer fallback.Close()
	for _, name := range []string{"account_chat_cancel", "account_chat_stream"} {
		method, ok := methodCore.Lookup(name)
		if !ok {
			t.Fatalf("%s is not registered", name)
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
	for _, name := range []string{"account_chat_cancel", "account_chat_stream"} {
		if selected.State(name) != router.Go {
			t.Fatalf("default route %s = %s", name, selected.State(name))
		}
	}
	t.Setenv(router.EnvRoute, "account_chat_cancel=rust,account_chat_stream=rust")
	rolled, err := router.New(fallback, svc.RouterOptions(&svc.Deps{}))
	if err != nil {
		t.Fatal(err)
	}
	defer rolled.Close()
	for _, name := range []string{"account_chat_cancel", "account_chat_stream"} {
		if rolled.State(name) != router.Rust {
			t.Fatalf("rollback route %s = %s", name, rolled.State(name))
		}
	}
}
