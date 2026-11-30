package svc

import (
	"msime/core/providers/voice"
	"msime/core/wire"
)

func init() { addArea("voice_catalog", voiceCatalogRegister) }

// voiceCatalogRegister 注册不访问设备和凭据的语音服务目录。
func voiceCatalogRegister(c *wire.Core, _ *Deps) {
	Handle(c, Spec{Name: "voice_provider_catalog", Shape: wire.ShapeVoid}, voiceProviderCatalog)
}

type voiceProviderCatalogValue struct {
	ASR                   []voice.ProviderPreset             `json:"asr"`
	Polish                []voice.ProviderPreset             `json:"polish"`
	DoubaoStreamEndpoints []voice.DoubaoStreamEndpointPreset `json:"doubao_stream_endpoints"`
}

func voiceProviderCatalog(*Request) []byte {
	asr, polish, endpoints := voice.ProviderCatalog()
	return OK(voiceProviderCatalogValue{ASR: asr, Polish: polish, DoubaoStreamEndpoints: endpoints})
}
