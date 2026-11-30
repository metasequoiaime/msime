package svc

import (
	"msime/core/online"
	"msime/core/wire"
)

func init() { addArea("cloud_clipboard_provider", cloudClipboardProviderRegister) }

func cloudClipboardProviderRegister(c *wire.Core, _ *Deps) {
	Handle(c, Spec{
		Name:  "cloud_clipboard_provider_request",
		Shape: wire.ShapeMulti,
		Args:  []wire.Arg{{Name: "request", Enc: wire.EncJSON}, {Name: "socket_path", Enc: wire.EncText}},
	}, cloudClipboardProviderRequest)
}

func cloudClipboardProviderRequest(r *Request) []byte {
	args, err := DecodeRow(wire.ShapeMulti, []RowArg{{Name: "request", Kind: KindJSON}, {Name: "socket_path", Kind: KindText}}, r.Params)
	if err != nil {
		return InvalidParams(r.Method, err.Error())
	}
	request := args[0].([]byte)
	if failure := online.ValidateCloudClipboardRequest(request); failure != "" {
		return Err(failure, nil)
	}
	socketPath := args[1].(string)
	if failure := online.ValidateSocketPath(socketPath); failure != "" {
		return Err(failure, nil)
	}
	value, available := online.CloudClipboard(request, socketPath)
	if !available {
		return OK(nil)
	}
	return OK(value)
}
