package svc

import (
	"msime/core/providers/ai"
	"msime/core/wire"
)

func init() { addArea("ai_update", aiUpdateRegister) }

// aiUpdateRegister 注册 AI 服务商切换补丁。
func aiUpdateRegister(c *wire.Core, _ *Deps) {
	Handle(c, Spec{Name: "ai_provider_update", Shape: wire.ShapeBuf, Args: []wire.Arg{{Name: "request", Enc: wire.EncJSON}}}, aiProviderUpdate)
}

func aiProviderUpdate(r *Request) []byte {
	if len(r.Params) > 16*1024 {
		return Err("ai_invalid", nil)
	}
	var request struct {
		_        Serde               `serde:"AIProviderUpdateRequest,deny_unknown_fields"`
		Provider string              `serde:"provider"`
		Current  ai.AiProviderFields `serde:"current"`
	}
	if failure := r.Parse(&request); failure != nil {
		return Err("ai_invalid", nil)
	}
	value, ok := ai.ProviderUpdate(request.Provider, request.Current)
	if !ok {
		return Err("ai_invalid", nil)
	}
	return OK(value)
}
