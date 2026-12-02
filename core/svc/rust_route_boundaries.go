package svc

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"msime/core/base/pathtrust"
	"msime/core/base/serde"
	"msime/core/base/sjson"
	"msime/core/base/storage"
	"msime/core/clipboard/webdav"
	dictionarysync "msime/core/dictionary/sync"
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
	_                sjson.DenyUnknownFields
	Operation        string `json:"operation"`
	Trigger          string `json:"trigger"`
	ConfirmDeletions bool   `json:"confirm_deletions"`
	RestoreDeletions bool   `json:"restore_deletions"`
}

type dictionarySyncDeviceAction struct {
	_         sjson.DenyUnknownFields
	Operation string `json:"operation"`
	DeviceID  string `json:"device_id"`
}

type dictionarySyncSimpleAction struct {
	_         sjson.DenyUnknownFields
	Operation string `json:"operation"`
}

func dictionarySyncActionValid(raw []byte) bool {
	_, ok := dictionarysync.ValidAction(raw)
	return ok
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
		return dictionarysync.ProbeErrorCode(codeError.Code)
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
	if !dictionarySyncActionValid(request.Action) {
		return Err("invalid_dictionary_sync", nil)
	}
	var action dictionarySyncProbeAction
	if sjson.Unmarshal(request.Action, &action) == nil && action.Operation == "probe" {
		return dictionarySyncProbe(r, d.Network, request.AccountDirectory, action)
	}
	if dictionarySyncNotConfigured(request) {
		return Err(dictionarysync.ErrorNotConfigured, nil)
	}
	if action.Operation == "status" {
		if answer, handled := dictionarySyncEmptyStatus(request); handled {
			return answer
		}
		if answer, handled := dictionarySyncLocalStateStatus(request, dictionarySyncNowMS(d)); handled {
			return answer
		}
	}
	if action.Operation == "devices" {
		if answer, handled := dictionarySyncDevices(r, d, request); handled {
			return answer
		}
	}
	var deviceAction dictionarySyncDeviceAction
	if sjson.Unmarshal(request.Action, &deviceAction) == nil && deviceAction.Operation == "reject" {
		if answer, handled := dictionarySyncReject(r, d, request, deviceAction.DeviceID); handled {
			return answer
		}
	}
	if sjson.Unmarshal(request.Action, &deviceAction) == nil && deviceAction.Operation == "approve" {
		if answer, handled := dictionarySyncApprove(r, d, request, deviceAction.DeviceID); handled {
			return answer
		}
	}
	if sjson.Unmarshal(request.Action, &deviceAction) == nil && (deviceAction.Operation == "remove" || deviceAction.Operation == "reset") {
		revoke := deviceAction.DeviceID
		if deviceAction.Operation == "reset" {
			revoke = ""
		}
		if answer, handled := dictionarySyncRotate(r, d, request, revoke); handled {
			return answer
		}
	}
	if sjson.Unmarshal(request.Action, &deviceAction) == nil && deviceAction.Operation == "restart" {
		if answer, handled := dictionarySyncRestart(r, d, request); handled {
			return answer
		}
	}
	var runAction dictionarySyncRunAction
	if sjson.Unmarshal(request.Action, &runAction) == nil && runAction.Operation == "run" && request.CreateIdentity != nil && !*request.CreateIdentity {
		if answer, handled := dictionarySyncMissingIdentity(request, runAction, dictionarySyncNowMS(d)); handled {
			return answer
		}
	}
	if sjson.Unmarshal(request.Action, &runAction) == nil && runAction.Operation == "run" {
		if answer, handled := dictionarySyncNetworkRun(r, d, request, runAction); handled {
			return answer
		}
		if answer, handled := dictionarySyncLocalRun(r, d, request, runAction); handled {
			return answer
		}
	}
	if request.CreateIdentity != nil && !*request.CreateIdentity && dictionarySyncKeystoreMissingOrInvalid(request) {
		var identityAction struct {
			Operation string `json:"operation"`
		}
		if sjson.Unmarshal(request.Action, &identityAction) == nil {
			switch identityAction.Operation {
			case "devices", "approve", "reject", "remove", "reset", "restart":
				return Err("clipboard_identity_missing", nil)
			}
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

func dictionarySyncNotConfigured(request dictionarySyncBoundaryRequest) bool {
	var options dictionaryHostOptions
	if serde.Parse(request.HostOptions, &options) != nil || options.APIVersion != 1 || options.Preferences.Validate() != nil {
		return false
	}
	return options.Preferences.DictionarySyncWebDav.IsZero()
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

func dictionarySyncMissingIdentity(request dictionarySyncBoundaryRequest, action dictionarySyncRunAction, nowMS uint64) ([]byte, bool) {
	if action.Trigger != "local_change" && action.Trigger != "periodic" && action.Trigger != "opened" && action.Trigger != "manual" {
		return nil, false
	}
	if !dictionarySyncOptionsConfigured(request) || !dictionarySyncKeystoreMissingOrInvalid(request) {
		return nil, false
	}
	status := dictionarySyncEmptyStatusValue()
	if value, handled := dictionarySyncLocalStateValue(request, nowMS); handled {
		status = value
	}
	return OK(map[string]any{
		"network": false, "error": "clipboard_identity_missing", "next_check_ms": 30 * 60 * 1000,
		"status": status,
	}), true
}

type dictionarySyncIdentity struct {
	DeviceID string
	Code     string
	Approved bool
}

func dictionarySyncKeystoreMissingOrInvalid(request dictionarySyncBoundaryRequest) bool {
	if err := storage.RejectSymlink(request.AccountDirectory); err != nil {
		return false
	}
	private, err := storage.OpenPrivateDirectory(request.AccountDirectory)
	if err != nil {
		return false
	}
	defer private.Close()
	file, err := private.OpenFile("cloud-clipboard-relay-keystore")
	if err != nil {
		return os.IsNotExist(err)
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil || info.Size() > dictionarysync.MaxKeystoreFileBytes {
		return true
	}
	data, err := io.ReadAll(io.LimitReader(file, dictionarysync.MaxKeystoreFileBytes+1))
	if err != nil || len(data) > dictionarysync.MaxKeystoreFileBytes {
		return true
	}
	var options dictionaryHostOptions
	if serde.Parse(request.HostOptions, &options) != nil {
		return false
	}
	configURL := strings.TrimRight(options.Preferences.DictionarySyncWebDav.URL, "/")
	space := dictionarysync.ConfigSpaceID(configURL, options.Preferences.DictionarySyncWebDav.Username)
	_, err = dictionarysync.ParseStoredKeystore(data, configURL, space)
	return err != nil
}

func dictionarySyncKeystoreValid(value string) bool {
	return dictionarysync.ValidKeystore(value)
}

func dictionarySyncIdentityFromKeystore(value string) (dictionarySyncIdentity, bool) {
	identity, ok := dictionarysync.IdentityFromKeystore(value)
	return dictionarySyncIdentity(identity), ok
}

func dictionarySyncLocalIdentity(request dictionarySyncBoundaryRequest) (dictionarySyncIdentity, bool) {
	private, err := storage.OpenPrivateDirectory(request.AccountDirectory)
	if err != nil {
		return dictionarySyncIdentity{}, false
	}
	defer private.Close()
	file, err := private.OpenFile("cloud-clipboard-relay-keystore")
	if err != nil {
		return dictionarySyncIdentity{}, false
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, dictionarysync.MaxKeystoreFileBytes+1))
	if err != nil || len(data) > dictionarysync.MaxKeystoreFileBytes {
		return dictionarySyncIdentity{}, false
	}
	var options dictionaryHostOptions
	if serde.Parse(request.HostOptions, &options) != nil {
		return dictionarySyncIdentity{}, false
	}
	configURL := strings.TrimRight(options.Preferences.DictionarySyncWebDav.URL, "/")
	space := dictionarysync.ConfigSpaceID(configURL, options.Preferences.DictionarySyncWebDav.Username)
	stored, err := dictionarysync.ParseStoredKeystore(data, configURL, space)
	if err != nil {
		return dictionarySyncIdentity{}, false
	}
	identity, ok := dictionarySyncIdentityFromKeystore(stored.Keystore)
	if !ok {
		return dictionarySyncIdentity{}, false
	}
	cacheFile, err := private.OpenFile("cloud-clipboard-webdav-state")
	if err != nil {
		return dictionarySyncIdentity{}, false
	}
	defer cacheFile.Close()
	cacheBytes, err := io.ReadAll(io.LimitReader(cacheFile, 4<<20+1))
	if err != nil || len(cacheBytes) > 4<<20 {
		return dictionarySyncIdentity{}, false
	}
	if dictionarysync.CacheHasDevice(cacheBytes, configURL, space, identity.DeviceID) {
		return identity, true
	}
	return dictionarySyncIdentity{}, false
}

func dictionarySyncEmptyStatusValue() map[string]any {
	return dictionarysync.EmptyStatus()
}

func dictionarySyncNowMS(d *Deps) uint64 {
	now := time.Now()
	if d != nil && d.Now != nil {
		now = d.Now()
	}
	if now.UnixMilli() <= 0 {
		return 0
	}
	return uint64(now.UnixMilli())
}

func dictionarySyncLocalStateValue(request dictionarySyncBoundaryRequest, nowMS uint64) (map[string]any, bool) {
	if !dictionarySyncOptionsConfigured(request) {
		return nil, false
	}
	stored, err := dictionarysync.ReadStoredState(request.AccountDirectory)
	if err != nil {
		return dictionarySyncEmptyStatusValue(), true
	}
	var options dictionaryHostOptions
	if serde.Parse(request.HostOptions, &options) != nil {
		return nil, false
	}
	configURL := strings.TrimRight(options.Preferences.DictionarySyncWebDav.URL, "/")
	space := dictionarysync.ConfigSpaceID(configURL, options.Preferences.DictionarySyncWebDav.Username)
	if stored.Relay != configURL || stored.Space != space {
		return dictionarySyncEmptyStatusValue(), true
	}
	value, handled := dictionarysync.StateStatus(stored.State, nowMS)
	if !handled {
		return dictionarySyncEmptyStatusValue(), true
	}
	if identity, registered := dictionarySyncLocalIdentity(request); registered {
		value["device_id"] = identity.DeviceID
		value["code"] = identity.Code
		value["approved"] = identity.Approved
	}
	return value, true
}

func dictionarySyncLocalStateStatus(request dictionarySyncBoundaryRequest, nowMS uint64) ([]byte, bool) {
	value, handled := dictionarySyncLocalStateValue(request, nowMS)
	if !handled {
		return nil, false
	}
	return OK(value), true
}
