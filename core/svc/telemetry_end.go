package svc

import (
	"msime/core/base/pathtrust"
	"msime/core/base/sjson"
	"msime/core/telemetry"
	"msime/core/wire"
)

const telemetryEndRequestLimit = 16 * 1024

func init() { addArea("telemetry_end", telemetryEndRegister) }

type telemetryEndRequest struct {
	_         sjson.DenyUnknownFields
	Directory string  `json:"directory"`
	Session   *string `json:"session,omitzero"`
}

func telemetryEndRegister(c *wire.Core, _ *Deps) {
	Handle(c, Spec{
		Name:  "telemetry_end",
		Shape: wire.ShapeBuf,
		Args:  []wire.Arg{{Name: "request", Enc: wire.EncJSON}},
	}, telemetryEnd)
}

func telemetryEnd(r *Request) []byte {
	if len(r.Params) > telemetryEndRequestLimit {
		return Err("invalid request buffer", nil)
	}
	if len(r.Params) == 0 {
		return Err("invalid request document", nil)
	}
	var request telemetryEndRequest
	if sjson.Unmarshal(r.Params, &request) != nil {
		return Err("invalid request document", nil)
	}
	if !pathtrust.IsAbs(request.Directory) {
		return Err("directory must be absolute", nil)
	}
	ended, err := telemetry.End(request.Directory, request.Session)
	if err != nil {
		return Err(err.Error(), nil)
	}
	return OK(ended)
}
