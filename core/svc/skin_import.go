package svc

import (
	"msime/core/base/pathtrust"
	"msime/core/base/sjson"
	"msime/core/skin/folder"
	"msime/core/wire"
)

const skinImportRequestLimit = 65_536

type skinImportRequest struct {
	sjson.DenyUnknownFields
	Source    *string `json:"source"`
	Directory *string `json:"directory"`
}

func init() { addArea("skin_import", skinImportRegister) }

func skinImportRegister(c *wire.Core, _ *Deps) {
	Handle(c, Spec{
		Name:  "skin_import",
		Flags: FlagJobAllowed,
		Shape: wire.ShapeBuf,
		Args:  []wire.Arg{{Name: "request", Enc: wire.EncJSON}},
	}, skinImport)
}

func skinImport(r *Request) []byte {
	if len(r.Params) == 0 || len(r.Params) > skinImportRequestLimit {
		return Err("invalid skin import request", nil)
	}
	var request skinImportRequest
	if err := sjson.Unmarshal(r.Params, &request); err != nil || request.Source == nil || request.Directory == nil {
		return Err("invalid skin import request", nil)
	}
	if !pathtrust.IsAbs(*request.Source) || !pathtrust.IsAbs(*request.Directory) {
		return Err("skin paths must be absolute", nil)
	}
	id, err := folder.Import(*request.Source, *request.Directory)
	if err != nil {
		return Err(err.Error(), nil)
	}
	return OK(map[string]string{"id": id})
}
