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

func TestTranslationResponseRouteUsesGoOnDesktopAndRollsBack(t *testing.T) {
	method := "parse_tencent_translation_response"
	goos := runtime.GOOS
	if goos != "darwin" && goos != "linux" && goos != "windows" {
		t.Skip("desktop route test")
	}
	t.Run(goos, func(t *testing.T) {
		methodCore := wire.New(wire.Options{})
		defer methodCore.Close()
		svc.Register(methodCore, &svc.Deps{})
		description, ok := methodCore.Lookup(method)
		if !ok {
			t.Fatal("method is not registered")
		}
		fallback := wire.New(wire.Options{Platform: goos})
		defer fallback.Close()
		fallback.Handle(description, func(context.Context, json.RawMessage) (any, error) {
			return map[string]string{"phase2_owner": "rust"}, nil
		})
		t.Setenv(router.EnvRoute, "")
		selected, err := router.New(fallback, svc.RouterOptions(&svc.Deps{}))
		if err != nil {
			t.Fatal(err)
		}
		defer selected.Close()
		if selected.State(method) != router.Go {
			t.Fatalf("default route = %s", selected.State(method))
		}
		raw, err := selected.Call(context.Background(), method, []byte(`{"body":"{\"Response\":{\"TargetTextList\":[\" hello \"]}}","expected":1}`))
		if err != nil || string(raw) != `{"ok":true,"value":["hello"]}` {
			t.Fatalf("Go response = %s, err=%v", raw, err)
		}

		t.Setenv(router.EnvRoute, method+"=rust")
		rolled, err := router.New(fallback, svc.RouterOptions(&svc.Deps{}))
		if err != nil {
			t.Fatal(err)
		}
		defer rolled.Close()
		if rolled.State(method) != router.Rust {
			t.Fatalf("rollback route = %s", rolled.State(method))
		}
		raw, err = rolled.Call(context.Background(), method, []byte(`{"body":"x","expected":1}`))
		if err != nil || string(raw) != `{"ok":true,"value":{"phase2_owner":"rust"}}` {
			t.Fatalf("Rust rollback = %s, err=%v", raw, err)
		}
	})
}
