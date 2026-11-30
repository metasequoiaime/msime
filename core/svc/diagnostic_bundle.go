package svc

import (
	"msime/core/base/sjson"
	"msime/core/diagnostics"
	"msime/core/wire"
)

const diagnosticBundleRequestLimit = 64 * 1024

func init() { addArea("diagnostic_bundle", diagnosticBundleRegister) }

type diagnosticBundleRequest struct {
	sjson.DenyUnknownFields
	StateRoot   string              `json:"state_root"`
	Include     diagnostics.Include `json:"include"`
	Sources     diagnostics.Sources `json:"sources"`
	Destination *string             `json:"destination"`
}

func diagnosticBundleRegister(c *wire.Core, _ *Deps) {
	Handle(c, Spec{
		Name:  "diagnostic_bundle",
		Shape: wire.ShapeBuf,
		Args:  []wire.Arg{{Name: "request", Enc: wire.EncJSON}},
	}, diagnosticBundle)
}

func diagnosticBundle(r *Request) []byte {
	if len(r.Params) == 0 || len(r.Params) > diagnosticBundleRequestLimit {
		return Err("invalid diagnostic bundle buffer", nil)
	}
	var request diagnosticBundleRequest
	if err := sjson.Unmarshal(r.Params, &request); err != nil {
		return Err("diagnostics_invalid", nil)
	}
	value, err := diagnostics.Build(diagnostics.Request{
		StateRoot:   request.StateRoot,
		Include:     request.Include,
		Sources:     request.Sources,
		Destination: request.Destination,
	})
	if err != nil {
		return Err(diagnostics.ErrorCode(err), nil)
	}
	return OK(value)
}
