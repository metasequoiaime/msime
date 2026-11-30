package svc

import (
	"msime/core/base/serde"
	"msime/core/providers/ai"
	"msime/core/wire"
)

func init() { addArea("providers_ai_test", providersAITestRegister) }

type providersAITestRequest struct {
	_        serde.Serde `serde:"ProvidersAITestRequest,deny_unknown_fields"`
	Provider string      `serde:"provider"`
	Endpoint string      `serde:"endpoint"`
	Model    string      `serde:"model"`
	Prompt   string      `serde:"prompt"`
	Text     string      `serde:"text"`
	Token    *string     `serde:"token,default"`
	Options  *string     `serde:"options,default"`
}

func providersAITestRegister(c *wire.Core, d *Deps) {
	Handle(c, Spec{
		Name:  "providers.ai_test",
		Flags: FlagJobAllowed | FlagCancellable,
		Shape: wire.ShapeMulti,
		Args: []wire.Arg{
			{Name: "provider", Enc: wire.EncText},
			{Name: "endpoint", Enc: wire.EncText},
			{Name: "model", Enc: wire.EncText},
			{Name: "prompt", Enc: wire.EncText},
			{Name: "text", Enc: wire.EncText},
			{Name: "token", Enc: wire.EncOptText},
			{Name: "options", Enc: wire.EncOptText},
		},
	}, func(r *Request) []byte { return providersAITest(r, d) })
}

func providersAITest(r *Request, d *Deps) []byte {
	var request providersAITestRequest
	if failure := r.Parse(&request); failure != nil {
		return failure
	}
	token := ""
	if request.Token != nil && ai.ProviderUsesToken(request.Provider) {
		token = *request.Token
	}
	if err := ai.ValidateTestRequest(request.Endpoint, request.Model, request.Prompt, token, request.Text); err != nil {
		return Err(err.Error(), nil)
	}
	if d.Network == nil {
		return Err(ai.ErrTestUnavailable.Error(), nil)
	}
	reply, err := fetchAITest(r.Ctx, d.Network, aiTestRequest{
		Endpoint: request.Endpoint,
		Model:    request.Model,
		Prompt:   request.Prompt,
		Token:    token,
		Text:     request.Text,
	})
	if err != nil {
		return Err(err.Error(), nil)
	}
	return OK(reply)
}
