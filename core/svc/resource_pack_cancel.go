package svc

import (
	"msime/core/resources"
	"msime/core/router"
	"msime/core/wire"
)

func init() { addArea("resource_pack_cancel", resourcePackCancelRegister) }

func resourcePackCancelRegister(c *wire.Core, d *Deps) {
	Handle(c, Spec{
		Name:  "resource_pack_cancel",
		Shape: wire.ShapeBuf,
		Args:  []wire.Arg{{Name: "pack", Enc: wire.EncText}},
		Ret:   "void",
	}, func(r *Request) []byte { return resourcePackCancel(r, d.Rust) })
}

func resourcePackCancel(r *Request, rust router.Caller) []byte {
	args, err := DecodeRow(wire.ShapeBuf, []RowArg{{Name: "pack", Kind: KindNonEmptyText}}, r.Params)
	if err != nil {
		return InvalidParams(r.Method, err.Error())
	}
	pack := args[0].(string)
	if len(pack) <= 256 {
		resources.CancelResourcePack(pack)
	}
	if _, goOwned := resources.ResourcePackVerificationSet(pack); goOwned {
		return OK(nil)
	}
	if rust == nil {
		return OK(nil)
	}
	raw, err := rust.Call(r.Ctx, r.Method, r.Params)
	if err != nil {
		return Err(err.Error(), nil)
	}
	return raw
}
