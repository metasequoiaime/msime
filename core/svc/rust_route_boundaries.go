package svc

import (
	"context"
	"encoding/json"

	"msime/core/base/pathtrust"
	"msime/core/base/sjson"
	"msime/core/router"
	"msime/core/wire"
)

const (
	communityRequestLimit       = 9_000_000
	dictionarySyncRequestLimit  = 2 * 1024 * 1024
	cloudClipboardRelayLimit    = 131_072
	userWordsMirrorRequestLimit = MaxHostOptionsBytes + 64*1024
)

func init() { addArea("rust_route_boundaries", rustRouteBoundariesRegister) }

func rustRouteBoundariesRegister(c *wire.Core, d *Deps) {
	Handle(c, Spec{
		Name:  "community",
		Flags: FlagJobAllowed | FlagAcceptsStore,
		Shape: wire.ShapeBuf,
		Args:  []wire.Arg{{Name: "request", Enc: wire.EncJSON}},
	}, func(r *Request) []byte { return communityCall(r, d) })
	Handle(c, Spec{
		Name:  "dictionary_sync",
		Flags: FlagJobRequired,
		Shape: wire.ShapeBuf,
		Args:  []wire.Arg{{Name: "request", Enc: wire.EncJSON}},
	}, func(r *Request) []byte {
		return dictionarySyncBoundary(r, d.Rust)
	})
	Handle(c, Spec{
		Name:  "user_words_mirror",
		Shape: wire.ShapeBuf,
		Args:  []wire.Arg{{Name: "request", Enc: wire.EncJSON}},
	}, func(r *Request) []byte {
		return userWordsMirrorCall(r, d)
	})
}

type dictionarySyncBoundaryRequest struct {
	HostOptions      string          `json:"host_options"`
	AccountDirectory string          `json:"account_directory"`
	Action           json.RawMessage `json:"action"`
}

func dictionarySyncBoundary(r *Request, rust router.Caller) []byte {
	if len(r.Params) == 0 || len(r.Params) > dictionarySyncRequestLimit {
		return Err("invalid_dictionary_sync", nil)
	}
	var request dictionarySyncBoundaryRequest
	if sjson.Unmarshal(r.Params, &request) != nil || request.HostOptions == "" || len(request.Action) == 0 || string(request.Action) == "null" || len(request.AccountDirectory) > 16*1024 || !pathtrust.IsAbs(request.AccountDirectory) {
		return Err("invalid_dictionary_sync", nil)
	}
	if rust == nil {
		return Err(wire.CodeHostUnavailable, nil)
	}
	answer, err := rust.Call(context.WithoutCancel(r.Ctx), r.Method, r.Params)
	if err != nil {
		return Err(wire.CodeHostUnavailable, nil)
	}
	return answer
}

func rustJSONBoundary(r *Request, rust router.Caller, limit int, invalid string) []byte {
	if len(r.Params) == 0 || len(r.Params) > limit {
		return Err(invalid, nil)
	}
	var object map[string]json.RawMessage
	if sjson.Unmarshal(r.Params, &object) != nil || object == nil {
		return Err(invalid, nil)
	}
	if rust == nil {
		return Err(wire.CodeHostUnavailable, nil)
	}
	answer, err := rust.Call(context.WithoutCancel(r.Ctx), r.Method, r.Params)
	if err != nil {
		return Err(wire.CodeHostUnavailable, nil)
	}
	return answer
}
