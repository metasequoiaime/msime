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

type iosDictionaryImportValidationEngine struct{}

func (iosDictionaryImportValidationEngine) UserDictionaryValidate(entry svc.DictionaryValidationEntry) (svc.DictionaryValidationEntry, error) {
	return entry, nil
}

func TestIOSDictionaryImportRouteUsesGoAndCanRollBack(t *testing.T) {
	methodCore := wire.New(wire.Options{})
	defer methodCore.Close()
	svc.Register(methodCore, &svc.Deps{DictionaryValidationEngine: iosDictionaryImportValidationEngine{}})
	method, ok := methodCore.Lookup("dictionary_import_entries")
	if !ok {
		t.Fatal("dictionary_import_entries is not registered")
	}
	fallback := wire.New(wire.Options{Platform: "ios"})
	defer fallback.Close()
	fallback.Handle(method, func(context.Context, json.RawMessage) (any, error) {
		return map[string]string{"phase2_owner": "rust"}, nil
	})
	params := []byte(`{"request":{"kind":"pinyin","format":"standard","text":"合成\t he'cheng\n"},"resources":"/synthetic/resources"}`)

	t.Setenv(router.EnvRoute, "")
	selected, err := router.New(fallback, svc.RouterOptions(&svc.Deps{DictionaryValidationEngine: iosDictionaryImportValidationEngine{}}))
	if err != nil {
		t.Fatal(err)
	}
	defer selected.Close()
	if selected.State("dictionary_import_entries") != router.Go {
		t.Fatalf("default route = %s", selected.State("dictionary_import_entries"))
	}
	raw, err := selected.Call(context.Background(), "dictionary_import_entries", params)
	var envelope struct {
		OK bool `json:"ok"`
	}
	if err != nil || json.Unmarshal(raw, &envelope) != nil || !envelope.OK {
		t.Fatalf("Go response = %s, err=%v", raw, err)
	}

	t.Setenv(router.EnvRoute, "dictionary_import_entries=rust")
	rolled, err := router.New(fallback, svc.RouterOptions(&svc.Deps{DictionaryValidationEngine: iosDictionaryImportValidationEngine{}}))
	if err != nil {
		t.Fatal(err)
	}
	defer rolled.Close()
	if rolled.State("dictionary_import_entries") != router.Rust {
		t.Fatalf("rollback route = %s", rolled.State("dictionary_import_entries"))
	}
	raw, err = rolled.Call(context.Background(), "dictionary_import_entries", params)
	if err != nil || string(raw) != `{"ok":true,"value":{"phase2_owner":"rust"}}` {
		t.Fatalf("Rust rollback = %s, err=%v", raw, err)
	}
}
