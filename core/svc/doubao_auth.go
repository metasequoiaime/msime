package svc

import (
	"msime/core/providers/credentials"
	"msime/core/wire"
)

const doubaoAuthRequestLimit = 32 * 1024

func init() { addArea("doubao_auth", doubaoAuthRegister) }

func doubaoAuthRegister(c *wire.Core, _ *Deps) {
	Handle(c, Spec{Name: "doubao_auth_headers", Shape: wire.ShapeBuf, Args: []wire.Arg{{Name: "request", Enc: wire.EncJSON}}}, doubaoAuthHeaders)
}

func doubaoAuthHeaders(r *Request) []byte {
	if len(r.Params) == 0 || len(r.Params) > doubaoAuthRequestLimit {
		return Err("invalid Doubao authentication request", nil)
	}
	var request struct {
		_          Serde  `serde:"Request,deny_unknown_fields"`
		AuthMode   string `serde:"auth_mode,default"`
		AppID      string `serde:"app_id,default"`
		Token      string `serde:"token"`
		ResourceID string `serde:"resource_id"`
	}
	if failure := r.Parse(&request); failure != nil {
		return Err("invalid Doubao authentication request", nil)
	}
	headers, ok := credentials.DoubaoAuthHeaders(request.AuthMode, request.AppID, request.Token, request.ResourceID)
	if !ok {
		return Err("invalid Doubao authentication configuration", nil)
	}
	return OK(map[string]any{"headers": headers})
}
