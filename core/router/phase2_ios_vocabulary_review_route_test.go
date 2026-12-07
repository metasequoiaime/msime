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

func TestIOSVocabularyReviewRouteUsesGoAndCanRollBack(t *testing.T) {
	methodCore := wire.New(wire.Options{})
	defer methodCore.Close()
	svc.Register(methodCore, &svc.Deps{})
	method, ok := methodCore.Lookup("vocabulary.review")
	if !ok { t.Fatal("vocabulary.review is not registered") }
	fallback := wire.New(wire.Options{Platform: "ios"})
	defer fallback.Close()
	fallback.Handle(method, func(context.Context, json.RawMessage) (any, error) { return map[string]string{"phase2_owner":"rust"}, nil })
	params := []byte(`{"host_options":"relative","directory":"relative","day":"2026-01-01","action":{"operation":"load"}}`)
	t.Setenv(router.EnvRoute, "")
	selected, err := router.New(fallback, svc.RouterOptions(&svc.Deps{}))
	if err != nil { t.Fatal(err) }
	defer selected.Close()
	if selected.State("vocabulary.review") != router.Go { t.Fatalf("default route = %s", selected.State("vocabulary.review")) }
	raw, err := selected.Call(context.Background(), "vocabulary.review", params)
	if err != nil || string(raw) != `{"detail":"directory must be absolute","error":"dispatch_invalid_params","method":"vocabulary.review","ok":false}` { t.Fatalf("Go response = %s, err=%v", raw, err) }
	t.Setenv(router.EnvRoute, "vocabulary.review=rust")
	rolled, err := router.New(fallback, svc.RouterOptions(&svc.Deps{}))
	if err != nil { t.Fatal(err) }
	defer rolled.Close()
	if rolled.State("vocabulary.review") != router.Rust { t.Fatalf("rollback route = %s", rolled.State("vocabulary.review")) }
	raw, err = rolled.Call(context.Background(), "vocabulary.review", params)
	if err != nil || string(raw) != `{"ok":true,"value":{"phase2_owner":"rust"}}` { t.Fatalf("Rust rollback = %s, err=%v", raw, err) }
}
