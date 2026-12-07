package svc

import (
	"msime/core/account"
	"msime/core/wire"
)

const accountNameRequestLimit = 16 * 1024

func init() { addArea("account_name", accountNameRegister) }

// accountNameRegister 注册昵称规范化和展示名计算。
func accountNameRegister(c *wire.Core, _ *Deps) {
	Handle(c, Spec{Name: "account_name", Shape: wire.ShapeBuf, Args: []wire.Arg{{Name: "request", Enc: wire.EncJSON}}}, func(r *Request) []byte { return accountName(r) })
}

func accountName(r *Request) []byte {
	if len(r.Params) > accountNameRequestLimit {
		return Err("account_invalid", nil)
	}
	var request struct {
		_    Serde  `serde:"AccountNameRequest,deny_unknown_fields"`
		Name string `serde:"name"`
		ID   string `serde:"id"`
	}
	if failure := r.Parse(&request); failure != nil {
		return Err("account_invalid", nil)
	}
	return OK(account.PresentName(request.Name, request.ID))
}
