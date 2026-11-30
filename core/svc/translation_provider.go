package svc

import (
	"msime/core/online"
	"msime/core/wire"
)

func init() { addArea("translation_provider", translationProviderRegister) }

func translationProviderRegister(c *wire.Core, _ *Deps) {
	Handle(c, Spec{
		Name:  "translation_provider_request",
		Shape: wire.ShapeMulti,
		Args:  []wire.Arg{{Name: "query", Enc: wire.EncJSON}, {Name: "socket_path", Enc: wire.EncText}},
	}, translationProviderRequest)
}

func translationProviderRequest(r *Request) []byte {
	args, err := DecodeRow(wire.ShapeMulti, []RowArg{{Name: "query", Kind: KindJSON}, {Name: "socket_path", Kind: KindText}}, r.Params)
	if err != nil {
		return InvalidParams(r.Method, err.Error())
	}
	query := args[0].([]byte)
	if failure := online.ValidateTranslationQuery(query); failure != "" {
		return Err(failure, nil)
	}
	socketPath := args[1].(string)
	if failure := online.ValidateSocketPath(socketPath); failure != "" {
		return Err(failure, nil)
	}
	translations, available := online.Translate(query, socketPath)
	if !available {
		return OK(nil)
	}
	return OK(struct {
		Translations []online.TranslationResult `json:"translations"`
	}{Translations: translations})
}
