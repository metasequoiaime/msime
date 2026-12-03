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

type iosPronunciationEngine struct{}

func (iosPronunciationEngine) Pronunciation([]byte, string) (json.RawMessage, error) {
	return json.RawMessage(`{"generation":3,"pronunciations":[]}`), nil
}

func TestIOSPronunciationRouteUsesGoAndCanRollBack(t *testing.T) {
	methodCore := wire.New(wire.Options{})
	defer methodCore.Close()
	svc.Register(methodCore, &svc.Deps{PronunciationEngine: iosPronunciationEngine{}})
	method, ok := methodCore.Lookup("pronunciation_request")
	if !ok {
		t.Fatal("pronunciation_request is not registered")
	}
	fallback := wire.New(wire.Options{Platform: "ios"})
	defer fallback.Close()
	fallback.Handle(method, func(context.Context, json.RawMessage) (any, error) {
		return map[string]string{"phase2_owner": "rust"}, nil
	})
	params := []byte(`{"request":{"generation":3,"items":[]},"resources":"/synthetic/resources"}`)

	t.Setenv(router.EnvRoute, "")
	selected, err := router.New(fallback, svc.RouterOptions(&svc.Deps{PronunciationEngine: iosPronunciationEngine{}}))
	if err != nil {
		t.Fatal(err)
	}
	defer selected.Close()
	if selected.State("pronunciation_request") != router.Go {
		t.Fatalf("default route = %s", selected.State("pronunciation_request"))
	}
	raw, err := selected.Call(context.Background(), "pronunciation_request", params)
	if err != nil || string(raw) != `{"ok":true,"value":{"generation":3,"pronunciations":[]}}` {
		t.Fatalf("Go response = %s, err=%v", raw, err)
	}

	t.Setenv(router.EnvRoute, "pronunciation_request=rust")
	rolled, err := router.New(fallback, svc.RouterOptions(&svc.Deps{PronunciationEngine: iosPronunciationEngine{}}))
	if err != nil {
		t.Fatal(err)
	}
	defer rolled.Close()
	if rolled.State("pronunciation_request") != router.Rust {
		t.Fatalf("rollback route = %s", rolled.State("pronunciation_request"))
	}
	raw, err = rolled.Call(context.Background(), "pronunciation_request", params)
	if err != nil || string(raw) != `{"ok":true,"value":{"phase2_owner":"rust"}}` {
		t.Fatalf("Rust rollback = %s, err=%v", raw, err)
	}
}
