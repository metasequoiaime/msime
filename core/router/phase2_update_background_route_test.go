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

func TestUpdateBackgroundCheckRouteUsesGoBeforeStorage(t *testing.T) {
	methodCore := wire.New(wire.Options{})
	defer methodCore.Close()
	svc.Register(methodCore, &svc.Deps{})
	method, ok := methodCore.Lookup("update_background_check")
	if !ok {
		t.Fatal("update_background_check is not registered")
	}
	fallback := wire.New(wire.Options{Platform: "linux"})
	defer fallback.Close()
	fallback.Handle(method, func(context.Context, json.RawMessage) (any, error) {
		return map[string]string{"phase2_owner": "rust"}, nil
	})
	request := []byte(`{"directory":"relative","platform":"linux","current_version":"1.0.0"}`)
	selected, err := router.New(fallback, svc.RouterOptions(&svc.Deps{}))
	if err != nil {
		t.Fatal(err)
	}
	defer selected.Close()
	if selected.State("update_background_check") != router.Go {
		t.Fatalf("default route = %s", selected.State("update_background_check"))
	}
	raw, err := selected.Call(context.Background(), "update_background_check", request)
	if err != nil || string(raw) != `{"error":"invalid update check request","ok":false}` {
		t.Fatalf("Go response = %s, err=%v", raw, err)
	}
}
