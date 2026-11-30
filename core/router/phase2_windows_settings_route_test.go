//go:build windows

package router_test

import (
	"context"
	"encoding/json"
	"testing"

	"msime/core/router"
	"msime/core/svc"
	"msime/core/wire"
)

func TestWindowsSettingsMethodsUseGoRoutesAndCanRollBack(t *testing.T) {
	methods := []string{"settings.export_personal_vocabulary", "settings.host_capabilities", "settings.host_paths", "settings.oobe_status", "settings.read_skin_stylesheet", "settings.restored_draft", "support.app_info"}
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
		"settings.export_personal_vocabulary": []byte(`{"directory":"relative"}`),
		"settings.host_capabilities":          []byte(`{"platform":7}`),
		"settings.host_paths":                 []byte(`{"unexpected":true}`),
		"settings.oobe_status":               []byte(`{"directory":"relative"}`),
		"settings.read_skin_stylesheet":      []byte(`{"directory":"relative","id":"x","relative":"x.css"}`),
		"settings.restored_draft":            []byte(`{"directory":"relative"}`),
		"support.app_info":                   []byte(`{"unexpected":true}`),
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
		if !windowsSettingsInvalidParams(raw, name) {
			t.Fatalf("%s Go response = %s", name, raw)
		}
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
			if !windowsSettingsRustMarker(raw, name) {
				t.Fatalf("%s rollback = %s", name, raw)
			}
		})
	}
}

func windowsSettingsInvalidParams(raw []byte, method string) bool {
	var envelope struct {
		OK     bool   `json:"ok"`
		Error  string `json:"error"`
		Method string `json:"method"`
	}
	if json.Unmarshal(raw, &envelope) != nil || envelope.OK || envelope.Method != method {
		return false
	}
	return envelope.Error == wire.CodeInvalidParams
}

func windowsSettingsRustMarker(raw []byte, method string) bool {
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
