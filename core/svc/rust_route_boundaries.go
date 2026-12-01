package svc

import (
	"context"
	"encoding/json"
	"errors"

	"msime/core/base/pathtrust"
	"msime/core/base/sjson"
	"msime/core/clipboard/webdav"
	"msime/core/netx"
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
		return dictionarySyncBoundary(r, d)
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

type dictionarySyncProbeAction struct {
	_           sjson.DenyUnknownFields
	Operation   string `json:"operation"`
	URL         string `json:"url"`
	Username    string `json:"username"`
	Password    string `json:"password"`
	TrustRemote bool   `json:"trust_remote"`
}

func dictionarySyncProbe(r *Request, network *netx.Service, directory string, action dictionarySyncProbeAction) []byte {
	if action.URL == "" || action.Username == "" || action.Password == "" {
		return Err("invalid_dictionary_sync", nil)
	}
	if err := webdav.ProbeDictionary(r.Ctx, network, action.URL, action.Username, action.Password); err != nil {
		return Err(dictionarySyncProbeError(err), nil)
	}
	if action.TrustRemote {
		if err := dictionarySyncTrustRemote(directory); err != nil {
			return Err("dictionary_sync_storage", nil)
		}
	}
	return OK(map[string]any{})
}

func dictionarySyncProbeError(err error) string {
	var codeError *webdav.CodeError
	if errors.As(err, &codeError) {
		switch codeError.Code {
		case "relay_not_configured":
			return "dictionary_sync_not_configured"
		case "invalid_cloud_clipboard":
			return "invalid_dictionary_sync"
		case "relay_unauthorized":
			return "dictionary_sync_unauthorized"
		case "webdav_unsupported":
			return "dictionary_sync_unsupported"
		case "relay_storage":
			return "dictionary_sync_storage"
		default:
			return "dictionary_sync_unavailable"
		}
	}
	return "dictionary_sync_unavailable"
}

func dictionarySyncBoundary(r *Request, d *Deps) []byte {
	if len(r.Params) == 0 || len(r.Params) > dictionarySyncRequestLimit {
		return Err("invalid_dictionary_sync", nil)
	}
	var request dictionarySyncBoundaryRequest
	if sjson.Unmarshal(r.Params, &request) != nil || request.HostOptions == "" || len(request.Action) == 0 || string(request.Action) == "null" || len(request.AccountDirectory) > 16*1024 || !pathtrust.IsAbs(request.AccountDirectory) {
		return Err("invalid_dictionary_sync", nil)
	}
	var action dictionarySyncProbeAction
	if sjson.Unmarshal(request.Action, &action) == nil && action.Operation == "probe" {
		return dictionarySyncProbe(r, d.Network, request.AccountDirectory, action)
	}
	if d.Rust == nil {
		return Err(wire.CodeHostUnavailable, nil)
	}
	answer, err := d.Rust.Call(context.WithoutCancel(r.Ctx), r.Method, r.Params)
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
