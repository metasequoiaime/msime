package svc

import (
	"msime/core/providers/voice"
	"msime/core/wire"
)

func init() { addArea("voice_update", voiceUpdateRegister) }

// voiceUpdateRegister 注册语音服务切换补丁。
func voiceUpdateRegister(c *wire.Core, _ *Deps) {
	Handle(c, Spec{Name: "voice_provider_update", Shape: wire.ShapeBuf, Args: []wire.Arg{{Name: "request", Enc: wire.EncJSON}}}, voiceProviderUpdate)
}

func voiceProviderUpdate(r *Request) []byte {
	if len(r.Params) == 0 || len(r.Params) > 1<<20 {
		return Err("invalid voice request buffer", nil)
	}
	var request struct {
		_           Serde                `serde:"VoiceProviderUpdateRequest,deny_unknown_fields"`
		Service     string               `serde:"service"`
		Provider    string               `serde:"provider"`
		Current     voice.ProviderFields `serde:"current"`
		FieldPolicy string               `serde:"field_policy,default"`
	}
	if failure := r.Parse(&request); failure != nil {
		return Err("invalid voice request", nil)
	}
	value, ok := voice.ProviderUpdateFor(request.Service, request.Provider, request.Current, request.FieldPolicy)
	if !ok {
		return Err("invalid voice request", nil)
	}
	return OK(value)
}
