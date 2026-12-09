package svc

import (
	"msime/core/base/sjson"
	"msime/core/cloudsync"
	"msime/core/ioskeyboard"
)

// cloudSyncCommitIOS 在 iOS 宿主保存原生设置后，由 Go 应用共享偏好并提交 pending 进度。
func cloudSyncCommitIOS(r *Request, request *cloudSyncRequest, d *Deps) ([]byte, bool) {
	if request.PreferencesDirectory == nil || len(request.Action.HostResults) == 0 || string(request.Action.HostResults) == "null" {
		return nil, false
	}
	var results struct {
		SavedNative ioskeyboard.Preferences `json:"saved_native"`
	}
	if sjson.Unmarshal(request.Action.HostResults, &results) != nil || !results.SavedNative.IsValid() {
		return nil, false
	}
	identity, err := cloudSyncRunIdentity(r, request, d)
	if err != nil || identity == nil {
		return nil, false
	}
	status, err := cloudsync.CommitPendingIOS(request.StateDirectory, *request.PreferencesDirectory, *identity, request.Action.RunID, results.SavedNative, cloudSyncNow(d))
	if err == nil {
		return OK(status), true
	}
	if err == cloudsync.ErrHostWriteback {
		return nil, false
	}
	return Err(err.Error(), nil), true
}
