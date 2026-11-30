package svc

import (
	"context"
	"encoding/json"
	"testing"

	"msime/core/wire"
)

type learnedTranslationEngineFake struct {
	request []byte
}

func (f *learnedTranslationEngineFake) LearnedTranslation(request []byte) (json.RawMessage, error) {
	f.request = append([]byte(nil), request...)
	return json.RawMessage(`{"generation":7,"translations":[],"saved":0}`), nil
}

func TestLearnedTranslationRequestUsesInjectedEngine(t *testing.T) {
	engine := &learnedTranslationEngineFake{}
	c := wire.New(wire.Options{})
	defer c.Close()
	learnedTranslationRegister(c, &Deps{LearnedTranslationEngine: engine})
	raw, err := c.Call(context.Background(), "learned_translation_request", []byte(`{"directory":"/synthetic/user","target_language":"en","generation":7,"action":"lookup","items":[]}`))
	if err != nil || string(raw) != `{"ok":true,"value":{"generation":7,"translations":[],"saved":0}}` {
		t.Fatalf("response = %s, err=%v", raw, err)
	}
	if string(engine.request) != `{"directory":"/synthetic/user","target_language":"en","generation":7,"action":"lookup","items":[]}` {
		t.Fatalf("engine received request=%s", engine.request)
	}
}
