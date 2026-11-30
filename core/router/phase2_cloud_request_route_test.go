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

func TestCloudRequestURLRouteUsesGoAndCanRollBack(t *testing.T) {
	methodCore := wire.New(wire.Options{})
	defer methodCore.Close()
	svc.Register(methodCore, &svc.Deps{})
	method, ok := methodCore.Lookup("cloud_request_url")
	if !ok {
		t.Fatal("cloud_request_url is not registered")
	}
	fallback := wire.New(wire.Options{Platform: runtime.GOOS})
	defer fallback.Close()
	fallback.Handle(method, func(context.Context, json.RawMessage) (any, error) {
		return map[string]string{"phase2_owner": "rust"}, nil
	})
	params := []byte(`{"scheme":2,"generation":1,"identity":"synthetic","query_text":"nihao","cache_key":"synthetic","pinyin_segments":[],"cloud_eligible":true,"ai_eligible":false,"cloud_candidates":true,"session_id":1}`)
	t.Setenv(router.EnvRoute, "")
	selected, err := router.New(fallback, svc.RouterOptions(&svc.Deps{}))
	if err != nil {
		t.Fatal(err)
	}
	defer selected.Close()
	if selected.State("cloud_request_url") != router.Go {
		t.Fatalf("default route = %s", selected.State("cloud_request_url"))
	}
	raw, err := selected.Call(context.Background(), "cloud_request_url", params)
	if err != nil || string(raw) != `{"error":"cloud query is not eligible","ok":false}` {
		t.Fatalf("Go response = %s, err=%v", raw, err)
	}
	t.Setenv(router.EnvRoute, "cloud_request_url=rust")
	rolled, err := router.New(fallback, svc.RouterOptions(&svc.Deps{}))
	if err != nil {
		t.Fatal(err)
	}
	defer rolled.Close()
	if rolled.State("cloud_request_url") != router.Rust {
		t.Fatalf("rollback route = %s", rolled.State("cloud_request_url"))
	}
	raw, err = rolled.Call(context.Background(), "cloud_request_url", params)
	if err != nil || string(raw) != `{"ok":true,"value":{"phase2_owner":"rust"}}` {
		t.Fatalf("Rust rollback = %s, err=%v", raw, err)
	}
}
