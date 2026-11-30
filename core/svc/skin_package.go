package svc

import (
	"msime/core/base/pathtrust"
	"msime/core/base/sjson"
	"msime/core/skin/catalog"
	"msime/core/wire"
)

const skinPackageRequestLimit = 65_536

func init() { addArea("skin_package", skinPackageRegister) }

type skinPackageRequest struct {
	sjson.DenyUnknownFields
	Directory string `json:"directory"`
	ID        string `json:"id"`
}

func skinPackageRegister(c *wire.Core, _ *Deps) {
	Handle(c, Spec{
		Name:  "skin_package",
		Shape: wire.ShapeBuf,
		Args:  []wire.Arg{{Name: "request", Enc: wire.EncJSON}},
	}, skinPackage)
}

func skinPackage(r *Request) []byte {
	if len(r.Params) == 0 || len(r.Params) > skinPackageRequestLimit {
		return Err("invalid skin package request", nil)
	}
	var request skinPackageRequest
	if err := sjson.Unmarshal(r.Params, &request); err != nil {
		return Err("invalid skin package request", nil)
	}
	if !pathtrust.IsAbs(request.Directory) {
		return Err("skin directory must be absolute", nil)
	}
	packageValue, err := catalog.Load(request.Directory, request.ID)
	if err != nil {
		return Err(err.Error(), nil)
	}
	return OK(packageValue)
}
