package svc

import (
	"encoding/json"

	"msime/core/account"
	"msime/core/base/pathtrust"
	"msime/core/base/sjson"
	"msime/core/cloudsync"
)

// cloudSyncDesktopRun 在不涉及宿主写回值和词库快照队列时，由 Go 完成设置和常用语轮次。
func cloudSyncDesktopRun(r *Request, request *cloudSyncRequest, d *Deps) ([]byte, bool) {
	if d.Network == nil || request.PreferencesDirectory == nil || len(*request.PreferencesDirectory) > 16*1024 || !pathtrust.IsAbs(*request.PreferencesDirectory) {
		return nil, false
	}
	var envelope struct {
		Action map[string]json.RawMessage `json:"action"`
	}
	if sjson.Unmarshal(r.Params, &envelope) != nil || envelope.Action == nil {
		return nil, false
	}
	var action cloudSyncRunAction
	if sjson.Unmarshal(r.Params, &struct {
		Action *cloudSyncRunAction `json:"action"`
	}{Action: &action}) != nil {
		return nil, false
	}
	if hostInputs, ok := envelope.Action["host_inputs"]; ok && string(hostInputs) != "null" {
		var fields map[string]json.RawMessage
		if sjson.Unmarshal(hostInputs, &fields) != nil || len(fields) != 0 {
			return nil, false
		}
	}
	api, err := account.NewClient(d.Network)
	if err != nil {
		return Err("account_unavailable", nil), true
	}
	defer api.Close()
	session, err := cloudSyncDesktopSession(r, request, api, d)
	if err != nil {
		return Err(accountAccessTokenError(err), nil), true
	}
	value, err := cloudsync.DesktopRun(r.Ctx, request.StateDirectory, *request.PreferencesDirectory, session, cloudsync.DesktopRunAction{
		Trigger: action.Trigger, Choice: action.Choice, Capabilities: action.Capabilities,
	}, cloudSyncNow(d))
	if err == cloudsync.ErrUnsupported {
		return nil, false
	}
	if err == cloudsync.ErrRunBusy {
		status, statusErr := cloudsync.Status(request.StateDirectory, nil, cloudSyncNow(d))
		if statusErr != nil {
			return Err(statusErr.Error(), nil), true
		}
		return OK(map[string]any{"outcome": "skipped", "reason": string(cloudsync.SkipBusy), "status": status}), true
	}
	if err != nil {
		return Err(err.Error(), nil), true
	}
	return OK(value), true
}

func cloudSyncDesktopSession(r *Request, request *cloudSyncRequest, api *account.BackendClient, d *Deps) (*account.Session, error) {
	if request.SessionStore != nil {
		backend, locks, err := newSessionStoreBackend(r.Ctx, sessionStoreEngineFor(d), *request.SessionStore)
		if err != nil {
			return nil, err
		}
		return account.NewSession(api, account.NewHostSessionStorage(backend, account.AccountSlot, locks)), nil
	}
	if !cloudSyncDirectorySessionValid(request) {
		return nil, account.Unauthorized
	}
	if request.LegacyDirectory != nil {
		account.AdoptLegacyAccountSession(*request.LegacyDirectory, *request.Directory)
	}
	return account.NewSession(api, account.NewFileSessionStorage(*request.Directory, account.NativeLayout)), nil
}
