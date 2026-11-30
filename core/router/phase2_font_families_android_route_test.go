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

func TestFontFamiliesAndroidRouteUsesGoAndCanRollBack(t *testing.T) {
	methodCore := wire.New(wire.Options{})
	defer methodCore.Close()
	svc.Register(methodCore, &svc.Deps{})
	method, ok := methodCore.Lookup("resolve_font_families")
	if !ok {
		t.Fatal("resolve_font_families is not registered")
	}
	listMethod, ok := methodCore.Lookup("list_font_families")
	if !ok {
		t.Fatal("list_font_families is not registered")
	}
	fallback := wire.New(wire.Options{Platform: "android"})
	defer fallback.Close()
	fallback.Handle(method, func(context.Context, json.RawMessage) (any, error) {
		return []string{"rust"}, nil
	})
	fallback.Handle(listMethod, func(context.Context, json.RawMessage) (any, error) {
		return []string{"rust"}, nil
	})
	request := []byte(`["synthetic-family"]`)
	t.Setenv(router.EnvRoute, "")
	selected, err := router.New(fallback, svc.RouterOptions(&svc.Deps{}))
	if err != nil {
		t.Fatal(err)
	}
	defer selected.Close()
	if selected.State("resolve_font_families") != router.Go {
		t.Fatalf("default route = %s", selected.State("resolve_font_families"))
	}
	if selected.State("list_font_families") != router.Go {
		t.Fatalf("list default route = %s", selected.State("list_font_families"))
	}
	raw, err := selected.Call(context.Background(), "resolve_font_families", request)
	if err != nil || string(raw) != `{"ok":true,"value":["synthetic-family"]}` {
		t.Fatalf("Go response = %s, err=%v", raw, err)
	}
	raw, err = selected.Call(context.Background(), "list_font_families", []byte(`null`))
	if err != nil || string(raw) != `{"error":"unsupported","ok":false}` {
		t.Fatalf("Go list response = %s, err=%v", raw, err)
	}
	t.Setenv(router.EnvRoute, "resolve_font_families=rust,list_font_families=rust")
	rolled, err := router.New(fallback, svc.RouterOptions(&svc.Deps{}))
	if err != nil {
		t.Fatal(err)
	}
	defer rolled.Close()
	if rolled.State("resolve_font_families") != router.Rust {
		t.Fatalf("rollback route = %s", rolled.State("resolve_font_families"))
	}
	raw, err = rolled.Call(context.Background(), "resolve_font_families", request)
	if err != nil || string(raw) != `{"ok":true,"value":["rust"]}` {
		t.Fatalf("Rust rollback = %s, err=%v", raw, err)
	}
	raw, err = rolled.Call(context.Background(), "list_font_families", []byte(`null`))
	if err != nil || string(raw) != `{"ok":true,"value":["rust"]}` {
		t.Fatalf("Rust list rollback = %s, err=%v", raw, err)
	}
}
