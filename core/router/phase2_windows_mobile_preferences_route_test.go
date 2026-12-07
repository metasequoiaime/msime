//go:build windows

package router_test

import (
	"context"
	"encoding/json"
	"testing"

	"msime/core/router"
	"msime/core/svc"
	"msime/core/wire"
)

func TestWindowsMobilePreferenceRoutesUseGoAndCanRollBack(t *testing.T) {
	methods := map[string][]byte{
		"text_trackpad_options": []byte(`null`),
		"toggle_hotkey_chords":  []byte(`{"keybindings":null}`),
		"touch_quick_symbols":   []byte(`{"symbols":["，","。"]}`),
	}
	methodCore := wire.New(wire.Options{})
	defer methodCore.Close()
	svc.Register(methodCore, &svc.Deps{})
	fallback := wire.New(wire.Options{Platform: "windows"})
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
			t.Fatalf("default route %s = %s", name, selected.State(name))
		}
		raw, err := selected.Call(context.Background(), name, params)
		if err != nil || string(raw) == `{"ok":true,"value":{"phase2_owner":"rust"}}` {
			t.Fatalf("Go response %s = %s, err=%v", name, raw, err)
		}
	}
	t.Setenv(router.EnvRoute, "text_trackpad_options=rust")
	rolled, err := router.New(fallback, svc.RouterOptions(&svc.Deps{}))
	if err != nil {
		t.Fatal(err)
	}
	defer rolled.Close()
	if rolled.State("text_trackpad_options") != router.Rust || rolled.State("toggle_hotkey_chords") != router.Go {
		t.Fatal("individual rollback changed another preference route")
	}
	raw, err := rolled.Call(context.Background(), "text_trackpad_options", methods["text_trackpad_options"])
	if err != nil || string(raw) != `{"ok":true,"value":{"phase2_owner":"rust"}}` {
		t.Fatalf("Rust rollback = %s, err=%v", raw, err)
	}
}
