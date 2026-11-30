package svc

import (
	"msime/core/base/pathtrust"
	"msime/core/base/sjson"
	"msime/core/resources"
	"msime/core/wire"
)

const resourcePacksListRequestLimit = 16 * 1024

func init() { addArea("resource_packs", resourcePacksRegister) }

type resourcePacksListRequest struct {
	_         sjson.DenyUnknownFields
	StateRoot string `json:"state_root"`
}

func resourcePacksRegister(c *wire.Core, _ *Deps) {
	Handle(c, Spec{
		Name:  "resource_packs",
		Shape: wire.ShapeBuf,
		Args:  []wire.Arg{{Name: "request", Enc: wire.EncJSON}},
	}, resourcePacks)
}

func resourcePacks(r *Request) []byte {
	if len(r.Params) == 0 || len(r.Params) > resourcePacksListRequestLimit {
		return Err("invalid resource pack request", nil)
	}
	var request resourcePacksListRequest
	if sjson.Unmarshal(r.Params, &request) != nil {
		return Err("invalid resource pack request", nil)
	}
	if len(request.StateRoot) > 4096 || !pathtrust.IsAbs(request.StateRoot) {
		return Err("invalid state root", nil)
	}
	return OK(resources.ResourcePackStatuses(request.StateRoot))
}
