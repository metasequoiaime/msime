//go:build darwin || (linux && !android) || windows

package router_test

import (
	"context"
	"encoding/json"
	"errors"
	"runtime"
	"testing"

	"msime/core/router"
	"msime/core/svc"
	"msime/core/wire"
)

type settingsDictionaryWubiCodesRouteEngine struct{}

func (settingsDictionaryWubiCodesRouteEngine) WubiCodes(resources, userData, cache, dictionaries, text string) (json.RawMessage, error) {
	if resources != "/resources" || userData != "/user" || cache != "/cache" || dictionaries != "/dictionaries" || text != "合成" {
		return nil, errors.New("unexpected wubi request")
	}
	return json.RawMessage(`{"phrase":null,"characters":[],"truncated":false}`), nil
}

func TestSettingsDictionaryWubiCodesRouteUsesGo(t *testing.T) {
	methodCore := wire.New(wire.Options{})
	defer methodCore.Close()
	deps := &svc.Deps{WubiCodesEngine: settingsDictionaryWubiCodesRouteEngine{}}
	svc.Register(methodCore, deps)
	method, ok := methodCore.Lookup("settings_dictionary")
	if !ok {
		t.Fatal("settings_dictionary is not registered")
	}
	fallback := wire.New(wire.Options{Platform: runtime.GOOS})
	defer fallback.Close()
	fallback.Handle(method, func(context.Context, json.RawMessage) (any, error) {
		return map[string]string{"phase2_owner": "rust"}, nil
	})
	selected, err := router.New(fallback, svc.RouterOptions(deps))
	if err != nil {
		t.Fatal(err)
	}
	defer selected.Close()
	raw, err := selected.Call(context.Background(), "settings_dictionary", []byte(`{"options":{"api_version":1,"resources":"/resources","user_data":"/user","cache":"/cache","dictionaries":"/dictionaries"},"action":{"operation":"wubi_codes","text":"合成"}}`))
	if err != nil || string(raw) != `{"ok":true,"value":{"phrase":null,"characters":[],"truncated":false}}` {
		t.Fatalf("Go response = %s, err=%v", raw, err)
	}
}
