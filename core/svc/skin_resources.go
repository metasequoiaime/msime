package svc

import (
	"encoding/base64"
	"encoding/json"
	"strings"

	"msime/core/base/pathtrust"
	"msime/core/base/sjson"
	"msime/core/skin/catalog"
	"msime/core/wire"
)

const skinResourceRequestLimit = 65_536

type skinResourceRequest struct {
	sjson.DenyUnknownFields
	Directory string  `json:"directory"`
	ID        string  `json:"id"`
	Relative  string  `json:"relative"`
	Kind      string  `json:"kind"`
	Encoding  *string `json:"encoding"`
}

type skinStylesheetRequest struct {
	sjson.DenyUnknownFields
	Directory string `json:"directory"`
	ID        string `json:"id"`
}

type skinResourceResponse struct {
	ContentType string  `json:"contentType"`
	Bytes       *[]byte `json:"bytes,omitzero"`
	BytesBase64 *string `json:"bytesBase64,omitzero"`
}

func init() { addArea("skin_resources", skinResourcesRegister) }

func skinResourcesRegister(c *wire.Core, _ *Deps) {
	Handle(c, Spec{
		Name:  "skin_resource",
		Shape: wire.ShapeBuf,
		Args:  []wire.Arg{{Name: "request", Enc: wire.EncJSON}},
	}, skinResourceCall)
	Handle(c, Spec{
		Name:  "skin_toolbar_stylesheet",
		Shape: wire.ShapeBuf,
		Args:  []wire.Arg{{Name: "request", Enc: wire.EncJSON}},
	}, skinToolbarStylesheetCall)
}

func skinResourceCall(r *Request) []byte {
	if len(r.Params) == 0 || len(r.Params) > skinResourceRequestLimit {
		return Err("invalid skin resource request", nil)
	}
	var request skinResourceRequest
	if err := sjson.Unmarshal(r.Params, &request); err != nil {
		return Err("invalid skin resource request", nil)
	}
	if request.Kind != "image" && request.Kind != "font" {
		return Err("unsupported skin resource kind", nil)
	}
	asBase64 := false
	if request.Encoding != nil {
		if *request.Encoding != "base64" {
			return Err("unsupported skin resource encoding", nil)
		}
		asBase64 = true
	}
	if !pathtrust.IsAbs(request.Directory) {
		return Err("skin directory must be absolute", nil)
	}
	resource, err := catalog.ReadResource(request.Directory, request.ID, request.Relative, catalog.CheckPackage)
	if err != nil {
		return Err("skin resource unavailable", nil)
	}
	wantedPrefix := request.Kind + "/"
	if !strings.HasPrefix(resource.ContentType, wantedPrefix) {
		return Err("skin resource type mismatch", nil)
	}
	if asBase64 {
		encoded := base64.StdEncoding.EncodeToString(resource.Bytes)
		return OK(skinResourceResponse{ContentType: resource.ContentType, BytesBase64: &encoded})
	}
	bytes := resource.Bytes
	return OK(skinResourceResponse{ContentType: resource.ContentType, Bytes: &bytes})
}

func skinToolbarStylesheetCall(r *Request) []byte {
	if len(r.Params) == 0 || len(r.Params) > skinResourceRequestLimit {
		return Err("invalid skin stylesheet request", nil)
	}
	var request skinStylesheetRequest
	if err := sjson.Unmarshal(r.Params, &request); err != nil {
		return Err("invalid skin stylesheet request", nil)
	}
	if !pathtrust.IsAbs(request.Directory) {
		return Err("skin directory must be absolute", nil)
	}
	packageValue, err := catalog.Load(request.Directory, request.ID)
	if err != nil {
		return Err("skin stylesheet unavailable", nil)
	}
	if packageValue.ToolbarStylesheet == nil {
		return OK(json.RawMessage("null"))
	}
	stylesheet, err := catalog.ReadStylesheet(request.Directory, request.ID, *packageValue.ToolbarStylesheet, catalog.CheckPackage)
	if err != nil {
		return Err("skin stylesheet unavailable", nil)
	}
	return OK(stylesheet)
}
