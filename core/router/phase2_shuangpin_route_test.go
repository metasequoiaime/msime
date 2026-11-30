//go:build darwin || (linux && !android) || windows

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

func TestShuangpinRoutesUseGoWithoutEngineAndAllowExplicitRollback(t *testing.T) {
	methods := []string{"settings.builtin_shuangpin_table", "settings.validate_shuangpin_custom_profile"}
	methodCore := wire.New(wire.Options{})
	defer methodCore.Close()
	svc.Register(methodCore, &svc.Deps{Getenv: func(string) string { return "" }})
	lookups := make(map[string]wire.Method, len(methods))
	for _, name := range methods {
		method, ok := methodCore.Lookup(name)
		if !ok {
			t.Fatal("method is not registered", name)
		}
		lookups[name] = method
	}
	var rustCalls atomic.Int64
	newFallback := func() *wire.Core {
		fallback := wire.New(wire.Options{Platform: "synthetic"})
		for _, name := range methods {
			name := name
			fallback.Handle(lookups[name], func(context.Context, json.RawMessage) (any, error) {
				rustCalls.Add(1)
				return map[string]string{"phase2_owner": "rust", "method": name}, nil
			})
		}
		return fallback
	}
	callParams := map[string][]byte{
		"settings.builtin_shuangpin_table":           []byte(`{"name":"xiaohe"}`),
		"settings.validate_shuangpin_custom_profile": []byte(`{"profile":{}}`),
	}

	fallback := newFallback()
	selected, err := router.New(fallback, svc.RouterOptions(&svc.Deps{Getenv: func(string) string { return "" }}))
	if err != nil {
		t.Fatal(err)
	}
	defer selected.Close()
	for _, name := range methods {
		if selected.State(name) != router.Go {
			t.Fatalf("%s default route = %s", name, selected.State(name))
		}
		raw, err := selected.Call(context.Background(), name, callParams[name])
		if err != nil {
			t.Fatal(err)
		}
		if !json.Valid(raw) || !jsonContainsOK(raw) || rustCalls.Load() != 0 {
			t.Fatalf("%s Go response = %s, Rust calls=%d", name, raw, rustCalls.Load())
		}
	}

	t.Setenv(router.EnvRoute, "settings.builtin_shuangpin_table=rust,settings.validate_shuangpin_custom_profile=rust")

	fallback = newFallback()
	selected, err = router.New(fallback, svc.RouterOptions(&svc.Deps{Getenv: func(string) string { return "" }}))
	if err != nil {
		t.Fatal(err)
	}
	defer selected.Close()
	for _, name := range methods {
		if selected.State(name) != router.Rust {
			t.Fatalf("%s explicit rollback route = %s", name, selected.State(name))
		}
		raw, err := selected.Call(context.Background(), name, callParams[name])
		if err != nil {
			t.Fatal(err)
		}
		if !jsonContainsRustMarker(raw, name) {
			t.Fatalf("%s Rust fallback = %s", name, raw)
		}
	}
}

func jsonContainsOK(raw []byte) bool {
	var envelope struct {
		OK bool `json:"ok"`
	}
	return json.Unmarshal(raw, &envelope) == nil && envelope.OK
}

func jsonContainsRustMarker(raw []byte, method string) bool {
	var envelope struct {
		OK    bool `json:"ok"`
		Value struct {
			Owner  string `json:"phase2_owner"`
			Method string `json:"method"`
		} `json:"value"`
	}
	return json.Unmarshal(raw, &envelope) == nil && envelope.OK && envelope.Value.Owner == "rust" && envelope.Value.Method == method
}
