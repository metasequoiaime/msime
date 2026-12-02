package svc

import (
	"msime/core/base/pathtrust"
	"msime/core/base/sjson"
	"msime/core/resources"
	"msime/core/router"
	"msime/core/wire"
)

func init() { addArea("resource_pack_remove", resourcePackRemoveRegister) }

type resourcePackRemoveRequest struct {
	_         sjson.DenyUnknownFields
	StateRoot string `json:"state_root"`
	Pack      string `json:"pack"`
}

func resourcePackRemoveRegister(c *wire.Core, d *Deps) {
	Handle(c, Spec{
		Name:  "resource_pack_remove",
		Shape: wire.ShapeBuf,
		Args:  []wire.Arg{{Name: "request", Enc: wire.EncJSON}},
	}, func(r *Request) []byte { return resourcePackRemove(r, d.Rust) })
}

func resourcePackRemove(r *Request, rust router.Caller) []byte {
	if len(r.Params) == 0 || len(r.Params) > resourcePackVerifyRequestLimit {
		return Err("invalid resource pack request", nil)
	}
	var request resourcePackRemoveRequest
	if sjson.Unmarshal(r.Params, &request) != nil {
		return Err("invalid resource pack request", nil)
	}
	if len(request.StateRoot) > 4096 || !pathtrust.IsAbs(request.StateRoot) {
		return Err("invalid state root", nil)
	}
	if !resources.KnownResourcePack(request.Pack) {
		return Err("resource_pack_unknown", nil)
	}
	if _, ok := resources.ResourcePackVerificationSet(request.Pack); !ok {
		if rust == nil {
			return Err("resource_pack_unknown", nil)
		}
		raw, err := rust.Call(r.Ctx, r.Method, r.Params)
		if err != nil {
			return Err(err.Error(), nil)
		}
		return raw
	}
	removed, err := resources.RemoveResourcePack(request.StateRoot, request.Pack)
	if err != nil {
		return Err("local_model_io: "+err.Error(), nil)
	}
	return OK(map[string]bool{"removed": removed})
}
