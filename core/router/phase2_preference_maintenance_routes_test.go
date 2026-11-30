//go:build darwin || (linux && !android) || windows

package router_test

import (
	"context"
	"encoding/json"
	"testing"

	"msime/core/router"
	"msime/core/svc"
	"msime/core/wire"
)

func TestPreferenceMaintenanceRoutesUseGoOnDesktopAndCanRollBack(t *testing.T) {
	methods := []string{"recover_preferences", "repair_preferences", "restore_default_preferences", "save_preferences"}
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
	newFallback := func() *wire.Core {
		fallback := wire.New(wire.Options{Platform: "synthetic"})
		for _, name := range methods {
			name := name
			fallback.Handle(lookups[name], func(context.Context, json.RawMessage) (any, error) {
				return map[string]string{"phase2_owner": "rust", "method": name}, nil
			})
		}
		return fallback
	}
	params := map[string][]byte{
		"recover_preferences":         []byte(`"relative"`),
		"repair_preferences":          []byte(`"relative"`),
		"restore_default_preferences": []byte(`{"directory":"relative","expected_revision":0}`),
		"save_preferences":            []byte(`{"directory":"relative","expected_revision":0,"snapshot":{}}`),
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
			t.Fatalf("%s default route = %s", name, selected.State(name))
		}
		raw, err := selected.Call(context.Background(), name, params[name])
		if err != nil {
			t.Fatal(name, err)
		}
		var envelope struct {
			OK    bool   `json:"ok"`
			Error string `json:"error"`
		}
		if json.Unmarshal(raw, &envelope) != nil || envelope.OK || envelope.Error == "" {
			t.Fatalf("%s Go response = %s", name, raw)
		}
	}
	for _, name := range methods {
		t.Run(name+" rollback", func(t *testing.T) {
			t.Setenv(router.EnvRoute, name+"=rust")
			rolled, err := router.New(newFallback(), svc.RouterOptions(deps))
			if err != nil {
				t.Fatal(err)
			}
			defer rolled.Close()
			if rolled.State(name) != router.Rust {
				t.Fatalf("%s rollback route = %s", name, rolled.State(name))
			}
			raw, err := rolled.Call(context.Background(), name, params[name])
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
			if json.Unmarshal(raw, &envelope) != nil || !envelope.OK || envelope.Value.Owner != "rust" || envelope.Value.Method != name {
				t.Fatalf("%s rollback response = %s", name, raw)
			}
		})
	}
}
