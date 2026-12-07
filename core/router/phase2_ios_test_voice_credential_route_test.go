//go:build ios

package router_test

import (
	"context"
	"encoding/json"
	"testing"

	"msime/core/router"
	"msime/core/svc"
	"msime/core/wire"
)

func TestIOSTestVoiceCredentialRouteUsesGoAndCanRollBack(t *testing.T) {
	methodCore := wire.New(wire.Options{})
	defer methodCore.Close()
	svc.Register(methodCore, &svc.Deps{})
	method, ok := methodCore.Lookup("test_voice_credential")
	if !ok { t.Fatal("test_voice_credential is not registered") }
	fallback := wire.New(wire.Options{Platform: "ios"})
	defer fallback.Close()
	fallback.Handle(method, func(context.Context, json.RawMessage) (any, error) { return map[string]string{"phase2_owner":"rust"}, nil })
	params := []byte(`{"preferences_directory":"relative","service":"voice.asr"}`)
	t.Setenv(router.EnvRoute, "")
	selected, err := router.New(fallback, svc.RouterOptions(&svc.Deps{}))
	if err != nil { t.Fatal(err) }
	defer selected.Close()
	if selected.State("test_voice_credential") != router.Go { t.Fatalf("default route = %s", selected.State("test_voice_credential")) }
	raw, err := selected.Call(context.Background(), "test_voice_credential", params)
	if err != nil || string(raw) != `{"detail":"invalid preferences directory","error":"dispatch_invalid_params","method":"test_voice_credential","ok":false}` { t.Fatalf("Go response = %s, err=%v", raw, err) }
	t.Setenv(router.EnvRoute, "test_voice_credential=rust")
	rolled, err := router.New(fallback, svc.RouterOptions(&svc.Deps{}))
	if err != nil { t.Fatal(err) }
	defer rolled.Close()
	if rolled.State("test_voice_credential") != router.Rust { t.Fatalf("rollback route = %s", rolled.State("test_voice_credential")) }
	raw, err = rolled.Call(context.Background(), "test_voice_credential", params)
	if err != nil || string(raw) != `{"ok":true,"value":{"phase2_owner":"rust"}}` { t.Fatalf("Rust rollback = %s, err=%v", raw, err) }
}
