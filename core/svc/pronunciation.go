package svc

import "msime/core/wire"

const (
	pronunciationRequestLimit   = 262_144
	pronunciationResourcesLimit = 4 * 1024
)

func init() { addArea("pronunciation", pronunciationRegister) }

func pronunciationRegister(c *wire.Core, d *Deps) {
	Handle(c, Spec{
		Name:  "pronunciation_request",
		Shape: wire.ShapeMulti,
		Args:  []wire.Arg{{Name: "request", Enc: wire.EncJSON}, {Name: "resources", Enc: wire.EncText}},
	}, func(r *Request) []byte { return pronunciationRequest(r, d) })
}

func pronunciationRequest(r *Request, d *Deps) []byte {
	args, err := DecodeRow(wire.ShapeMulti, []RowArg{{Name: "request", Kind: KindJSON}, {Name: "resources", Kind: KindText}}, r.Params)
	if err != nil {
		return InvalidParams(r.Method, err.Error())
	}
	request := args[0].([]byte)
	resources := args[1].(string)
	if len(request) > pronunciationRequestLimit || len(resources) > pronunciationResourcesLimit {
		return Err("invalid pronunciation buffer", nil)
	}
	if d.PronunciationEngine == nil {
		return Err("engine_unavailable", nil)
	}
	value, err := d.PronunciationEngine.Pronunciation(request, resources)
	if err != nil {
		return Err("engine_error", map[string]string{"detail": err.Error()})
	}
	return OK(value)
}
