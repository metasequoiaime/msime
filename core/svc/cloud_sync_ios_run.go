package svc

import (
	"msime/core/account"
	"msime/core/base/sjson"
	"msime/core/cloudsync"
	"msime/core/ioskeyboard"
)

// cloudSyncIOSRun 在请求带 iOS 原生设置时，由 Go 计算同步计划并交回宿主写回值。
func cloudSyncIOSRun(r *Request, request *cloudSyncRequest, d *Deps) ([]byte, bool) {
	if d.Network == nil || request.PreferencesDirectory == nil || len(*request.PreferencesDirectory) > 16*1024 {
		return nil, false
	}
	var envelope struct {
		Action struct {
			Trigger      string          `json:"trigger"`
			Choice       string          `json:"choice"`
			Capabilities map[string]bool `json:"capabilities"`
			HostInputs   struct {
				IOSNative      ioskeyboard.Preferences `json:"ios_native"`
				SettingsLocked bool                    `json:"settings_locked"`
			} `json:"host_inputs"`
		} `json:"action"`
	}
	if sjson.Unmarshal(r.Params, &envelope) != nil || !envelope.Action.HostInputs.IOSNative.IsValid() {
		return nil, false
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
	value, err := cloudsync.IOSRun(r.Ctx, request.StateDirectory, *request.PreferencesDirectory, session, cloudsync.IOSRunAction{
		Trigger: envelope.Action.Trigger, Choice: envelope.Action.Choice, Capabilities: envelope.Action.Capabilities,
		Native: envelope.Action.HostInputs.IOSNative, SettingsLocked: envelope.Action.HostInputs.SettingsLocked,
	}, cloudSyncNow(d))
	if err == cloudsync.ErrUnsupported {
		return nil, false
	}
	if err == cloudsync.ErrRunBusy {
		identity, identityErr := cloudSyncRunIdentity(r, request, d)
		if identityErr != nil {
			return Err(accountAccessTokenError(identityErr), nil), true
		}
		status, statusErr := cloudsync.Status(request.StateDirectory, identity, cloudSyncNow(d))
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
