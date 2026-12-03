//go:build ios || ohos

package router_test

import (
	"bytes"
	"context"
	"encoding/json"
	"testing"

	"msime/core/router"
	"msime/core/svc"
	"msime/core/wire"
)

func TestMobileVoiceHotwordRouteUsesGoAndCanRollBack(t *testing.T) {
	methodCore := wire.New(wire.Options{})
	defer methodCore.Close()
	svc.Register(methodCore, &svc.Deps{})
	method, ok := methodCore.Lookup("voice_hotword_correct")
	if !ok {
		t.Fatal("voice_hotword_correct is not registered")
	}
	fallback := wire.New(wire.Options{Platform: "mobile"})
	defer fallback.Close()
	fallback.Handle(method, func(context.Context, json.RawMessage) (any, error) {
		return map[string]string{"phase2_owner": "rust"}, nil
	})
	params := []byte(`{"text":"名天","hotwords":[{"text":"明天","pinyin":"ming tian"}]}`)

	t.Setenv(router.EnvRoute, "")
	selected, err := router.New(fallback, svc.RouterOptions(&svc.Deps{}))
	if err != nil {
		t.Fatal(err)
	}
	defer selected.Close()
	if selected.State("voice_hotword_correct") != router.Go {
		t.Fatalf("default route = %s", selected.State("voice_hotword_correct"))
	}
	raw, err := selected.Call(context.Background(), "voice_hotword_correct", params)
	if err != nil || !json.Valid(raw) || bytes.Contains(raw, []byte(`"phase2_owner"`)) {
		t.Fatalf("Go response = %s, err=%v", raw, err)
	}

	t.Setenv(router.EnvRoute, "voice_hotword_correct=rust")
	rolled, err := router.New(fallback, svc.RouterOptions(&svc.Deps{}))
	if err != nil {
		t.Fatal(err)
	}
	defer rolled.Close()
	if rolled.State("voice_hotword_correct") != router.Rust {
		t.Fatalf("rollback route = %s", rolled.State("voice_hotword_correct"))
	}
	raw, err = rolled.Call(context.Background(), "voice_hotword_correct", params)
	if err != nil || string(raw) != `{"ok":true,"value":{"phase2_owner":"rust"}}` {
		t.Fatalf("Rust rollback = %s, err=%v", raw, err)
	}
}
