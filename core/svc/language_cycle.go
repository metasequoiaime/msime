package svc

import (
	"msime/core/prefs"
	"msime/core/wire"
)

func init() { addArea("language_cycle", languageCycleRegister) }

func languageCycleRegister(c *wire.Core, _ *Deps) {
	Handle(c, Spec{
		Name:  "language_cycle",
		Shape: wire.ShapeMulti,
		Args: []wire.Arg{
			{Name: "enabled", Enc: wire.EncBool},
			{Name: "mode", Enc: wire.EncU64},
			{Name: "scheme", Enc: wire.EncU64},
			{Name: "last_chinese_scheme", Enc: wire.EncI32},
			{Name: "has_composition", Enc: wire.EncBool},
		},
	}, languageCycle)
}

func languageCycle(r *Request) []byte {
	args, err := DecodeRow(wire.ShapeMulti, []RowArg{
		{Name: "enabled", Kind: KindBool},
		{Name: "mode", Kind: KindU8},
		{Name: "scheme", Kind: KindU8},
		{Name: "last_chinese_scheme", Kind: KindI8},
		{Name: "has_composition", Kind: KindBool},
	}, r.Params)
	if err != nil {
		return InvalidParams(r.Method, err.Error())
	}
	enabled := args[0].(bool)
	mode := args[1].(uint64)
	scheme := args[2].(uint64)
	last := args[3].(int64)
	hasComposition := args[4].(bool)
	if mode > 2 {
		return Err("invalid_language_cycle_mode", nil)
	}
	if scheme > uint64(prefs.InputSchemeStroke) {
		return Err("invalid_language_cycle_scheme", nil)
	}
	var lastScheme *prefs.ChineseScheme
	switch last {
	case -1:
	case 0, 1, 2, 5, 6, 9:
		value := prefs.ChineseScheme(last)
		lastScheme = &value
	default:
		return Err("invalid_language_cycle_last_chinese_scheme", nil)
	}
	if !enabled {
		return OK(nil)
	}
	commitRaw := hasComposition
	result := map[string]any{"commit_raw": commitRaw}
	switch mode {
	case 0:
		result["mode"] = uint64(1)
		result["scheme"] = uint64(prefs.InputSchemeJapanese)
	case 1:
		result["mode"] = uint64(2)
		result["scheme"] = nil
	case 2:
		target := prefs.InputSchemeQuanpin
		if lastScheme != nil {
			target = lastScheme.InputScheme()
		} else if chinese, ok := prefs.ChineseSchemeOf(prefs.InputScheme(scheme)); ok {
			target = chinese.InputScheme()
		}
		result["mode"] = uint64(0)
		result["scheme"] = uint64(target)
	}
	return OK(result)
}
