package svc

import (
	"context"
	"encoding/json"
	"errors"
	"strings"

	"msime/core/account"
	"msime/core/base/pathtrust"
	"msime/core/base/sjson"
	"msime/core/base/text"
	"msime/core/prefs"
	"msime/core/router"
	"msime/core/wire"
)

const accountCloudClipboardRequestLimit = 131072

func init() { addArea("account_cloud_clipboard", accountCloudClipboardRegister) }

type accountCloudClipboardRequest struct {
	_                    sjson.DenyUnknownFields
	Directory            *string         `json:"directory"`
	SessionStore         *uint64         `json:"session_store"`
	PreferencesDirectory *string         `json:"preferences_directory"`
	DeviceName           *string         `json:"device_name"`
	CreateIdentity       *bool           `json:"create_identity"`
	Action               json.RawMessage `json:"action"`
}

type accountCloudClipboardAction struct {
	Operation string  `json:"operation"`
	Search    string  `json:"search"`
	Text      *string `json:"text"`
	ID        *string `json:"id"`
	Enabled   *bool   `json:"enabled"`
	Pinned    *bool   `json:"pinned"`
	Days      *uint32 `json:"days"`
	DeviceID  *string `json:"device_id"`
}

func accountCloudClipboardRegister(c *wire.Core, d *Deps) {
	Handle(c, Spec{
		Name:  "account_cloud_clipboard",
		Flags: FlagAcceptsStore,
		Shape: wire.ShapeBuf,
		Args:  []wire.Arg{{Name: "request", Enc: wire.EncJSON}},
	}, func(r *Request) []byte { return accountCloudClipboard(r, d) })
}

func accountCloudClipboard(r *Request, d *Deps) []byte {
	if len(r.Params) == 0 || len(r.Params) > accountCloudClipboardRequestLimit {
		return Err(account.Invalid.Code(), nil)
	}
	var request accountCloudClipboardRequest
	if sjson.Unmarshal(r.Params, &request) != nil || len(request.Action) == 0 || strings.TrimSpace(string(request.Action)) == "null" {
		return Err(account.Invalid.Code(), nil)
	}
	if request.Directory != nil && (len(*request.Directory) > 16384 || !pathtrust.IsAbs(*request.Directory)) {
		return Err(account.Invalid.Code(), nil)
	}
	if request.PreferencesDirectory != nil && (len(*request.PreferencesDirectory) > 16384 || !pathtrust.IsAbs(*request.PreferencesDirectory)) {
		return Err(account.Invalid.Code(), nil)
	}
	if (request.Directory == nil) == (request.SessionStore == nil) {
		return Err(account.Invalid.Code(), nil)
	}
	var action accountCloudClipboardAction
	if sjson.Unmarshal(request.Action, &action) != nil || !accountCloudClipboardActionValid(action) {
		return Err(account.Invalid.Code(), nil)
	}
	if request.Directory == nil {
		if request.SessionStore != nil && accountCloudClipboardDirectOperation(action.Operation) {
			return accountCloudClipboardStoreDirect(r, d, action, *request.SessionStore)
		}
		if d.Network == nil {
			return Err(account.Unavailable.Code(), nil)
		}
		if d.E2ECodec == nil {
			return Err("engine_unavailable", nil)
		}
		api, err := account.NewClient(d.Network)
		if err != nil {
			return Err(accountAccessTokenError(err), nil)
		}
		defer api.Close()
		backend, locks, err := newSessionStoreBackend(r.Ctx, d.Rust, *request.SessionStore)
		if err != nil {
			return Err(accountAccessTokenError(err), nil)
		}
		storage := account.NewHostSessionStorage(backend, account.AccountSlot, locks)
		session := account.NewSessionWithEngine(api, storage, d.E2ECodec)
		if request.CreateIdentity != nil && !*request.CreateIdentity && accountCloudClipboardNeedsIdentity(action.Operation) {
			valid, err := session.HasClipboardIdentity()
			if err != nil {
				return Err(accountCloudClipboardErrorCode(err), nil)
			}
			if !valid {
				return Err("clipboard_identity_missing", nil)
			}
		}
		return accountCloudClipboardRun(r.Ctx, session, action, accountCloudClipboardDeviceName(request.DeviceName))
	}
	if d.Network == nil {
		return Err(account.Unavailable.Code(), nil)
	}
	if d.E2ECodec == nil && !accountCloudClipboardDirectOperation(action.Operation) {
		return Err("engine_unavailable", nil)
	}
	if request.PreferencesDirectory != nil {
		if failure := accountCloudClipboardSource(*request.PreferencesDirectory); failure != "" {
			return Err(failure, nil)
		}
	}
	api, err := account.NewClient(d.Network)
	if err != nil {
		return Err(accountAccessTokenError(err), nil)
	}
	defer api.Close()
	storage := account.NewFileSessionStorage(*request.Directory, account.NativeLayout)
	var session *account.Session
	if d.E2ECodec == nil {
		session = account.NewSession(api, storage)
	} else {
		session = account.NewSessionWithEngine(api, storage, d.E2ECodec)
	}
	if request.CreateIdentity != nil && !*request.CreateIdentity && accountCloudClipboardNeedsIdentity(action.Operation) {
		valid, err := session.HasClipboardIdentity()
		if err != nil {
			return Err(accountCloudClipboardErrorCode(err), nil)
		}
		if !valid {
			return Err("clipboard_identity_missing", nil)
		}
	}
	deviceName := accountCloudClipboardDeviceName(request.DeviceName)
	return accountCloudClipboardRun(r.Ctx, session, action, deviceName)
}

func accountCloudClipboardStoreDirect(r *Request, d *Deps, action accountCloudClipboardAction, store uint64) []byte {
	if d.Network == nil {
		return Err(account.Unavailable.Code(), nil)
	}
	api, err := account.NewClient(d.Network)
	if err != nil {
		return Err(accountAccessTokenError(err), nil)
	}
	defer api.Close()
	signedIn, anonymous, _, err := newHostSessionPairWithAPI(r.Ctx, d, store, api)
	if err != nil {
		return Err(accountCloudClipboardErrorCode(err), nil)
	}
	access, err := account.SharedAccessTokenIn(r.Ctx, signedIn, anonymous, nil, nil)
	if err != nil {
		return Err(accountCloudClipboardErrorCode(err), nil)
	}
	var value any
	switch action.Operation {
	case "delete":
		err = api.DeleteClipboard(r.Ctx, action.ID, access.AccessToken)
		value = struct{}{}
	case "set_enabled":
		err = api.SetClipboardEnabled(r.Ctx, *action.Enabled, access.AccessToken)
		value = map[string]bool{"enabled": *action.Enabled}
	case "pin":
		err = api.PinClipboard(r.Ctx, *action.ID, *action.Pinned, access.AccessToken)
		value = struct{}{}
	case "set_retention":
		err = api.SetClipboardRetention(r.Ctx, *action.Days, access.AccessToken)
		value = map[string]uint32{"retention_days": *action.Days}
	case "clear":
		err = api.DeleteClipboard(r.Ctx, nil, access.AccessToken)
		value = struct{}{}
	default:
		return accountCloudClipboardRust(r, d.Rust)
	}
	if err != nil {
		return Err(accountCloudClipboardErrorCode(err), nil)
	}
	return OK(value)
}

func accountCloudClipboardRust(r *Request, rust router.Caller) []byte {
	if rust == nil {
		return Err(wire.CodeHostUnavailable, nil)
	}
	raw, err := rust.Call(r.Ctx, r.Method, r.Params)
	if err != nil {
		return Err(account.Unavailable.Code(), nil)
	}
	return raw
}

func accountCloudClipboardActionValid(action accountCloudClipboardAction) bool {
	switch action.Operation {
	case "list":
		return text.IsBoundedText(action.Search, 1024)
	case "add":
		return action.Text != nil
	case "delete":
		return action.ID != nil && text.IsLowerHex(*action.ID, 64)
	case "set_enabled":
		return action.Enabled != nil
	case "devices", "reset", "clear":
		return true
	case "approve", "reject", "remove":
		return action.DeviceID != nil && text.IsLowerHex(*action.DeviceID, 32)
	case "pin":
		return action.ID != nil && text.IsLowerHex(*action.ID, 64) && action.Pinned != nil
	case "set_retention":
		if action.Days == nil {
			return false
		}
		switch *action.Days {
		case 0, 1, 7, 30:
			return true
		default:
			return false
		}
	default:
		return false
	}
}

func accountCloudClipboardNeedsIdentity(operation string) bool {
	switch operation {
	case "list", "add", "devices", "approve", "reject", "remove", "reset":
		return true
	default:
		return false
	}
}

func accountCloudClipboardDirectOperation(operation string) bool {
	switch operation {
	case "delete", "set_enabled", "pin", "set_retention", "clear":
		return true
	default:
		return false
	}
}

func accountCloudClipboardDeviceName(value *string) *string {
	if value == nil || strings.TrimSpace(*value) == "" || !text.IsBoundedText(*value, 256) {
		return nil
	}
	return value
}

func accountCloudClipboardSource(directory string) string {
	snapshot, err := prefs.NewPreferencesStore(directory).Load()
	if err != nil {
		return "storage"
	}
	if snapshot.Preferences.CloudClipboardWebDav.IsConfigured() {
		if snapshot.Preferences.CloudClipboardRelay.IsConfigured() || !snapshot.Preferences.CloudClipboardWebDav.Validate() {
			return "relay_not_configured"
		}
		return "clipboard_source_changed"
	}
	if snapshot.Preferences.CloudClipboardRelay.IsConfigured() {
		if !snapshot.Preferences.CloudClipboardRelay.Validate() {
			return "relay_not_configured"
		}
		return "clipboard_source_changed"
	}
	return ""
}

func accountCloudClipboardRun(ctx context.Context, session *account.Session, action accountCloudClipboardAction, deviceName *string) []byte {
	var value any
	var err error
	switch action.Operation {
	case "list":
		value, err = session.Clipboard(ctx, action.Search, deviceName)
	case "add":
		value, err = session.AddClipboard(ctx, *action.Text, deviceName)
	case "delete":
		err = session.DeleteClipboard(ctx, action.ID)
		value = struct{}{}
	case "set_enabled":
		err = session.SetClipboardEnabled(ctx, *action.Enabled)
		value = map[string]bool{"enabled": *action.Enabled}
	case "devices":
		value, err = session.ClipboardDevices(ctx, deviceName)
	case "approve":
		value, err = session.ApproveClipboardDevice(ctx, *action.DeviceID, deviceName)
	case "reject":
		value, err = session.RejectClipboardDevice(ctx, *action.DeviceID, deviceName)
	case "remove":
		value, err = session.RemoveClipboardDevice(ctx, *action.DeviceID, deviceName)
	case "reset":
		value, err = session.ResetClipboard(ctx, deviceName)
	case "pin":
		err = session.PinClipboard(ctx, *action.ID, *action.Pinned)
		value = struct{}{}
	case "set_retention":
		err = session.SetClipboardRetention(ctx, *action.Days)
		value = map[string]uint32{"retention_days": *action.Days}
	case "clear":
		err = session.DeleteClipboard(ctx, nil)
		value = struct{}{}
	}
	if err != nil {
		return Err(accountCloudClipboardErrorCode(err), nil)
	}
	return OK(value)
}

func accountCloudClipboardErrorCode(err error) string {
	var failure account.Failure
	if errors.As(err, &failure) {
		return failure.Code()
	}
	var classified account.Error
	if errors.As(err, &classified) {
		return classified.Code()
	}
	var driver account.ClipboardError
	if errors.As(err, &driver) {
		return driver.Code()
	}
	return account.Unavailable.Code()
}
