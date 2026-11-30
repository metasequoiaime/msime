package svc

import (
	"msime/core/base/pathtrust"
	"msime/core/base/sjson"
	"msime/core/notices"
	"msime/core/wire"
)

const noticeDismissRequestLimit = 65536

func init() { addArea("notice_dismiss", noticeDismissRegister) }

func noticeDismissRegister(c *wire.Core, _ *Deps) {
	Handle(c, Spec{Name: "notice_dismiss", Shape: wire.ShapeBuf, Args: []wire.Arg{{Name: "request", Enc: wire.EncJSON}}}, noticeDismiss)
}

func noticeDismiss(r *Request) []byte {
	if len(r.Params) == 0 || len(r.Params) > noticeDismissRequestLimit {
		return Err("invalid notice input", nil)
	}
	var request struct {
		sjson.DenyUnknownFields
		Directory string `json:"directory"`
		ID        string `json:"id"`
	}
	if err := sjson.Unmarshal(r.Params, &request); err != nil || !pathtrust.IsAbs(request.Directory) {
		return Err(notices.ErrStorage.Error(), nil)
	}
	if err := notices.Dismiss(request.Directory, request.ID); err != nil {
		return Err(err.Error(), nil)
	}
	return OK(true)
}
