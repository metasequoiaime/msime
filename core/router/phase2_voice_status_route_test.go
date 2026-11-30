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

func TestMobileVoiceStatusRoutesUseGoAndCanRollBack(t *testing.T) {
	if runtime.GOOS != "darwin" && runtime.GOOS != "linux" && runtime.GOOS != "windows" {
		t.Skip("desktop route test")
	}
	methodCore := wire.New(wire.Options{})
	defer methodCore.Close()
	svc.Register(methodCore, &svc.Deps{})
	methods := []string{"mobile_voice_status", "mobile_voice_polish_status", "mobile_voice_policy"}
	lookups := make(map[string]wire.Method, len(methods))
	for _, name := range methods {
		method, ok := methodCore.Lookup(name)
		if !ok {
			t.Fatal(name, "is not registered")
		}
		lookups[name] = method
	}
	fallback := wire.New(wire.Options{Platform: runtime.GOOS})
	defer fallback.Close()
	for _, name := range methods {
		name := name
		fallback.Handle(lookups[name], func(context.Context, json.RawMessage) (any, error) {
			return map[string]string{"phase2_owner": "rust", "method": name}, nil
		})
	}
	t.Setenv(router.EnvRoute, "")
	selected, err := router.New(fallback, svc.RouterOptions(&svc.Deps{}))
	if err != nil {
		t.Fatal(err)
	}
	defer selected.Close()
	for _, name := range methods {
		if selected.State(name) != router.Go {
			t.Fatalf("%s default route = %s", name, selected.State(name))
		}
	}
	params := map[string]string{
		"mobile_voice_status":        `{"provider":"local","resolved":false,"platform_available":true,"model_ready":true,"runtime_ready":true}`,
		"mobile_voice_polish_status": `{"enabled":true,"configured":false,"has_token":false}`,
		"mobile_voice_policy":        `{"provider":"openai","auth_mode":"legacy"}`,
	}
	for _, name := range methods {
		raw, err := selected.Call(context.Background(), name, []byte(params[name]))
		if err != nil || !json.Valid(raw) || string(raw) == `{"ok":true,"value":{"phase2_owner":"rust","method":"`+name+`"}}` {
			t.Fatalf("%s Go response = %s, err=%v", name, raw, err)
		}
	}
	t.Setenv(router.EnvRoute, "mobile_voice_status=rust,mobile_voice_polish_status=rust,mobile_voice_policy=rust")
	rolled, err := router.New(fallback, svc.RouterOptions(&svc.Deps{}))
	if err != nil {
		t.Fatal(err)
	}
	defer rolled.Close()
	for _, name := range methods {
		if rolled.State(name) != router.Rust {
			t.Fatalf("%s rollback route = %s", name, rolled.State(name))
		}
	}
}
