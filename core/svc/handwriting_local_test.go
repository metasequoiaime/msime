package svc

import (
	"context"
	"testing"

	"msime/core/wire"
)

type handwritingLocalEngineFake struct {
	models  []string
	strokes [][][]HandwritingPoint
}

func (f *handwritingLocalEngineFake) HandwritingLocal(model string, strokes [][]HandwritingPoint) ([]string, error) {
	f.models = append(f.models, model)
	f.strokes = append(f.strokes, strokes)
	return []string{"甲", "乙"}, nil
}

func TestHandwritingLocalRequestUsesInjectedEngine(t *testing.T) {
	engine := &handwritingLocalEngineFake{}
	c := wire.New(wire.Options{})
	defer c.Close()
	handwritingLocalRegister(c, &Deps{HandwritingEngine: engine})
	raw, err := c.Call(context.Background(), "handwriting_local_request", []byte(`{"query":{"language":"zh-CN","strokes":[{"points":[{"x":10,"y":10},{"x":10,"y":100}]},{"points":[{"x":250,"y":10},{"x":250,"y":100}]}]},"model_path":"/synthetic/handwriting.model"}`))
	if err != nil || string(raw) != `{"ok":true,"value":{"candidates":["甲甲","乙甲","甲乙"]}}` {
		t.Fatalf("response = %s, err=%v", raw, err)
	}
	if len(engine.models) != 2 || engine.models[0] != "/synthetic/handwriting.model" || len(engine.strokes[0]) != 1 {
		t.Fatalf("engine calls = %+v", engine.models)
	}
}

func TestHandwritingLocalRequestRejectsInvalidPoint(t *testing.T) {
	c := wire.New(wire.Options{})
	defer c.Close()
	handwritingLocalRegister(c, &Deps{HandwritingEngine: &handwritingLocalEngineFake{}})
	raw, err := c.Call(context.Background(), "handwriting_local_request", []byte(`{"query":{"strokes":[{"points":[{"x":421,"y":1}]}]},"model_path":"/synthetic/model"}`))
	if err != nil || string(raw) != `{"error":"invalid_stroke","ok":false}` {
		t.Fatalf("response = %s, err=%v", raw, err)
	}
}
