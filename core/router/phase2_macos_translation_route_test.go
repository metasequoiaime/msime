//go:build darwin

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

func TestMacosTranslationLanguagesUsesGoRouteAndCanRollBack(t *testing.T) {
	name := "macos.on_device_translation_languages"
	methodCore := wire.New(wire.Options{})
	defer methodCore.Close()
	svc.Register(methodCore, &svc.Deps{Getenv: func(string) string { return "" }})
	method, ok := methodCore.Lookup(name)
	if !ok {
		t.Fatal("method is not registered", name)
	}
	var rustCalls atomic.Int64
	newFallback := func() *wire.Core {
		fallback := wire.New(wire.Options{Platform: "synthetic"})
		fallback.Handle(method, func(context.Context, json.RawMessage) (any, error) {
			rustCalls.Add(1)
			return map[string]string{"phase2_owner": "rust", "method": name}, nil
		})
		return fallback
	}
	deps := &svc.Deps{Getenv: func(string) string { return "" }}

	t.Setenv(router.EnvRoute, "")
	fallback := newFallback()
	selected, err := router.New(fallback, svc.RouterOptions(deps))
	if err != nil {
		t.Fatal(err)
	}
	defer selected.Close()
	if selected.State(name) != router.Go {
		t.Fatalf("%s route = %s", name, selected.State(name))
	}
	// 合法调用会读取用户 defaults，本入口只锁定路由选择，不读取真实用户环境。
	if rustCalls.Load() != 0 {
		t.Fatalf("route setup called Rust %d times", rustCalls.Load())
	}

	t.Setenv(router.EnvRoute, name+"=rust")
	fallback = newFallback()
	selected, err = router.New(fallback, svc.RouterOptions(deps))
	if err != nil {
		t.Fatal(err)
	}
	defer selected.Close()
	if selected.State(name) != router.Rust {
		t.Fatalf("rollback route = %s", selected.State(name))
	}
	raw, err := selected.Call(context.Background(), name, []byte(`null`))
	if err != nil {
		t.Fatal(err)
	}
	var envelope struct {
		OK    bool `json:"ok"`
		Value struct {
			Owner  string `json:"phase2_owner"`
			Method string `json:"method"`
		} `json:"value"`
	}
	if json.Unmarshal(raw, &envelope) != nil || !envelope.OK || envelope.Value.Owner != "rust" || envelope.Value.Method != name || rustCalls.Load() != 1 {
		t.Fatalf("Rust rollback = %s, calls=%d", raw, rustCalls.Load())
	}
}

func TestMacosTranslationLanguageSettingsUsesGoRouteAndCanRollBack(t *testing.T) {
	name := "macos.open_translation_language_settings"
	methodCore := wire.New(wire.Options{})
	defer methodCore.Close()
	svc.Register(methodCore, &svc.Deps{Getenv: func(string) string { return "" }})
	method, ok := methodCore.Lookup(name)
	if !ok {
		t.Fatal("method is not registered", name)
	}
	var rustCalls atomic.Int64
	newFallback := func() *wire.Core {
		fallback := wire.New(wire.Options{Platform: "synthetic"})
		fallback.Handle(method, func(context.Context, json.RawMessage) (any, error) {
			rustCalls.Add(1)
			return map[string]string{"phase2_owner": "rust", "method": name}, nil
		})
		return fallback
	}
	deps := &svc.Deps{Getenv: func(string) string { return "" }}
	t.Setenv(router.EnvRoute, "")
	fallback := newFallback()
	selected, err := router.New(fallback, svc.RouterOptions(deps))
	if err != nil {
		t.Fatal(err)
	}
	defer selected.Close()
	if selected.State(name) != router.Go {
		t.Fatalf("%s route = %s", name, selected.State(name))
	}
	t.Setenv(router.EnvRoute, name+"=rust")
	fallback = newFallback()
	selected, err = router.New(fallback, svc.RouterOptions(deps))
	if err != nil {
		t.Fatal(err)
	}
	defer selected.Close()
	if selected.State(name) != router.Rust {
		t.Fatalf("rollback route = %s", selected.State(name))
	}
	raw, err := selected.Call(context.Background(), name, []byte(`null`))
	if err != nil {
		t.Fatal(err)
	}
	var envelope struct {
		OK    bool `json:"ok"`
		Value struct {
			Owner  string `json:"phase2_owner"`
			Method string `json:"method"`
		} `json:"value"`
	}
	if json.Unmarshal(raw, &envelope) != nil || !envelope.OK || envelope.Value.Owner != "rust" || envelope.Value.Method != name || rustCalls.Load() != 1 {
		t.Fatalf("Rust rollback = %s, calls=%d", raw, rustCalls.Load())
	}
}
