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
	PreferencesDirectory   *string         `json:"preferences_directory"`
	Options                json.RawMessage `json:"options"`
	SnapshotQueueDirectory string          `json:"snapshot_queue_directory,omitzero"`
	Action                 cloudSyncAction `json:"action"`
}

type cloudSyncAction struct {
	Operation   string          `json:"operation"`
	RunID       string          `json:"run_id"`
	HostResults json.RawMessage `json:"host_results"`
	Choice      string          `json:"choice"`
	Section     string          `json:"section"`
	Enabled     *bool           `json:"enabled"`
	IosV1       json.RawMessage `json:"ios_v1"`
	Android     json.RawMessage `json:"android"`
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
	if request.Action.Operation == "run" {
		if d.CloudSyncEngine == nil {
			if answer, handled := cloudSyncDesktopRun(r, &request, d); handled {
				return answer
			}
		} else if answer, handled := cloudSyncIOSRun(r, &request, d); handled {
			return answer
		}
		if answer, handled, prepared, release := cloudSyncGateSkip(r, &request, d); handled {
			return answer
		} else if prepared != nil {
			return cloudSyncNativeRun(d, prepared, release)
		}
	}
	if request.Action.Operation == "commit" {
		if d.CloudSyncEngine != nil {
			if answer, handled := cloudSyncCommitIOS(r, &request, d); handled {
				return answer
			}
		}
		if answer, handled := cloudSyncCommitPending(r, &request, d); handled {
			return answer
		}
	}
	if request.Action.Operation == "run" || request.Action.Operation == "commit" {
		if d.CloudSyncEngine != nil {
			return cloudSyncNativeRun(d, r.Params, nil)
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

type cloudSyncRunAction struct {
	Trigger      string          `json:"trigger"`
	Choice       string          `json:"choice"`
	Capabilities map[string]bool `json:"capabilities"`
}

// cloudSyncGateSkip 在进入网络与宿主写回之前处理确定不会执行的轮次。
// 读不到会话或状态时交回原生边界，让它保留既有错误码和会话语义。
func cloudSyncNativeRun(d *Deps, params []byte, release func()) []byte {
	answer, err := d.CloudSyncEngine.CloudSync(params)
	if err != nil {
		if release != nil {
			release()
		}
		return Err("account_unavailable", nil)
	}
	return answer
}

func cloudSyncGateSkip(r *Request, request *cloudSyncRequest, d *Deps) ([]byte, bool, []byte, func()) {
	var action cloudSyncRunAction
	var envelope struct {
		Action json.RawMessage `json:"action"`
	}
	if sjson.Unmarshal(r.Params, &envelope) != nil || sjson.Unmarshal(envelope.Action, &action) != nil {
		return nil, false, nil, nil
	}
	identity, err := cloudSyncRunIdentity(r, request, d)
	if err != nil {
		return nil, false, nil, nil
	}
	now := cloudSyncNow(d)
	status, err := cloudsync.Status(request.StateDirectory, identity, now)
	if err != nil {
		return nil, false, nil, nil
	}
	state := cloudSyncGateState(status, uint64(maxCloudSyncMillis(now)))
	sections := cloudSyncGateSections(action.Capabilities)
	allowed, reason := cloudsync.Gate(state, uint64(maxCloudSyncMillis(now)), action.Trigger, action.Choice != "", sections)
	if allowed {
		if d.CloudSyncEngine == nil || action.Capabilities["dictionary"] {
			return nil, false, nil, nil
		}
		leaseID, beginErr := cloudsync.BeginRun(request.StateDirectory, dereferenceString(identity), action.Choice, now)
		if beginErr == cloudsync.ErrRunBusy {
			if latest, statusErr := cloudsync.Status(request.StateDirectory, identity, now); statusErr == nil {
				status = latest
			}
			return OK(map[string]any{"outcome": "skipped", "reason": string(cloudsync.SkipBusy), "status": status}), true, nil, nil
		}
		if beginErr != nil {
			return nil, false, nil, nil
		}
		prepared, injectErr := cloudsync.InjectRunLease(r.Params, leaseID)
		if injectErr != nil {
			return nil, false, nil, nil
		}
		accountID := dereferenceString(identity)
		release := func() {
			_ = cloudsync.ReleaseRun(request.StateDirectory, accountID, leaseID)
		}
		return nil, false, prepared, release
	}
	return OK(map[string]any{"outcome": "skipped", "reason": string(reason), "status": status}), true, nil, nil
}

func dereferenceString(value *string) string {
	if value == nil {
		return ""
	}
	return *value
}

func cloudSyncCommitPending(r *Request, request *cloudSyncRequest, d *Deps) ([]byte, bool) {
	if cloudSyncHostResultsPresent(request.Action.HostResults) {
		return nil, false
	}
	identity, err := cloudSyncRunIdentity(r, request, d)
	if err != nil || identity == nil {
		return nil, false
	}
	status, err := cloudsync.CommitPending(request.StateDirectory, *identity, request.Action.RunID, cloudSyncNow(d))
	if err == nil {
		return OK(status), true
	}
	if err == cloudsync.ErrHostWriteback {
		return nil, false
	}
	return Err(err.Error(), nil), true
}

func cloudSyncHostResultsPresent(raw json.RawMessage) bool {
	if len(raw) == 0 || string(raw) == "null" {
		return false
	}
	var fields map[string]json.RawMessage
	return sjson.Unmarshal(raw, &fields) == nil && len(fields) > 0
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
		if sjson.Unmarshal(fields["trigger"], &trigger) != nil || !cloudsync.ValidTrigger(trigger) {
			return false
		}
		capabilities, ok := fields["capabilities"]
		if !ok || !cloudSyncCapabilitiesValid(capabilities) {
			return false
		}
		if choice, ok := fields["choice"]; ok {
			var value string
			if sjson.Unmarshal(choice, &value) != nil || !cloudsync.ValidChoice(value) || value == "disable" && trigger != "choice" {
				return false
			}
		}
		if hostInputs, ok := fields["host_inputs"]; ok && !cloudSyncHostInputsValid(hostInputs) {
			return false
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

func cloudSyncCapabilitiesValid(raw json.RawMessage) bool {
	var fields map[string]json.RawMessage
	if sjson.Unmarshal(raw, &fields) != nil || fields == nil {
		return false
	}
	for name, value := range fields {
		switch name {
		case "settings", "skins_library", "phrases", "dictionary":
			var enabled bool
			if sjson.Unmarshal(value, &enabled) != nil {
				return false
			}
		default:
			return false
		}
	}
	return true
}

func cloudSyncHostInputsValid(raw json.RawMessage) bool {
	var fields map[string]json.RawMessage
	if sjson.Unmarshal(raw, &fields) != nil || fields == nil {
		return false
	}
	for name, value := range fields {
		switch name {
		case "ios_native", "feedback", "android_local":
			if string(value) == "null" {
				continue
			}
			var object map[string]json.RawMessage
			if sjson.Unmarshal(value, &object) != nil || object == nil {
				return false
			}
		case "harmony", "settings_locked":
			var enabled bool
			if sjson.Unmarshal(value, &enabled) != nil {
				return false
			}
		case "custom_keyboard_skins":
			if string(value) != "null" {
				var text string
				if sjson.Unmarshal(value, &text) != nil {
					return false
				}
			}
		case "excluded_phrase_texts":
			var texts []string
			if sjson.Unmarshal(value, &texts) != nil {
				return false
			}
		default:
			return false
		}
	}
	return true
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

func cloudSyncSessionUserID(session *account.Session) (*string, error) {
	var userID *string
	err := session.WithCurrentIdentity(func(identity *account.SessionIdentity) error {
		if identity != nil {
			value := identity.UserID
			userID = &value
		}
		return nil
	})
	return userID, err
}

func cloudSyncStoreAccountState(r *Request, request *cloudSyncRequest, d *Deps) []byte {
	backend, locks, err := newSessionStoreBackend(r.Ctx, sessionStoreEngineFor(d), *request.SessionStore)
	if err != nil {
		return Err(accountAccessTokenError(err), nil)
	}
	signedIn := account.NewSession(nil, account.NewHostSessionStorage(backend, account.AccountSlot, locks))
	identity, err := cloudSyncSessionUserID(signedIn)
	if err != nil {
		return Err(accountAccessTokenError(err), nil)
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

func cloudSyncRunIdentity(r *Request, request *cloudSyncRequest, d *Deps) (*string, error) {
	if request.SessionStore != nil {
		backend, locks, err := newSessionStoreBackend(r.Ctx, sessionStoreEngineFor(d), *request.SessionStore)
		if err != nil {
			return nil, err
		}
		session := account.NewSession(nil, account.NewHostSessionStorage(backend, account.AccountSlot, locks))
		return cloudSyncSessionUserID(session)
	}
	if !cloudSyncDirectorySessionValid(request) {
		return nil, account.Unauthorized
	}
	if request.LegacyDirectory != nil {
		account.AdoptLegacyAccountSession(*request.LegacyDirectory, *request.Directory)
	}
	session := account.NewSession(nil, account.NewFileSessionStorage(*request.Directory, account.NativeLayout))
	return cloudSyncSessionUserID(session)
}

func cloudSyncGateSections(capabilities map[string]bool) []string {
	sections := make([]string, 0, 4)
	for _, item := range []struct {
		name string
		key  string
	}{
		{name: "settings", key: "settings"},
		{name: "skins", key: "skins_library"},
		{name: "phrases", key: "phrases"},
		{name: "dictionary", key: "dictionary"},
	} {
		if capabilities[item.key] {
			sections = append(sections, item.name)
		}
	}
	return sections
}

func cloudSyncGateState(status map[string]any, now uint64) cloudsync.GateState {
	state := cloudsync.GateState{}
	state.AccountID, _ = status["account_id"].(string)
	state.Enabled, _ = status["enabled"].(bool)
	if value := cloudSyncNumber(status["not_before_ms"]); value > now {
		state.BackoffUntil = &value
	}
	if value := cloudSyncNumber(status["last_attempt_ms"]); value != 0 {
		state.LastAttempt = &value
	}
	if running, _ := status["running"].(bool); running && now > 0 {
		value := now - 1
		state.LeaseStarted = &value
	}
	sections, _ := status["sections"].(map[string]any)
	state.Sections = make(map[string]cloudsync.GateSection, len(sections))
	for _, name := range []string{"settings", "skins", "phrases", "dictionary"} {
		section, _ := sections[name].(map[string]any)
		dirty, _ := section["dirty"].(bool)
		cleared, _ := section["cleared"].(bool)
		state.Sections[name] = cloudsync.GateSection{Dirty: dirty}
		state.CloudCleared = state.CloudCleared || cleared
	}
	return state
}

func cloudSyncNumber(value any) uint64 {
	switch number := value.(type) {
	case uint64:
		return number
	case int64:
		if number >= 0 {
			return uint64(number)
		}
	case float64:
		if number >= 0 {
			return uint64(number)
		}
	case json.Number:
		parsed, err := number.Int64()
		if err == nil && parsed >= 0 {
			return uint64(parsed)
		}
	}
	return 0
}

func maxCloudSyncMillis(value time.Time) int64 {
	millis := value.UnixMilli()
	if millis < 0 {
		return 0
	}
	return millis
}

func cloudSyncNow(d *Deps) time.Time {
	if d.Now != nil {
		return d.Now()
	}
	return time.Now()
}
