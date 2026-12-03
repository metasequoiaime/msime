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

type iosGlossBreakdownEngine struct{}

func (iosGlossBreakdownEngine) GlossBreakdown([]byte, string) (json.RawMessage, error) {
	return json.RawMessage(`{"generation":3,"breakdowns":[]}`), nil
}

func TestIOSGlossBreakdownRouteUsesGoAndCanRollBack(t *testing.T) {
	methodCore := wire.New(wire.Options{})
	defer methodCore.Close()
	svc.Register(methodCore, &svc.Deps{GlossBreakdownEngine: iosGlossBreakdownEngine{}})
	method, ok := methodCore.Lookup("gloss_breakdown_request")
	if !ok {
		t.Fatal("gloss_breakdown_request is not registered")
	}
	fallback := wire.New(wire.Options{Platform: "ios"})
	defer fallback.Close()
	fallback.Handle(method, func(context.Context, json.RawMessage) (any, error) {
		return map[string]string{"phase2_owner": "rust"}, nil
	})
	params := []byte(`{"request":{"generation":3,"texts":["合成"]},"resources":"/synthetic/resources"}`)

	t.Setenv(router.EnvRoute, "")
	selected, err := router.New(fallback, svc.RouterOptions(&svc.Deps{GlossBreakdownEngine: iosGlossBreakdownEngine{}}))
	if err != nil {
		t.Fatal(err)
	}
	defer selected.Close()
	if selected.State("gloss_breakdown_request") != router.Go {
		t.Fatalf("default route = %s", selected.State("gloss_breakdown_request"))
	}
	raw, err := selected.Call(context.Background(), "gloss_breakdown_request", params)
	if err != nil || string(raw) != `{"ok":true,"value":{"generation":3,"breakdowns":[]}}` {
		t.Fatalf("Go response = %s, err=%v", raw, err)
	}

	t.Setenv(router.EnvRoute, "gloss_breakdown_request=rust")
	rolled, err := router.New(fallback, svc.RouterOptions(&svc.Deps{GlossBreakdownEngine: iosGlossBreakdownEngine{}}))
	if err != nil {
		t.Fatal(err)
	}
	defer rolled.Close()
	if rolled.State("gloss_breakdown_request") != router.Rust {
		t.Fatalf("rollback route = %s", rolled.State("gloss_breakdown_request"))
	}
	raw, err = rolled.Call(context.Background(), "gloss_breakdown_request", params)
	if err != nil || string(raw) != `{"ok":true,"value":{"phase2_owner":"rust"}}` {
		t.Fatalf("Rust rollback = %s, err=%v", raw, err)
	}
}
