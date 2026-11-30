//go:build linux && !android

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

func TestLinuxSetupUsesGoRoutesAndCanRollBackWithoutRunningSystemCommands(t *testing.T) {
	methods := []string{
		"linux.dictionary_downloads",
		"linux.open_fcitx5_configtool",
		"linux.open_input_method_settings",
		"linux.restart_input_method",
		"linux.run_dictionary_update",
		"linux.run_setup",
		"linux.setup_status",
	}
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
		"linux.dictionary_downloads":       []byte(`{"unexpected":true}`),
		"linux.open_fcitx5_configtool":     []byte(`{"unexpected":true}`),
		"linux.open_input_method_settings": []byte(`{"unexpected":true}`),
		"linux.restart_input_method":       []byte(`{"unexpected":true}`),
		"linux.run_dictionary_update":      []byte(`null`),
		"linux.run_setup":                  []byte(`{}`),
		"linux.setup_status":               []byte(`{"unexpected":true}`),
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
		if !json.Valid(raw) || !linuxSetupRouteInvalidParams(raw, name) {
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
			if name == "linux.run_setup" || name == "linux.run_dictionary_update" {
				return
			}
			raw, err := selected.Call(context.Background(), name, params[name])
			if err != nil {
				t.Fatal(err)
			}
			if !linuxSetupRouteRustMarker(raw, name) {
				t.Fatalf("%s rollback = %s", name, raw)
			}
		})
	}
}

func linuxSetupRouteInvalidParams(raw []byte, method string) bool {
	var envelope struct {
		OK     bool   `json:"ok"`
		Error  string `json:"error"`
		Method string `json:"method"`
	}
	if json.Unmarshal(raw, &envelope) != nil {
		return false
	}
	if envelope.OK || envelope.Method != method {
		return false
	}
	if envelope.Error == "dispatch_requires_job" {
		return method == "linux.run_setup" || method == "linux.run_dictionary_update"
	}
	return envelope.Error == "dispatch_invalid_params"
}

func linuxSetupRouteRustMarker(raw []byte, method string) bool {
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
