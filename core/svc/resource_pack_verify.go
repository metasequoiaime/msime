package svc

import (
	"os"

	"msime/core/base/pathtrust"
	"msime/core/base/sjson"
	"msime/core/resources"
	"msime/core/router"
	"msime/core/wire"
)

const resourcePackVerifyRequestLimit = 16 * 1024

func init() { addArea("resource_pack_verify", resourcePackVerifyRegister) }

type resourcePackVerifyRequest struct {
	_         sjson.DenyUnknownFields
	StateRoot string `json:"state_root"`
	Pack      string `json:"pack"`
}

func resourcePackVerifyRegister(c *wire.Core, d *Deps) {
	Handle(c, Spec{
		Name:  "resource_pack_verify",
		Shape: wire.ShapeBuf,
		Args:  []wire.Arg{{Name: "request", Enc: wire.EncJSON}},
	}, func(r *Request) []byte { return resourcePackVerify(r, d.Rust) })
}

func resourcePackVerify(r *Request, rust router.Caller) []byte {
	if len(r.Params) == 0 || len(r.Params) > resourcePackVerifyRequestLimit {
		return Err("invalid resource pack request", nil)
	}
	var request resourcePackVerifyRequest
	if sjson.Unmarshal(r.Params, &request) != nil {
		return Err("invalid resource pack request", nil)
	}
	if len(request.StateRoot) > 4096 || !pathtrust.IsAbs(request.StateRoot) {
		return Err("invalid state root", nil)
	}
	if !resources.KnownResourcePack(request.Pack) {
		return Err("resource_pack_unknown", nil)
	}
	set, ok := resources.ResourcePackVerificationSet(request.Pack)
	if !ok {
		if rust == nil {
			return Err("resource_pack_unknown", nil)
		}
		raw, err := rust.Call(r.Ctx, r.Method, r.Params)
		if err != nil {
			return Err(err.Error(), nil)
		}
		return raw
	}
	directory := pathtrust.Join(pathtrust.Join(request.StateRoot, "resource-packs"), request.Pack)
	manifest, err := os.Lstat(pathtrust.Join(directory, "msime-model.json"))
	if err != nil || !manifest.Mode().IsRegular() || manifest.Mode()&os.ModeSymlink != 0 {
		return Err("local_model_invalid_root", nil)
	}
	if err := resources.NewResourceStore(request.StateRoot).Verify(directory, set); err != nil {
		return Err("local_model_invalid_root", nil)
	}
	return OK(map[string]string{"path": directory})
}
