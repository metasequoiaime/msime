//go:build android

package router_test

import (
	"context"
	"encoding/json"
	"testing"

	"msime/core/router"
	"msime/core/svc"
	"msime/core/wire"
)

func TestAndroidPersonalDictionarySyncRouteUsesGoAndCanRollBack(t *testing.T) {
	methodCore := wire.New(wire.Options{})
	defer methodCore.Close()
	svc.Register(methodCore, &svc.Deps{})
	method, ok := methodCore.Lookup("personal_dictionary_sync")
	if !ok {
		t.Fatal("personal_dictionary_sync is not registered")
	}
	fallback := wire.New(wire.Options{Platform: "android"})
	defer fallback.Close()
	fallback.Handle(method, func(context.Context, json.RawMessage) (any, error) {
		return map[string]string{"phase2_owner": "rust"}, nil
	})
	params := []byte(`{"invalid":true}`)
	t.Setenv(router.EnvRoute, "")
	selected, err := router.New(fallback, svc.RouterOptions(&svc.Deps{}))
	if err != nil {
		t.Fatal(err)
	}
	defer selected.Close()
	if selected.State("personal_dictionary_sync") != router.Go {
		t.Fatalf("default route = %s", selected.State("personal_dictionary_sync"))
	}
	raw, err := selected.Call(context.Background(), "personal_dictionary_sync", params)
	if err != nil || string(raw) != `{"error":"invalid dictionary buffer","ok":false}` {
		t.Fatalf("Go response = %s, err=%v", raw, err)
	}
	t.Setenv(router.EnvRoute, "personal_dictionary_sync=rust")
	rolled, err := router.New(fallback, svc.RouterOptions(&svc.Deps{}))
	if err != nil {
		t.Fatal(err)
	}
	defer rolled.Close()
	if rolled.State("personal_dictionary_sync") != router.Rust {
		t.Fatalf("rollback route = %s", rolled.State("personal_dictionary_sync"))
	}
	raw, err = rolled.Call(context.Background(), "personal_dictionary_sync", params)
	if err != nil || string(raw) != `{"ok":true,"value":{"phase2_owner":"rust"}}` {
		t.Fatalf("Rust rollback = %s, err=%v", raw, err)
	}
}
