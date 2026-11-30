package svc

import (
	"context"
	"encoding/json"
	"testing"

	"msime/core/wire"
)

type dictionaryHansEngineFake struct{ text, resources string }

func (f *dictionaryHansEngineFake) DictionaryHansEntries(text []byte, resources string) (json.RawMessage, error) {
	f.text, f.resources = string(text), resources
	return json.RawMessage(`{"entries":[]}`), nil
}

func TestDictionaryHansEntriesUsesInjectedEngine(t *testing.T) {
	engine := &dictionaryHansEngineFake{}
	c := wire.New(wire.Options{})
	defer c.Close()
	dictionaryHansRegister(c, &Deps{DictionaryHansEngine: engine})
	raw, err := c.Call(context.Background(), "dictionary_hans_entries", []byte(`{"text":"你好","resources":"/synthetic/resources"}`))
	if err != nil || string(raw) != `{"ok":true,"value":{"entries":[]}}` {
		t.Fatalf("response = %s, err=%v", raw, err)
	}
	if engine.text != "你好" || engine.resources != "/synthetic/resources" {
		t.Fatalf("engine received text=%q resources=%q", engine.text, engine.resources)
	}
}
