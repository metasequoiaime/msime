package svc

import "msime/core/wire"

const (
	candidateGlossRequestLimit   = 262_144
	candidateGlossResourcesLimit = 4_096
)

func init() { addArea("candidate_gloss_request", candidateGlossRequestRegister) }

func candidateGlossRequestRegister(c *wire.Core, d *Deps) {
	Handle(c, Spec{
		Name:  "candidate_gloss_request",
		Shape: wire.ShapeMulti,
		Args:  []wire.Arg{{Name: "request", Enc: wire.EncJSON}, {Name: "resources", Enc: wire.EncText}},
	}, func(r *Request) []byte { return candidateGlossRequest(r, d) })
}

func candidateGlossRequest(r *Request, d *Deps) []byte {
	args, err := DecodeRow(wire.ShapeMulti, []RowArg{{Name: "request", Kind: KindJSON}, {Name: "resources", Kind: KindText}}, r.Params)
	if err != nil {
		return InvalidParams(r.Method, err.Error())
	}
	request := args[0].([]byte)
	resources := args[1].(string)
	if len(request) > candidateGlossRequestLimit || len(resources) > candidateGlossResourcesLimit {
		return Err("invalid candidate gloss buffer", nil)
	}
	if d.CandidateGlossProcessor == nil {
		return Err("engine_unavailable", nil)
	}
	answer, err := d.CandidateGlossProcessor.ProcessCandidateGloss(request, resources)
	if err != nil {
		return Err(err.Error(), nil)
	}
	return answer
}
