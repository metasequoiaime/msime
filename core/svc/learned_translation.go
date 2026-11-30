package svc

import "msime/core/wire"

const learnedTranslationRequestLimit = 65_536

func init() { addArea("learned_translation", learnedTranslationRegister) }

func learnedTranslationRegister(c *wire.Core, d *Deps) {
	Handle(c, Spec{Name: "learned_translation_request", Shape: wire.ShapeBuf, Args: []wire.Arg{{Name: "request", Enc: wire.EncJSON}}}, func(r *Request) []byte {
		return learnedTranslationRequest(r, d)
	})
}

func learnedTranslationRequest(r *Request, d *Deps) []byte {
	if len(r.Params) > learnedTranslationRequestLimit {
		return Err("invalid learned translation buffer", nil)
	}
	if d.LearnedTranslationEngine == nil {
		return Err("engine_unavailable", nil)
	}
	value, err := d.LearnedTranslationEngine.LearnedTranslation(r.Params)
	if err != nil {
		return Err("engine_error", map[string]string{"detail": err.Error()})
	}
	return OK(value)
}
