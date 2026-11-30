package svc

import (
	"msime/core/dictionary/snapshot"
	"msime/core/wire"
)

const snapshotInspectPathLimit = 16 * 1024

func init() { addArea("snapshot_inspect", snapshotInspectRegister) }

func snapshotInspectRegister(c *wire.Core, _ *Deps) {
	Handle(c, Spec{
		Name:  "snapshot_inspect",
		Shape: wire.ShapeBuf,
		Args:  []wire.Arg{{Name: "path", Enc: wire.EncText}},
	}, snapshotInspect)
}

func snapshotInspect(r *Request) []byte {
	args, err := DecodeRow(wire.ShapeBuf, []RowArg{{Name: "path", Kind: KindText}}, r.Params)
	if err != nil {
		return Err("invalid snapshot path", nil)
	}
	path := args[0].(string)
	if len(path) == 0 || len(path) > snapshotInspectPathLimit {
		return Err("invalid snapshot path", nil)
	}
	metadata, err := snapshot.Inspect(path)
	if err != nil {
		return Err(err.Error(), nil)
	}
	return OK(metadata)
}
