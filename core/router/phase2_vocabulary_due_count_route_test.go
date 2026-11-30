//go:build darwin || (linux && !android) || windows

package router_test

import (
	"context"
	"encoding/json"
	"path/filepath"
	"runtime"
	"testing"

	"msime/core/router"
	"msime/core/svc"
	"msime/core/wire"
)

func TestVocabularyDueCountRouteUsesGoAndCanRollBack(t *testing.T) {
	methodCore := wire.New(wire.Options{})
	defer methodCore.Close()
	svc.Register(methodCore, &svc.Deps{})
	method, ok := methodCore.Lookup("vocabulary_due_count")
	if !ok {
		t.Fatal("vocabulary_due_count is not registered")
	}
	fallback := wire.New(wire.Options{Platform: runtime.GOOS})
	defer fallback.Close()
	fallback.Handle(method, func(context.Context, json.RawMessage) (any, error) { return int64(99), nil })
	root := t.TempDir()
	params := []byte(`{"directory":"` + root + `","resources":"` + filepath.Join(root, "resources") + `","day":"2026-09-23"}`)
	t.Setenv(router.EnvRoute, "")
	selected, err := router.New(fallback, svc.RouterOptions(&svc.Deps{}))
	if err != nil {
		t.Fatal(err)
	}
	defer selected.Close()
	if selected.State("vocabulary_due_count") != router.Go {
		t.Fatalf("default route = %s", selected.State("vocabulary_due_count"))
	}
	raw, err := selected.Call(context.Background(), "vocabulary_due_count", params)
	if err != nil || string(raw) != `{"ok":true,"value":0}` {
		t.Fatalf("Go response = %s, err=%v", raw, err)
	}
	t.Setenv(router.EnvRoute, "vocabulary_due_count=rust")
	rolled, err := router.New(fallback, svc.RouterOptions(&svc.Deps{}))
	if err != nil {
		t.Fatal(err)
	}
	defer rolled.Close()
	if rolled.State("vocabulary_due_count") != router.Rust {
		t.Fatalf("rollback route = %s", rolled.State("vocabulary_due_count"))
	}
	raw, err = rolled.Call(context.Background(), "vocabulary_due_count", params)
	if err != nil || string(raw) != `{"ok":true,"value":99}` {
		t.Fatalf("Rust rollback = %s, err=%v", raw, err)
	}
}
