//go:build darwin || linux || windows

package router_test

import (
	"bytes"
	"context"
	"encoding/json"
	"runtime"
	"testing"

	"msime/core/router"
	"msime/core/svc"
	"msime/core/wire"
)

func TestDesktopCommonPhrasesUsesGoAndCanRollBack(t *testing.T) {
	methodCore := wire.New(wire.Options{})
	defer methodCore.Close()
	svc.Register(methodCore, &svc.Deps{})
	method, ok := methodCore.Lookup("common_phrases")
	if !ok {
		t.Fatal("common_phrases is not registered")
	}
	params, err := json.Marshal(map[string]any{
		"directory": t.TempDir(),
		"action":    map[string]string{"operation": "load"},
	})
	if err != nil {
		t.Fatal(err)
	}
	fallback := wire.New(wire.Options{Platform: runtime.GOOS})
	defer fallback.Close()
	fallback.Handle(method, func(context.Context, json.RawMessage) (any, error) {
		return map[string]string{"phase2_owner": "rust"}, nil
	})
	t.Setenv(router.EnvRoute, "")
	selected, err := router.New(fallback, svc.RouterOptions(&svc.Deps{}))
	if err != nil {
		t.Fatal(err)
	}
	defer selected.Close()
	if selected.State("common_phrases") != router.Go {
		t.Fatalf("default route on %s = %s", runtime.GOOS, selected.State("common_phrases"))
	}
	raw, err := selected.Call(context.Background(), "common_phrases", params)
	if err != nil || bytes.Contains(raw, []byte(`phase2_owner`)) || !bytes.Contains(raw, []byte(`phrases`)) {
		t.Fatalf("Go response = %s, err=%v", raw, err)
	}
	t.Setenv(router.EnvRoute, "common_phrases=rust")
	rolled, err := router.New(fallback, svc.RouterOptions(&svc.Deps{}))
	if err != nil {
		t.Fatal(err)
	}
	defer rolled.Close()
	if rolled.State("common_phrases") != router.Rust {
		t.Fatalf("rollback route = %s", rolled.State("common_phrases"))
	}
}
