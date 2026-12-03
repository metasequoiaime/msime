//go:build ios

package router_test

import (
	"context"
	"encoding/json"
	"testing"

	"msime/core/router"
	"msime/core/svc"
	"msime/core/wire"
)

func TestIOSWebDAVProbeRouteUsesGoAndCanRollBack(t *testing.T) {
	fallback := wire.New(wire.Options{Platform: "ios"})
	defer fallback.Close()
	svc.Register(fallback, &svc.Deps{})
	method, ok := fallback.Lookup("cloud_clipboard_webdav_probe")
	if !ok {
		t.Fatal("method is not registered in fallback")
	}
	fallback.Handle(method, func(context.Context, json.RawMessage) (any, error) {
		return map[string]string{"phase2_owner": "rust"}, nil
	})
	t.Setenv(router.EnvRoute, "")
	selected, err := router.New(fallback, svc.RouterOptions(&svc.Deps{}))
	if err != nil {
		t.Fatal(err)
	}
	defer selected.Close()
	if selected.State("cloud_clipboard_webdav_probe") != router.Go {
		t.Fatalf("default route = %s", selected.State("cloud_clipboard_webdav_probe"))
	}
	raw, err := selected.Call(context.Background(), "cloud_clipboard_webdav_probe", []byte(`{"url":"https://dav.example.test","username":"synthetic","password":"synthetic","directory":"relative"}`))
	if err != nil || string(raw) != `{"error":"invalid_cloud_clipboard","ok":false}` {
		t.Fatalf("Go response = %s, err=%v", raw, err)
	}
	t.Setenv(router.EnvRoute, "cloud_clipboard_webdav_probe=rust")
	rolled, err := router.New(fallback, svc.RouterOptions(&svc.Deps{}))
	if err != nil {
		t.Fatal(err)
	}
	defer rolled.Close()
	if rolled.State("cloud_clipboard_webdav_probe") != router.Rust {
		t.Fatalf("rollback route = %s", rolled.State("cloud_clipboard_webdav_probe"))
	}
	raw, err = rolled.Call(context.Background(), "cloud_clipboard_webdav_probe", []byte(`{"url":"https://dav.example.test","username":"synthetic","password":"synthetic"}`))
	if err != nil || string(raw) != `{"ok":true,"value":{"phase2_owner":"rust"}}` {
		t.Fatalf("Rust rollback = %s, err=%v", raw, err)
	}
}
