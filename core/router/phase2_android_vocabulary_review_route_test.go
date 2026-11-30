//go:build android

package router_test

import (
	"context"
	"encoding/json"
	"path/filepath"
	"testing"

	"msime/core/router"
	"msime/core/svc"
	"msime/core/wire"
)

func TestAndroidVocabularyReviewLoadRouteUsesGo(t *testing.T) {
	methodCore := wire.New(wire.Options{})
	defer methodCore.Close()
	svc.Register(methodCore, &svc.Deps{})
	method, ok := methodCore.Lookup("vocabulary_review")
	if !ok {
		t.Fatal("vocabulary_review is not registered")
	}
	fallback := wire.New(wire.Options{Platform: "android"})
	defer fallback.Close()
	fallback.Handle(method, func(context.Context, json.RawMessage) (any, error) { return map[string]any{"from": "rust"}, nil })
	root := t.TempDir()
	params, err := json.Marshal(map[string]any{
		"directory": root,
		"resources": filepath.Join(root, "resources"),
		"day":       "2026-09-23",
		"action":    map[string]any{"operation": "load"},
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv(router.EnvRoute, "")
	selected, err := router.New(fallback, svc.RouterOptions(&svc.Deps{}))
	if err != nil {
		t.Fatal(err)
	}
	defer selected.Close()
	if selected.State("vocabulary_review") != router.Go {
		t.Fatalf("default route = %s", selected.State("vocabulary_review"))
	}
	raw, err := selected.Call(context.Background(), "vocabulary_review", params)
	if err != nil || string(raw) != `{"ok":true,"value":{"wordbooks":[],"settings":{"wordbook":"","newPerDay":20,"sessionLimit":200},"due":0,"answeredToday":0,"introducing":0,"remaining":0,"queue":[]}}` {
		t.Fatalf("Go response = %s, err=%v", raw, err)
	}
}
