//go:build android

package router_test

import (
	"context"
	"encoding/json"
	"testing"

	"msime/core/router"
	"msime/core/svc"
	"msime/core/wire"
)

func TestAndroidSupportAppInfoRouteUsesGoAndCanRollBack(t *testing.T) {
	methodCore := wire.New(wire.Options{})
	defer methodCore.Close()
	svc.Register(methodCore, &svc.Deps{})
	method, ok := methodCore.Lookup("support.app_info")
	if !ok { t.Fatal("support.app_info is not registered") }
	fallback := wire.New(wire.Options{Platform: "android"})
	defer fallback.Close()
	fallback.Handle(method, func(context.Context, json.RawMessage) (any, error) { return map[string]string{"phase2_owner":"rust"}, nil })
	params := []byte(`{"x":1}`)
	t.Setenv(router.EnvRoute, "")
	selected, err := router.New(fallback, svc.RouterOptions(&svc.Deps{}))
	if err != nil { t.Fatal(err) }
	defer selected.Close()
	if selected.State("support.app_info") != router.Go { t.Fatalf("default route = %s", selected.State("support.app_info")) }
	raw, err := selected.Call(context.Background(), "support.app_info", params)
	if err != nil || string(raw) != `{"detail":"takes no params","error":"dispatch_invalid_params","method":"support.app_info","ok":false}` { t.Fatalf("Go response = %s, err=%v", raw, err) }
	t.Setenv(router.EnvRoute, "support.app_info=rust")
	rolled, err := router.New(fallback, svc.RouterOptions(&svc.Deps{}))
	if err != nil { t.Fatal(err) }
	defer rolled.Close()
	if rolled.State("support.app_info") != router.Rust { t.Fatalf("rollback route = %s", rolled.State("support.app_info")) }
	raw, err = rolled.Call(context.Background(), "support.app_info", params)
	if err != nil || string(raw) != `{"ok":true,"value":{"phase2_owner":"rust"}}` { t.Fatalf("Rust rollback = %s, err=%v", raw, err) }
}
