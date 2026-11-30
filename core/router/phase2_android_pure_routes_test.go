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

func TestAndroidPureRoutesUseGoAndCanRollBack(t *testing.T) {
	methods := map[string]string{
		"host_capabilities":          `"android"`,
		"parse_surface_route":        `"settings:voice"`,
		"read_aloud_text":            `{"candidate":"synthetic"}`,
		"translation_endpoint_issue": `"https://synthetic.invalid/v1"`,
		"voice_credential_issue":     `{"provider":"doubao","value":"synthetic-key"}`,
		"voice_endpoint_issue":       `{"endpoint":"https://synthetic.invalid/v1","websocket":false}`,
		"voice_normalize_numbers":    `{"text":"一百二十三","kind":"offline_transducer"}`,
		"voice_punctuation":          `{"text":"合成。","mode":"omit_all"}`,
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
	t.Setenv(router.EnvRoute, "host_capabilities=rust")
	rolled, err := router.New(fallback, svc.RouterOptions(&svc.Deps{}))
	if err != nil {
		t.Fatal(err)
	}
	defer rolled.Close()
	if rolled.State("host_capabilities") != router.Rust || rolled.State("parse_surface_route") != router.Go {
		t.Fatalf("individual rollback changed routes: host=%s route=%s", rolled.State("host_capabilities"), rolled.State("parse_surface_route"))
	}
	raw, err := rolled.Call(context.Background(), "host_capabilities", []byte(methods["host_capabilities"]))
	if err != nil || string(raw) != `{"ok":true,"value":{"phase2_owner":"rust"}}` {
		t.Fatalf("Rust rollback = %s, err=%v", raw, err)
	}
}
