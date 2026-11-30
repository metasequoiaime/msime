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

func TestDebugProgressRouteUsesGoAndCanRollBack(t *testing.T) {
	methodCore := wire.New(wire.Options{})
	defer methodCore.Close()
	svc.Register(methodCore, &svc.Deps{})
	method, ok := methodCore.Lookup("debug.progress")
	if !ok {
		t.Fatal("debug.progress is not registered")
	}
	fallback := wire.New(wire.Options{Platform: runtime.GOOS})
	defer fallback.Close()
	fallback.HandleJob(method, func(*wire.Job, json.RawMessage) (any, error) {
		return map[string]string{"phase2_owner": "rust"}, nil
	})
	selected, err := router.New(fallback, svc.RouterOptions(&svc.Deps{}))
	if err != nil {
		t.Fatal(err)
	}
	defer selected.Close()
	if selected.State("debug.progress") != router.Go {
		t.Fatalf("default route = %s", selected.State("debug.progress"))
	}
	raw, err := selected.Call(context.Background(), "debug.progress", []byte(`{"steps":0}`))
	if err != nil || string(raw) != `{"error":"dispatch_requires_job","method":"debug.progress","ok":false}` {
		t.Fatalf("Go route raw=%s err=%v", raw, err)
	}
	t.Setenv(router.EnvRoute, "debug.progress=rust")
	rolled, err := router.New(fallback, svc.RouterOptions(&svc.Deps{}))
	if err != nil {
		t.Fatal(err)
	}
	defer rolled.Close()
	if rolled.State("debug.progress") != router.Rust {
		t.Fatalf("rollback route = %s", rolled.State("debug.progress"))
	}
	raw, err = rolled.Call(context.Background(), "job.start", []byte(`{"method":"debug.progress","params":{"steps":0}}`))
	if err != nil || len(raw) == 0 {
		t.Fatalf("Rust route raw=%s err=%v", raw, err)
	}
}
