package router_test

import (
	"context"
	"encoding/json"
	"runtime"
	"testing"

	"github.com/go-json-experiment/json/jsontext"
	"msime/core/account"
	"msime/core/router"
	"msime/core/svc"
	"msime/core/wire"
)

type cloudClipboardE2ERouteCodec struct{}

func (cloudClipboardE2ERouteCodec) E2EDrive([]byte) (jsontext.Value, error) {
	return jsontext.Value(`{"phase2_owner":"go"}`), nil
}

func (cloudClipboardE2ERouteCodec) E2EHasIdentity(string, string) (bool, error) { return true, nil }

func (cloudClipboardE2ERouteCodec) E2EOtherIdentity(string, *string, string) (*string, error) {
	return nil, nil
}

var _ account.E2ECodec = cloudClipboardE2ERouteCodec{}

func TestCloudClipboardE2ERouteUsesGoAndCanRollBack(t *testing.T) {
	if runtime.GOOS != "darwin" && runtime.GOOS != "linux" && runtime.GOOS != "windows" {
		t.Skip("platform-specific route test")
	}
	methodCore := wire.New(wire.Options{})
	defer methodCore.Close()
	svc.Register(methodCore, &svc.Deps{})
	method, ok := methodCore.Lookup("cloud_clipboard_e2e")
	if !ok {
		t.Fatal("cloud_clipboard_e2e is not registered")
	}
	fallback := wire.New(wire.Options{Platform: runtime.GOOS})
	defer fallback.Close()
	fallback.Handle(method, func(context.Context, json.RawMessage) (any, error) {
		return map[string]string{"phase2_owner": "rust"}, nil
	})
	t.Setenv(router.EnvRoute, "")
	selected, err := router.New(fallback, svc.RouterOptions(&svc.Deps{E2ECodec: cloudClipboardE2ERouteCodec{}}))
	if err != nil {
		t.Fatal(err)
	}
	defer selected.Close()
	if selected.State("cloud_clipboard_e2e") != router.Go {
		t.Fatalf("default route = %s", selected.State("cloud_clipboard_e2e"))
	}
	raw, err := selected.Call(context.Background(), "cloud_clipboard_e2e", []byte(`{"start":{}}`))
	if err != nil || string(raw) != `{"ok":true,"value":{"phase2_owner":"go"}}` {
		t.Fatalf("Go response = %s, err=%v", raw, err)
	}
	t.Setenv(router.EnvRoute, "cloud_clipboard_e2e=rust")
	rolled, err := router.New(fallback, svc.RouterOptions(&svc.Deps{}))
	if err != nil {
		t.Fatal(err)
	}
	defer rolled.Close()
	if rolled.State("cloud_clipboard_e2e") != router.Rust {
		t.Fatalf("rollback route = %s", rolled.State("cloud_clipboard_e2e"))
	}
	raw, err = rolled.Call(context.Background(), "cloud_clipboard_e2e", nil)
	if err != nil || string(raw) != `{"ok":true,"value":{"phase2_owner":"rust"}}` {
		t.Fatalf("Rust rollback = %s, err=%v", raw, err)
	}
}
