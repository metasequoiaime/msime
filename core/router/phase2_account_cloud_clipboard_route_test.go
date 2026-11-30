package router_test

import (
	"context"
	"encoding/json"
	"runtime"
	"testing"

	"msime/core/router"
	"msime/core/svc"
	"msime/core/wire"
)

func TestAccountCloudClipboardRouteUsesGoAndCanRollBack(t *testing.T) {
	if runtime.GOOS != "darwin" && runtime.GOOS != "linux" && runtime.GOOS != "windows" {
		t.Skip("platform-specific route test")
	}
	methodCore := wire.New(wire.Options{})
	defer methodCore.Close()
	svc.Register(methodCore, &svc.Deps{})
	method, ok := methodCore.Lookup("account_cloud_clipboard")
	if !ok {
		t.Fatal("account_cloud_clipboard is not registered")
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
	if selected.State("account_cloud_clipboard") != router.Go {
		t.Fatalf("default route = %s", selected.State("account_cloud_clipboard"))
	}
	raw, err := selected.Call(context.Background(), "account_cloud_clipboard", []byte(`{"directory":"relative","action":{"operation":"list"}}`))
	if err != nil || string(raw) != `{"error":"account_invalid","ok":false}` {
		t.Fatalf("Go response = %s, err=%v", raw, err)
	}
	t.Setenv(router.EnvRoute, "account_cloud_clipboard=rust")
	rolled, err := router.New(fallback, svc.RouterOptions(&svc.Deps{}))
	if err != nil {
		t.Fatal(err)
	}
	defer rolled.Close()
	if rolled.State("account_cloud_clipboard") != router.Rust {
		t.Fatalf("rollback route = %s", rolled.State("account_cloud_clipboard"))
	}
	raw, err = rolled.Call(context.Background(), "account_cloud_clipboard", []byte(`{"directory":"relative","action":{"operation":"list"}}`))
	if err != nil || string(raw) != `{"ok":true,"value":{"phase2_owner":"rust"}}` {
		t.Fatalf("Rust rollback = %s, err=%v", raw, err)
	}
}
