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

func TestMacosApplicationInfoUsesGoRoutesAndCanRollBackWithoutReadingApps(t *testing.T) {
	methods := []string{"macos.application_info", "macos.application_names", "macos.enabled_input_modes", "macos.open_directory", "macos.open_input_source_settings", "macos.shuangpin_keymap_legacy"}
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
		"macos.application_info":           []byte(`{"path":"relative"}`),
		"macos.application_names":          []byte(`{"bundle_identifiers":"synthetic"}`),
		"macos.enabled_input_modes":        []byte(`{"unexpected":true}`),
		"macos.open_directory":             []byte(`{"path":"relative"}`),
		"macos.open_input_source_settings": []byte(`{"unexpected":true}`),
		"macos.shuangpin_keymap_legacy":    []byte(`{"unexpected":true}`),
	}
	deps := &svc.Deps{Getenv: func(string) string { return "" }}

	t.Setenv(router.EnvRoute, "")
	fallback := newFallback()
	selected, err := router.New(fallback, svc.RouterOptions(deps))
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
		if !json.Valid(raw) || !macosAppsRouteInvalidParams(raw, name) {
			t.Fatalf("%s Go route = %s", name, raw)
		}
	}
	if rustCalls.Load() != 0 {
		t.Fatalf("Go routes called Rust %d times", rustCalls.Load())
	}

	for _, name := range methods {
		t.Run(name+" rollback", func(t *testing.T) {
			t.Setenv(router.EnvRoute, name+"=rust")
			fallback := newFallback()
			defer fallback.Close()
			selected, err := router.New(fallback, svc.RouterOptions(deps))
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
			if !macosAppsRouteRustMarker(raw, name) {
				t.Fatalf("%s rollback = %s", name, raw)
			}
		})
	}
}

func macosAppsRouteInvalidParams(raw []byte, method string) bool {
	var envelope struct {
		OK     bool   `json:"ok"`
		Error  string `json:"error"`
		Method string `json:"method"`
	}
	if json.Unmarshal(raw, &envelope) != nil || envelope.OK || envelope.Method != method {
		return false
	}
	return envelope.Error == "dispatch_invalid_params"
}

func macosAppsRouteRustMarker(raw []byte, method string) bool {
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
