package svc

import (
	"msime/core/online"
	"msime/core/wire"
)

func init() { addArea("online_provider", onlineProviderRegister) }

func onlineProviderRegister(c *wire.Core, _ *Deps) {
	Handle(c, Spec{
		Name:  "online_provider_request",
		Shape: wire.ShapeMulti,
		Args:  []wire.Arg{{Name: "query", Enc: wire.EncJSON}, {Name: "socket_path", Enc: wire.EncText}},
	}, onlineProviderRequest)
}

func onlineProviderRequest(r *Request) []byte {
	args, err := DecodeRow(wire.ShapeMulti, []RowArg{{Name: "query", Kind: KindJSON}, {Name: "socket_path", Kind: KindText}}, r.Params)
	if err != nil {
		return InvalidParams(r.Method, err.Error())
	}
	query := args[0].([]byte)
	if failure := online.ValidateQuery(query); failure != "" {
		return Err(failure, nil)
	}
	socketPath := args[1].(string)
	if failure := online.ValidateSocketPath(socketPath); failure != "" {
		return Err(failure, nil)
	}
	candidates, available := online.Query(query, socketPath)
	if !available {
		return OK(nil)
	}
	return OK(struct {
		Candidates []online.Candidate `json:"candidates"`
	}{Candidates: candidates})
}
