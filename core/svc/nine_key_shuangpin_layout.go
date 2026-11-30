package svc

import (
	"msime/core/base/sjson"
	"msime/core/ninekey"
	"msime/core/prefs"
	"msime/core/wire"
)

const nineKeyShuangpinLayoutRequestLimit = 16 * 1024

type nineKeyShuangpinLayoutRequest struct {
	sjson.DenyUnknownFields
	Profile *prefs.NineKeyShuangpinProfile `json:"profile"`
	Table   prefs.ShuangpinCustomProfile   `json:"table"`
}

func init() { addArea("nine_key_shuangpin_layout", nineKeyShuangpinLayoutRegister) }

func nineKeyShuangpinLayoutRegister(c *wire.Core, _ *Deps) {
	Handle(c, Spec{
		Name:  "nine_key_shuangpin_layout",
		Shape: wire.ShapeBuf,
		Args:  []wire.Arg{{Name: "request", Enc: wire.EncJSON}},
	}, nineKeyShuangpinLayoutCall)
}

func nineKeyShuangpinLayoutCall(r *Request) []byte {
	if len(r.Params) == 0 || len(r.Params) > nineKeyShuangpinLayoutRequestLimit {
		return Err("invalid nine-key shuangpin request buffer", nil)
	}
	var request nineKeyShuangpinLayoutRequest
	if err := sjson.Unmarshal(r.Params, &request); err != nil || request.Profile == nil {
		return Err("invalid nine-key shuangpin request", nil)
	}
	return OK(ninekey.Resolve(*request.Profile, request.Table))
}
