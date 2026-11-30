package router_test

import (
	"context"
	"encoding/json"
	"testing"

	"msime/core/router"
	"msime/core/svc"
	"msime/core/wire"
)

func TestDictionaryScelTextUsesGoAndCanRollBack(t *testing.T) {
	fallback := wire.New(wire.Options{Platform: "linux"})
	defer fallback.Close()
	svc.Register(fallback, &svc.Deps{})
	method, ok := fallback.Lookup("dictionary_scel_text")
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
	if selected.State("dictionary_scel_text") != router.Go {
		t.Fatalf("default route = %s", selected.State("dictionary_scel_text"))
	}
	raw, err := selected.Call(context.Background(), "dictionary_scel_text", []byte(`{"bytes_base64":"not base64"}`))
	if err != nil || string(raw) != `{"error":"dictionary_scel_invalid","ok":false}` {
		t.Fatalf("Go response = %s, err=%v", raw, err)
	}

	t.Setenv(router.EnvRoute, "dictionary_scel_text=rust")
	rolled, err := router.New(fallback, svc.RouterOptions(&svc.Deps{}))
	if err != nil {
		t.Fatal(err)
	}
	defer rolled.Close()
	if rolled.State("dictionary_scel_text") != router.Rust {
		t.Fatalf("rollback route = %s", rolled.State("dictionary_scel_text"))
	}
	raw, err = rolled.Call(context.Background(), "dictionary_scel_text", []byte(`{"bytes_base64":"not base64"}`))
	if err != nil || string(raw) != `{"ok":true,"value":{"phase2_owner":"rust"}}` {
		t.Fatalf("Rust rollback = %s, err=%v", raw, err)
	}
}
