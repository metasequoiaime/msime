//go:build darwin || linux

package router_test

import (
	"bytes"
	"context"
	"encoding/json"
	"runtime"
	"testing"

	"msime/core/router"
	"msime/core/svc"
	"msime/core/wire"
)

func TestDesktopClipboardHistoryUsesGoOnSupportedDesktopsAndCanRollBack(t *testing.T) {
	methodCore := wire.New(wire.Options{})
	defer methodCore.Close()
	svc.Register(methodCore, &svc.Deps{})
	method, ok := methodCore.Lookup("desktop_clipboard_history")
	if !ok {
		t.Fatal("desktop_clipboard_history is not registered")
	}
	params, err := json.Marshal(map[string]any{
		"directory": t.TempDir(),
		"action":    map[string]string{"operation": "list"},
	})
	if err != nil {
		t.Fatal(err)
	}
	fallback := wire.New(wire.Options{Platform: runtime.GOOS})
	defer fallback.Close()
	fallback.Handle(method, func(context.Context, json.RawMessage) (any, error) {
		return map[string]string{"phase2_owner": "rust"}, nil
	})
	t.Setenv(router.EnvRoute, "")
	selected, err := router.New(fallback, svc.RouterOptions(&svc.Deps{}))
	if err != nil {
		t.Fatal(err)
	}
	defer selected.Close()
	if selected.State("desktop_clipboard_history") != router.Go {
		t.Fatalf("default route = %s", selected.State("desktop_clipboard_history"))
	}
	raw, err := selected.Call(context.Background(), "desktop_clipboard_history", params)
	if err != nil || bytes.Contains(raw, []byte(`phase2_owner`)) || !bytes.Contains(raw, []byte(`entries`)) {
		t.Fatalf("Go response = %s, err=%v", raw, err)
	}
	t.Setenv(router.EnvRoute, "desktop_clipboard_history=rust")
	rolled, err := router.New(fallback, svc.RouterOptions(&svc.Deps{}))
	if err != nil {
		t.Fatal(err)
	}
	defer rolled.Close()
	if rolled.State("desktop_clipboard_history") != router.Rust {
		t.Fatalf("rollback route = %s", rolled.State("desktop_clipboard_history"))
	}
}
