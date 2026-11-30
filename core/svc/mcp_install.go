package svc

import (
	"os"

	"msime/core/base/sjson"
	"msime/core/mcp"
	"msime/core/wire"
)

type mcpInstallRequest struct {
	sjson.DenyUnknownFields
	Options *string  `json:"options"`
	Client  string   `json:"client"`
	Flags   []string `json:"flags"`
	Replace bool     `json:"replace"`
}

func init() { addArea("mcp_install", mcpInstallRegister) }

func mcpInstallRegister(c *wire.Core, _ *Deps) {
	Handle(c, Spec{
		Name:  "mcp_install",
		Flags: FlagJobAllowed,
		Shape: wire.ShapeBuf,
		Args:  []wire.Arg{{Name: "request", Enc: wire.EncJSON}},
	}, mcpInstall)
}

func mcpInstall(r *Request) []byte {
	if len(r.Params) == 0 || len(r.Params) > 64*1024 {
		return Err("invalid mcp request buffer", nil)
	}
	var request mcpInstallRequest
	if err := sjson.Unmarshal(r.Params, &request); err != nil || request.Options == nil {
		return Err("invalid mcp request", nil)
	}
	executable, err := os.Executable()
	if err != nil {
		return Err("storage", nil)
	}
	outcome, err := mcp.InstallClient(executable, *request.Options, request.Client, request.Flags, request.Replace, os.Getenv)
	if err != nil {
		return Err(err.Error(), nil)
	}
	return OK(outcome)
}
