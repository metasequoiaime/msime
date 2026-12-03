//go:build darwin || (linux && !android) || windows || ios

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

func TestCrossCommitSpacingRouteUsesGoAndCanRollBack(t *testing.T) {
	methodCore := wire.New(wire.Options{})
	defer methodCore.Close()
	svc.Register(methodCore, &svc.Deps{})
	method, ok := methodCore.Lookup("cross_commit_spacing")
	if !ok {
		t.Fatal("cross_commit_spacing is not registered")
	}
	fallback := wire.New(wire.Options{Platform: runtime.GOOS})
	defer fallback.Close()
	fallback.Handle(method, func(context.Context, json.RawMessage) (any, error) {
		return map[string]string{"phase2_owner": "rust"}, nil
	})
	params := []byte(`{"config":{"enabled":true,"excluded_apps":[]},"application":"com.example.Writer","context":{"scheme":3,"local_mode":"none"},"text":"写","preceding":116}`)
	t.Setenv(router.EnvRoute, "")
	selected, err := router.New(fallback, svc.RouterOptions(&svc.Deps{}))
	if err != nil {
		t.Fatal(err)
	}
	defer selected.Close()
	if selected.State("cross_commit_spacing") != router.Go {
		t.Fatalf("default route = %s", selected.State("cross_commit_spacing"))
	}
	raw, err := selected.Call(context.Background(), "cross_commit_spacing", params)
	if err != nil || string(raw) != `{"ok":true,"value":{"enabled":false,"text":"写"}}` {
		t.Fatalf("Go response = %s, err=%v", raw, err)
	}
	t.Setenv(router.EnvRoute, "cross_commit_spacing=rust")
	rolled, err := router.New(fallback, svc.RouterOptions(&svc.Deps{}))
	if err != nil {
		t.Fatal(err)
	}
	defer rolled.Close()
	if rolled.State("cross_commit_spacing") != router.Rust {
		t.Fatalf("rollback route = %s", rolled.State("cross_commit_spacing"))
	}
	raw, err = rolled.Call(context.Background(), "cross_commit_spacing", params)
	if err != nil || string(raw) != `{"ok":true,"value":{"phase2_owner":"rust"}}` {
		t.Fatalf("Rust rollback = %s, err=%v", raw, err)
	}
}
