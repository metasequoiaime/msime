package svc

import (
	"encoding/json"
	"strings"

	"msime/core/account"
	"msime/core/base/pathtrust"
	"msime/core/base/sjson"
	"msime/core/base/text"
	"msime/core/clipboard/webdav"
	"msime/core/prefs"
	"msime/core/router"
	"msime/core/wire"
)

const relayCloudClipboardRequestLimit = 131_072

type relayCloudClipboardRequest struct {
	_                    sjson.DenyUnknownFields
	PreferencesDirectory string          `json:"preferences_directory"`
	ExpectedRevision     *uint64         `json:"expected_revision"`
	Directory            string          `json:"directory"`
	DeviceName           *string         `json:"device_name"`
	CreateIdentity       *bool           `json:"create_identity"`
	Action               json.RawMessage `json:"action"`
}

type relayCloudClipboardAction struct {
	Operation string  `json:"operation"`
	Search    *string `json:"search"`
	Text      *string `json:"text"`
	ID        *string `json:"id"`
	Enabled   *bool   `json:"enabled"`
	Pinned    *bool   `json:"pinned"`
	Days      *uint32 `json:"days"`
	DeviceID  *string `json:"device_id"`
}

func init() { addArea("relay_cloud_clipboard", relayCloudClipboardRegister) }

func relayCloudClipboardRegister(c *wire.Core, d *Deps) {
	Handle(c, Spec{
		Name:  "relay_cloud_clipboard",
		Shape: wire.ShapeBuf,
		Args:  []wire.Arg{{Name: "request", Enc: wire.EncJSON}},
	}, func(r *Request) []byte { return relayCloudClipboard(r, d) })
}

func relayCloudClipboard(r *Request, d *Deps) []byte {
	if len(r.Params) == 0 || len(r.Params) > relayCloudClipboardRequestLimit {
		return Err("invalid_cloud_clipboard", nil)
	}
	var request relayCloudClipboardRequest
	if sjson.Unmarshal(r.Params, &request) != nil || len(request.Action) == 0 || strings.TrimSpace(string(request.Action)) == "null" {
		return Err("invalid_cloud_clipboard", nil)
	}
	if len(request.PreferencesDirectory) > 16*1024 || !pathtrust.IsAbs(request.PreferencesDirectory) || len(request.Directory) > 16*1024 || !pathtrust.IsAbs(request.Directory) {
		return Err("invalid_cloud_clipboard", nil)
	}
	var action relayCloudClipboardAction
	if sjson.Unmarshal(request.Action, &action) != nil || !relayCloudClipboardActionValid(action) {
		return Err("invalid_cloud_clipboard", nil)
	}
	snapshot, err := prefs.NewPreferencesStore(request.PreferencesDirectory).Load()
	if err != nil {
		return Err("storage", nil)
	}
	if request.ExpectedRevision != nil && *request.ExpectedRevision != snapshot.Revision {
		return Err("clipboard_source_changed", nil)
	}
	webdavPreferences := snapshot.Preferences.CloudClipboardWebDav
	relay := snapshot.Preferences.CloudClipboardRelay
	if webdavPreferences.IsConfigured() {
		if relay.IsConfigured() || !webdavPreferences.Validate() {
			return Err("relay_not_configured", nil)
		}
		if d.Network == nil {
			return Err("relay_unavailable", nil)
		}
		if relayCloudClipboardDirectOperation(action.Operation) {
			return relayCloudClipboardWebDAVDirect(r, d, request.Directory, webdavPreferences, action)
		}
		if _, ok := relayCloudClipboardE2EOperation(action); ok {
			return relayCloudClipboardWebDAVE2E(r, d, request, action, webdavPreferences)
		}
		return relayCloudClipboardRust(r, d.Rust)
	}
	if !relay.IsConfigured() || !relay.Validate() {
		return Err("relay_not_configured", nil)
	}
	if _, ok := relayCloudClipboardE2EOperation(action); ok {
		return relayCloudClipboardHTTPE2E(r, d, request, action, relay)
	}
	if !relayCloudClipboardDirectOperation(action.Operation) {
		return relayCloudClipboardRust(r, d.Rust)
	}
	if d.Network == nil {
		return Err("relay_unavailable", nil)
	}
	path, method, body, value, ok := relayCloudClipboardDirectRequest(action)
	if !ok {
		return Err("invalid_cloud_clipboard", nil)
	}
	response, err := sendRelayCloudClipboardExchange(r.Ctx, d.Network, relay.URL, relay.Token, method, path, body)
	if err != nil {
		if err == errRelayCloudClipboardUnauthorized {
			return Err("relay_unauthorized", nil)
		}
		return Err("relay_unavailable", nil)
	}
	if response.Status < 200 || response.Status >= 300 {
		return Err(relayCloudClipboardResponseCode(response), nil)
	}
	return OK(value)
}

func relayCloudClipboardWebDAVDirect(r *Request, d *Deps, directory string, config prefs.CloudClipboardWebDavPreferences, action relayCloudClipboardAction) []byte {
	pathValue, method, body, value, ok := relayCloudClipboardDirectRequest(action)
	if !ok {
		return Err("invalid_cloud_clipboard", nil)
	}
	store, err := webdav.NewDictionaryStore(d.Network, config.URL, config.Username, config.Password)
	if err != nil {
		return Err(webdavRelayErrorCode(err), nil)
	}
	defer store.Close()
	var response webdav.ExchangeResponse
	err = webdav.WithRelayLock(directory, func() error {
		var exchangeErr error
		response, exchangeErr = store.Exchange(r.Ctx, method, pathValue, body)
		return exchangeErr
	})
	if err != nil {
		return Err(webdavRelayErrorCode(err), nil)
	}
	if response.Status < 200 || response.Status >= 300 {
		return Err(relayCloudClipboardResponseCode(account.ClipboardHTTPResponse{Status: uint16(response.Status), Body: response.Body}), nil)
	}
	return OK(value)
}

func webdavRelayErrorCode(err error) string {
	if code, ok := err.(*webdav.CodeError); ok {
		return code.Code
	}
	return "relay_unavailable"
}

func relayCloudClipboardActionValid(action relayCloudClipboardAction) bool {
	switch action.Operation {
	case "list":
		search := ""
		if action.Search != nil {
			search = *action.Search
		}
		return text.IsBoundedText(search, 1024)
	case "add":
		return action.Text != nil && *action.Text != "" && text.IsBoundedUTF16(*action.Text, 4000) && !text.HasDisallowedControlWithOptions(*action.Text, true)
	case "delete":
		return action.ID != nil && text.IsBoundedASCIIIdentifier(*action.ID, 256)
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

func relayCloudClipboardDirectOperation(operation string) bool {
	switch operation {
	case "set_enabled", "delete", "pin", "set_retention", "clear":
		return true
	default:
		return false
	}
}

func relayCloudClipboardDirectRequest(action relayCloudClipboardAction) (path, method string, body *string, value any, ok bool) {
	const pathPrefix = relayCloudClipboardExchangePath
	switch action.Operation {
	case "set_enabled":
		encoded, err := sjson.Marshal(struct {
			Enabled bool `json:"enabled"`
		}{Enabled: *action.Enabled})
		if err != nil {
			return "", "", nil, nil, false
		}
		result := map[string]bool{"enabled": *action.Enabled}
		return pathPrefix + "/settings", "PUT", stringPtr(string(encoded)), result, true
	case "delete":
		return pathPrefix + "/" + *action.ID, "DELETE", nil, map[string]any{}, true
	case "pin":
		encoded, err := sjson.Marshal(struct {
			Pinned bool `json:"pinned"`
		}{Pinned: *action.Pinned})
		if err != nil {
			return "", "", nil, nil, false
		}
		return pathPrefix + "/" + *action.ID + "/pin", "PUT", stringPtr(string(encoded)), map[string]any{}, true
	case "set_retention":
		encoded, err := sjson.Marshal(struct {
			Days uint32 `json:"days"`
		}{Days: *action.Days})
		if err != nil {
			return "", "", nil, nil, false
		}
		return pathPrefix + "/retention", "PUT", stringPtr(string(encoded)), map[string]uint32{"retention_days": *action.Days}, true
	case "clear":
		return pathPrefix, "DELETE", nil, map[string]any{}, true
	default:
		return "", "", nil, nil, false
	}
}

func relayCloudClipboardResponseCode(response account.ClipboardHTTPResponse) string {
	var envelope struct {
		Error struct {
			Code string `json:"code"`
		} `json:"error"`
	}
	if sjson.Unmarshal([]byte(response.Body), &envelope) == nil && envelope.Error.Code != "" {
		if code, known := account.CloudClipboardErrorCode(envelope.Error.Code); known {
			return code
		}
	}
	switch response.Status {
	case 400:
		return "invalid_cloud_clipboard"
	case 404:
		return "not_found"
	default:
		return "relay_unavailable"
	}
}

func relayCloudClipboardRust(r *Request, rust router.Caller) []byte {
	if rust == nil {
		return Err(wire.CodeHostUnavailable, nil)
	}
	answer, err := rust.Call(r.Ctx, r.Method, r.Params)
	if err != nil {
		return Err(wire.CodeHostUnavailable, nil)
	}
	return answer
}

func stringPtr(value string) *string { return &value }
