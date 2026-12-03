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

func TestAITranslationHTTPRouteUsesGoAndCanRollBack(t *testing.T) {
	methodCore := wire.New(wire.Options{})
	defer methodCore.Close()
	svc.Register(methodCore, &svc.Deps{})
	method, ok := methodCore.Lookup("ai_translation_http_request")
	if !ok {
		t.Fatal("ai_translation_http_request is not registered")
	}
	fallback := wire.New(wire.Options{Platform: runtime.GOOS})
	defer fallback.Close()
	fallback.Handle(method, func(context.Context, json.RawMessage) (any, error) {
		return map[string]string{"phase2_owner": "rust"}, nil
	})
	params := []byte(`{"config":{"enabled":true,"provider":"openai","model":"synthetic","endpoint":"https://api.openai.com/v1/chat/completions","tokens":{"https://api.openai.com:443":"synthetic-token"}},"input":{"text":"合成文本","source_language":"zh","target_language":"en"}}`)
	t.Setenv(router.EnvRoute, "")
	selected, err := router.New(fallback, svc.RouterOptions(&svc.Deps{}))
	if err != nil {
		t.Fatal(err)
	}
	defer selected.Close()
	if selected.State("ai_translation_http_request") != router.Go {
		t.Fatalf("default route = %s", selected.State("ai_translation_http_request"))
	}
	raw, err := selected.Call(context.Background(), "ai_translation_http_request", params)
	if err != nil || !json.Valid(raw) || string(raw) == `{"error":"internal runtime failure","ok":false}` {
		t.Fatalf("Go response = %s, err=%v", raw, err)
	}
	t.Setenv(router.EnvRoute, "ai_translation_http_request=rust")
	rolled, err := router.New(fallback, svc.RouterOptions(&svc.Deps{}))
	if err != nil {
		t.Fatal(err)
	}
	defer rolled.Close()
	if rolled.State("ai_translation_http_request") != router.Rust {
		t.Fatalf("rollback route = %s", rolled.State("ai_translation_http_request"))
	}
	raw, err = rolled.Call(context.Background(), "ai_translation_http_request", params)
	if err != nil || string(raw) != `{"ok":true,"value":{"phase2_owner":"rust"}}` {
		t.Fatalf("Rust rollback = %s, err=%v", raw, err)
	}
}
