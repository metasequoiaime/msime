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

func TestCandidateSkinEditorRouteUsesGoOnDesktopAndCanRollBack(t *testing.T) {
	methodCore := wire.New(wire.Options{})
	defer methodCore.Close()
	svc.Register(methodCore, &svc.Deps{})
	method, ok := methodCore.Lookup("candidate_skin_editor")
	if !ok {
		t.Fatal("candidate_skin_editor is not registered")
	}
	fallback := wire.New(wire.Options{Platform: runtime.GOOS})
	defer fallback.Close()
	fallback.Handle(method, func(context.Context, json.RawMessage) (any, error) {
		return map[string]string{"phase2_owner": "rust"}, nil
	})
	selected, err := router.New(fallback, svc.RouterOptions(&svc.Deps{}))
	if err != nil {
		t.Fatal(err)
	}
	defer selected.Close()
	if runtime.GOOS == "darwin" || runtime.GOOS == "linux" || runtime.GOOS == "windows" {
		if selected.State("candidate_skin_editor") != router.Go {
			t.Fatalf("default route = %s", selected.State("candidate_skin_editor"))
		}
		raw, err := selected.Call(context.Background(), "candidate_skin_editor", []byte(`{"operation":"check","package_id":"bad id","manifest":""}`))
		if err != nil || string(raw) != `{"error":"candidate_skin_id","ok":false}` {
			t.Fatalf("Go response = %s, err=%v", raw, err)
		}
	}
	t.Setenv(router.EnvRoute, "candidate_skin_editor=rust")
	rolled, err := router.New(fallback, svc.RouterOptions(&svc.Deps{}))
	if err != nil {
		t.Fatal(err)
	}
	defer rolled.Close()
	if rolled.State("candidate_skin_editor") != router.Rust {
		t.Fatalf("rollback route = %s", rolled.State("candidate_skin_editor"))
	}
	raw, err := rolled.Call(context.Background(), "candidate_skin_editor", []byte(`{"operation":"check"}`))
	if err != nil || string(raw) != `{"ok":true,"value":{"phase2_owner":"rust"}}` {
		t.Fatalf("Rust rollback = %s, err=%v", raw, err)
	}
}
