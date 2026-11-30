package svc

import (
	"unicode/utf8"

	"msime/core/chinese"
	"msime/core/wire"
)

const chineseConversionLimit = 1 << 20

func init() { addArea("chinese_conversion", chineseConversionRegister) }

func chineseConversionRegister(c *wire.Core, _ *Deps) {
	Handle(c, Spec{Name: "simplified_to_traditional", Shape: wire.ShapeBuf, Args: []wire.Arg{{Name: "text", Enc: wire.EncText}}, Ret: "text"}, simplifiedToTraditional)
	Handle(c, Spec{Name: "convert_to_traditional", Shape: wire.ShapeMulti, Args: []wire.Arg{{Name: "text", Enc: wire.EncText}, {Name: "variant", Enc: wire.EncU64}}, Ret: "text"}, convertToTraditional)
}

func chineseConversionText(args []any) (string, *wire.Error) {
	textValue, ok := args[0].(string)
	if !ok || len(textValue) > chineseConversionLimit || !utf8.ValidString(textValue) {
		return "", wire.Fail("invalid", nil)
	}
	return textValue, nil
}

func simplifiedToTraditional(r *Request) []byte {
	args, err := DecodeRow(wire.ShapeBuf, []RowArg{{Name: "text", Kind: KindText}}, r.Params)
	if err != nil {
		return InvalidParams(r.Method, err.Error())
	}
	value, failure := chineseConversionText(args)
	if failure != nil {
		return Err(failure.Code, failure.Extra)
	}
	return OK(chinese.SimplifiedToTraditional(value))
}

func convertToTraditional(r *Request) []byte {
	args, err := DecodeRow(wire.ShapeMulti, []RowArg{{Name: "text", Kind: KindText}, {Name: "variant", Kind: KindU32}}, r.Params)
	if err != nil {
		return InvalidParams(r.Method, err.Error())
	}
	value, failure := chineseConversionText(args)
	if failure != nil {
		return Err(failure.Code, failure.Extra)
	}
	variant := args[1].(uint64)
	if variant > 2 {
		return Err("invalid", nil)
	}
	return OK(chinese.ConvertToTraditional(value, uint32(variant)))
}
