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

func TestNineKeyShuangpinLayoutRouteUsesGoAndCanRollBack(t *testing.T) {
	if runtime.GOOS != "darwin" && runtime.GOOS != "linux" && runtime.GOOS != "windows" && runtime.GOOS != "android" {
		t.Skip("platform-specific route test")
	}
	methodCore := wire.New(wire.Options{})
	defer methodCore.Close()
	svc.Register(methodCore, &svc.Deps{})
	method, ok := methodCore.Lookup("nine_key_shuangpin_layout")
	if !ok {
		t.Fatal("nine_key_shuangpin_layout is not registered")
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
	if selected.State("nine_key_shuangpin_layout") != router.Go {
		t.Fatalf("default route = %s", selected.State("nine_key_shuangpin_layout"))
	}
	raw, err := selected.Call(context.Background(), "nine_key_shuangpin_layout", []byte(`{"profile":"migala3"}`))
	if err != nil || !json.Valid(raw) || string(raw) == `{"ok":true,"value":{"phase2_owner":"rust"}}` {
		t.Fatalf("Go response = %s, err=%v", raw, err)
	}
	t.Setenv(router.EnvRoute, "nine_key_shuangpin_layout=rust")
	rolled, err := router.New(fallback, svc.RouterOptions(&svc.Deps{}))
	if err != nil {
		t.Fatal(err)
	}
	defer rolled.Close()
	if rolled.State("nine_key_shuangpin_layout") != router.Rust {
		t.Fatalf("rollback route = %s", rolled.State("nine_key_shuangpin_layout"))
	}
	raw, err = rolled.Call(context.Background(), "nine_key_shuangpin_layout", []byte(`{"profile":"migala3"}`))
	if err != nil || string(raw) != `{"ok":true,"value":{"phase2_owner":"rust"}}` {
		t.Fatalf("Rust rollback = %s, err=%v", raw, err)
	}
}
