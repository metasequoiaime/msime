package svc

import (
	"msime/core/base/serde"
	"msime/core/providers/ai"
	"msime/core/wire"
)

func init() { addArea("providers_ai_models", providersAIModelsRegister) }

type providersAIModelsRequest struct {
	_        serde.Serde `serde:"ProvidersAIModelsRequest,deny_unknown_fields"`
	Provider string      `serde:"provider"`
	Endpoint string      `serde:"endpoint"`
	Token    *string     `serde:"token,default"`
	Options  *string     `serde:"options,default"`
}

func providersAIModelsRegister(c *wire.Core, d *Deps) {
	Handle(c, Spec{
		Name:  "providers.ai_models",
		Flags: FlagJobAllowed | FlagCancellable,
		Shape: wire.ShapeMulti,
		Args: []wire.Arg{
			{Name: "provider", Enc: wire.EncText},
			{Name: "endpoint", Enc: wire.EncText},
			{Name: "token", Enc: wire.EncOptText},
			{Name: "options", Enc: wire.EncOptText},
		},
	}, func(r *Request) []byte { return providersAIModels(r, d) })
}

func providersAIModels(r *Request, d *Deps) []byte {
	var request providersAIModelsRequest
	if failure := r.Parse(&request); failure != nil {
		return failure
	}
	token := ""
	if request.Token != nil && ai.ProviderUsesToken(request.Provider) {
		token = *request.Token
	}
	modelsURL, err := ai.ModelsURL(request.Endpoint)
	if err != nil {
		return Err(err.Error(), nil)
	}
	if d.Network == nil {
		return Err(ai.ErrModelsUnavailable.Error(), nil)
	}
	models, err := fetchAIModels(r.Ctx, d.Network, modelsURL, token)
	if err != nil {
		return Err(err.Error(), nil)
	}
	return OK(models)
}
