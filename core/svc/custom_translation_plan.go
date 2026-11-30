package svc

import (
	"msime/core/providers/translation"
	"msime/core/wire"
)

const customTranslationPlanRequestLimit = 65536

func init() { addArea("custom_translation_plan", customTranslationPlanRegister) }

func customTranslationPlanRegister(c *wire.Core, _ *Deps) {
	Handle(c, Spec{Name: "custom_translation_plan", Shape: wire.ShapeBuf, Args: []wire.Arg{{Name: "request", Enc: wire.EncJSON}}}, customTranslationPlan)
}

func customTranslationPlan(r *Request) []byte {
	if len(r.Params) > customTranslationPlanRequestLimit {
		return Err("invalid translation plan buffer", nil)
	}
	var request struct {
		_              Serde                                  `serde:"Request,deny_unknown_fields"`
		TargetLanguage string                                 `serde:"target_language"`
		Candidates     []translation.TranslationPlanCandidate `serde:"candidates"`
	}
	if failure := r.Parse(&request); failure != nil {
		return Err("invalid translation plan", nil)
	}
	items, ok := translation.CustomTranslationPlan(request.TargetLanguage, request.Candidates)
	if !ok {
		return Err("invalid translation plan parameters", nil)
	}
	return OK(items)
}
