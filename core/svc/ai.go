package svc

import (
	"msime/core/providers/ai"
	"msime/core/wire"
)

func init() { addArea("ai_catalog", aiCatalogRegister) }

// aiCatalogRegister 注册不访问网络和凭据的 AI 服务商目录。
func aiCatalogRegister(c *wire.Core, _ *Deps) {
	Handle(c, Spec{Name: "ai_provider_catalog", Shape: wire.ShapeVoid}, aiProviderCatalog)
	Handle(c, Spec{Name: "parse_ai_response", Shape: wire.ShapeMulti, Args: []wire.Arg{{Name: "body", Enc: wire.EncText}, {Name: "limit", Enc: wire.EncU64}}}, parseAIResponse)
}

func aiProviderCatalog(*Request) []byte {
	return OK(ai.ProviderCatalog())
}

func parseAIResponse(r *Request) []byte {
	var params struct {
		_     Serde  `serde:"AIResponseRequest,deny_unknown_fields"`
		Body  string `serde:"body"`
		Limit uint64 `serde:"limit"`
	}
	if failure := r.Parse(&params); failure != nil {
		return failure
	}
	values, valid, err := ai.ParseResponse([]byte(params.Body), params.Limit)
	if err != nil {
		return Err(err.Error(), nil)
	}
	if !valid || values == nil {
		return OK(nil)
	}
	return OK(values)
}
