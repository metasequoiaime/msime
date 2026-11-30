package svc

import (
	"msime/core/base/pathtrust"
	"msime/core/base/sjson"
	"msime/core/clipboard/webdav"
	"msime/core/wire"
)

const cloudClipboardWebDAVProbeRequestLimit = 131_072

func init() { addArea("cloud_clipboard_webdav_probe", cloudClipboardWebDAVProbeRegister) }

type cloudClipboardWebDAVProbeRequest struct {
	_         sjson.DenyUnknownFields
	URL       string  `json:"url"`
	Username  string  `json:"username"`
	Password  string  `json:"password"`
	Directory *string `json:"directory"`
}

func cloudClipboardWebDAVProbeRegister(c *wire.Core, d *Deps) {
	Handle(c, Spec{
		Name:  "cloud_clipboard_webdav_probe",
		Shape: wire.ShapeBuf,
		Args:  []wire.Arg{{Name: "request", Enc: wire.EncJSON}},
	}, func(r *Request) []byte { return cloudClipboardWebDAVProbe(r, d) })
}

// cloudClipboardWebDAVProbe 在 Go core 中执行 WebDAV 探测。
func cloudClipboardWebDAVProbe(r *Request, d *Deps) []byte {
	if len(r.Params) == 0 || len(r.Params) > cloudClipboardWebDAVProbeRequestLimit {
		return Err("invalid_cloud_clipboard", nil)
	}
	var request cloudClipboardWebDAVProbeRequest
	if err := sjson.Unmarshal(r.Params, &request); err != nil {
		return Err("invalid_cloud_clipboard", nil)
	}
	if request.Directory != nil && (len(*request.Directory) > 16*1024 || !pathtrust.IsAbs(*request.Directory)) {
		return Err("invalid_cloud_clipboard", nil)
	}
	directory := ""
	if request.Directory != nil {
		directory = *request.Directory
	}
	if err := webdav.Probe(r.Ctx, d.Network, request.URL, request.Username, request.Password, directory); err != nil {
		if code, ok := err.(*webdav.CodeError); ok {
			return Err(code.Code, nil)
		}
		return Err("relay_unavailable", nil)
	}
	return OK(map[string]any{})
}
