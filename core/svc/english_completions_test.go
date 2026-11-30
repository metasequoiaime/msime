package svc

import (
	"context"
	"encoding/json"
	"testing"

	"msime/core/wire"
)

type englishCompletionsEngineFake struct {
	request   []byte
	resources string
}

func (f *englishCompletionsEngineFake) EnglishCompletions(request []byte, resources string) (json.RawMessage, error) {
	f.request = append([]byte(nil), request...)
	f.resources = resources
	return json.RawMessage(`{"prefix":"hel","items":["hello"]}`), nil
}

func TestEnglishCompletionsRequestUsesInjectedEngine(t *testing.T) {
	engine := &englishCompletionsEngineFake{}
	c := wire.New(wire.Options{})
	defer c.Close()
	englishCompletionsRegister(c, &Deps{EnglishCompletionsEngine: engine})
	raw, err := c.Call(context.Background(), "english_completions_request", []byte(`{"request":{"prefix":"hel","limit":3},"resources":"/synthetic/resources"}`))
	if err != nil || string(raw) != `{"ok":true,"value":{"prefix":"hel","items":["hello"]}}` {
		t.Fatalf("response = %s, err=%v", raw, err)
	}
	if string(engine.request) != `{"limit":3,"prefix":"hel"}` || engine.resources != "/synthetic/resources" {
		t.Fatalf("engine received request=%s resources=%q", engine.request, engine.resources)
	}
}
