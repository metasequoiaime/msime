//go:build darwin || (linux && !android) || windows || ios

package router_test

import (
	"context"
	"encoding/json"
	"runtime"
	"testing"

	"msime/core/router"
	"msime/core/svc"
	"msime/core/wire"
)

func TestNiuTransTranslationHTTPRouteUsesGoAndCanRollBack(t *testing.T) {
	methodCore := wire.New(wire.Options{})
	defer methodCore.Close()
	svc.Register(methodCore, &svc.Deps{})
	method, ok := methodCore.Lookup("niutrans_translation_http_request")
	if !ok {
		t.Fatal("niutrans_translation_http_request is not registered")
	}
	fallback := wire.New(wire.Options{Platform: runtime.GOOS})
	defer fallback.Close()
	fallback.Handle(method, func(context.Context, json.RawMessage) (any, error) {
		return map[string]string{"phase2_owner": "rust"}, nil
	})
	params := []byte(`{"config":{"enabled":false},"text":"hello","source_language":"en","target_language":"zh","timestamp":"1704067200000"}`)
	t.Setenv(router.EnvRoute, "")
	selected, err := router.New(fallback, svc.RouterOptions(&svc.Deps{}))
	if err != nil {
		t.Fatal(err)
	}
	defer selected.Close()
	if selected.State("niutrans_translation_http_request") != router.Go {
		t.Fatalf("default route = %s", selected.State("niutrans_translation_http_request"))
	}
	raw, err := selected.Call(context.Background(), "niutrans_translation_http_request", params)
	if err != nil || string(raw) != `{"ok":true,"value":null}` {
		t.Fatalf("Go response = %s, err=%v", raw, err)
	}
	t.Setenv(router.EnvRoute, "niutrans_translation_http_request=rust")
	rolled, err := router.New(fallback, svc.RouterOptions(&svc.Deps{}))
	if err != nil {
		t.Fatal(err)
	}
	defer rolled.Close()
	if rolled.State("niutrans_translation_http_request") != router.Rust {
		t.Fatalf("rollback route = %s", rolled.State("niutrans_translation_http_request"))
	}
	raw, err = rolled.Call(context.Background(), "niutrans_translation_http_request", params)
	if err != nil || string(raw) != `{"ok":true,"value":{"phase2_owner":"rust"}}` {
		t.Fatalf("Rust rollback = %s, err=%v", raw, err)
	}
}
