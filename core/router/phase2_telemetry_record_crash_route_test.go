//go:build linux && !android

package router_test

import (
	"context"
	"encoding/json"
	"testing"

	"msime/core/router"
	"msime/core/svc"
	"msime/core/wire"
)

func TestTelemetryRecordCrashRouteUsesGoBeforeStorage(t *testing.T) {
	methodCore := wire.New(wire.Options{})
	defer methodCore.Close()
	svc.Register(methodCore, &svc.Deps{})
	method, ok := methodCore.Lookup("telemetry_record_crash")
	if !ok {
		t.Fatal("telemetry_record_crash is not registered")
	}
	fallback := wire.New(wire.Options{Platform: "linux"})
	defer fallback.Close()
	fallback.Handle(method, func(context.Context, json.RawMessage) (any, error) {
		return map[string]string{"phase2_owner": "rust"}, nil
	})
	selected, err := router.New(fallback, svc.RouterOptions(&svc.Deps{}))
	if err != nil {
		t.Fatal(err)
	}
	defer selected.Close()
	if selected.State("telemetry_record_crash") != router.Go {
		t.Fatalf("default route = %s", selected.State("telemetry_record_crash"))
	}
	raw, err := selected.Call(context.Background(), "telemetry_record_crash", []byte(`{"directory":"relative","message":"synthetic"}`))
	if err != nil || string(raw) != `{"error":"invalid telemetry input","ok":false}` {
		t.Fatalf("Go response = %s, err=%v", raw, err)
	}
}
