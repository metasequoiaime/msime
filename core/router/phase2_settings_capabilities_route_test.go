//go:build darwin || (linux && !android)

package router_test

import (
	"context"
	"encoding/json"
	"runtime"
	"testing"

	"msime/core/base/hostplatform"
	"msime/core/router"
	"msime/core/svc"
	"msime/core/wire"
)

func TestSettingsHostCapabilitiesUsesGoRoute(t *testing.T) {
	platform := hostplatform.Linux
	if runtime.GOOS == "darwin" {
		platform = hostplatform.MacOS
	}
	deps := &svc.Deps{
		HostParams: func() (svc.HostParams, bool) {
			return svc.HostParams{Platform: platform}, true
		},
		Getenv: func(string) string { return "" },
	}
	fallback := wire.New(wire.Options{Platform: "synthetic"})
	defer fallback.Close()
	selected, err := router.New(fallback, svc.RouterOptions(deps))
	if err != nil {
		t.Fatal(err)
	}
	defer selected.Close()
	if selected.State("settings.host_capabilities") != router.Go {
		t.Fatalf("settings.host_capabilities route = %s", selected.State("settings.host_capabilities"))
	}
	params, err := json.Marshal(map[string]string{"platform": platform.AsStr()})
	if err != nil {
		t.Fatal(err)
	}
	raw, err := selected.Call(context.Background(), "settings.host_capabilities", params)
	if err != nil {
		t.Fatal(err)
	}
	var envelope struct {
		OK    bool            `json:"ok"`
		Value json.RawMessage `json:"value"`
	}
	if err := json.Unmarshal(raw, &envelope); err != nil {
		t.Fatal(err)
	}
	if !envelope.OK || len(envelope.Value) == 0 || string(envelope.Value) == "null" {
		t.Fatalf("settings.host_capabilities = %s", raw)
	}
}
