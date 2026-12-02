package svc

import (
	"errors"
	"fmt"

	"msime/core/base/pathtrust"
	"msime/core/base/sjson"
	"msime/core/resources"
	"msime/core/router"
	"msime/core/wire"
)

func init() { addArea("resource_pack_adopt", resourcePackAdoptRegister) }

type resourcePackAdoptRequest struct {
	_         sjson.DenyUnknownFields
	StateRoot string `json:"state_root"`
	Pack      string `json:"pack"`
	Source    string `json:"source"`
}

func resourcePackAdoptRegister(c *wire.Core, d *Deps) {
	Handle(c, Spec{
		Name:  "resource_pack_adopt",
		Shape: wire.ShapeBuf,
		Args:  []wire.Arg{{Name: "request", Enc: wire.EncJSON}},
	}, func(r *Request) []byte { return resourcePackAdopt(r, d.Rust) })
}

func resourcePackAdopt(r *Request, rust router.Caller) []byte {
	if len(r.Params) == 0 || len(r.Params) > resourcePackVerifyRequestLimit {
		return Err("invalid resource pack request", nil)
	}
	var request resourcePackAdoptRequest
	if sjson.Unmarshal(r.Params, &request) != nil {
		return Err("invalid resource pack request", nil)
	}
	if len(request.StateRoot) > 4096 || !pathtrust.IsAbs(request.StateRoot) {
		return Err("invalid state root", nil)
	}
	if len(request.Source) > 4096 || !pathtrust.IsAbs(request.Source) {
		return Err("invalid source", nil)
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
	path, err := resources.AdoptResourcePack(request.StateRoot, request.Pack, request.Source)
	if err != nil {
		switch {
		case errors.Is(err, resources.ErrResourcePackUnknown):
			return Err("resource_pack_unknown", nil)
		case errors.Is(err, resources.ErrResourcePackAdoptInvalidRoot):
			return Err("local_model_invalid_root", nil)
		case errors.Is(err, resources.ErrResourcePackAdoptInvalidSource):
			return Err("invalid source", nil)
		case errors.Is(err, resources.ErrResourcePackAdoptBusy):
			return Err("resource_pack_busy", nil)
		default:
			return Err(fmt.Sprintf("local_model_io: %v", err), nil)
		}
	}
	return OK(map[string]string{"path": path})
}
