package router_test

import (
	"context"
	"encoding/json"
	"path/filepath"
	"runtime"
	"testing"

	"msime/core/router"
	"msime/core/svc"
	"msime/core/wire"
)

func TestPluginsMentionsAndCatalogUseGoAndUnmigratedOperationsStayRust(t *testing.T) {
	methodCore := wire.New(wire.Options{})
	defer methodCore.Close()
	svc.Register(methodCore, &svc.Deps{})
	method, ok := methodCore.Lookup("plugins")
	if !ok {
		t.Fatal("plugins is not registered")
	}
	fallback := wire.New(wire.Options{Platform: runtime.GOOS})
	defer fallback.Close()
	fallback.Handle(method, func(_ context.Context, params json.RawMessage) (any, error) {
		var request struct {
			Action map[string]any `json:"action"`
		}
		if err := json.Unmarshal(params, &request); err != nil {
			return nil, err
		}
		return map[string]any{"phase2_owner": "rust", "operation": request.Action["operation"]}, nil
	})
	selected, err := router.New(fallback, svc.RouterOptions(&svc.Deps{}))
	if err != nil {
		t.Fatal(err)
	}
	defer selected.Close()
	if selected.State("plugins") != router.Go {
		t.Fatalf("plugins route = %s", selected.State("plugins"))
	}
	stateRoot := t.TempDir()
	params := []byte(`{"state_root":"` + filepath.ToSlash(stateRoot) + `","action":{"operation":"save_mentions","entries":[{"text":"合成联系人","key":"he'cheng"}]}}`)
	raw, err := selected.Call(context.Background(), "plugins", params)
	if err != nil || string(raw) != `{"ok":true,"value":null}` {
		t.Fatalf("save mentions = %s, err=%v", raw, err)
	}
	raw, err = selected.Call(context.Background(), "plugins", []byte(`{"state_root":"`+filepath.ToSlash(stateRoot)+`","action":{"operation":"load_mentions"}}`))
	if err != nil || string(raw) != `{"ok":true,"value":[{"text":"合成联系人","key":"he'cheng","phone":""}]}` {
		t.Fatalf("load mentions = %s, err=%v", raw, err)
	}
	raw, err = selected.Call(context.Background(), "plugins", []byte(`{"state_root":"`+filepath.ToSlash(stateRoot)+`","action":{"operation":"catalog"}}`))
	if err != nil || string(raw) != `{"ok":true,"value":{"packages":[],"issues":[]}}` {
		t.Fatalf("Go catalog = %s, err=%v", raw, err)
	}
	raw, err = selected.Call(context.Background(), "plugins", []byte(`{"state_root":"`+filepath.ToSlash(stateRoot)+`","action":{"operation":"script_grants"}}`))
	want := `{"ok":true,"value":{"revision":0,"plugins":[],"health":[],"commands":[]}}`
	if runtime.GOOS != "darwin" && runtime.GOOS != "windows" && runtime.GOOS != "linux" {
		want = `{"ok":false,"error":"invalid"}`
	}
	if err != nil || string(raw) != want {
		t.Fatalf("Go script grants = %s, err=%v", raw, err)
	}
	raw, err = selected.Call(context.Background(), "plugins", []byte(`{"state_root":"`+filepath.ToSlash(stateRoot)+`","action":{"operation":"set_script_grant","id":"synthetic","hash":"0000000000000000000000000000000000000000000000000000000000000000","enabled":false,"granted":[]}}`))
	if err != nil || string(raw) != `{"ok":true,"value":{"operation":"set_script_grant","phase2_owner":"rust"}}` {
		t.Fatalf("script grant mutation fallback = %s, err=%v", raw, err)
	}

}
