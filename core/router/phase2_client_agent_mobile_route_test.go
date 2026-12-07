package router_test

import (
	"context"
	"encoding/json"
	"testing"

	"msime/core/router"
	"msime/core/svc"
	"msime/core/wire"
)

func TestClientAgentMobileRoutesUseGoAndCanRollBack(t *testing.T) {
	for _, platform := range []string{"android", "ios", "ohos"} {
		t.Run(platform, func(t *testing.T) {
			methodCore := wire.New(wire.Options{})
			defer methodCore.Close()
			svc.Register(methodCore, &svc.Deps{})
			method, ok := methodCore.Lookup("client_agent")
			if !ok {
				t.Fatal("client_agent is not registered")
			}
			fallback := wire.New(wire.Options{Platform: platform})
			defer fallback.Close()
			fallback.Handle(method, func(context.Context, json.RawMessage) (any, error) {
				return map[string]string{"phase2_owner": "rust"}, nil
			})
			opts := svc.RouterOptions(&svc.Deps{})
			opts.Routes = map[string]router.State{"client_agent": router.Go}
			t.Setenv(router.EnvRoute, "")
			selected, err := router.New(fallback, opts)
			if err != nil {
				t.Fatal(err)
			}
			defer selected.Close()
			if selected.State("client_agent") != router.Go {
				t.Fatalf("default route = %s", selected.State("client_agent"))
			}
			raw, err := selected.Call(context.Background(), "client_agent", []byte(`{"platform":"`+platform+`","version":"1.2.3","edition":"full"}`))
			if err != nil || !json.Valid(raw) || string(raw) == `{"ok":true,"value":{"phase2_owner":"rust"}}` {
				t.Fatalf("Go response = %s, err=%v", raw, err)
			}

			t.Setenv(router.EnvRoute, "client_agent=rust")
			rolled, err := router.New(fallback, opts)
			if err != nil {
				t.Fatal(err)
			}
			defer rolled.Close()
			if rolled.State("client_agent") != router.Rust {
				t.Fatalf("rollback route = %s", rolled.State("client_agent"))
			}
			raw, err = rolled.Call(context.Background(), "client_agent", []byte(`{"platform":"`+platform+`","version":"1.2.3","edition":"full"}`))
			if err != nil || string(raw) != `{"ok":true,"value":{"phase2_owner":"rust"}}` {
				t.Fatalf("Rust rollback = %s, err=%v", raw, err)
			}
		})
	}
}
