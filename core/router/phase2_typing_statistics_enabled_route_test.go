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

func TestTypingStatisticsEnabledRouteUsesGoAndCanRollBack(t *testing.T) {
	methodCore := wire.New(wire.Options{})
	defer methodCore.Close()
	svc.Register(methodCore, &svc.Deps{})
	method, ok := methodCore.Lookup("typing_statistics_enabled")
	if !ok {
		t.Fatal("typing_statistics_enabled is not registered")
	}
	fallback := wire.New(wire.Options{Platform: "synthetic"})
	defer fallback.Close()
	fallback.Handle(method, func(context.Context, json.RawMessage) (any, error) {
		return "rust", nil
	})
	request := []byte(`"` + filepath.Join(t.TempDir(), "statistics") + `"`)
	t.Setenv(router.EnvRoute, "")
	selected, err := router.New(fallback, svc.RouterOptions(&svc.Deps{}))
	if err != nil {
		t.Fatal(err)
	}
	defer selected.Close()
	if selected.State("typing_statistics_enabled") != router.Go {
		t.Fatalf("default route = %s", selected.State("typing_statistics_enabled"))
	}
	raw, err := selected.Call(context.Background(), "typing_statistics_enabled", request)
	if err != nil || string(raw) != `{"ok":true,"value":0}` {
		t.Fatalf("Go response = %s, err=%v", raw, err)
	}
	t.Setenv(router.EnvRoute, "typing_statistics_enabled=rust")
	rolled, err := router.New(fallback, svc.RouterOptions(&svc.Deps{}))
	if err != nil {
		t.Fatal(err)
	}
	defer rolled.Close()
	if rolled.State("typing_statistics_enabled") != router.Rust {
		t.Fatalf("rollback route = %s", rolled.State("typing_statistics_enabled"))
	}
	raw, err = rolled.Call(context.Background(), "typing_statistics_enabled", request)
	if err != nil || string(raw) != `{"ok":true,"value":"rust"}` {
		t.Fatalf("Rust rollback = %s, err=%v", raw, err)
	}
}
