package svc

import "msime/core/wire"

const translationGlossSaveRequestLimit = 131_072

func init() { addArea("translation_gloss_save", translationGlossSaveRegister) }

func translationGlossSaveRegister(c *wire.Core, d *Deps) {
	Handle(c, Spec{
		Name:  "translation_gloss_save",
		Shape: wire.ShapeMulti,
		Args:  []wire.Arg{{Name: "request", Enc: wire.EncJSON}, {Name: "user_data", Enc: wire.EncText}},
	}, func(r *Request) []byte { return translationGlossSave(r, d) })
}

func translationGlossSave(r *Request, d *Deps) []byte {
	args, err := DecodeRow(wire.ShapeMulti, []RowArg{{Name: "request", Kind: KindJSON}, {Name: "user_data", Kind: KindText}}, r.Params)
	if err != nil {
		return InvalidParams(r.Method, err.Error())
	}
	request := args[0].([]byte)
	userData := args[1].(string)
	if len(request) > translationGlossSaveRequestLimit {
		return Err("invalid translation persistence buffer", nil)
	}
	if d.TranslationGlossSaver == nil {
		return Err("engine_unavailable", nil)
	}
	answer, err := d.TranslationGlossSaver.SaveTranslationGloss(request, userData)
	if err != nil {
		return Err(err.Error(), nil)
	}
	return answer
}
