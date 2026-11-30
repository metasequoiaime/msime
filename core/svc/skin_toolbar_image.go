package svc

import (
	"msime/core/base/sjson"
	"msime/core/skin/catalog"
	"msime/core/wire"
)

type skinToolbarImageRequest struct {
	sjson.DenyUnknownFields
	Toolbar catalog.SkinToolbarImage `json:"toolbar"`
	Shown   [][2]string              `json:"shown"`
}

func init() { addArea("skin_toolbar_image", skinToolbarImageRegister) }

func skinToolbarImageRegister(c *wire.Core, _ *Deps) {
	Handle(c, Spec{
		Name:  "skin_toolbar_image_layout",
		Shape: wire.ShapeBuf,
		Args:  []wire.Arg{{Name: "request", Enc: wire.EncJSON}},
	}, skinToolbarImageLayoutCall)
}

func skinToolbarImageLayoutCall(r *Request) []byte {
	if len(r.Params) == 0 || len(r.Params) > skinResourceRequestLimit {
		return Err("invalid toolbar image layout request", nil)
	}
	var request skinToolbarImageRequest
	if err := sjson.Unmarshal(r.Params, &request); err != nil || len(request.Shown) > catalog.MaxImageToolbarButtons {
		return Err("invalid toolbar image layout request", nil)
	}
	for _, shown := range request.Shown {
		if len(shown[0]) > 32 || len(shown[1]) > 32 {
			return Err("invalid toolbar image button request", nil)
		}
	}
	layout, valid := request.Toolbar.CheckedLayout(request.Shown)
	if !valid {
		return Err("invalid toolbar image layout", nil)
	}
	return OK(layout)
}
