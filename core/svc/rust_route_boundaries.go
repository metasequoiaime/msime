package svc

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"

	"msime/core/base/pathtrust"
	"msime/core/base/serde"
	"msime/core/base/sjson"
	"msime/core/base/storage"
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
	HostOptions      json.RawMessage `json:"host_options"`
	AccountDirectory string          `json:"account_directory"`
	Action           json.RawMessage `json:"action"`
	CreateIdentity   *bool           `json:"create_identity"`
}

type dictionarySyncRunAction struct {
	Operation string `json:"operation"`
	Trigger   string `json:"trigger"`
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
	if sjson.Unmarshal(r.Params, &request) != nil || len(request.HostOptions) == 0 || string(request.HostOptions) == "null" || len(request.Action) == 0 || string(request.Action) == "null" || len(request.AccountDirectory) > 16*1024 || !pathtrust.IsAbs(request.AccountDirectory) {
		return Err("invalid_dictionary_sync", nil)
	}
	var action dictionarySyncProbeAction
	if sjson.Unmarshal(request.Action, &action) == nil && action.Operation == "probe" {
		return dictionarySyncProbe(r, d.Network, request.AccountDirectory, action)
	}
	if action.Operation == "status" {
		if answer, handled := dictionarySyncEmptyStatus(request); handled {
			return answer
		}
		if answer, handled := dictionarySyncLocalStateStatus(request); handled {
			return answer
		}
	}
	var runAction dictionarySyncRunAction
	if sjson.Unmarshal(request.Action, &runAction) == nil && runAction.Operation == "run" && request.CreateIdentity != nil && !*request.CreateIdentity {
		if answer, handled := dictionarySyncMissingIdentity(request, runAction); handled {
			return answer
		}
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

func dictionarySyncOptionsConfigured(request dictionarySyncBoundaryRequest) bool {
	var options dictionaryHostOptions
	return serde.Parse(request.HostOptions, &options) == nil && options.APIVersion == 1 && options.Preferences.Validate() == nil && options.Preferences.DictionarySyncWebDav.Validate() && options.Preferences.DictionarySyncWebDav.IsConfigured()
}

func dictionarySyncFilesAbsent(directory string) bool {
	if err := storage.RejectSymlink(directory); err != nil {
		return false
	}
	for _, name := range []string{"dictionary-sync-state", "cloud-clipboard-relay-keystore"} {
		_, err := os.Lstat(filepath.Join(directory, name))
		if err == nil || !os.IsNotExist(err) {
			return false
		}
	}
	return true
}

func dictionarySyncEmptyStatus(request dictionarySyncBoundaryRequest) ([]byte, bool) {
	if !dictionarySyncOptionsConfigured(request) {
		var raw dictionaryHostOptions
		if serde.Parse(request.HostOptions, &raw) == nil && raw.APIVersion == 1 && raw.Preferences.Validate() == nil && raw.Preferences.DictionarySyncWebDav.IsZero() {
			return Err("dictionary_sync_not_configured", nil), true
		}
		return nil, false
	}
	if !dictionarySyncFilesAbsent(request.AccountDirectory) {
		return nil, false
	}
	return OK(dictionarySyncEmptyStatusValue()), true
}

func dictionarySyncMissingIdentity(request dictionarySyncBoundaryRequest, action dictionarySyncRunAction) ([]byte, bool) {
	if action.Trigger != "local_change" && action.Trigger != "periodic" && action.Trigger != "opened" && action.Trigger != "manual" {
		return nil, false
	}
	if !dictionarySyncOptionsConfigured(request) || !dictionarySyncFilesAbsent(request.AccountDirectory) {
		return nil, false
	}
	return OK(map[string]any{
		"network": false, "error": "clipboard_identity_missing", "next_check_ms": 30 * 60 * 1000,
		"status": dictionarySyncEmptyStatusValue(),
	}), true
}

func dictionarySyncEmptyStatusValue() map[string]any {
	return map[string]any{
		"device_id": nil, "code": nil, "approved": false, "joined": false,
		"words": 0, "pending_upload": 0, "pending_apply": 0, "held_deletions": nil,
		"clock_skew": false, "last_success_ms": nil, "last_error": nil, "budget_wait_until": nil,
	}
}

type dictionarySyncStoredState struct {
	Relay string          `json:"relay"`
	Space string          `json:"space"`
	State json.RawMessage `json:"state"`
}

type dictionarySyncLocalState struct {
	Ledger  json.RawMessage            `json:"ledger"`
	Outbox  map[string]json.RawMessage `json:"outbox"`
	Applied json.RawMessage            `json:"applied"`
	Guard   *struct {
		Deletions int `json:"deletions"`
	} `json:"guard"`
	Skew     bool `json:"skew"`
	Schedule struct {
		LastSuccessMS uint64  `json:"last_success_ms"`
		LastError     *string `json:"last_error"`
	} `json:"schedule"`
}

func dictionarySyncLocalStateStatus(request dictionarySyncBoundaryRequest) ([]byte, bool) {
	if !dictionarySyncOptionsConfigured(request) {
		return nil, false
	}
	private, err := storage.OpenPrivateDirectory(request.AccountDirectory)
	if err != nil {
		return nil, false
	}
	defer private.Close()
	file, err := private.OpenFile("dictionary-sync-state")
	if err != nil {
		return nil, false
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil || info.Size() > dictionarySyncMaxStateBytes {
		return nil, false
	}
	data, err := io.ReadAll(io.LimitReader(file, dictionarySyncMaxStateBytes+1))
	if err != nil || len(data) > dictionarySyncMaxStateBytes {
		return nil, false
	}
	var stored dictionarySyncStoredState
	if sjson.Unmarshal(data, &stored) != nil || len(stored.State) == 0 || string(stored.State) == "null" {
		return nil, false
	}
	var options dictionaryHostOptions
	if serde.Parse(request.HostOptions, &options) != nil {
		return nil, false
	}
	configURL := strings.TrimRight(options.Preferences.DictionarySyncWebDav.URL, "/")
	digest := sha256.New()
	digest.Write([]byte("webdav\x00"))
	digest.Write([]byte(configURL))
	digest.Write([]byte("\x00"))
	digest.Write([]byte(options.Preferences.DictionarySyncWebDav.Username))
	space := hex.EncodeToString(digest.Sum(nil)[:16])
	if stored.Relay != configURL || stored.Space != space {
		return nil, false
	}
	var state dictionarySyncLocalState
	if sjson.Unmarshal(stored.State, &state) != nil || len(state.Ledger) != 0 && string(state.Ledger) != "null" || len(state.Applied) != 0 && string(state.Applied) != "null" {
		return nil, false
	}
	var lastSuccess any
	if state.Schedule.LastSuccessMS > 0 {
		lastSuccess = state.Schedule.LastSuccessMS
	}
	var held any
	if state.Guard != nil {
		held = state.Guard.Deletions
	}
	return OK(map[string]any{
		"device_id": nil, "code": nil, "approved": false, "joined": false,
		"words": 0, "pending_upload": len(state.Outbox), "pending_apply": 0,
		"held_deletions": held, "clock_skew": state.Skew, "last_success_ms": lastSuccess,
		"last_error": state.Schedule.LastError, "budget_wait_until": nil,
	}), true
}
