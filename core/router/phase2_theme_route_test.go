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

func TestThemeCatalogRouteUsesGoAndCanRollBack(t *testing.T) {
	if runtime.GOOS != "darwin" && runtime.GOOS != "linux" && runtime.GOOS != "windows" && runtime.GOOS != "android" && runtime.GOOS != "ios" && runtime.GOOS != "ohos" {
		t.Skip("unsupported route test platform")
	}
	methodCore := wire.New(wire.Options{})
	defer methodCore.Close()
	svc.Register(methodCore, &svc.Deps{})
	method, ok := methodCore.Lookup("theme_catalog")
	if !ok {
		t.Fatal("theme_catalog is not registered")
	}
	appMethod, ok := methodCore.Lookup("app_theme_catalog")
	if !ok {
		t.Fatal("app_theme_catalog is not registered")
	}
	resolveMethod, ok := methodCore.Lookup("resolve_app_theme")
	if !ok {
		t.Fatal("resolve_app_theme is not registered")
	}
	resolveThemeMethod, ok := methodCore.Lookup("resolve_theme")
	if !ok {
		t.Fatal("resolve_theme is not registered")
	}
	skinResourceMethod, ok := methodCore.Lookup("skin_resource")
	if !ok {
		t.Fatal("skin_resource is not registered")
	}
	skinStylesheetMethod, ok := methodCore.Lookup("skin_toolbar_stylesheet")
	if !ok {
		t.Fatal("skin_toolbar_stylesheet is not registered")
	}
	skinToolbarMethod, ok := methodCore.Lookup("skin_toolbar_image_layout")
	if !ok {
		t.Fatal("skin_toolbar_image_layout is not registered")
	}
	fallback := wire.New(wire.Options{Platform: runtime.GOOS})
	defer fallback.Close()
	fallback.Handle(method, func(context.Context, json.RawMessage) (any, error) {
		return map[string]string{"phase2_owner": "rust"}, nil
	})
	fallback.Handle(appMethod, func(context.Context, json.RawMessage) (any, error) {
		return map[string]string{"phase2_owner": "rust"}, nil
	})
	fallback.Handle(resolveMethod, func(context.Context, json.RawMessage) (any, error) {
		return map[string]string{"phase2_owner": "rust"}, nil
	})
	fallback.Handle(resolveThemeMethod, func(context.Context, json.RawMessage) (any, error) {
		return map[string]string{"phase2_owner": "rust"}, nil
	})
	fallback.Handle(skinResourceMethod, func(context.Context, json.RawMessage) (any, error) {
		return map[string]string{"phase2_owner": "rust"}, nil
	})
	fallback.Handle(skinStylesheetMethod, func(context.Context, json.RawMessage) (any, error) {
		return map[string]string{"phase2_owner": "rust"}, nil
	})
	fallback.Handle(skinToolbarMethod, func(context.Context, json.RawMessage) (any, error) {
		return map[string]string{"phase2_owner": "rust"}, nil
	})
	t.Setenv(router.EnvRoute, "")
	selected, err := router.New(fallback, svc.RouterOptions(&svc.Deps{}))
	if err != nil {
		t.Fatal(err)
	}
	defer selected.Close()
	if selected.State("theme_catalog") != router.Go {
		t.Fatalf("default route = %s", selected.State("theme_catalog"))
	}
	raw, err := selected.Call(context.Background(), "theme_catalog", []byte("null"))
	if err != nil {
		t.Fatal(err)
	}
	var envelope struct {
		OK    bool `json:"ok"`
		Value struct {
			Themes []json.RawMessage `json:"themes"`
		} `json:"value"`
	}
	if err := json.Unmarshal(raw, &envelope); err != nil || !envelope.OK || len(envelope.Value.Themes) < 2 {
		t.Fatalf("Go response = %s, err=%v", raw, err)
	}
	raw, err = selected.Call(context.Background(), "app_theme_catalog", []byte("null"))
	if err != nil || !json.Valid(raw) || string(raw) == `{"ok":true,"value":{"phase2_owner":"rust"}}` {
		t.Fatalf("Go app theme response = %s, err=%v", raw, err)
	}
	raw, err = selected.Call(context.Background(), "resolve_app_theme", []byte(`{"app_theme":"siji","month":10,"dark":true}`))
	if err != nil || !json.Valid(raw) || string(raw) == `{"ok":true,"value":{"phase2_owner":"rust"}}` {
		t.Fatalf("Go resolved app theme response = %s, err=%v", raw, err)
	}
	raw, err = selected.Call(context.Background(), "resolve_theme", []byte(`{"global_theme":"ink","dark":true,"layout":"horizontal"}`))
	if err != nil || !json.Valid(raw) || string(raw) == `{"ok":true,"value":{"phase2_owner":"rust"}}` {
		t.Fatalf("Go resolved theme response = %s, err=%v", raw, err)
	}
	raw, err = selected.Call(context.Background(), "skin_resource", []byte(`{"directory":"/synthetic/skins","id":"demo","relative":"x.png","kind":"script"}`))
	if err != nil || string(raw) != `{"error":"unsupported skin resource kind","ok":false}` {
		t.Fatalf("Go skin resource response = %s, err=%v", raw, err)
	}
	raw, err = selected.Call(context.Background(), "skin_toolbar_stylesheet", []byte(`{"directory":"relative","id":"demo"}`))
	if err != nil || string(raw) != `{"error":"skin directory must be absolute","ok":false}` {
		t.Fatalf("Go skin stylesheet response = %s, err=%v", raw, err)
	}
	raw, err = selected.Call(context.Background(), "skin_toolbar_image_layout", []byte(`{"toolbar":{},"shown":[]}`))
	if err != nil || string(raw) != `{"error":"invalid toolbar image layout","ok":false}` {
		t.Fatalf("Go skin toolbar response = %s, err=%v", raw, err)
	}

	t.Setenv(router.EnvRoute, "theme_catalog=rust,app_theme_catalog=rust,resolve_app_theme=rust,resolve_theme=rust,skin_resource=rust,skin_toolbar_image_layout=rust,skin_toolbar_stylesheet=rust")
	rolled, err := router.New(fallback, svc.RouterOptions(&svc.Deps{}))
	if err != nil {
		t.Fatal(err)
	}
	defer rolled.Close()
	if rolled.State("theme_catalog") != router.Rust {
		t.Fatalf("rollback route = %s", rolled.State("theme_catalog"))
	}
	raw, err = rolled.Call(context.Background(), "theme_catalog", []byte("null"))
	if err != nil || string(raw) != `{"ok":true,"value":{"phase2_owner":"rust"}}` {
		t.Fatalf("Rust rollback = %s, err=%v", raw, err)
	}
	raw, err = rolled.Call(context.Background(), "app_theme_catalog", []byte("null"))
	if err != nil || string(raw) != `{"ok":true,"value":{"phase2_owner":"rust"}}` {
		t.Fatalf("Rust app theme rollback = %s, err=%v", raw, err)
	}
	raw, err = rolled.Call(context.Background(), "resolve_app_theme", []byte(`{"app_theme":"siji","month":10,"dark":true}`))
	if err != nil || string(raw) != `{"ok":true,"value":{"phase2_owner":"rust"}}` {
		t.Fatalf("Rust resolved app theme rollback = %s, err=%v", raw, err)
	}
	raw, err = rolled.Call(context.Background(), "resolve_theme", []byte(`{"global_theme":"ink","dark":true,"layout":"horizontal"}`))
	if err != nil || string(raw) != `{"ok":true,"value":{"phase2_owner":"rust"}}` {
		t.Fatalf("Rust resolved theme rollback = %s, err=%v", raw, err)
	}
	raw, err = rolled.Call(context.Background(), "skin_resource", []byte(`{"directory":"/synthetic/skins","id":"demo","relative":"x.png","kind":"script"}`))
	if err != nil || string(raw) != `{"ok":true,"value":{"phase2_owner":"rust"}}` {
		t.Fatalf("Rust skin resource rollback = %s, err=%v", raw, err)
	}
	raw, err = rolled.Call(context.Background(), "skin_toolbar_stylesheet", []byte(`{"directory":"relative","id":"demo"}`))
	if err != nil || string(raw) != `{"ok":true,"value":{"phase2_owner":"rust"}}` {
		t.Fatalf("Rust skin stylesheet rollback = %s, err=%v", raw, err)
	}
	raw, err = rolled.Call(context.Background(), "skin_toolbar_image_layout", []byte(`{"toolbar":{},"shown":[]}`))
	if err != nil || string(raw) != `{"ok":true,"value":{"phase2_owner":"rust"}}` {
		t.Fatalf("Rust skin toolbar rollback = %s, err=%v", raw, err)
	}
}
