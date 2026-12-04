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

func TestMacosDictionaryHooksUseGoRoutesAndCanRollBack(t *testing.T) {
	methods := []string{"dictionary.settings", "dictionary.sync"}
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
	params := map[string][]byte{
		"dictionary.settings": []byte(`null`),
		"dictionary.sync":     []byte(`{"host_options":"/synthetic/missing.json","account_directory":"/synthetic","action":{"operation":"status"}}`),
	}
	deps := &svc.Deps{Getenv: func(string) string { return "" }}

	t.Setenv(router.EnvRoute, "")
	selected, err := router.New(newFallback(), svc.RouterOptions(deps))
	if err != nil {
		t.Fatal(err)
	}
	defer selected.Close()
	for _, name := range methods {
		if selected.State(name) != router.Go {
			t.Fatalf("%s route = %s", name, selected.State(name))
		}
		raw, err := selected.Call(context.Background(), name, params[name])
		if err != nil {
			t.Fatal(name, err)
		}
		// dictionary.settings 与 dictionary.sync 都由 Go 包装处理，显式回退测试在下面单独覆盖。
		if name == "dictionary.settings" {
			if string(raw) != `{"detail":"invalid type: null, expected struct SettingsParams at line 1 column 4","error":"dispatch_invalid_params","method":"dictionary.settings","ok":false}` {
				t.Fatalf("%s Go response = %s", name, raw)
			}
			continue
		}
		if string(raw) != `{"error":"storage","ok":false}` {
			t.Fatalf("%s Go wrapper response = %s", name, raw)
		}
	}
	if rustCalls.Load() != 0 {
		t.Fatalf("Go wrappers called Rust %d times", rustCalls.Load())
	}

	for _, name := range methods {
		t.Run(name+" rollback", func(t *testing.T) {
			t.Setenv(router.EnvRoute, name+"=rust")
			selected, err := router.New(newFallback(), svc.RouterOptions(deps))
			if err != nil {
				t.Fatal(err)
			}
			defer selected.Close()
			if selected.State(name) != router.Rust {
				t.Fatalf("%s rollback route = %s", name, selected.State(name))
			}
			raw, err := selected.Call(context.Background(), name, params[name])
			if err != nil {
				t.Fatal(err)
			}
			if !macosDictionaryRustMarker(raw, name) {
				t.Fatalf("%s rollback = %s", name, raw)
			}
		})
	}
}

func macosDictionaryRustMarker(raw []byte, method string) bool {
	var envelope struct {
		OK    bool `json:"ok"`
		Value struct {
			Owner  string `json:"phase2_owner"`
			Method string `json:"method"`
		} `json:"value"`
	}
	if json.Unmarshal(raw, &envelope) != nil {
		return false
	}
	return envelope.OK && envelope.Value.Owner == "rust" && envelope.Value.Method == method
}
