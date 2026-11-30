package svc

import (
	"encoding/json"

	"msime/core/wire"
)

const cloudClipboardE2ERequestLimit = 2 * 1024 * 1024

func init() { addArea("cloud_clipboard_e2e", cloudClipboardE2ERegister) }

func cloudClipboardE2ERegister(c *wire.Core, d *Deps) {
	Handle(c, Spec{
		Name:  "cloud_clipboard_e2e",
		Shape: wire.ShapeBuf,
		Args:  []wire.Arg{{Name: "request", Enc: wire.EncJSON}},
	}, func(r *Request) []byte { return cloudClipboardE2E(r, d) })
}

func cloudClipboardE2E(r *Request, d *Deps) []byte {
	if len(r.Params) == 0 || len(r.Params) > cloudClipboardE2ERequestLimit {
		return Err("invalid cloud clipboard e2e buffer", nil)
	}
	if d.E2ECodec == nil {
		return Err("engine_unavailable", nil)
	}
	value, err := d.E2ECodec.E2EDrive(r.Params)
	if err != nil {
		return Err(err.Error(), nil)
	}
	return OK(json.RawMessage(value))
}
