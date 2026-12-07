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

func TestIOSVocabularyStateRoutesUseGoAndCanRollBack(t *testing.T) {
	methodCore := wire.New(wire.Options{})
	defer methodCore.Close()
	svc.Register(methodCore, &svc.Deps{})
	methods := []string{"vocabulary_review", "vocabulary_due_count"}
	fallback := wire.New(wire.Options{Platform: "ios"})
	defer fallback.Close()
	for _, name := range methods {
		method, ok := methodCore.Lookup(name)
		if !ok { t.Fatalf("%s is not registered", name) }
		fallback.Handle(method, func(context.Context, json.RawMessage) (any, error) { return map[string]string{"phase2_owner":"rust"}, nil })
	}
	params := []byte(`{"directory":"relative","resources":"relative","day":"2026-01-01","action":{"operation":"load"}}`)
	t.Setenv(router.EnvRoute, "")
	selected, err := router.New(fallback, svc.RouterOptions(&svc.Deps{}))
	if err != nil { t.Fatal(err) }
	defer selected.Close()
	for _, name := range methods {
		if selected.State(name) != router.Go { t.Fatalf("%s default route = %s", name, selected.State(name)) }
		raw, err := selected.Call(context.Background(), name, params)
		if err != nil || string(raw) != `{"error":"invalid","ok":false}` { t.Fatalf("%s Go response = %s, err=%v", name, raw, err) }
	}
	t.Setenv(router.EnvRoute, "vocabulary_review=rust,vocabulary_due_count=rust")
	rolled, err := router.New(fallback, svc.RouterOptions(&svc.Deps{}))
	if err != nil { t.Fatal(err) }
	defer rolled.Close()
	for _, name := range methods {
		if rolled.State(name) != router.Rust { t.Fatalf("%s rollback route = %s", name, rolled.State(name)) }
		raw, err := rolled.Call(context.Background(), name, params)
		if err != nil || string(raw) != `{"ok":true,"value":{"phase2_owner":"rust"}}` { t.Fatalf("%s Rust rollback = %s, err=%v", name, raw, err) }
	}
}
