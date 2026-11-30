package svc

import "msime/core/wire"

const (
	englishCompletionsRequestLimit   = 16 * 1024
	englishCompletionsResourcesLimit = 4 * 1024
)

func init() { addArea("english_completions", englishCompletionsRegister) }

func englishCompletionsRegister(c *wire.Core, d *Deps) {
	Handle(c, Spec{
		Name:  "english_completions_request",
		Shape: wire.ShapeMulti,
		Args:  []wire.Arg{{Name: "request", Enc: wire.EncJSON}, {Name: "resources", Enc: wire.EncText}},
	}, func(r *Request) []byte { return englishCompletionsRequest(r, d) })
}

func englishCompletionsRequest(r *Request, d *Deps) []byte {
	args, err := DecodeRow(wire.ShapeMulti, []RowArg{{Name: "request", Kind: KindJSON}, {Name: "resources", Kind: KindText}}, r.Params)
	if err != nil {
		return InvalidParams(r.Method, err.Error())
	}
	request := args[0].([]byte)
	resources := args[1].(string)
	if len(request) > englishCompletionsRequestLimit || len(resources) > englishCompletionsResourcesLimit {
		return Err("invalid English completion buffer", nil)
	}
	if d.EnglishCompletionsEngine == nil {
		return Err("engine_unavailable", nil)
	}
	value, err := d.EnglishCompletionsEngine.EnglishCompletions(request, resources)
	if err != nil {
		return Err("engine_error", map[string]string{"detail": err.Error()})
	}
	return OK(value)
}
