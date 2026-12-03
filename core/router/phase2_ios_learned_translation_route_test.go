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

type iosLearnedTranslationEngine struct{}

func (iosLearnedTranslationEngine) LearnedTranslation([]byte) (json.RawMessage, error) {
	return json.RawMessage(`{"generation":7,"translations":[],"saved":0}`), nil
}

func TestIOSLearnedTranslationRouteUsesGoAndCanRollBack(t *testing.T) {
	methodCore := wire.New(wire.Options{})
	defer methodCore.Close()
	svc.Register(methodCore, &svc.Deps{LearnedTranslationEngine: iosLearnedTranslationEngine{}})
	method, ok := methodCore.Lookup("learned_translation_request")
	if !ok {
		t.Fatal("learned_translation_request is not registered")
	}
	fallback := wire.New(wire.Options{Platform: "ios"})
	defer fallback.Close()
	fallback.Handle(method, func(context.Context, json.RawMessage) (any, error) {
		return map[string]string{"phase2_owner": "rust"}, nil
	})
	params := []byte(`{"directory":"/synthetic/user","target_language":"en","generation":7,"action":"lookup","items":[]}`)

	t.Setenv(router.EnvRoute, "")
	selected, err := router.New(fallback, svc.RouterOptions(&svc.Deps{LearnedTranslationEngine: iosLearnedTranslationEngine{}}))
	if err != nil {
		t.Fatal(err)
	}
	defer selected.Close()
	if selected.State("learned_translation_request") != router.Go {
		t.Fatalf("default route = %s", selected.State("learned_translation_request"))
	}
	raw, err := selected.Call(context.Background(), "learned_translation_request", params)
	if err != nil || string(raw) != `{"ok":true,"value":{"generation":7,"translations":[],"saved":0}}` {
		t.Fatalf("Go response = %s, err=%v", raw, err)
	}

	t.Setenv(router.EnvRoute, "learned_translation_request=rust")
	rolled, err := router.New(fallback, svc.RouterOptions(&svc.Deps{LearnedTranslationEngine: iosLearnedTranslationEngine{}}))
	if err != nil {
		t.Fatal(err)
	}
	defer rolled.Close()
	if rolled.State("learned_translation_request") != router.Rust {
		t.Fatalf("rollback route = %s", rolled.State("learned_translation_request"))
	}
	raw, err = rolled.Call(context.Background(), "learned_translation_request", params)
	if err != nil || string(raw) != `{"ok":true,"value":{"phase2_owner":"rust"}}` {
		t.Fatalf("Rust rollback = %s, err=%v", raw, err)
	}
}
