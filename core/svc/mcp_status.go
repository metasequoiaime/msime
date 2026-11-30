package svc

import (
	"os"

	"msime/core/base/pathtrust"
	"msime/core/base/sjson"
	"msime/core/mcp"
	"msime/core/wire"
)

type mcpStatusRequest struct {
	sjson.DenyUnknownFields
	Options *string `json:"options"`
}

func init() { addArea("mcp_status", mcpStatusRegister) }

func mcpStatusRegister(c *wire.Core, _ *Deps) {
	Handle(c, Spec{
		Name:  "mcp_status",
		Shape: wire.ShapeBuf,
		Args:  []wire.Arg{{Name: "request", Enc: wire.EncJSON}},
	}, mcpStatus)
}

func mcpStatus(r *Request) []byte {
	if len(r.Params) == 0 || len(r.Params) > 64*1024 {
		return Err("invalid mcp request buffer", nil)
	}
	var request mcpStatusRequest
	if err := sjson.Unmarshal(r.Params, &request); err != nil {
		return Err("invalid mcp request", nil)
	}
	options := ""
	if request.Options != nil {
		options = *request.Options
		if !pathtrust.IsAbs(options) {
			return Err("mcp options must be absolute", nil)
		}
	}
	executable, err := os.Executable()
	if err != nil {
		return Err("storage", nil)
	}
	status, err := mcp.ServerStatus(executable, options, os.Getenv)
	if err != nil {
		return Err(err.Error(), nil)
	}
	return OK(status)
}
