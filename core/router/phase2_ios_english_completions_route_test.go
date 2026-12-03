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

type iosEnglishCompletionsEngine struct{}

func (iosEnglishCompletionsEngine) EnglishCompletions([]byte, string) (json.RawMessage, error) {
	return json.RawMessage(`{"prefix":"hel","items":["hello"]}`), nil
}

func TestIOSEnglishCompletionsRouteUsesGoAndCanRollBack(t *testing.T) {
	methodCore := wire.New(wire.Options{})
	defer methodCore.Close()
	svc.Register(methodCore, &svc.Deps{EnglishCompletionsEngine: iosEnglishCompletionsEngine{}})
	method, ok := methodCore.Lookup("english_completions_request")
	if !ok {
		t.Fatal("english_completions_request is not registered")
	}
	fallback := wire.New(wire.Options{Platform: "ios"})
	defer fallback.Close()
	fallback.Handle(method, func(context.Context, json.RawMessage) (any, error) {
		return map[string]string{"phase2_owner": "rust"}, nil
	})
	params := []byte(`{"request":{"prefix":"hel","limit":3},"resources":"/synthetic/resources"}`)

	t.Setenv(router.EnvRoute, "")
	selected, err := router.New(fallback, svc.RouterOptions(&svc.Deps{EnglishCompletionsEngine: iosEnglishCompletionsEngine{}}))
	if err != nil {
		t.Fatal(err)
	}
	defer selected.Close()
	if selected.State("english_completions_request") != router.Go {
		t.Fatalf("default route = %s", selected.State("english_completions_request"))
	}
	raw, err := selected.Call(context.Background(), "english_completions_request", params)
	if err != nil || string(raw) != `{"ok":true,"value":{"prefix":"hel","items":["hello"]}}` {
		t.Fatalf("Go response = %s, err=%v", raw, err)
	}

	t.Setenv(router.EnvRoute, "english_completions_request=rust")
	rolled, err := router.New(fallback, svc.RouterOptions(&svc.Deps{EnglishCompletionsEngine: iosEnglishCompletionsEngine{}}))
	if err != nil {
		t.Fatal(err)
	}
	defer rolled.Close()
	if rolled.State("english_completions_request") != router.Rust {
		t.Fatalf("rollback route = %s", rolled.State("english_completions_request"))
	}
	raw, err = rolled.Call(context.Background(), "english_completions_request", params)
	if err != nil || string(raw) != `{"ok":true,"value":{"phase2_owner":"rust"}}` {
		t.Fatalf("Rust rollback = %s, err=%v", raw, err)
	}
}
