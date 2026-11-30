package svc

import (
	"context"
	"encoding/json"
	"testing"

	"msime/core/wire"
)

type pronunciationEngineFake struct {
	request   []byte
	resources string
}

func (f *pronunciationEngineFake) Pronunciation(request []byte, resources string) (json.RawMessage, error) {
	f.request = append([]byte(nil), request...)
	f.resources = resources
	return json.RawMessage(`{"generation":3,"pronunciations":[]}`), nil
}

func TestPronunciationRequestUsesInjectedEngine(t *testing.T) {
	engine := &pronunciationEngineFake{}
	c := wire.New(wire.Options{})
	defer c.Close()
	pronunciationRegister(c, &Deps{PronunciationEngine: engine})
	raw, err := c.Call(context.Background(), "pronunciation_request", []byte(`{"request":{"generation":3,"items":[]},"resources":"/synthetic/resources"}`))
	if err != nil || string(raw) != `{"ok":true,"value":{"generation":3,"pronunciations":[]}}` {
		t.Fatalf("response = %s, err=%v", raw, err)
	}
	if string(engine.request) != `{"generation":3,"items":[]}` || engine.resources != "/synthetic/resources" {
		t.Fatalf("engine received request=%s resources=%q", engine.request, engine.resources)
	}
}
