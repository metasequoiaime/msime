package router_test

import (
	"context"
	"encoding/json"
	"runtime"
	"strings"
	"testing"

	"msime/core/router"
	"msime/core/svc"
	"msime/core/wire"
)

func TestTelemetryConsentRouteUsesGoAndCanRollBack(t *testing.T) {
	if runtime.GOOS != "darwin" && runtime.GOOS != "linux" && runtime.GOOS != "windows" && runtime.GOOS != "ios" {
		t.Skip("platform-specific route test")
	}
	methodCore := wire.New(wire.Options{})
	defer methodCore.Close()
	svc.Register(methodCore, &svc.Deps{})
	method, ok := methodCore.Lookup("telemetry_consent")
	if !ok {
		t.Fatal("telemetry_consent is not registered")
	}
	fallback := wire.New(wire.Options{Platform: runtime.GOOS})
	defer fallback.Close()
	fallback.Handle(method, func(context.Context, json.RawMessage) (any, error) {
		return map[string]string{"phase2_owner": "rust"}, nil
	})
	t.Setenv(router.EnvRoute, "")
	selected, err := router.New(fallback, svc.RouterOptions(&svc.Deps{}))
	if err != nil {
		t.Fatal(err)
	}
	defer selected.Close()
	if selected.State("telemetry_consent") != router.Go {
		t.Fatalf("default route = %s", selected.State("telemetry_consent"))
	}
	directory := t.TempDir()
	params := []byte(`{"directory":"` + directory + `"}`)
	raw, err := selected.Call(context.Background(), "telemetry_consent", params)
	if err != nil || !strings.Contains(string(raw), `{"ok":true,"value":{"enabled":true,"epoch":"`) {
		t.Fatalf("Go response = %s, err=%v", raw, err)
	}
	t.Setenv(router.EnvRoute, "telemetry_consent=rust")
	rolled, err := router.New(fallback, svc.RouterOptions(&svc.Deps{}))
	if err != nil {
		t.Fatal(err)
	}
	defer rolled.Close()
	if rolled.State("telemetry_consent") != router.Rust {
		t.Fatalf("rollback route = %s", rolled.State("telemetry_consent"))
	}
	raw, err = rolled.Call(context.Background(), "telemetry_consent", params)
	if err != nil || string(raw) != `{"ok":true,"value":{"phase2_owner":"rust"}}` {
		t.Fatalf("Rust rollback = %s, err=%v", raw, err)
	}
}
