//go:build darwin || (linux && !android) || windows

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

func TestNoticeDismissRouteUsesGoAndCanRollBack(t *testing.T) {
	methodCore := wire.New(wire.Options{})
	defer methodCore.Close()
	svc.Register(methodCore, &svc.Deps{})
	method, ok := methodCore.Lookup("notice_dismiss")
	if !ok {
		t.Fatal("notice_dismiss is not registered")
	}
	fallback := wire.New(wire.Options{Platform: runtime.GOOS})
	defer fallback.Close()
	fallback.Handle(method, func(context.Context, json.RawMessage) (any, error) {
		return map[string]string{"phase2_owner": "rust"}, nil
	})
	params := []byte(`{"directory":"relative","id":"synthetic"}`)
	t.Setenv(router.EnvRoute, "")
	selected, err := router.New(fallback, svc.RouterOptions(&svc.Deps{}))
	if err != nil {
		t.Fatal(err)
	}
	defer selected.Close()
	if selected.State("notice_dismiss") != router.Go {
		t.Fatalf("default route = %s", selected.State("notice_dismiss"))
	}
	raw, err := selected.Call(context.Background(), "notice_dismiss", params)
	if err != nil || string(raw) != `{"error":"notice storage is unavailable","ok":false}` {
		t.Fatalf("Go response = %s, err=%v", raw, err)
	}
	t.Setenv(router.EnvRoute, "notice_dismiss=rust")
	rolled, err := router.New(fallback, svc.RouterOptions(&svc.Deps{}))
	if err != nil {
		t.Fatal(err)
	}
	defer rolled.Close()
	if rolled.State("notice_dismiss") != router.Rust {
		t.Fatalf("rollback route = %s", rolled.State("notice_dismiss"))
	}
	raw, err = rolled.Call(context.Background(), "notice_dismiss", params)
	if err != nil || string(raw) != `{"ok":true,"value":{"phase2_owner":"rust"}}` {
		t.Fatalf("Rust rollback = %s, err=%v", raw, err)
	}
}
