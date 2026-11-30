package svc

import "msime/core/wire"

const (
	dictionaryHansTextLimit      = 1_048_576
	dictionaryHansResourcesLimit = 4 * 1024
)

func init() { addArea("dictionary_hans", dictionaryHansRegister) }

func dictionaryHansRegister(c *wire.Core, d *Deps) {
	Handle(c, Spec{Name: "dictionary_hans_entries", Shape: wire.ShapeMulti, Args: []wire.Arg{{Name: "text", Enc: wire.EncText}, {Name: "resources", Enc: wire.EncText}}}, func(r *Request) []byte {
		return dictionaryHansEntries(r, d)
	})
}

func dictionaryHansEntries(r *Request, d *Deps) []byte {
	args, err := DecodeRow(wire.ShapeMulti, []RowArg{{Name: "text", Kind: KindText}, {Name: "resources", Kind: KindText}}, r.Params)
	if err != nil {
		return InvalidParams(r.Method, err.Error())
	}
	text, resources := args[0].(string), args[1].(string)
	if len(text) > dictionaryHansTextLimit || len(resources) > dictionaryHansResourcesLimit {
		return Err("invalid dictionary buffer", nil)
	}
	if d.DictionaryHansEngine == nil {
		return Err("engine_unavailable", nil)
	}
	value, err := d.DictionaryHansEngine.DictionaryHansEntries([]byte(text), resources)
	if err != nil {
		return Err("engine_error", map[string]string{"detail": err.Error()})
	}
	return OK(value)
}
