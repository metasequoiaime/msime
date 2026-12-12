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

type androidDictionaryHansEngine struct{}

func (androidDictionaryHansEngine) DictionaryHansEntries([]byte, string) (json.RawMessage, error) {
	return json.RawMessage(`{"entries":[]}`), nil
}

func TestAndroidDictionaryHansRouteUsesGoAndCanRollBack(t *testing.T) {
	deps := &svc.Deps{DictionaryHansEngine: androidDictionaryHansEngine{}}
	methodCore := wire.New(wire.Options{})
	defer methodCore.Close()
	svc.Register(methodCore, deps)
	method, ok := methodCore.Lookup("dictionary_hans_entries")
	if !ok {
		t.Fatal("dictionary_hans_entries is not registered")
	}
	fallback := wire.New(wire.Options{Platform: "android"})
	defer fallback.Close()
	fallback.Handle(method, func(context.Context, json.RawMessage) (any, error) {
		return map[string]string{"phase2_owner": "rust"}, nil
	})
	params := []byte(`{"text":"合成","resources":"/synthetic/resources"}`)
	t.Setenv(router.EnvRoute, "")
	selected, err := router.New(fallback, svc.RouterOptions(deps))
	if err != nil {
		t.Fatal(err)
	}
	defer selected.Close()
	if selected.State("dictionary_hans_entries") != router.Go {
		t.Fatalf("default route = %s", selected.State("dictionary_hans_entries"))
	}
	raw, err := selected.Call(context.Background(), "dictionary_hans_entries", params)
	if err != nil || string(raw) != `{"ok":true,"value":{"entries":[]}}` {
		t.Fatalf("Go response = %s, err=%v", raw, err)
	}
	t.Setenv(router.EnvRoute, "dictionary_hans_entries=rust")
	rolled, err := router.New(fallback, svc.RouterOptions(deps))
	if err != nil {
		t.Fatal(err)
	}
	defer rolled.Close()
	if rolled.State("dictionary_hans_entries") != router.Rust {
		t.Fatalf("rollback route = %s", rolled.State("dictionary_hans_entries"))
	}
	raw, err = rolled.Call(context.Background(), "dictionary_hans_entries", params)
	if err != nil || string(raw) != `{"ok":true,"value":{"phase2_owner":"rust"}}` {
		t.Fatalf("Rust rollback = %s, err=%v", raw, err)
	}
}
