//go:build android

package svc

import (
	"msime/core/base/sjson"
	"msime/core/base/text"
	"msime/core/wire"
)

const (
	fontFamiliesAndroidRequestLimit = 32 * 1024
	fontFamiliesAndroidMaximum      = 33
	fontFamiliesAndroidNameLimit    = 128
)

func init() { addArea("font_families_android", fontFamiliesAndroidRegister) }

func fontFamiliesAndroidRegister(c *wire.Core, _ *Deps) {
	Handle(c, Spec{Name: "list_font_families", Shape: wire.ShapeVoid}, fontFamiliesAndroidList)
	Handle(c, Spec{
		Name:  "resolve_font_families",
		Shape: wire.ShapeBuf,
		Args:  []wire.Arg{{Name: "value", Enc: wire.EncJSON}},
	}, fontFamiliesAndroidResolve)
}

func fontFamiliesAndroidList(r *Request) []byte {
	if !TakesNoParams(r.Params) {
		return InvalidParams(r.Method, "this method takes no params")
	}
	return Err("unsupported", nil)
}

func fontFamiliesAndroidResolve(r *Request) []byte {
	if len(r.Params) > fontFamiliesAndroidRequestLimit {
		return Err("font_family", nil)
	}
	var names []string
	if err := sjson.Unmarshal(r.Params, &names); err != nil || len(names) > fontFamiliesAndroidMaximum {
		return Err("font_family", nil)
	}
	for _, name := range names {
		if name == "" || !text.IsBoundedText(name, fontFamiliesAndroidNameLimit) {
			return Err("font_family", nil)
		}
	}
	return OK(names)
}
