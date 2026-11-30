//go:build linux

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

func TestVoiceProviderControlRoutesUseGoAndCanRollBack(t *testing.T) {
	for _, methodName := range []string{"voice_provider_cancel", "voice_provider_stop"} {
		t.Run(methodName, func(t *testing.T) {
			methodCore := wire.New(wire.Options{})
			defer methodCore.Close()
			svc.Register(methodCore, &svc.Deps{})
			method, ok := methodCore.Lookup(methodName)
			if !ok {
				t.Fatal("method is not registered")
			}
			fallback := wire.New(wire.Options{Platform: runtime.GOOS})
			defer fallback.Close()
			fallback.Handle(method, func(context.Context, json.RawMessage) (any, error) {
				return map[string]string{"phase2_owner": "rust"}, nil
			})
			params := []byte(`{"socket_path":"relative/provider","generation":1}`)
			t.Setenv(router.EnvRoute, "")
			selected, err := router.New(fallback, svc.RouterOptions(&svc.Deps{}))
			if err != nil {
				t.Fatal(err)
			}
			defer selected.Close()
			if selected.State(methodName) != router.Go {
				t.Fatalf("default route = %s", selected.State(methodName))
			}
			raw, err := selected.Call(context.Background(), methodName, params)
			if err != nil || string(raw) == `{"ok":true,"value":{"phase2_owner":"rust"}}` {
				t.Fatalf("Go response = %s, err=%v", raw, err)
			}
			t.Setenv(router.EnvRoute, methodName+"=rust")
			rolled, err := router.New(fallback, svc.RouterOptions(&svc.Deps{}))
			if err != nil {
				t.Fatal(err)
			}
			defer rolled.Close()
			if rolled.State(methodName) != router.Rust {
				t.Fatalf("rollback route = %s", rolled.State(methodName))
			}
			raw, err = rolled.Call(context.Background(), methodName, params)
			if err != nil || string(raw) != `{"ok":true,"value":{"phase2_owner":"rust"}}` {
				t.Fatalf("Rust rollback = %s, err=%v", raw, err)
			}
		})
	}
}
