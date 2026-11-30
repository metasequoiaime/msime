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

func TestAndroidPreferencePureRoutesUseGoAndCanRollBack(t *testing.T) {
	methods := map[string]string{
		"check_toggle_hotkey":   `{"field":"toggle_full_width","chord":"Ctrl+Shift+KeyH","voice_ctrl_f9":false}`,
		"default_preferences":   `null`,
		"text_trackpad_options": `null`,
		"toggle_hotkey_chords":  `{"keybindings":null}`,
		"touch_quick_symbols":   `{"symbols":["，","。"]}`,
	}
	methodCore := wire.New(wire.Options{})
	defer methodCore.Close()
	svc.Register(methodCore, &svc.Deps{})
	fallback := wire.New(wire.Options{Platform: "android"})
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
		raw, err := selected.Call(context.Background(), name, []byte(params))
		if err != nil || bytes.Contains(raw, []byte(`"phase2_owner"`)) {
			t.Fatalf("%s Go response = %s, err=%v", name, raw, err)
		}
	}
	t.Setenv(router.EnvRoute, "default_preferences=rust")
	rolled, err := router.New(fallback, svc.RouterOptions(&svc.Deps{}))
	if err != nil {
		t.Fatal(err)
	}
	defer rolled.Close()
	if rolled.State("default_preferences") != router.Rust || rolled.State("touch_quick_symbols") != router.Go {
		t.Fatalf("individual rollback changed routes: default=%s symbols=%s", rolled.State("default_preferences"), rolled.State("touch_quick_symbols"))
	}
	raw, err := rolled.Call(context.Background(), "default_preferences", []byte(`null`))
	if err != nil || string(raw) != `{"ok":true,"value":{"phase2_owner":"rust"}}` {
		t.Fatalf("Rust rollback = %s, err=%v", raw, err)
	}
}
