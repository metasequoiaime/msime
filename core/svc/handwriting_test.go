package svc

import (
	"context"
	"testing"

	"msime/core/wire"
)

func TestHandwritingRequestUsesInjectedEngine(t *testing.T) {
	engine := &handwritingLocalEngineFake{}
	c := wire.New(wire.Options{})
	defer c.Close()
	handwritingRegister(c, &Deps{HandwritingEngine: engine})
	raw, err := c.Call(context.Background(), "handwriting", []byte(`{"model":"/synthetic/model","request":{"strokes":[{"points":[{"x":10,"y":10},{"x":10,"y":100}]}]}}`))
	if err != nil || string(raw) != `{"ok":true,"value":{"candidates":["甲","乙"]}}` {
		t.Fatalf("response = %s, err=%v", raw, err)
	}
}

func TestHandwritingRequestRejectsUnsupportedLanguage(t *testing.T) {
	c := wire.New(wire.Options{})
	defer c.Close()
	handwritingRegister(c, &Deps{HandwritingEngine: &handwritingLocalEngineFake{}})
	raw, err := c.Call(context.Background(), "handwriting", []byte(`{"model":"/synthetic/model","request":{"language":"ja","strokes":[{"points":[{"x":10,"y":10}]}]}}`))
	if err != nil || string(raw) != `{"error":"unsupported_handwriting_language","ok":false}` {
		t.Fatalf("response = %s, err=%v", raw, err)
	}
}
