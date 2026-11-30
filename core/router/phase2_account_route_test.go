package router_test

import (
	"context"
	"encoding/json"
	"runtime"
	"testing"

	"msime/core/netx"
	"msime/core/router"
	"msime/core/svc"
	"msime/core/wire"
)

func TestAccountRouteUsesGoForReadOnlyStatusAndCanRollBack(t *testing.T) {
	if runtime.GOOS != "darwin" && runtime.GOOS != "linux" && runtime.GOOS != "windows" {
		t.Skip("platform-specific route test")
	}
	methodCore := wire.New(wire.Options{})
	defer methodCore.Close()
	svc.Register(methodCore, &svc.Deps{})
	method, ok := methodCore.Lookup("account")
	if !ok {
		t.Fatal("account is not registered")
	}
	fallback := wire.New(wire.Options{Platform: runtime.GOOS})
	defer fallback.Close()
	fallback.Handle(method, func(context.Context, json.RawMessage) (any, error) {
		return map[string]string{"phase2_owner": "rust"}, nil
	})
	network := netx.NewService(netx.Options{})
	defer network.Close()
	t.Setenv(router.EnvRoute, "")
	selected, err := router.New(fallback, svc.RouterOptions(&svc.Deps{Network: network}))
	if err != nil {
		t.Fatal(err)
	}
	defer selected.Close()
	if selected.State("account") != router.Go {
		t.Fatalf("default route = %s", selected.State("account"))
	}
	raw, err := selected.Call(context.Background(), "account", []byte(`{"directory":"/synthetic","action":{"operation":"status"}}`))
	if err != nil || string(raw) != `{"ok":true,"value":{"user":null}}` {
		t.Fatalf("Go response = %s, err=%v", raw, err)
	}
	t.Setenv(router.EnvRoute, "account=rust")
	rolled, err := router.New(fallback, svc.RouterOptions(&svc.Deps{Network: network}))
	if err != nil {
		t.Fatal(err)
	}
	defer rolled.Close()
	if rolled.State("account") != router.Rust {
		t.Fatalf("rollback route = %s", rolled.State("account"))
	}
	raw, err = rolled.Call(context.Background(), "account", []byte(`{"directory":"/synthetic","action":{"operation":"status"}}`))
	if err != nil || string(raw) != `{"ok":true,"value":{"phase2_owner":"rust"}}` {
		t.Fatalf("Rust rollback = %s, err=%v", raw, err)
	}
}
