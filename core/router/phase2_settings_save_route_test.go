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

func TestSettingsSavePreferencesUsesGoAndCanRollBackToRust(t *testing.T) {
	methodCore := wire.New(wire.Options{})
	defer methodCore.Close()
	svc.Register(methodCore, &svc.Deps{Getenv: func(string) string { return "" }})
	method, ok := methodCore.Lookup("settings.save_preferences")
	if !ok {
		t.Fatal("settings.save_preferences is not registered")
	}

	newFallback := func() *wire.Core {
		fallback := wire.New(wire.Options{Platform: "synthetic"})
		fallback.Handle(method, func(context.Context, json.RawMessage) (any, error) {
			return map[string]string{"phase2_owner": "rust", "method": "settings.save_preferences"}, nil
		})
		return fallback
	}
	deps := &svc.Deps{Getenv: func(string) string { return "" }}
	params := []byte(`{"directory":"relative","expected_revision":0,"snapshot":{}}`)

	selected, err := router.New(newFallback(), svc.RouterOptions(deps))
	if err != nil {
		t.Fatal(err)
	}
	defer selected.Close()
	if selected.State("settings.save_preferences") != router.Go {
		t.Fatalf("default route = %s", selected.State("settings.save_preferences"))
	}
	raw, err := selected.Call(context.Background(), "settings.save_preferences", params)
	if err != nil {
		t.Fatal(err)
	}
	var goEnvelope struct {
		OK    bool   `json:"ok"`
		Error string `json:"error"`
	}
	if err := json.Unmarshal(raw, &goEnvelope); err != nil {
		t.Fatal(err)
	}
	if goEnvelope.OK || goEnvelope.Error != "preferences directory must be absolute" {
		t.Fatalf("Go response = %s", raw)
	}

	t.Setenv(router.EnvRoute, "settings.save_preferences=rust")
	selected, err = router.New(newFallback(), svc.RouterOptions(deps))
	if err != nil {
		t.Fatal(err)
	}
	defer selected.Close()
	if selected.State("settings.save_preferences") != router.Rust {
		t.Fatalf("rollback route = %s", selected.State("settings.save_preferences"))
	}
	raw, err = selected.Call(context.Background(), "settings.save_preferences", params)
	if err != nil {
		t.Fatal(err)
	}
	var rustEnvelope struct {
		OK    bool `json:"ok"`
		Value struct {
			Owner  string `json:"phase2_owner"`
			Method string `json:"method"`
		} `json:"value"`
	}
	if err := json.Unmarshal(raw, &rustEnvelope); err != nil || !rustEnvelope.OK || rustEnvelope.Value.Owner != "rust" || rustEnvelope.Value.Method != "settings.save_preferences" {
		t.Fatalf("Rust rollback response = %s", raw)
	}
}
