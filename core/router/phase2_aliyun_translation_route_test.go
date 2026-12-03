//go:build darwin || (linux && !android) || windows || ios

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

func TestAliyunTranslationRouteUsesGoAndCanRollBack(t *testing.T) {
	methodCore := wire.New(wire.Options{})
	defer methodCore.Close()
	svc.Register(methodCore, &svc.Deps{})
	method, ok := methodCore.Lookup("aliyun_translation")
	if !ok {
		t.Fatal("aliyun_translation is not registered")
	}
	fallback := wire.New(wire.Options{Platform: runtime.GOOS})
	defer fallback.Close()
	fallback.Handle(method, func(context.Context, json.RawMessage) (any, error) {
		return map[string]string{"phase2_owner": "rust"}, nil
	})
	params := []byte(`{"operation":"request","config":{"enabled":false},"text":"合成","source_language":"zh","target_language":"en"}`)
	t.Setenv(router.EnvRoute, "")
	selected, err := router.New(fallback, svc.RouterOptions(&svc.Deps{}))
	if err != nil {
		t.Fatal(err)
	}
	defer selected.Close()
	if selected.State("aliyun_translation") != router.Go {
		t.Fatalf("default route = %s", selected.State("aliyun_translation"))
	}
	raw, err := selected.Call(context.Background(), "aliyun_translation", params)
	if err != nil || string(raw) != `{"ok":true,"value":null}` {
		t.Fatalf("Go response = %s, err=%v", raw, err)
	}
	t.Setenv(router.EnvRoute, "aliyun_translation=rust")
	rolled, err := router.New(fallback, svc.RouterOptions(&svc.Deps{}))
	if err != nil {
		t.Fatal(err)
	}
	defer rolled.Close()
	if rolled.State("aliyun_translation") != router.Rust {
		t.Fatalf("rollback route = %s", rolled.State("aliyun_translation"))
	}
	raw, err = rolled.Call(context.Background(), "aliyun_translation", params)
	if err != nil || string(raw) != `{"ok":true,"value":{"phase2_owner":"rust"}}` {
		t.Fatalf("Rust rollback = %s, err=%v", raw, err)
	}
}
