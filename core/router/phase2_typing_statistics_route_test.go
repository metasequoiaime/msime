//go:build android || darwin || (linux && !android) || windows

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

func TestTypingStatisticsRouteUsesGoAndCanRollBack(t *testing.T) {
	methodCore := wire.New(wire.Options{})
	defer methodCore.Close()
	svc.Register(methodCore, &svc.Deps{})
	method, ok := methodCore.Lookup("typing_statistics")
	if !ok {
		t.Fatal("typing_statistics is not registered")
	}
	fallback := wire.New(wire.Options{Platform: "synthetic"})
	defer fallback.Close()
	fallback.Handle(method, func(context.Context, json.RawMessage) (any, error) {
		return "rust", nil
	})
	request := []byte(`{"directory":"` + filepath.Join(t.TempDir(), "statistics") + `","action":{"operation":"load"}}`)
	t.Setenv(router.EnvRoute, "")
	selected, err := router.New(fallback, svc.RouterOptions(&svc.Deps{}))
	if err != nil {
		t.Fatal(err)
	}
	defer selected.Close()
	if selected.State("typing_statistics") != router.Go {
		t.Fatalf("default route = %s", selected.State("typing_statistics"))
	}
	raw, err := selected.Call(context.Background(), "typing_statistics", request)
	if err != nil || !json.Valid(raw) {
		t.Fatalf("Go response = %s, err=%v", raw, err)
	}
	t.Setenv(router.EnvRoute, "typing_statistics=rust")
	rolled, err := router.New(fallback, svc.RouterOptions(&svc.Deps{}))
	if err != nil {
		t.Fatal(err)
	}
	defer rolled.Close()
	if rolled.State("typing_statistics") != router.Rust {
		t.Fatalf("rollback route = %s", rolled.State("typing_statistics"))
	}
	raw, err = rolled.Call(context.Background(), "typing_statistics", request)
	if err != nil || string(raw) != `{"ok":true,"value":"rust"}` {
		t.Fatalf("Rust rollback = %s, err=%v", raw, err)
	}
}
