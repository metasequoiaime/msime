//go:build linux

package router_test

import (
	"context"
	"encoding/json"
	"testing"

	"msime/core/router"
	"msime/core/svc"
	"msime/core/wire"
)

func TestVoiceLocalModelRemoveUsesGoAndCanRollBack(t *testing.T) {
	fallback := wire.New(wire.Options{Platform: "linux"})
	defer fallback.Close()
	svc.Register(fallback, &svc.Deps{})
	method, ok := fallback.Lookup("voice_local_model_remove")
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
	if selected.State("voice_local_model_remove") != router.Go {
		t.Fatalf("default route = %s", selected.State("voice_local_model_remove"))
	}
	raw, err := selected.Call(context.Background(), "voice_local_model_remove", []byte(`{"root":"relative","id":"x-asr-zh-en-streaming"}`))
	if err != nil || string(raw) != `{"error":"invalid local model root","ok":false}` {
		t.Fatalf("Go response = %s, err=%v", raw, err)
	}
	t.Setenv(router.EnvRoute, "voice_local_model_remove=rust")
	rolled, err := router.New(fallback, svc.RouterOptions(&svc.Deps{}))
	if err != nil {
		t.Fatal(err)
	}
	defer rolled.Close()
	if rolled.State("voice_local_model_remove") != router.Rust {
		t.Fatalf("rollback route = %s", rolled.State("voice_local_model_remove"))
	}
	raw, err = rolled.Call(context.Background(), "voice_local_model_remove", []byte(`{"root":"relative","id":"x-asr-zh-en-streaming"}`))
	if err != nil || string(raw) != `{"ok":true,"value":{"phase2_owner":"rust"}}` {
		t.Fatalf("Rust rollback = %s, err=%v", raw, err)
	}
}
