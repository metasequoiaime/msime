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

func TestMobileMarkdownRouteUsesGoAndCanRollBack(t *testing.T) {
	methodCore := wire.New(wire.Options{})
	defer methodCore.Close()
	svc.Register(methodCore, &svc.Deps{})
	method, ok := methodCore.Lookup("markdown_to_html")
	if !ok {
		t.Fatal("markdown_to_html is not registered")
	}
	fallback := wire.New(wire.Options{Platform: "mobile"})
	defer fallback.Close()
	fallback.Handle(method, func(context.Context, json.RawMessage) (any, error) {
		return map[string]string{"phase2_owner": "rust"}, nil
	})
	params := []byte(`{"markdown":"# 合成\n\n[链接](https://synthetic.invalid)"}`)
	t.Setenv(router.EnvRoute, "")
	selected, err := router.New(fallback, svc.RouterOptions(&svc.Deps{}))
	if err != nil {
		t.Fatal(err)
	}
	defer selected.Close()
	if selected.State("markdown_to_html") != router.Go {
		t.Fatalf("default route = %s", selected.State("markdown_to_html"))
	}
	raw, err := selected.Call(context.Background(), "markdown_to_html", params)
	if err != nil || !json.Valid(raw) || bytes.Contains(raw, []byte(`"phase2_owner"`)) {
		t.Fatalf("Go response = %s, err=%v", raw, err)
	}
	t.Setenv(router.EnvRoute, "markdown_to_html=rust")
	rolled, err := router.New(fallback, svc.RouterOptions(&svc.Deps{}))
	if err != nil {
		t.Fatal(err)
	}
	defer rolled.Close()
	raw, err = rolled.Call(context.Background(), "markdown_to_html", params)
	if err != nil || string(raw) != `{"ok":true,"value":{"phase2_owner":"rust"}}` {
		t.Fatalf("Rust rollback = %s, err=%v", raw, err)
	}
}
