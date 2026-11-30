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

type dictionaryWubiCodesRouteEngine struct{}

func (dictionaryWubiCodesRouteEngine) WubiCodes(resources, userData, cache, dictionaries, text string) (json.RawMessage, error) {
	if resources != "/resources" || userData != "/user" || cache != "/cache" || dictionaries != "/dictionaries" || text != "合成" {
		return nil, errors.New("unexpected wubi request")
	}
	return json.RawMessage(`{"phrase":null,"characters":[],"truncated":false}`), nil
}

func TestDictionaryWubiCodesRouteUsesGo(t *testing.T) {
	methodCore := wire.New(wire.Options{})
	defer methodCore.Close()
	deps := &svc.Deps{WubiCodesEngine: dictionaryWubiCodesRouteEngine{}}
	svc.Register(methodCore, deps)
	method, ok := methodCore.Lookup("dictionary")
	if !ok {
		t.Fatal("dictionary is not registered")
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
	if selected.State("dictionary") != router.Go {
		t.Fatalf("dictionary route = %s", selected.State("dictionary"))
	}
	raw, err := selected.Call(context.Background(), "dictionary", []byte(`{"options":{"api_version":1,"resources":"/resources","user_data":"/user","cache":"/cache","dictionaries":"/dictionaries"},"action":{"operation":"wubi_codes","text":"合成"}}`))
	if err != nil || string(raw) != `{"ok":true,"value":{"phrase":null,"characters":[],"truncated":false}}` {
		t.Fatalf("Go response = %s, err=%v", raw, err)
	}
}
