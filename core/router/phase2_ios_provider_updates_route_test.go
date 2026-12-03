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

func TestIOSProviderUpdateRoutesUseGoAndCanRollBackIndividually(t *testing.T) {
	methods := map[string][]byte{
		"ai_provider_update":    []byte(`{"provider":"openai","current":{"enabled":true,"provider":"deepseek","endpoint":"","model":""}}`),
		"voice_provider_update": []byte(`{"service":"voice.asr","provider":"local","current":{"provider":"openai","endpoint":"https://api.openai.com/v1/audio/transcriptions","model":"whisper-1","token":"synthetic"}}`),
	}
	methodCore := wire.New(wire.Options{})
	defer methodCore.Close()
	svc.Register(methodCore, &svc.Deps{})
	fallback := wire.New(wire.Options{Platform: "ios"})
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
		raw, err := selected.Call(context.Background(), name, params)
		if err != nil || !json.Valid(raw) || string(raw) == `{"ok":true,"value":{"phase2_owner":"rust"}}` {
			t.Fatalf("%s Go response = %s, err=%v", name, raw, err)
		}
	}

	t.Setenv(router.EnvRoute, "ai_provider_update=rust")
	rolled, err := router.New(fallback, svc.RouterOptions(&svc.Deps{}))
	if err != nil {
		t.Fatal(err)
	}
	defer rolled.Close()
	if rolled.State("ai_provider_update") != router.Rust || rolled.State("voice_provider_update") != router.Go {
		t.Fatalf("individual rollback changed routes: ai=%s voice=%s", rolled.State("ai_provider_update"), rolled.State("voice_provider_update"))
	}
	raw, err := rolled.Call(context.Background(), "ai_provider_update", methods["ai_provider_update"])
	if err != nil || string(raw) != `{"ok":true,"value":{"phase2_owner":"rust"}}` {
		t.Fatalf("Rust rollback = %s, err=%v", raw, err)
	}
}
