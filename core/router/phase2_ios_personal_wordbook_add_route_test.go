//go:build ios

package router_test

import (
	"context"
	"encoding/json"
	"testing"

	"msime/core/router"
	"msime/core/svc"
	"msime/core/wire"
)

func TestIOSPersonalWordbookAddRouteUsesGoAndCanRollBack(t *testing.T) {
	methodCore := wire.New(wire.Options{})
	defer methodCore.Close()
	svc.Register(methodCore, &svc.Deps{})
	method, ok := methodCore.Lookup("personal_wordbook_add")
	if !ok {
		t.Fatal("personal_wordbook_add is not registered")
	}
	fallback := wire.New(wire.Options{Platform: "ios"})
	defer fallback.Close()
	fallback.Handle(method, func(context.Context, json.RawMessage) (any, error) {
		return map[string]string{"phase2_owner": "rust"}, nil
	})
	params := []byte(`{"directory":"relative","candidate":"面试","gloss":"interview","pronunciation":"mian shi"}`)
	t.Setenv(router.EnvRoute, "")
	selected, err := router.New(fallback, svc.RouterOptions(&svc.Deps{}))
	if err != nil {
		t.Fatal(err)
	}
	defer selected.Close()
	if selected.State("personal_wordbook_add") != router.Go {
		t.Fatalf("default route = %s", selected.State("personal_wordbook_add"))
	}
	raw, err := selected.Call(context.Background(), "personal_wordbook_add", params)
	if err != nil || string(raw) != `{"error":"invalid","ok":false}` {
		t.Fatalf("Go response = %s, err=%v", raw, err)
	}
	t.Setenv(router.EnvRoute, "personal_wordbook_add=rust")
	rolled, err := router.New(fallback, svc.RouterOptions(&svc.Deps{}))
	if err != nil {
		t.Fatal(err)
	}
	defer rolled.Close()
	if rolled.State("personal_wordbook_add") != router.Rust {
		t.Fatalf("rollback route = %s", rolled.State("personal_wordbook_add"))
	}
	raw, err = rolled.Call(context.Background(), "personal_wordbook_add", params)
	if err != nil || string(raw) != `{"ok":true,"value":{"phase2_owner":"rust"}}` {
		t.Fatalf("Rust rollback = %s, err=%v", raw, err)
	}
}
