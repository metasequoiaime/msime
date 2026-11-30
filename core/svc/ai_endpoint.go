package svc

import (
	"msime/core/providers/credentials"
	"msime/core/wire"
)

func init() { addArea("ai_endpoint", aiEndpointRegister) }

// aiEndpointRegister 注册 AI 接口地址的纯校验。
func aiEndpointRegister(c *wire.Core, _ *Deps) {
	Handle(c, Spec{Name: "ai_endpoint_check", Shape: wire.ShapeBuf, Args: []wire.Arg{{Name: "endpoint", Enc: wire.EncText}}}, aiEndpointCheck)
}

func aiEndpointCheck(r *Request) []byte {
	var endpoint string
	if failure := r.Parse(&endpoint); failure != nil {
		return failure
	}
	result, err := credentials.AIEndpointCheck(endpoint)
	if err != nil {
		return Err(err.Error(), nil)
	}
	return OK(result)
}
