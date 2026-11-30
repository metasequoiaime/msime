package svc

import (
	"msime/core/account"
	"msime/core/wire"
)

const clientAgentRequestLimit = 16 * 1024

func init() { addArea("account_agent", accountAgentRegister) }

// accountAgentRegister 注册不访问网络和文件的 client_agent 拼装。
func accountAgentRegister(c *wire.Core, _ *Deps) {
	Handle(c, Spec{Name: "client_agent", Shape: wire.ShapeBuf, Args: []wire.Arg{{Name: "request", Enc: wire.EncJSON}}}, accountAgent)
}

func accountAgent(r *Request) []byte {
	if len(r.Params) > clientAgentRequestLimit {
		return Err("account_invalid", nil)
	}
	var request struct {
		_        Serde   `serde:"ClientAgentRequest,deny_unknown_fields"`
		Platform string  `serde:"platform"`
		Version  string  `serde:"version"`
		Device   *string `serde:"device"`
		System   *string `serde:"system"`
		Edition  string  `serde:"edition"`
	}
	if failure := r.Parse(&request); failure != nil {
		return Err("account_invalid", nil)
	}
	device, system := "", ""
	if request.Device != nil {
		device = *request.Device
	}
	if request.System != nil {
		system = *request.System
	}
	agent, err := account.ClientAgent(request.Platform, request.Version, device, system, request.Edition)
	if err != nil {
		return Err(account.Invalid.Code(), nil)
	}
	return OK(agent)
}
