package svc

import (
	"context"
	"encoding/json"
	"testing"

	"msime/core/wire"
)

func TestAIProviderCatalogReturnsAllPresets(t *testing.T) {
	c := wire.New(wire.Options{})
	defer c.Close()
	aiCatalogRegister(c, &Deps{})
	raw, err := c.Call(context.Background(), "ai_provider_catalog", []byte("null"))
	if err != nil {
		t.Fatal(err)
	}
	var envelope struct {
		OK    bool              `json:"ok"`
		Value []json.RawMessage `json:"value"`
	}
	if err := json.Unmarshal(raw, &envelope); err != nil || !envelope.OK || len(envelope.Value) != 15 {
		t.Fatalf("catalog = %s, err=%v", raw, err)
	}
}

func TestParseAIResponseReturnsDeduplicatedCandidates(t *testing.T) {
	c := wire.New(wire.Options{})
	defer c.Close()
	aiCatalogRegister(c, &Deps{})
	raw, err := c.Call(context.Background(), "parse_ai_response", []byte(`{"body":"{\"choices\":[{\"message\":{\"content\":\"{\\\"candidates\\\":[{\\\"text\\\":\\\"first\\\"},{\\\"text\\\":\\\"first\\\"},{\\\"text\\\":\\\"second\\\"}]}\"}}]}","limit":2}`))
	if err != nil || string(raw) != `{"ok":true,"value":["first","second"]}` {
		t.Fatalf("got %s, err=%v", raw, err)
	}
}
