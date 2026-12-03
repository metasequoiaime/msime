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

func TestMobileCommonPhrasesRouteUsesGoAndCanRollBack(t *testing.T) {
	methodCore := wire.New(wire.Options{})
	defer methodCore.Close()
	svc.Register(methodCore, &svc.Deps{})
	method, ok := methodCore.Lookup("common_phrases")
	if !ok {
		t.Fatal("common_phrases is not registered")
	}
	fallback := wire.New(wire.Options{Platform: "mobile"})
	defer fallback.Close()
	fallback.Handle(method, func(context.Context, json.RawMessage) (any, error) {
		return map[string]string{"phase2_owner": "rust"}, nil
	})
	params := []byte(`{"directory":"/synthetic/common-phrases","action":{"operation":"load"}}`)
	t.Setenv(router.EnvRoute, "")
	selected, err := router.New(fallback, svc.RouterOptions(&svc.Deps{}))
	if err != nil {
		t.Fatal(err)
	}
	defer selected.Close()
	if selected.State("common_phrases") != router.Go {
		t.Fatalf("default route = %s", selected.State("common_phrases"))
	}
	raw, err := selected.Call(context.Background(), "common_phrases", params)
	if err != nil || !json.Valid(raw) || bytes.Contains(raw, []byte(`"phase2_owner"`)) {
		t.Fatalf("Go response = %s, err=%v", raw, err)
	}
	t.Setenv(router.EnvRoute, "common_phrases=rust")
	rolled, err := router.New(fallback, svc.RouterOptions(&svc.Deps{}))
	if err != nil {
		t.Fatal(err)
	}
	defer rolled.Close()
	raw, err = rolled.Call(context.Background(), "common_phrases", params)
	if err != nil || string(raw) != `{"ok":true,"value":{"phase2_owner":"rust"}}` {
		t.Fatalf("Rust rollback = %s, err=%v", raw, err)
	}
}
