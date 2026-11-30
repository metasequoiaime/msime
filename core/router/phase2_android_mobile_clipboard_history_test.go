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

func TestAndroidMobileClipboardHistoryUsesGoAndCanRollBack(t *testing.T) {
	methodCore := wire.New(wire.Options{})
	defer methodCore.Close()
	svc.Register(methodCore, &svc.Deps{})
	method, ok := methodCore.Lookup("mobile_clipboard_history")
	if !ok {
		t.Fatal("mobile_clipboard_history is not registered")
	}
	directory := t.TempDir()
	params, err := json.Marshal(map[string]any{
		"directory": directory,
		"action":    map[string]string{"operation": "load"},
	})
	if err != nil {
		t.Fatal(err)
	}
	newFallback := func() *wire.Core {
		fallback := wire.New(wire.Options{Platform: "android"})
		fallback.Handle(method, func(context.Context, json.RawMessage) (any, error) {
			return map[string]string{"phase2_owner": "rust", "method": "mobile_clipboard_history"}, nil
		})
		return fallback
	}

	t.Setenv(router.EnvRoute, "")
	selected, err := router.New(newFallback(), svc.RouterOptions(&svc.Deps{}))
	if err != nil {
		t.Fatal(err)
	}
	defer selected.Close()
	if selected.State("mobile_clipboard_history") != router.Go {
		t.Fatalf("default route = %s", selected.State("mobile_clipboard_history"))
	}
	raw, err := selected.Call(context.Background(), "mobile_clipboard_history", params)
	if err != nil || bytes.Contains(raw, []byte(`"phase2_owner"`)) || !bytes.Contains(raw, []byte(`"entries"`)) {
		t.Fatalf("Go response = %s, err=%v", raw, err)
	}

	t.Setenv(router.EnvRoute, "mobile_clipboard_history=rust")
	rolled, err := router.New(newFallback(), svc.RouterOptions(&svc.Deps{}))
	if err != nil {
		t.Fatal(err)
	}
	defer rolled.Close()
	if rolled.State("mobile_clipboard_history") != router.Rust {
		t.Fatalf("rollback route = %s", rolled.State("mobile_clipboard_history"))
	}
	raw, err = rolled.Call(context.Background(), "mobile_clipboard_history", params)
	if err != nil || string(raw) != `{"ok":true,"value":{"method":"mobile_clipboard_history","phase2_owner":"rust"}}` {
		t.Fatalf("Rust fallback = %s, err=%v", raw, err)
	}
}
