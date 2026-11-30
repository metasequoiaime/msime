//go:build darwin || (linux && !android)

package router_test

import (
	"context"
	"encoding/json"
	"runtime"
	"sync/atomic"
	"testing"

	"msime/core/base/hostplatform"
	"msime/core/router"
	"msime/core/svc"
	"msime/core/wire"
)

func TestDesktopVoiceCaptureDevicesUsesGoRouteAndCanRollBack(t *testing.T) {
	platform := hostplatform.Linux
	if runtime.GOOS == "darwin" {
		platform = hostplatform.MacOS
	}
	methodCore := wire.New(wire.Options{})
	defer methodCore.Close()
	svc.Register(methodCore, &svc.Deps{Getenv: func(string) string { return "" }})
	method, ok := methodCore.Lookup("desktop.voice_capture_devices")
	if !ok {
		t.Fatal("desktop.voice_capture_devices is not registered")
	}
	var rustCalls atomic.Int64
	newFallback := func() *wire.Core {
		fallback := wire.New(wire.Options{Platform: "synthetic"})
		fallback.Handle(method, func(context.Context, json.RawMessage) (any, error) {
			rustCalls.Add(1)
			return map[string]string{"phase2_owner": "rust"}, nil
		})
		return fallback
	}
	deps := &svc.Deps{
		Getenv: func(string) string { return "" },
		HostParams: func() (svc.HostParams, bool) {
			return svc.HostParams{Platform: platform}, true
		},
	}

	t.Setenv(router.EnvRoute, "")
	fallback := newFallback()
	selected, err := router.New(fallback, svc.RouterOptions(deps))
	if err != nil {
		t.Fatal(err)
	}
	defer selected.Close()
	if selected.State("desktop.voice_capture_devices") != router.Go {
		t.Fatalf("desktop.voice_capture_devices route = %s", selected.State("desktop.voice_capture_devices"))
	}
	// Invalid parameters are rejected before the platform lister runs, so this entry test never exposes real device data.
	raw, err := selected.Call(context.Background(), "desktop.voice_capture_devices", []byte(`{"unexpected":true}`))
	if err != nil {
		t.Fatal(err)
	}
	if string(raw) != `{"detail":"takes no params","error":"dispatch_invalid_params","method":"desktop.voice_capture_devices","ok":false}` {
		t.Fatalf("Go route = %s", raw)
	}
	if rustCalls.Load() != 0 {
		t.Fatalf("Go route called Rust %d times", rustCalls.Load())
	}

	t.Setenv(router.EnvRoute, "desktop.voice_capture_devices=rust")
	fallback = newFallback()
	selected, err = router.New(fallback, svc.RouterOptions(deps))
	if err != nil {
		t.Fatal(err)
	}
	defer selected.Close()
	if selected.State("desktop.voice_capture_devices") != router.Rust {
		t.Fatalf("rollback route = %s", selected.State("desktop.voice_capture_devices"))
	}
	raw, err = selected.Call(context.Background(), "desktop.voice_capture_devices", []byte(`null`))
	if err != nil {
		t.Fatal(err)
	}
	if string(raw) != `{"ok":true,"value":{"phase2_owner":"rust"}}` || rustCalls.Load() != 1 {
		t.Fatalf("Rust rollback = %s, calls=%d", raw, rustCalls.Load())
	}
}
