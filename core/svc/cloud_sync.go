package svc

import (
	"encoding/json"
	"msime/core/account"
	"msime/core/base/pathtrust"
	"msime/core/base/sjson"
	"msime/core/cloudsync"
	"msime/core/wire"
	"time"
)

const cloudSyncRequestLimit = 4 * 1024 * 1024

type cloudSyncRequest struct {
	sjson.DenyUnknownFields
	Directory              *string         `json:"directory"`
	LegacyDirectory        *string         `json:"legacy_directory"`
	SessionStore           *uint64         `json:"session_store"`
	StateDirectory         string          `json:"state_directory"`
	SnapshotQueueDirectory string          `json:"snapshot_queue_directory,omitzero"`
	Action                 cloudSyncAction `json:"action"`
}

type cloudSyncAction struct {
	Operation string          `json:"operation"`
	Choice    string          `json:"choice"`
	Section   string          `json:"section"`
	Enabled   *bool           `json:"enabled"`
	IosV1     json.RawMessage `json:"ios_v1"`
	Android   json.RawMessage `json:"android"`
}

func init() { addArea("cloud_sync", cloudSyncRegister) }

func cloudSyncRegister(c *wire.Core, d *Deps) {
	Handle(c, Spec{
		Name:  "cloud_sync",
		Flags: FlagJobAllowed,
		Shape: wire.ShapeBuf,
		Args:  []wire.Arg{{Name: "request", Enc: wire.EncJSON}},
	}, func(r *Request) []byte { return cloudSync(r, d) })
}

func cloudSync(r *Request, d *Deps) []byte {
	if len(r.Params) == 0 || len(r.Params) > cloudSyncRequestLimit {
		return Err("cloud_sync_invalid", nil)
	}
	var request cloudSyncRequest
	if sjson.Unmarshal(r.Params, &request) != nil {
		return Err("cloud_sync_invalid", nil)
	}
	switch request.Action.Operation {
	case "":
		return Err("cloud_sync_invalid", nil)
	case "mark_dirty", "dictionary_reset", "peek", "status", "set_enabled", "sign_out", "import_legacy", "run", "commit":
	default:
		return Err("cloud_sync_invalid", nil)
	}
	if request.Action.Operation == "run" || request.Action.Operation == "commit" {
		var envelope struct {
			Action json.RawMessage `json:"action"`
		}
		if sjson.Unmarshal(r.Params, &envelope) != nil || !cloudSyncNativeActionValid(envelope.Action) {
			return Err("cloud_sync_invalid", nil)
		}
	}
	if request.Action.Operation == "run" && request.Action.Choice == "disable" {
		if request.SessionStore != nil {
			return cloudSyncStoreDisable(r, &request, d)
		}
		if cloudSyncDirectorySessionValid(&request) {
			return cloudSyncDirectoryDisable(r, &request, d)
		}
		return Err("cloud_sync_invalid", nil)
	}
	if request.Action.Operation == "run" || request.Action.Operation == "commit" {
		if d.CloudSyncEngine != nil {
			answer, err := d.CloudSyncEngine.CloudSync(r.Params)
			if err != nil {
				return Err("account_unavailable", nil)
			}
			return answer
		}
		return Err("account_unavailable", nil)
	}
	if request.Action.Operation == "set_enabled" && request.Action.Enabled == nil {
		return Err("cloud_sync_invalid", nil)
	}
	if request.Action.Operation == "import_legacy" {
		var value map[string]any
		var err error
		switch {
		case len(request.Action.IosV1) != 0 && string(request.Action.IosV1) != "null" && len(request.Action.Android) == 0:
			var record map[string]any
			if sjson.Unmarshal(request.Action.IosV1, &record) != nil || record == nil {
				return Err("cloud_sync_invalid", nil)
			}
			value, err = cloudsync.ImportIOSLegacy(request.StateDirectory, record, cloudSyncNow(d))
		case len(request.Action.Android) != 0 && string(request.Action.Android) != "null" && (len(request.Action.IosV1) == 0 || string(request.Action.IosV1) == "null"):
			var legacy struct {
				SyncV1          map[string]any `json:"sync_v1"`
				CloudSyncStatus map[string]any `json:"cloud_sync_status"`
			}
			if sjson.Unmarshal(request.Action.Android, &legacy) != nil || legacy.SyncV1 == nil {
				return Err("cloud_sync_invalid", nil)
			}
			value, err = cloudsync.ImportAndroidLegacy(request.StateDirectory, legacy.SyncV1, legacy.CloudSyncStatus, request.SnapshotQueueDirectory, cloudSyncNow(d))
		default:
			return Err("cloud_sync_invalid", nil)
		}
		if err != nil {
			return Err(err.Error(), nil)
		}
		return OK(value)
	}
	if request.Action.Operation == "status" || request.Action.Operation == "set_enabled" || request.Action.Operation == "sign_out" {
		if request.SessionStore != nil {
			return cloudSyncStoreAccountState(r, &request, d)
		}
		if cloudSyncDirectorySessionValid(&request) {
			return cloudSyncAccountState(r, &request, d)
		}
		if request.Directory != nil && request.SessionStore == nil && request.LegacyDirectory != nil {
			return Err("cloud_sync_invalid", nil)
		}
		if request.Directory == nil && request.SessionStore == nil && request.LegacyDirectory == nil {
			return cloudSyncUnboundState(&request, d)
		}
		return Err("cloud_sync_invalid", nil)
	}
	if request.Action.Operation == "peek" {
		value, err := cloudsync.Peek(request.StateDirectory)
		if err != nil {
			return Err(err.Error(), nil)
		}
		return OK(value)
	}
	if request.Action.Operation == "dictionary_reset" {
		var marked bool
		var err error
		if request.SnapshotQueueDirectory == "" {
			marked, err = cloudsync.ResetDictionary(request.StateDirectory)
		} else {
			marked, err = cloudsync.ResetDictionaryWithSnapshot(request.StateDirectory, request.SnapshotQueueDirectory)
		}
		if err != nil {
			return Err(err.Error(), nil)
		}
		return OK(map[string]bool{"marked": marked})
	}
	marked, err := cloudsync.MarkDirty(request.StateDirectory, request.Action.Section)
	if err != nil {
		return Err(err.Error(), nil)
	}
	return OK(map[string]bool{"marked": marked})
}

// cloudSyncNativeActionValid 在请求进入仍由宿主 Engine 执行的动作前，收紧 Rust ABI 的顶层动作字段。
func cloudSyncNativeActionValid(raw []byte) bool {
	var fields map[string]json.RawMessage
	if len(raw) == 0 || sjson.Unmarshal(raw, &fields) != nil || fields == nil {
		return false
	}
	var operation string
	if sjson.Unmarshal(fields["operation"], &operation) != nil {
		return false
	}
	allowed := map[string]bool{"operation": true}
	switch operation {
	case "run":
		allowed["trigger"], allowed["choice"], allowed["capabilities"], allowed["host_inputs"] = true, true, true, true
		var trigger string
		if sjson.Unmarshal(fields["trigger"], &trigger) != nil || !cloudSyncTriggerValid(trigger) {
			return false
		}
		if _, ok := fields["capabilities"]; !ok {
			return false
		}
		if choice, ok := fields["choice"]; ok {
			var value string
			if sjson.Unmarshal(choice, &value) != nil || !cloudSyncChoiceValid(value) || value == "disable" && trigger != "choice" {
				return false
			}
		}
	case "commit":
		allowed["run_id"], allowed["host_results"] = true, true
		var runID string
		if sjson.Unmarshal(fields["run_id"], &runID) != nil || runID == "" {
			return false
		}
	default:
		return false
	}
	for name := range fields {
		if !allowed[name] {
			return false
		}
	}
	return true
}

func cloudSyncTriggerValid(value string) bool {
	switch value {
	case "active", "enable", "choice", "manual":
		return true
	default:
		return false
	}
}

func cloudSyncChoiceValid(value string) bool {
	switch value {
	case "merge", "use_cloud", "disable":
		return true
	default:
		return false
	}
}

func cloudSyncDirectoryDisable(r *Request, request *cloudSyncRequest, d *Deps) []byte {
	if request.LegacyDirectory != nil {
		account.AdoptLegacyAccountSession(*request.LegacyDirectory, *request.Directory)
	}
	session := account.NewSession(nil, account.NewFileSessionStorage(*request.Directory, account.NativeLayout))
	var userID string
	if err := session.WithCurrentIdentity(func(identity *account.SessionIdentity) error {
		if identity == nil {
			return account.Unauthorized
		}
		userID = identity.UserID
		return nil
	}); err != nil {
		return Err(accountAccessTokenError(err), nil)
	}
	value, err := cloudsync.DisableKeepingLocal(request.StateDirectory, userID, cloudSyncNow(d))
	if err != nil {
		return Err(err.Error(), nil)
	}
	return OK(value)
}

func cloudSyncStoreDisable(r *Request, request *cloudSyncRequest, d *Deps) []byte {
	backend, locks, err := newSessionStoreBackend(r.Ctx, sessionStoreEngineFor(d), *request.SessionStore)
	if err != nil {
		return Err(accountAccessTokenError(err), nil)
	}
	session := account.NewSession(nil, account.NewHostSessionStorage(backend, account.AccountSlot, locks))
	var userID string
	if err := session.WithCurrentIdentity(func(identity *account.SessionIdentity) error {
		if identity == nil {
			return account.Unauthorized
		}
		userID = identity.UserID
		return nil
	}); err != nil {
		return Err(accountAccessTokenError(err), nil)
	}
	value, err := cloudsync.DisableKeepingLocal(request.StateDirectory, userID, cloudSyncNow(d))
	if err != nil {
		return Err(err.Error(), nil)
	}
	return OK(value)
}

func cloudSyncUnboundState(request *cloudSyncRequest, d *Deps) []byte {
	now := cloudSyncNow(d)
	var (
		value map[string]any
		err   error
	)
	switch request.Action.Operation {
	case "status":
		value, err = cloudsync.Status(request.StateDirectory, nil, now)
	case "sign_out":
		value, err = cloudsync.SignOut(request.StateDirectory, request.SnapshotQueueDirectory, now)
	case "set_enabled":
		if request.Action.Enabled == nil {
			return Err("cloud_sync_invalid", nil)
		}
		value, err = cloudsync.SetEnabled(request.StateDirectory, nil, *request.Action.Enabled, now)
	}
	if err != nil {
		return Err(err.Error(), nil)
	}
	return OK(value)
}

func cloudSyncStoreAccountState(r *Request, request *cloudSyncRequest, d *Deps) []byte {
	backend, locks, err := newSessionStoreBackend(r.Ctx, sessionStoreEngineFor(d), *request.SessionStore)
	if err != nil {
		return Err(accountAccessTokenError(err), nil)
	}
	signedIn := account.NewSession(nil, account.NewHostSessionStorage(backend, account.AccountSlot, locks))
	anonymous := account.NewSession(nil, account.NewHostSessionStorage(backend, account.AnonymousSlot, locks))
	access, err := account.SharedAccessTokenIn(r.Ctx, signedIn, anonymous, nil, nil)
	if err != nil {
		return Err(accountAccessTokenError(err), nil)
	}
	var identity *string
	if !access.Anonymous {
		identity = &access.UserID
	}
	now := cloudSyncNow(d)
	var value map[string]any
	switch request.Action.Operation {
	case "status":
		value, err = cloudsync.Status(request.StateDirectory, identity, now)
	case "sign_out":
		value, err = cloudsync.SignOut(request.StateDirectory, request.SnapshotQueueDirectory, now)
	case "set_enabled":
		if request.Action.Enabled == nil {
			return Err("cloud_sync_invalid", nil)
		}
		value, err = cloudsync.SetEnabled(request.StateDirectory, identity, *request.Action.Enabled, now)
	}
	if err != nil {
		return Err(err.Error(), nil)
	}
	return OK(value)
}

func cloudSyncAccountState(r *Request, request *cloudSyncRequest, d *Deps) []byte {
	// 这三个操作只读本地会话身份和状态文件，不需要创建账号 HTTP 客户端。
	if request.LegacyDirectory != nil {
		account.AdoptLegacyAccountSession(*request.LegacyDirectory, *request.Directory)
	}
	session := account.NewSession(nil, account.NewFileSessionStorage(*request.Directory, account.NativeLayout))
	var userID string
	var signedIn bool
	if err := session.WithCurrentIdentity(func(identity *account.SessionIdentity) error {
		if identity != nil {
			userID = identity.UserID
			signedIn = true
		}
		return nil
	}); err != nil {
		return Err(accountAccessTokenError(err), nil)
	}
	var identity *string
	if signedIn {
		identity = &userID
	}
	now := cloudSyncNow(d)
	if request.Action.Operation == "status" {
		value, err := cloudsync.Status(request.StateDirectory, identity, now)
		if err != nil {
			return Err(err.Error(), nil)
		}
		return OK(value)
	}
	if request.Action.Operation == "sign_out" {
		value, err := cloudsync.SignOut(request.StateDirectory, request.SnapshotQueueDirectory, now)
		if err != nil {
			return Err(err.Error(), nil)
		}
		return OK(value)
	}
	if request.Action.Enabled == nil {
		return Err("cloud_sync_invalid", nil)
	}
	value, err := cloudsync.SetEnabled(request.StateDirectory, identity, *request.Action.Enabled, now)
	if err != nil {
		return Err(err.Error(), nil)
	}
	return OK(value)
}

func cloudSyncDirectorySessionValid(request *cloudSyncRequest) bool {
	if request.Directory == nil || request.SessionStore != nil || len(*request.Directory) > 16*1024 || !pathtrust.IsAbs(*request.Directory) {
		return false
	}
	if request.LegacyDirectory != nil && (len(*request.LegacyDirectory) > 16*1024 || !pathtrust.IsAbs(*request.LegacyDirectory)) {
		return false
	}
	return true
}

func cloudSyncNow(d *Deps) time.Time {
	if d.Now != nil {
		return d.Now()
	}
	return time.Now()
}
