//go:build linux && !android

package router_test

import (
	"context"
	"encoding/json"
	"path/filepath"
	"sync/atomic"
	"testing"

	"msime/core/router"
	"msime/core/svc"
	"msime/core/wire"
)

func TestLinuxCredentialsUsesGoRoutesAndCanRollBackWithoutReadingUserFiles(t *testing.T) {
	methods := []string{
		"linux.clear_ai_credential", "linux.clear_tencent_credential", "linux.clear_voice_credential",
		"linux.provider_credentials_status", "linux.save_ai_credential", "linux.save_tencent_credential", "linux.save_voice_credential",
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
		"linux.clear_ai_credential":         []byte(`{"unexpected":true}`),
		"linux.clear_tencent_credential":    []byte(`{"unexpected":true}`),
		"linux.clear_voice_credential":      []byte(`{"unexpected":true}`),
		"linux.provider_credentials_status": []byte(`{"unexpected":true}`),
		"linux.save_ai_credential":          []byte(`{"provider":"synthetic","unexpected":true}`),
		"linux.save_tencent_credential":     []byte(`{"region":"synthetic","unexpected":true}`),
		"linux.save_voice_credential":       []byte(`{"kind":"asr","unexpected":true}`),
	}
	deps := &svc.Deps{Getenv: func(string) string { return "" }}
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(t.TempDir(), "config"))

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
		if !json.Valid(raw) || !linuxCredentialsRouteResponse(raw, name) {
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
			if !linuxCredentialsRouteRustMarker(raw, name) {
				t.Fatalf("%s rollback = %s", name, raw)
			}
		})
	}
}

func linuxCredentialsRouteResponse(raw []byte, method string) bool {
	var envelope struct {
		OK     bool   `json:"ok"`
		Error  string `json:"error"`
		Method string `json:"method"`
	}
	if json.Unmarshal(raw, &envelope) != nil {
		return false
	}
	if method == "linux.clear_tencent_credential" || method == "linux.provider_credentials_status" {
		return envelope.OK
	}
	return !envelope.OK && envelope.Error == "dispatch_invalid_params" && envelope.Method == method
}

func linuxCredentialsRouteRustMarker(raw []byte, method string) bool {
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
