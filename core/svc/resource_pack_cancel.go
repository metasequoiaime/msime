package svc

import (
	"msime/core/resources"
	"msime/core/wire"
)

func init() { addArea("resource_pack_cancel", resourcePackCancelRegister) }

func resourcePackCancelRegister(c *wire.Core, d *Deps) {
	Handle(c, Spec{
		Name:  "resource_pack_cancel",
		Shape: wire.ShapeBuf,
		Args:  []wire.Arg{{Name: "pack", Enc: wire.EncText}},
		Ret:   "void",
	}, func(r *Request) []byte { return resourcePackCancel(r) })
}

func resourcePackCancel(r *Request) []byte {
	args, err := DecodeRow(wire.ShapeBuf, []RowArg{{Name: "pack", Kind: KindNonEmptyText}}, r.Params)
	if err != nil {
		return InvalidParams(r.Method, err.Error())
	}
	pack := args[0].(string)
	if len(pack) <= 256 {
		resources.CancelResourcePack(pack)
	}
	return OK(nil)
}
