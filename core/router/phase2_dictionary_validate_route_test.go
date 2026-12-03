//go:build darwin || (linux && !android) || windows || ios

package router_test

import (
	"context"
	"encoding/json"
	"testing"

	"msime/core/router"
	"msime/core/svc"
	"msime/core/wire"
)

type dictionaryValidateRouteEngine struct{}

func (dictionaryValidateRouteEngine) UserDictionaryValidate(entry svc.DictionaryValidationEntry) (svc.DictionaryValidationEntry, error) {
	entry.Key = "normalized"
	entry.Weight = 100000
	return entry, nil
}

func TestDictionaryValidateRouteUsesGoWithEngineAndRustWithout(t *testing.T) {
	methodCore := wire.New(wire.Options{})
	defer methodCore.Close()
	svc.Register(methodCore, &svc.Deps{DictionaryValidationEngine: dictionaryValidateRouteEngine{}})
	method, ok := methodCore.Lookup("dictionary_validate")
	if !ok {
		t.Fatal("dictionary_validate is not registered")
	}
	newFallback := func() *wire.Core {
		fallback := wire.New(wire.Options{Platform: "synthetic"})
		fallback.Handle(method, func(context.Context, json.RawMessage) (any, error) {
			return map[string]string{"owner": "rust"}, nil
		})
		return fallback
	}
	selected, err := router.New(newFallback(), svc.RouterOptions(&svc.Deps{DictionaryValidationEngine: dictionaryValidateRouteEngine{}}))
	if err != nil {
		t.Fatal(err)
	}
	defer selected.Close()
	if selected.State("dictionary_validate") != router.Go {
		t.Fatalf("Go route = %s", selected.State("dictionary_validate"))
	}
	raw, err := selected.Call(context.Background(), "dictionary_validate", []byte(`{"kind":"english","key":"dont","value":"don't"}`))
	if err != nil || !jsonContainsOK(raw) {
		t.Fatalf("Go response = %s, err=%v", raw, err)
	}

	selected, err = router.New(newFallback(), svc.RouterOptions(&svc.Deps{}))
	if err != nil {
		t.Fatal(err)
	}
	defer selected.Close()
	if selected.State("dictionary_validate") != router.Go {
		t.Fatalf("Go route without engine = %s", selected.State("dictionary_validate"))
	}
	raw, err = selected.Call(context.Background(), "dictionary_validate", []byte(`{"kind":"english","key":"dont","value":"don't"}`))
	if err != nil || string(raw) != `{"error":"engine_unavailable","ok":false}` {
		t.Fatalf("missing engine response = %s, err=%v", raw, err)
	}
}
