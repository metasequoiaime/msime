//go:build android

package router_test

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"msime/core/router"
	"msime/core/svc"
	"msime/core/wire"
)

func TestAndroidMobileVoiceConfigurationUsesGoAndCanRollBack(t *testing.T) {
	methodCore := wire.New(wire.Options{})
	defer methodCore.Close()
	svc.Register(methodCore, &svc.Deps{})
	method, ok := methodCore.Lookup("mobile_voice_configuration")
	if !ok {
		t.Fatal("mobile_voice_configuration is not registered")
	}
	params, err := json.Marshal(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	newFallback := func() *wire.Core {
		fallback := wire.New(wire.Options{Platform: "android"})
		fallback.Handle(method, func(context.Context, json.RawMessage) (any, error) {
			return map[string]string{"phase2_owner": "rust", "method": "mobile_voice_configuration"}, nil
		})
		return fallback
	}

	t.Setenv(router.EnvRoute, "")
	selected, err := router.New(newFallback(), svc.RouterOptions(&svc.Deps{}))
	if err != nil {
		t.Fatal(err)
	}
	defer selected.Close()
	if selected.State("mobile_voice_configuration") != router.Go {
		t.Fatalf("default route = %s", selected.State("mobile_voice_configuration"))
	}
	raw, err := selected.Call(context.Background(), "mobile_voice_configuration", params)
	if err != nil || !strings.Contains(string(raw), `"punctuationMode":"auto"`) || strings.Contains(string(raw), `"phase2_owner"`) {
		t.Fatalf("Go response = %s, err=%v", raw, err)
	}

	t.Setenv(router.EnvRoute, "mobile_voice_configuration=rust")
	rolled, err := router.New(newFallback(), svc.RouterOptions(&svc.Deps{}))
	if err != nil {
		t.Fatal(err)
	}
	defer rolled.Close()
	if rolled.State("mobile_voice_configuration") != router.Rust {
		t.Fatalf("rollback route = %s", rolled.State("mobile_voice_configuration"))
	}
	raw, err = rolled.Call(context.Background(), "mobile_voice_configuration", params)
	envelope, parseErr := wire.ParseEnvelope(raw)
	var fallbackValue struct {
		Owner  string `json:"phase2_owner"`
		Method string `json:"method"`
	}
	if parseErr == nil && envelope.OK {
		parseErr = json.Unmarshal(envelope.Value, &fallbackValue)
	}
	if err != nil || parseErr != nil || !envelope.OK || fallbackValue.Owner != "rust" || fallbackValue.Method != "mobile_voice_configuration" {
		t.Fatalf("Rust fallback = %s, err=%v parse=%v", raw, err, parseErr)
	}
}
