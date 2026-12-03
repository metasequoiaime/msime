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

type iosTranslationGlossSaver struct{}

func (iosTranslationGlossSaver) SaveTranslationGloss([]byte, string) ([]byte, error) {
	return []byte(`{"ok":true,"value":{"saved":2}}`), nil
}

func TestIOSTranslationGlossSaveRouteUsesGoAndCanRollBack(t *testing.T) {
	methodCore := wire.New(wire.Options{})
	defer methodCore.Close()
	svc.Register(methodCore, &svc.Deps{TranslationGlossSaver: iosTranslationGlossSaver{}})
	method, ok := methodCore.Lookup("translation_gloss_save")
	if !ok {
		t.Fatal("translation_gloss_save is not registered")
	}
	fallback := wire.New(wire.Options{Platform: "ios"})
	defer fallback.Close()
	fallback.Handle(method, func(context.Context, json.RawMessage) (any, error) {
		return map[string]string{"phase2_owner": "rust"}, nil
	})
	params := []byte(`{"request":{"target_language":"en","translations":[]},"user_data":"/synthetic/user"}`)

	t.Setenv(router.EnvRoute, "")
	selected, err := router.New(fallback, svc.RouterOptions(&svc.Deps{TranslationGlossSaver: iosTranslationGlossSaver{}}))
	if err != nil {
		t.Fatal(err)
	}
	defer selected.Close()
	if selected.State("translation_gloss_save") != router.Go {
		t.Fatalf("default route = %s", selected.State("translation_gloss_save"))
	}
	raw, err := selected.Call(context.Background(), "translation_gloss_save", params)
	if err != nil || string(raw) != `{"ok":true,"value":{"saved":2}}` {
		t.Fatalf("Go response = %s, err=%v", raw, err)
	}

	t.Setenv(router.EnvRoute, "translation_gloss_save=rust")
	rolled, err := router.New(fallback, svc.RouterOptions(&svc.Deps{TranslationGlossSaver: iosTranslationGlossSaver{}}))
	if err != nil {
		t.Fatal(err)
	}
	defer rolled.Close()
	if rolled.State("translation_gloss_save") != router.Rust {
		t.Fatalf("rollback route = %s", rolled.State("translation_gloss_save"))
	}
	raw, err = rolled.Call(context.Background(), "translation_gloss_save", params)
	if err != nil || string(raw) != `{"ok":true,"value":{"phase2_owner":"rust"}}` {
		t.Fatalf("Rust rollback = %s, err=%v", raw, err)
	}
}
