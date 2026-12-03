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

func TestIOSClipboardRemoveRouteUsesGoAndCanRollBack(t *testing.T) {
	methodCore := wire.New(wire.Options{})
	defer methodCore.Close()
	svc.Register(methodCore, &svc.Deps{})
	method, ok := methodCore.Lookup("remove_clipboard_history")
	if !ok {
		t.Fatal("remove_clipboard_history is not registered")
	}
	fallback := wire.New(wire.Options{Platform: "ios"})
	defer fallback.Close()
	fallback.Handle(method, func(context.Context, json.RawMessage) (any, error) {
		return map[string]string{"phase2_owner": "rust"}, nil
	})
	params := []byte(`{"directory":"` + t.TempDir() + `","text":"synthetic"}`)
	t.Setenv(router.EnvRoute, "")
	selected, err := router.New(fallback, svc.RouterOptions(&svc.Deps{}))
	if err != nil {
		t.Fatal(err)
	}
	defer selected.Close()
	if selected.State("remove_clipboard_history") != router.Go {
		t.Fatalf("default route = %s", selected.State("remove_clipboard_history"))
	}
	raw, err := selected.Call(context.Background(), "remove_clipboard_history", params)
	if err != nil || string(raw) == `{"ok":true,"value":{"phase2_owner":"rust"}}` {
		t.Fatalf("Go response = %s, err=%v", raw, err)
	}
	t.Setenv(router.EnvRoute, "remove_clipboard_history=rust")
	rolled, err := router.New(fallback, svc.RouterOptions(&svc.Deps{}))
	if err != nil {
		t.Fatal(err)
	}
	defer rolled.Close()
	if rolled.State("remove_clipboard_history") != router.Rust {
		t.Fatalf("rollback route = %s", rolled.State("remove_clipboard_history"))
	}
	raw, err = rolled.Call(context.Background(), "remove_clipboard_history", params)
	if err != nil || string(raw) != `{"ok":true,"value":{"phase2_owner":"rust"}}` {
		t.Fatalf("Rust rollback = %s, err=%v", raw, err)
	}
}
