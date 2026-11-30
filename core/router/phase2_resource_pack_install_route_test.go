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

func TestResourcePackInstallUsesGoAndCanRollBack(t *testing.T) {
	fallback := wire.New(wire.Options{Platform: runtime.GOOS})
	defer fallback.Close()
	svc.Register(fallback, &svc.Deps{})
	method, ok := fallback.Lookup("resource_pack_install")
	if !ok {
		t.Fatal("method is not registered in fallback")
	}
	fallback.Handle(method, func(context.Context, json.RawMessage) (any, error) {
		return map[string]string{"phase2_owner": "rust"}, nil
	})
	selected, err := router.New(fallback, svc.RouterOptions(&svc.Deps{}))
	if err != nil {
		t.Fatal(err)
	}
	defer selected.Close()
	if selected.State("resource_pack_install") != router.Go {
		t.Fatalf("default route = %s", selected.State("resource_pack_install"))
	}
	start, err := selected.Call(context.Background(), "job.start", []byte(`{"method":"resource_pack_install","params":{"state_root":"relative","pack":"wubi"}}`))
	if err != nil || string(start) == "" {
		t.Fatalf("job start = %s err=%v", start, err)
	}
	t.Setenv(router.EnvRoute, "resource_pack_install=rust")
	rolled, err := router.New(fallback, svc.RouterOptions(&svc.Deps{}))
	if err != nil {
		t.Fatal(err)
	}
	defer rolled.Close()
	if rolled.State("resource_pack_install") != router.Rust {
		t.Fatalf("rollback route = %s", rolled.State("resource_pack_install"))
	}
}
