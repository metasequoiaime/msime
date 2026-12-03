//go:build ios || ohos

package router_test

import (
	"context"
	"encoding/json"
	"testing"

	"msime/core/router"
	"msime/core/svc"
	"msime/core/wire"
)

func TestMobileNoticesRoutesUseGoAndCanRollBack(t *testing.T) {
	methodCore := wire.New(wire.Options{})
	defer methodCore.Close()
	svc.Register(methodCore, &svc.Deps{})
	for _, name := range []string{"notices", "notice_dismiss"} {
		method, ok := methodCore.Lookup(name)
		if !ok {
			t.Fatal(name, " is not registered")
		}
		fallback := wire.New(wire.Options{Platform: "mobile"})
		fallback.Handle(method, func(context.Context, json.RawMessage) (any, error) {
			return map[string]string{"phase2_owner": "rust"}, nil
		})
		t.Run(name, func(t *testing.T) {
			params := []byte(`{"directory":"relative","platform":"ios"}`)
			if name == "notice_dismiss" {
				params = []byte(`{"directory":"relative","id":"synthetic"}`)
			}
			t.Setenv(router.EnvRoute, "")
			selected, err := router.New(fallback, svc.RouterOptions(&svc.Deps{}))
			if err != nil {
				t.Fatal(err)
			}
			defer selected.Close()
			if selected.State(name) != router.Go {
				t.Fatalf("default route = %s", selected.State(name))
			}
			raw, err := selected.Call(context.Background(), name, params)
			if err != nil || !json.Valid(raw) {
				t.Fatalf("Go response = %s, err=%v", raw, err)
			}
			t.Setenv(router.EnvRoute, name+"=rust")
			rolled, err := router.New(fallback, svc.RouterOptions(&svc.Deps{}))
			if err != nil {
				t.Fatal(err)
			}
			defer rolled.Close()
			raw, err = rolled.Call(context.Background(), name, params)
			if err != nil || string(raw) != `{"ok":true,"value":{"phase2_owner":"rust"}}` {
				t.Fatalf("Rust rollback = %s, err=%v", raw, err)
			}
		})
		_ = fallback.Close()
	}
}
