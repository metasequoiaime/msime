package svc

import (
	"context"
	"encoding/json"
	"testing"

	"msime/core/wire"
)

type glossBreakdownEngineFake struct {
	request   []byte
	resources string
}

func (f *glossBreakdownEngineFake) GlossBreakdown(request []byte, resources string) (json.RawMessage, error) {
	f.request = append([]byte(nil), request...)
	f.resources = resources
	return json.RawMessage(`{"generation":3,"breakdowns":[]}`), nil
}

func TestGlossBreakdownRequestUsesInjectedEngine(t *testing.T) {
	engine := &glossBreakdownEngineFake{}
	c := wire.New(wire.Options{})
	defer c.Close()
	glossBreakdownRegister(c, &Deps{GlossBreakdownEngine: engine})
	raw, err := c.Call(context.Background(), "gloss_breakdown_request", []byte(`{"request":{"generation":3,"texts":["我喜欢你"]},"resources":"/synthetic/resources"}`))
	if err != nil || string(raw) != `{"ok":true,"value":{"generation":3,"breakdowns":[]}}` {
		t.Fatalf("response = %s, err=%v", raw, err)
	}
	if string(engine.request) != `{"generation":3,"texts":["我喜欢你"]}` || engine.resources != "/synthetic/resources" {
		t.Fatalf("engine received request=%s resources=%q", engine.request, engine.resources)
	}
}
