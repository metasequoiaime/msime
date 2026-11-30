package svc

import (
	"context"
	"encoding/json"
	"testing"

	"msime/core/wire"
)

func TestVoiceProviderCatalogReturnsSharedTables(t *testing.T) {
	c := wire.New(wire.Options{})
	defer c.Close()
	voiceCatalogRegister(c, &Deps{})
	raw, err := c.Call(context.Background(), "voice_provider_catalog", []byte("null"))
	if err != nil {
		t.Fatal(err)
	}
	var envelope struct {
		OK    bool `json:"ok"`
		Value struct {
			ASR    []json.RawMessage `json:"asr"`
			Polish []json.RawMessage `json:"polish"`
			Doubao []json.RawMessage `json:"doubao_stream_endpoints"`
		} `json:"value"`
	}
	if err := json.Unmarshal(raw, &envelope); err != nil || !envelope.OK || len(envelope.Value.ASR) != 10 || len(envelope.Value.Polish) != 11 || len(envelope.Value.Doubao) != 2 {
		t.Fatalf("catalog = %s, err=%v", raw, err)
	}
}
