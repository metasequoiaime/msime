package cloudsync

import (
	"errors"
	"path/filepath"
	"time"
	"uuid"

	"msime/core/base/filelock"
	"msime/core/base/pathtrust"
	"msime/core/base/sjson"
	"msime/core/base/storage"
)

const runLeaseMillis uint64 = 180 * 1000

var ErrRunBusy = errors.New("cloud_sync_busy")

// ReadState 在 status、租约创建和 pending 提交共用的独占锁下读取状态快照。
func ReadState(stateDirectory string) (map[string]any, error) {
	if !pathtrust.IsAbs(stateDirectory) {
		return nil, ErrInvalid
	}
	directory := filepath.Join(stateDirectory, directoryName)
	private, err := storage.OpenPrivateDirectory(directory)
	if err != nil {
		return nil, ErrStorage
	}
	defer private.Close()
	lockFile, err := private.OpenLockFile("state.lock")
	if err != nil {
		return nil, ErrStorage
	}
	lock, err := filelock.Exclusive(lockFile)
	if err != nil {
		return nil, ErrStorage
	}
	defer lock.Release()
	return readState(private)
}

// WritePending 在状态锁下写入与原生驱动兼容的 pending 进度文档。调用方必须已经在 state.json 中建立轮次租约。
func WritePending(stateDirectory string, pending map[string]any) error {
	if !pathtrust.IsAbs(stateDirectory) || pending == nil {
		return ErrInvalid
	}
	directory := filepath.Join(stateDirectory, directoryName)
	private, err := storage.OpenPrivateDirectory(directory)
	if err != nil {
		return ErrStorage
	}
	defer private.Close()
	lockFile, err := private.OpenLockFile("state.lock")
	if err != nil {
		return ErrStorage
	}
	lock, err := filelock.Exclusive(lockFile)
	if err != nil {
		return ErrStorage
	}
	defer lock.Release()
	data, err := sjson.Marshal(pending)
	if err != nil || len(data) > pendingLimit {
		return ErrStorage
	}
	if err := private.WriteFile("pending.json", data); err != nil {
		return ErrStorage
	}
	return nil
}

// BeginRun 写入原生云同步驱动使用的轮次租约。门禁和租约分成两个操作，是因为调用方需要保留原生请求信封。持有状态锁时会再次检查租约，避免两个调用方同时进入原生驱动。
func BeginRun(stateDirectory, accountID, choice string, now time.Time) (string, error) {
	if !pathtrust.IsAbs(stateDirectory) || accountID == "" {
		return "", ErrInvalid
	}
	if choice != "" && choice != string(ChoiceMerge) && choice != string(ChoiceUseCloud) {
		return "", ErrInvalid
	}
	directory := filepath.Join(stateDirectory, directoryName)
	ok, err := storage.CreateDirectoryAndCheck(directory)
	if err != nil || !ok {
		return "", ErrStorage
	}
	private, err := storage.OpenPrivateDirectory(directory)
	if err != nil {
		return "", ErrStorage
	}
	defer private.Close()
	lockFile, err := private.OpenLockFile("state.lock")
	if err != nil {
		return "", ErrStorage
	}
	lock, err := filelock.Exclusive(lockFile)
	if err != nil {
		return "", ErrStorage
	}
	defer lock.Release()
	state, err := readState(private)
	if err != nil {
		return "", err
	}
	if current, _ := state["account_id"].(string); current != accountID || !boolValue(state["enabled"]) {
		return "", ErrSignedOut
	}
	nowMillis := uint64(maxInt64(now.UnixMilli(), 0))
	if run, ok := state["run"].(map[string]any); ok {
		started := numberValue(run["started_ms"])
		if started <= nowMillis && nowMillis-started < runLeaseMillis {
			return "", ErrRunBusy
		}
	}
	if choice == "" {
		if pending, ok := state["pending_choice"].(string); ok && (pending == string(ChoiceMerge) || pending == string(ChoiceUseCloud)) {
			choice = pending
		}
	}
	id := uuid.NewV4().String()
	state["last_attempt_ms"] = nowMillis
	state["state_version"] = numberValue(state["state_version"]) + 1
	lease := map[string]any{
		"id":            id,
		"user_id":       accountID,
		"state_version": numberValue(state["state_version"]),
		"started_ms":    nowMillis,
	}
	if choice != "" {
		lease["choice"] = choice
	}
	state["run"] = lease
	if err := writeState(private, state); err != nil {
		return "", err
	}
	return id, nil
}

// ReleaseRun 在无法进入原生传输时放弃 Go 持有的租约。原生云同步结果会由 Rust 状态机释放租约，因此调用方只在传输失败时使用它。
func ReleaseRun(stateDirectory, accountID, runID string) error {
	if !pathtrust.IsAbs(stateDirectory) || accountID == "" || runID == "" {
		return ErrInvalid
	}
	directory := filepath.Join(stateDirectory, directoryName)
	private, err := storage.OpenPrivateDirectory(directory)
	if err != nil {
		return ErrStorage
	}
	defer private.Close()
	lockFile, err := private.OpenLockFile("state.lock")
	if err != nil {
		return ErrStorage
	}
	lock, err := filelock.Exclusive(lockFile)
	if err != nil {
		return ErrStorage
	}
	defer lock.Release()
	state, err := readState(private)
	if err != nil {
		return err
	}
	run, ok := state["run"].(map[string]any)
	if !ok || stringValue(state["account_id"]) != accountID || stringValue(run["id"]) != runID {
		return ErrStaleRun
	}
	delete(state, "run")
	state["state_version"] = numberValue(state["state_version"]) + 1
	return writeState(private, state)
}

// InjectRunLease 向原生云同步请求加入 Go 租约标记，并保留宿主提供的全部字段。
func InjectRunLease(request []byte, leaseID string) ([]byte, error) {
	if leaseID == "" {
		return nil, ErrInvalid
	}
	var envelope map[string]any
	if sjson.Unmarshal(request, &envelope) != nil || envelope == nil {
		return nil, ErrInvalid
	}
	action, ok := envelope["action"].(map[string]any)
	if !ok || action == nil {
		return nil, ErrInvalid
	}
	action["go_lease_id"] = leaseID
	return sjson.Marshal(envelope)
}
