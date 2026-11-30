package svc

import (
	"msime/core/dictionary/scel"
	"msime/core/wire"
)

func init() { addArea("dictionary_scel_text", dictionaryScelTextRegister) }

func dictionaryScelTextRegister(c *wire.Core, _ *Deps) {
	Handle(c, Spec{
		Name:  "dictionary_scel_text",
		Shape: wire.ShapeBuf,
		Args:  []wire.Arg{{Name: "request", Enc: wire.EncJSON}},
	}, dictionaryScelText)
}

func dictionaryScelText(r *Request) []byte {
	result, err := scel.Request(r.Params)
	if err != nil {
		return Err(err.Error(), nil)
	}
	return OK(result)
}
