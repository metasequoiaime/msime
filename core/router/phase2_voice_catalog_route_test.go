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

func TestVoiceProviderCatalogRouteUsesGoAndCanRollBack(t *testing.T) {
	if runtime.GOOS != "darwin" && runtime.GOOS != "linux" && runtime.GOOS != "windows" {
		t.Skip("desktop route test")
	}
	methodCore := wire.New(wire.Options{})
	defer methodCore.Close()
	svc.Register(methodCore, &svc.Deps{})
	method, ok := methodCore.Lookup("voice_provider_catalog")
	if !ok {
		t.Fatal("voice_provider_catalog is not registered")
	}
	fallback := wire.New(wire.Options{Platform: runtime.GOOS})
	defer fallback.Close()
	fallback.Handle(method, func(context.Context, json.RawMessage) (any, error) {
		return map[string]string{"phase2_owner": "rust"}, nil
	})
	t.Setenv(router.EnvRoute, "")
	selected, err := router.New(fallback, svc.RouterOptions(&svc.Deps{}))
	if err != nil {
		t.Fatal(err)
	}
	defer selected.Close()
	if selected.State("voice_provider_catalog") != router.Go {
		t.Fatalf("default route = %s", selected.State("voice_provider_catalog"))
	}
	raw, err := selected.Call(context.Background(), "voice_provider_catalog", []byte("null"))
	if err != nil {
		t.Fatal(err)
	}
	var envelope struct {
		OK    bool `json:"ok"`
		Value struct {
			ASR []json.RawMessage `json:"asr"`
		} `json:"value"`
	}
	if err := json.Unmarshal(raw, &envelope); err != nil || !envelope.OK || len(envelope.Value.ASR) != 10 {
		t.Fatalf("Go response = %s, err=%v", raw, err)
	}
	t.Setenv(router.EnvRoute, "voice_provider_catalog=rust")
	rolled, err := router.New(fallback, svc.RouterOptions(&svc.Deps{}))
	if err != nil {
		t.Fatal(err)
	}
	defer rolled.Close()
	if rolled.State("voice_provider_catalog") != router.Rust {
		t.Fatalf("rollback route = %s", rolled.State("voice_provider_catalog"))
	}
	raw, err = rolled.Call(context.Background(), "voice_provider_catalog", []byte("null"))
	if err != nil || string(raw) != `{"ok":true,"value":{"phase2_owner":"rust"}}` {
		t.Fatalf("Rust rollback = %s, err=%v", raw, err)
	}
}
