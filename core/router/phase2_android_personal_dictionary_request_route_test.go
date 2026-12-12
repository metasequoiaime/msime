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

func TestAndroidPersonalDictionaryRequestRouteUsesGoAndCanRollBack(t *testing.T) {
	methodCore := wire.New(wire.Options{})
	defer methodCore.Close()
	deps := &svc.Deps{MobilePersonalDictionary: true}
	svc.Register(methodCore, deps)
	method, ok := methodCore.Lookup("personal_dictionary_request")
	if !ok {
		t.Fatal("personal_dictionary_request is not registered")
	}
	fallback := wire.New(wire.Options{Platform: "android"})
	defer fallback.Close()
	fallback.Handle(method, func(context.Context, json.RawMessage) (any, error) {
		return map[string]string{"phase2_owner": "rust"}, nil
	})
	params := []byte(`{"invalid":true}`)
	t.Setenv(router.EnvRoute, "")
	selected, err := router.New(fallback, svc.RouterOptions(deps))
	if err != nil {
		t.Fatal(err)
	}
	defer selected.Close()
	if selected.State("personal_dictionary_request") != router.Go {
		t.Fatalf("default route = %s", selected.State("personal_dictionary_request"))
	}
	raw, err := selected.Call(context.Background(), "personal_dictionary_request", params)
	if err != nil || string(raw) != `{"error":"invalid dictionary buffer","ok":false}` {
		t.Fatalf("Go response = %s, err=%v", raw, err)
	}
	t.Setenv(router.EnvRoute, "personal_dictionary_request=rust")
	rolled, err := router.New(fallback, svc.RouterOptions(deps))
	if err != nil {
		t.Fatal(err)
	}
	defer rolled.Close()
	if rolled.State("personal_dictionary_request") != router.Rust {
		t.Fatalf("rollback route = %s", rolled.State("personal_dictionary_request"))
	}
	raw, err = rolled.Call(context.Background(), "personal_dictionary_request", params)
	if err != nil || string(raw) != `{"ok":true,"value":{"phase2_owner":"rust"}}` {
		t.Fatalf("Rust rollback = %s, err=%v", raw, err)
	}
}
