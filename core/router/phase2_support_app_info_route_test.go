//go:build darwin || (linux && !android)

package router_test

import (
	"context"
	"encoding/json"
	"sync/atomic"
	"testing"

	"msime/core/router"
	"msime/core/svc"
	"msime/core/wire"
)

func TestSupportAppInfoUsesGoRouteAndCanRollBack(t *testing.T) {
	methodCore := wire.New(wire.Options{})
	defer methodCore.Close()
	svc.Register(methodCore, &svc.Deps{Getenv: func(string) string { return "" }})
	method, ok := methodCore.Lookup("support.app_info")
	if !ok {
		t.Fatal("support.app_info is not registered")
	}

	var rustCalls atomic.Int64
	newFallback := func() *wire.Core {
		fallback := wire.New(wire.Options{Platform: "synthetic"})
		fallback.Handle(method, func(context.Context, json.RawMessage) (any, error) {
			rustCalls.Add(1)
			return map[string]string{"phase2_owner": "rust"}, nil
		})
		return fallback
	}

	t.Run("default_go", func(t *testing.T) {
		t.Setenv(router.EnvRoute, "")
		fallback := newFallback()
		defer fallback.Close()
		selected, err := router.New(fallback, svc.RouterOptions(&svc.Deps{Getenv: func(string) string { return "" }}))
		if err != nil {
			t.Fatal(err)
		}
		defer selected.Close()
		if selected.State("support.app_info") != router.Go {
			t.Fatalf("support.app_info route = %s", selected.State("support.app_info"))
		}
		raw, err := selected.Call(context.Background(), "support.app_info", []byte("null"))
		if err != nil {
			t.Fatal(err)
		}
		var envelope struct {
			OK    bool `json:"ok"`
			Value struct {
				Version string `json:"version"`
			} `json:"value"`
		}
		if err := json.Unmarshal(raw, &envelope); err != nil {
			t.Fatal(err)
		}
		if !envelope.OK || envelope.Value.Version == "" {
			t.Fatalf("support.app_info = %s", raw)
		}
		if rustCalls.Load() != 0 {
			t.Fatalf("Go route called Rust %d times", rustCalls.Load())
		}
	})

	t.Run("explicit_rust", func(t *testing.T) {
		t.Setenv(router.EnvRoute, "support.app_info=rust")
		fallback := newFallback()
		defer fallback.Close()
		selected, err := router.New(fallback, svc.RouterOptions(&svc.Deps{Getenv: func(string) string { return "" }}))
		if err != nil {
			t.Fatal(err)
		}
		defer selected.Close()
		if selected.State("support.app_info") != router.Rust {
			t.Fatalf("support.app_info rollback route = %s", selected.State("support.app_info"))
		}
		raw, err := selected.Call(context.Background(), "support.app_info", []byte("null"))
		if err != nil {
			t.Fatal(err)
		}
		if !json.Valid(raw) || !supportAppInfoRouteContainsRustMarker(raw) {
			t.Fatalf("Rust rollback = %s", raw)
		}
		if rustCalls.Load() != 1 {
			t.Fatalf("Rust rollback calls = %d", rustCalls.Load())
		}
	})
}

func supportAppInfoRouteContainsRustMarker(raw []byte) bool {
	return string(raw) == `{"ok":true,"value":{"phase2_owner":"rust"}}`
}
