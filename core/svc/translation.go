package svc

import (
	"msime/core/providers/translation"
	"msime/core/wire"
)

func init() { addArea("translation", translationRegister) }

// translationRegister 注册不访问网络的腾讯翻译响应解析。
func translationRegister(c *wire.Core, _ *Deps) {
	Handle(c, Spec{
		Name:  "format_translation_gloss",
		Shape: wire.ShapeBuf,
		Args:  []wire.Arg{{Name: "text", Enc: wire.EncText}},
	}, translationFormatGloss)
	Handle(c, Spec{
		Name:  "parse_ai_translation_response",
		Shape: wire.ShapeBuf,
		Args:  []wire.Arg{{Name: "body", Enc: wire.EncText}},
	}, translationParseAIResponse)
	Handle(c, Spec{
		Name:  "parse_custom_translation_response",
		Shape: wire.ShapeBuf,
		Args:  []wire.Arg{{Name: "body", Enc: wire.EncText}},
	}, translationParseCustomResponse)
	Handle(c, Spec{
		Name:  "parse_niutrans_translation_response",
		Shape: wire.ShapeBuf,
		Args:  []wire.Arg{{Name: "body", Enc: wire.EncText}},
	}, translationParseNiuTransResponse)
	Handle(c, Spec{
		Name:  "parse_tencent_translation_response",
		Shape: wire.ShapeMulti,
		Args:  []wire.Arg{{Name: "body", Enc: wire.EncText}, {Name: "expected", Enc: wire.EncU64}},
	}, translationParseTencentResponse)
}

func translationFormatGloss(r *Request) []byte {
	var text string
	if failure := r.Parse(&text); failure != nil {
		return failure
	}
	if len(text) > 65536 {
		return Err("invalid translation gloss buffer", nil)
	}
	formatted, ok := translation.FormatGloss(text)
	if !ok {
		return OK(nil)
	}
	return OK(formatted)
}

func translationParseAIResponse(r *Request) []byte {
	return translationParseTextResponse(r, translation.ParseAIResponse)
}

func translationParseCustomResponse(r *Request) []byte {
	return translationParseTextResponse(r, translation.ParseCustomResponse)
}

func translationParseNiuTransResponse(r *Request) []byte {
	return translationParseTextResponse(r, translation.ParseNiuTransResponse)
}

func translationParseTextResponse(r *Request, parse func([]byte) (string, bool, error)) []byte {
	var body string
	if failure := r.Parse(&body); failure != nil {
		return failure
	}
	text, valid, err := parse([]byte(body))
	if err != nil {
		return Err(err.Error(), nil)
	}
	if !valid || text == "" {
		return OK(nil)
	}
	return OK(text)
}

func translationParseTencentResponse(r *Request) []byte {
	var params struct {
		_        Serde  `serde:"TencentResponseRequest,deny_unknown_fields"`
		Body     string `serde:"body"`
		Expected uint64 `serde:"expected"`
	}
	if failure := r.Parse(&params); failure != nil {
		return failure
	}
	values, valid, err := translation.ParseTencentResponse([]byte(params.Body), params.Expected)
	if err != nil {
		return Err(err.Error(), nil)
	}
	if !valid || values == nil {
		return OK(nil)
	}
	return OK(values)
}
