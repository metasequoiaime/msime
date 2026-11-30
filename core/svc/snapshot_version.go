package svc

import (
	"strings"

	"msime/core/base/sjson"
	"msime/core/wire"
)

const snapshotVersionRequestLimit = 64 * 1024

func init() { addArea("snapshot_version", snapshotVersionRegister) }

func snapshotVersionRegister(c *wire.Core, d *Deps) {
	Handle(c, Spec{
		Name:  "snapshot_version",
		Shape: wire.ShapeBuf,
		Args:  []wire.Arg{{Name: "options", Enc: wire.EncJSON}},
	}, func(r *Request) []byte { return snapshotVersion(r, d) })
}

func snapshotVersion(r *Request, d *Deps) []byte {
	if len(r.Params) == 0 || len(r.Params) > snapshotVersionRequestLimit {
		return Err("invalid snapshot buffer", nil)
	}
	var options map[string]any
	if sjson.Unmarshal(r.Params, &options) != nil {
		return Err("invalid snapshot buffer", nil)
	}
	if d.SnapshotProcessor == nil {
		return Err("snapshot version unavailable", nil)
	}
	version, err := d.SnapshotProcessor.PreviewLocalVersion(r.Params)
	if err != nil {
		return Err("snapshot version unavailable", nil)
	}
	fields := strings.Split(version, ":")
	if len(fields) != 3 || fields[1] == "" {
		return Err("snapshot version unavailable", nil)
	}
	return OK(map[string]string{"version": version, "generation": fields[1]})
}
