package svc

import "msime/core/wire"

const (
	glossBreakdownRequestLimit   = 65_536
	glossBreakdownResourcesLimit = 4 * 1024
)

func init() { addArea("gloss_breakdown", glossBreakdownRegister) }

func glossBreakdownRegister(c *wire.Core, d *Deps) {
	Handle(c, Spec{
		Name:  "gloss_breakdown_request",
		Shape: wire.ShapeMulti,
		Args:  []wire.Arg{{Name: "request", Enc: wire.EncJSON}, {Name: "resources", Enc: wire.EncText}},
	}, func(r *Request) []byte { return glossBreakdownRequest(r, d) })
}

func glossBreakdownRequest(r *Request, d *Deps) []byte {
	args, err := DecodeRow(wire.ShapeMulti, []RowArg{{Name: "request", Kind: KindJSON}, {Name: "resources", Kind: KindText}}, r.Params)
	if err != nil {
		return InvalidParams(r.Method, err.Error())
	}
	request := args[0].([]byte)
	resources := args[1].(string)
	if len(request) > glossBreakdownRequestLimit || len(resources) > glossBreakdownResourcesLimit {
		return Err("invalid breakdown buffer", nil)
	}
	if d.GlossBreakdownEngine == nil {
		return Err("engine_unavailable", nil)
	}
	value, err := d.GlossBreakdownEngine.GlossBreakdown(request, resources)
	if err != nil {
		return Err("engine_error", map[string]string{"detail": err.Error()})
	}
	return OK(value)
}
