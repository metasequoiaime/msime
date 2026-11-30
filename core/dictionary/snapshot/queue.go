package snapshot

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf16"

	"uuid"

	"msime/core/base/boundedio"
	"msime/core/base/filelock"
	"msime/core/base/pathtrust"
	"msime/core/base/sjson"
	"msime/core/base/storage"
)

const (
	maxStateBytes     = 65_536
	maxDirectoryBytes = 16_384
	maxSnapshotBytes  = 512 * 1024 * 1024
	stateName         = "state.json"
	legacyName        = "state.bin"
	lockName          = "state.lock"
)

var (
	ErrUnavailable = errors.New("snapshot_unavailable")
	ErrBusy        = errors.New("snapshot_busy")
	ErrInvalid     = errors.New("snapshot_invalid")
	ErrConflict    = errors.New("snapshot_conflict")
)

const localRestoreOwner = "local-backup"

type RequestStatus string

const (
	StatusQueued    RequestStatus = "queued"
	StatusPreparing RequestStatus = "preparing"
	StatusApplied   RequestStatus = "applied"
	StatusConflict  RequestStatus = "conflict"
	StatusFailed    RequestStatus = "failed"
	StatusCancelled RequestStatus = "cancelled"
)

func (s RequestStatus) active() bool { return s == StatusQueued || s == StatusPreparing }

type Request struct {
	_                    sjson.DenyUnknownFields
	ID                   uuid.UUID     `json:"id"`
	AccountID            string        `json:"accountId"`
	CloudRevision        int64         `json:"cloudRevision"`
	ExpectedLocalVersion string        `json:"expectedLocalVersion"`
	FileSHA256           string        `json:"fileSha256"`
	Status               RequestStatus `json:"status"`
	KeepLocalLearning    *bool         `json:"keepLocalLearning,omitzero"`
}

// KeepsLocalLearning 还原状态文件省略的旧默认值：云端应用保留本机学习，完整本机恢复不保留。
func (r Request) KeepsLocalLearning() bool {
	if r.KeepLocalLearning != nil {
		return *r.KeepLocalLearning
	}
	return r.AccountID != localRestoreOwner
}

type State struct {
	_            sjson.DenyUnknownFields
	Version      uint8    `json:"version"`
	LocalVersion *string  `json:"localVersion"`
	Request      *Request `json:"request"`
}

// UnmarshalJSON 在版本成员缺失时补上 serde 的默认值 1。
func (s *State) UnmarshalJSON(data []byte) error {
	type state State
	value := state{Version: 1}
	if err := sjson.Unmarshal(data, &value); err != nil {
		return err
	}
	*s = State(value)
	return nil
}

func emptyState() State { return State{Version: 1} }

func (s State) validate() error {
	if s.Version != 1 || (s.LocalVersion != nil && !validLocalVersion(*s.LocalVersion)) {
		return ErrInvalid
	}
	if s.Request == nil {
		return nil
	}
	r := s.Request
	if r.ID == uuid.Nil() || r.AccountID == "" || len(r.AccountID) > 128 || r.CloudRevision < 0 ||
		!validLocalVersion(r.ExpectedLocalVersion) || !isLowerHex(r.FileSHA256, 64) {
		return ErrInvalid
	}
	if !validStatus(r.Status) {
		return ErrInvalid
	}
	// 与所有者推导出的旧值相同的字段由 serde 省略。
	if r.KeepLocalLearning != nil && *r.KeepLocalLearning == (r.AccountID != localRestoreOwner) {
		r.KeepLocalLearning = nil
	}
	return nil
}

func validStatus(status RequestStatus) bool {
	switch status {
	case StatusQueued, StatusPreparing, StatusApplied, StatusConflict, StatusFailed, StatusCancelled:
		return true
	default:
		return false
	}
}

func isLowerHex(value string, length int) bool {
	if len(value) != length {
		return false
	}
	for _, r := range value {
		if !(r >= '0' && r <= '9' || r >= 'a' && r <= 'f') {
			return false
		}
	}
	return true
}

func validLocalVersion(value string) bool {
	fields := strings.Split(value, ":")
	if len(fields) != 3 || !isLowerHex(fields[2], 64) {
		return false
	}
	if fields[1] == "legacy" {
		return true
	}
	id, err := uuid.Parse(fields[1])
	return err == nil && id != uuid.Nil() && id.String() == fields[1]
}

func existingDirectory(path string) (*storage.Directory, error) {
	if err := storage.RejectSymlink(path); err != nil {
		return nil, ErrUnavailable
	}
	info, err := os.Lstat(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil || !info.IsDir() {
		return nil, ErrInvalid
	}
	directory, err := storage.OpenPrivateDirectory(path)
	if err != nil {
		return nil, ErrUnavailable
	}
	return directory, nil
}

func readJSON(directory *storage.Directory) (State, error) {
	file, err := directory.OpenFile(stateName)
	if errors.Is(err, fs.ErrNotExist) {
		return readLegacy(directory)
	}
	if err != nil {
		if errors.Is(err, storage.ErrNotRegular) {
			return State{}, ErrInvalid
		}
		return State{}, ErrUnavailable
	}
	defer file.Close()
	data, err := boundedio.ReadBoundedFile(file, maxStateBytes, func() error { return ErrInvalid })
	if err != nil {
		if errors.Is(err, ErrInvalid) {
			return State{}, ErrInvalid
		}
		return State{}, ErrUnavailable
	}
	var state State
	if err := sjson.Unmarshal(data, &state); err != nil {
		return State{}, ErrInvalid
	}
	if err := state.validate(); err != nil {
		return State{}, err
	}
	return state, nil
}

type legacyReader struct {
	data []byte
	pos  int
}

func (r *legacyReader) take(size int) ([]byte, error) {
	if size < 0 || len(r.data)-r.pos < size {
		return nil, ErrInvalid
	}
	value := r.data[r.pos : r.pos+size]
	r.pos += size
	return value, nil
}

func (r *legacyReader) byte() (byte, error) {
	value, err := r.take(1)
	if err != nil {
		return 0, err
	}
	return value[0], nil
}

func (r *legacyReader) u32() (uint32, error) {
	value, err := r.take(4)
	if err != nil {
		return 0, err
	}
	return binary.BigEndian.Uint32(value), nil
}

func (r *legacyReader) u64() (uint64, error) {
	value, err := r.take(8)
	if err != nil {
		return 0, err
	}
	return binary.BigEndian.Uint64(value), nil
}

func (r *legacyReader) i64() (int64, error) {
	value, err := r.u64()
	return int64(value), err
}

func (r *legacyReader) u16() (uint16, error) {
	value, err := r.take(2)
	if err != nil {
		return 0, err
	}
	return binary.BigEndian.Uint16(value), nil
}

func (r *legacyReader) boolean() (bool, error) {
	value, err := r.byte()
	return value != 0, err
}

func (r *legacyReader) modifiedUTF() (string, error) {
	length, err := r.u16()
	if err != nil {
		return "", err
	}
	value, err := r.take(int(length))
	if err != nil {
		return "", err
	}
	units := make([]uint16, 0, len(value))
	for index := 0; index < len(value); {
		lead := value[index]
		switch lead >> 4 {
		case 0, 1, 2, 3, 4, 5, 6, 7:
			units = append(units, uint16(lead))
			index++
		case 12, 13:
			if index+1 >= len(value) || value[index+1]&0xc0 != 0x80 {
				return "", ErrInvalid
			}
			units = append(units, uint16(lead&0x1f)<<6|uint16(value[index+1]&0x3f))
			index += 2
		case 14:
			if index+2 >= len(value) || value[index+1]&0xc0 != 0x80 || value[index+2]&0xc0 != 0x80 {
				return "", ErrInvalid
			}
			units = append(units, uint16(lead&0x0f)<<12|uint16(value[index+1]&0x3f)<<6|uint16(value[index+2]&0x3f))
			index += 3
		default:
			return "", ErrInvalid
		}
	}
	for index := 0; index < len(units); index++ {
		switch {
		case units[index] >= 0xd800 && units[index] <= 0xdbff:
			if index+1 >= len(units) || units[index+1] < 0xdc00 || units[index+1] > 0xdfff {
				return "", ErrInvalid
			}
			index++
		case units[index] >= 0xdc00 && units[index] <= 0xdfff:
			return "", ErrInvalid
		}
	}
	return string(utf16.Decode(units)), nil
}

func decodeLegacy(data []byte) (State, error) {
	r := &legacyReader{data: data}
	magic, err := r.u32()
	if err != nil || magic != 0x4d535131 {
		return State{}, ErrInvalid
	}
	version, err := r.u32()
	if err != nil || version != 1 {
		return State{}, ErrInvalid
	}
	var localVersion *string
	if present, err := r.boolean(); err != nil {
		return State{}, ErrInvalid
	} else if present {
		value, err := r.modifiedUTF()
		if err != nil {
			return State{}, ErrInvalid
		}
		localVersion = &value
	}
	var request *Request
	if present, err := r.boolean(); err != nil {
		return State{}, ErrInvalid
	} else if present {
		most, err := r.u64()
		if err != nil {
			return State{}, ErrInvalid
		}
		least, err := r.u64()
		if err != nil {
			return State{}, ErrInvalid
		}
		accountID, err := r.modifiedUTF()
		if err != nil {
			return State{}, ErrInvalid
		}
		expected, err := r.modifiedUTF()
		if err != nil {
			return State{}, ErrInvalid
		}
		fileSHA, err := r.modifiedUTF()
		if err != nil {
			return State{}, ErrInvalid
		}
		cloudRevision, err := r.i64()
		if err != nil {
			return State{}, ErrInvalid
		}
		statusNumber, err := r.byte()
		if err != nil {
			return State{}, ErrInvalid
		}
		status, ok := legacyStatus(statusNumber)
		if !ok {
			return State{}, ErrInvalid
		}
		id := uuid.UUID{}
		binary.BigEndian.PutUint64(id[:8], most)
		binary.BigEndian.PutUint64(id[8:], least)
		keep := accountID != localRestoreOwner
		request = &Request{ID: id, AccountID: accountID, CloudRevision: cloudRevision, ExpectedLocalVersion: expected, FileSHA256: fileSHA, Status: status}
		if keep {
			request.KeepLocalLearning = &keep
		}
	}
	if r.pos != len(r.data) {
		return State{}, ErrInvalid
	}
	state := State{Version: 1, LocalVersion: localVersion, Request: request}
	if err := state.validate(); err != nil {
		return State{}, err
	}
	return state, nil
}

func legacyStatus(value byte) (RequestStatus, bool) {
	statuses := [...]RequestStatus{StatusQueued, StatusPreparing, StatusApplied, StatusConflict, StatusFailed, StatusCancelled}
	if int(value) >= len(statuses) {
		return "", false
	}
	return statuses[value], true
}

func readLegacy(directory *storage.Directory) (State, error) {
	file, err := directory.OpenFile(legacyName)
	if errors.Is(err, fs.ErrNotExist) {
		return emptyState(), nil
	}
	if err != nil {
		if errors.Is(err, storage.ErrNotRegular) {
			return State{}, ErrInvalid
		}
		return State{}, ErrUnavailable
	}
	defer file.Close()
	data, err := boundedio.ReadBoundedFile(file, maxStateBytes, func() error { return ErrInvalid })
	if err != nil {
		if errors.Is(err, ErrInvalid) {
			return State{}, ErrInvalid
		}
		return State{}, ErrUnavailable
	}
	if len(data) == 0 {
		return State{}, ErrInvalid
	}
	return decodeLegacy(data)
}

// ImportAndroidV1 将旧版 state.bin 在 state.lock 内原子转换为 state.json。
func ImportAndroidV1(path string) (bool, State, error) {
	if len(path) > maxDirectoryBytes || !pathtrust.IsAbs(path) {
		return false, State{}, ErrInvalid
	}
	directory, err := existingDirectory(path)
	if err != nil {
		return false, State{}, err
	}
	if directory == nil {
		return false, emptyState(), nil
	}
	defer directory.Close()
	legacy, err := directory.OpenFile(legacyName)
	if errors.Is(err, fs.ErrNotExist) {
		return false, emptyState(), nil
	}
	if err != nil {
		if errors.Is(err, storage.ErrNotRegular) {
			return false, State{}, ErrInvalid
		}
		return false, State{}, ErrUnavailable
	}
	legacy.Close()
	lockFile, err := directory.OpenLockFile(lockName)
	if err != nil {
		return false, State{}, ErrUnavailable
	}
	lock, err := filelock.Exclusive(lockFile)
	if err != nil {
		return false, State{}, ErrUnavailable
	}
	defer lock.Release()
	if stateFile, err := directory.OpenFile(stateName); err == nil {
		stateFile.Close()
		if err := directory.RemoveFile(legacyName); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return false, State{}, ErrUnavailable
		}
		state, err := readJSON(directory)
		return false, state, err
	} else if !errors.Is(err, fs.ErrNotExist) {
		return false, State{}, ErrInvalid
	}
	state, err := readLegacy(directory)
	if err != nil {
		return false, State{}, err
	}
	if err := writeState(directory, state); err != nil {
		return false, State{}, err
	}
	if err := directory.Sync(); err != nil {
		return false, State{}, ErrUnavailable
	}
	if err := directory.RemoveFile(legacyName); err != nil {
		return false, State{}, ErrUnavailable
	}
	return true, state, nil
}

// Read 读取状态，不创建队列目录或状态文件。
func Read(path string) (State, error) {
	if len(path) > maxDirectoryBytes || !pathtrust.IsAbs(path) {
		return State{}, ErrInvalid
	}
	directory, err := existingDirectory(path)
	if err != nil || directory == nil {
		if directory == nil && err == nil {
			return emptyState(), nil
		}
		return State{}, err
	}
	defer directory.Close()
	return readJSON(directory)
}

// SnapshotPath 返回队列请求对应的快照文件路径。
func SnapshotPath(path string, id uuid.UUID) (string, error) {
	if len(path) > maxDirectoryBytes || !pathtrust.IsAbs(path) || id == uuid.Nil() {
		return "", ErrInvalid
	}
	return filepath.Join(path, id.String()+".ndjson"), nil
}

func writeState(directory *storage.Directory, state State) error {
	if err := state.validate(); err != nil {
		return err
	}
	data, err := sjson.Marshal(state)
	if err != nil || len(data) == 0 || len(data) > maxStateBytes {
		return ErrInvalid
	}
	if err := directory.WriteFile(stateName, data); err != nil {
		return ErrUnavailable
	}
	return nil
}

func removeSnapshot(directory *storage.Directory, id uuid.UUID) error {
	err := directory.RemoveFile(id.String() + ".ndjson")
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return ErrUnavailable
	}
	return nil
}

// Cancel 把 accountID 所有的活动请求标记为已取消，再像 Rust 的 cancel 接 take_state 一样只确认一次终态。
func Cancel(path, accountID string) (State, error) {
	if len(path) > maxDirectoryBytes || accountID == "" || len(accountID) > 128 || !pathtrust.IsAbs(path) {
		return State{}, ErrInvalid
	}
	if err := storage.RejectSymlink(path); err != nil {
		return State{}, ErrUnavailable
	}
	if _, _, err := ImportAndroidV1(path); err != nil {
		return State{}, err
	}
	if ok, err := storage.CreateDirectoryAndCheck(path); err != nil || !ok {
		if err != nil {
			return State{}, ErrUnavailable
		}
		return State{}, ErrInvalid
	}
	directory, err := storage.OpenPrivateDirectory(path)
	if err != nil {
		return State{}, ErrUnavailable
	}
	defer directory.Close()
	lockFile, err := directory.OpenLockFile(lockName)
	if err != nil {
		return State{}, ErrUnavailable
	}
	lock, err := filelock.Exclusive(lockFile)
	if err != nil {
		return State{}, ErrUnavailable
	}
	defer lock.Release()

	state, err := readJSON(directory)
	if err != nil {
		return State{}, err
	}
	if request := state.Request; request != nil && request.Status.active() && request.AccountID == accountID {
		request.Status = StatusCancelled
		if err := writeState(directory, state); err != nil {
			return State{}, err
		}
		if err := removeSnapshot(directory, request.ID); err != nil {
			return State{}, err
		}
	}
	result := state
	if request := state.Request; request != nil && !request.Status.active() {
		result = state
		state.Request = nil
		if err := writeState(directory, state); err != nil {
			return State{}, err
		}
	}
	return result, nil
}

// TakeState 读取并确认一个已结束的请求，保留本机版本。
func TakeState(path string) (State, error) {
	if len(path) > maxDirectoryBytes || !pathtrust.IsAbs(path) {
		return State{}, ErrInvalid
	}
	if _, _, err := ImportAndroidV1(path); err != nil {
		return State{}, err
	}
	if ok, err := storage.CreateDirectoryAndCheck(path); err != nil || !ok {
		if err != nil {
			return State{}, ErrUnavailable
		}
		return State{}, ErrInvalid
	}
	directory, err := storage.OpenPrivateDirectory(path)
	if err != nil {
		return State{}, ErrUnavailable
	}
	defer directory.Close()
	lockFile, err := directory.OpenLockFile(lockName)
	if err != nil {
		return State{}, ErrUnavailable
	}
	lock, err := filelock.Exclusive(lockFile)
	if err != nil {
		return State{}, ErrUnavailable
	}
	defer lock.Release()
	state, err := readJSON(directory)
	if err != nil {
		return State{}, err
	}
	result := state
	if request := state.Request; request != nil && !request.Status.active() {
		if err := removeSnapshot(directory, request.ID); err != nil {
			return State{}, err
		}
		state.Request = nil
	}
	if err := writeState(directory, state); err != nil {
		return State{}, err
	}
	return result, nil
}

// PublishLocalVersion 发布 Engine 的本机版本，并把同一代次的活动请求标记为已应用。
func PublishLocalVersion(path, version string) error {
	if len(path) > maxDirectoryBytes || !pathtrust.IsAbs(path) || !validLocalVersion(version) {
		return ErrInvalid
	}
	if _, _, err := ImportAndroidV1(path); err != nil {
		return err
	}
	if ok, err := storage.CreateDirectoryAndCheck(path); err != nil || !ok {
		if err != nil {
			return ErrUnavailable
		}
		return ErrInvalid
	}
	directory, err := storage.OpenPrivateDirectory(path)
	if err != nil {
		return ErrUnavailable
	}
	defer directory.Close()
	lockFile, err := directory.OpenLockFile(lockName)
	if err != nil {
		return ErrUnavailable
	}
	lock, err := filelock.Exclusive(lockFile)
	if err != nil {
		return ErrUnavailable
	}
	defer lock.Release()
	state, err := readJSON(directory)
	if err != nil {
		return err
	}
	changed := state.LocalVersion == nil || *state.LocalVersion != version
	state.LocalVersion = &version
	var applied uuid.UUID
	owner := strings.Split(version, ":")[1]
	if request := state.Request; request != nil && request.Status.active() && request.ID.String() == owner {
		request.Status = StatusApplied
		changed = true
		applied = request.ID
	}
	if changed {
		if err := writeState(directory, state); err != nil {
			return err
		}
	}
	if applied != uuid.Nil() {
		return removeSnapshot(directory, applied)
	}
	return nil
}

// Worker 持有一次快照处理的 worker.lock，状态锁只在短事务内获取。
type Worker struct {
	directory *storage.Directory
	lock      *filelock.Scoped
}

// AcquireWorker 获取非阻塞的 worker.lock。
func AcquireWorker(path string) (*Worker, error) {
	if len(path) > maxDirectoryBytes || !pathtrust.IsAbs(path) {
		return nil, ErrInvalid
	}
	if _, _, err := ImportAndroidV1(path); err != nil {
		return nil, err
	}
	if ok, err := storage.CreateDirectoryAndCheck(path); err != nil || !ok {
		if err != nil {
			return nil, ErrUnavailable
		}
		return nil, ErrInvalid
	}
	directory, err := storage.OpenPrivateDirectory(path)
	if err != nil {
		return nil, ErrUnavailable
	}
	lockFile, err := directory.OpenLockFile("worker.lock")
	if err != nil {
		directory.Close()
		return nil, ErrUnavailable
	}
	lock, err := filelock.TryExclusiveWithGrace(lockFile)
	if err != nil {
		directory.Close()
		return nil, ErrUnavailable
	}
	if lock == nil {
		directory.Close()
		return nil, ErrBusy
	}
	return &Worker{directory: directory, lock: lock}, nil
}

// Close 释放 worker.lock 和队列目录句柄。
func (w *Worker) Close() error {
	if w == nil {
		return nil
	}
	if err := w.lock.Release(); err != nil {
		w.directory.Close()
		return err
	}
	return w.directory.Close()
}

func (w *Worker) stateLock() (*filelock.Scoped, error) {
	lockFile, err := w.directory.OpenLockFile(lockName)
	if err != nil {
		return nil, ErrUnavailable
	}
	lock, err := filelock.Exclusive(lockFile)
	if err != nil {
		return nil, ErrUnavailable
	}
	return lock, nil
}

func ownsRequest(request *Request, accountID *string) *bool {
	if request.AccountID == localRestoreOwner {
		value := true
		return &value
	}
	if accountID == nil {
		return nil
	}
	value := request.AccountID == *accountID
	return &value
}

// Claim 将当前账号拥有的活动请求切换为 preparing。未知账号保留请求，其他账号的请求取消并清理文件。
func (w *Worker) Claim(accountID *string) (*Request, error) {
	lock, err := w.stateLock()
	if err != nil {
		return nil, err
	}
	defer lock.Release()
	state, err := readJSON(w.directory)
	if err != nil {
		return nil, err
	}
	request := state.Request
	if request == nil || !request.Status.active() {
		return nil, writeState(w.directory, state)
	}
	owned := ownsRequest(request, accountID)
	if owned == nil {
		return nil, nil
	}
	if !*owned {
		request.Status = StatusCancelled
		if err := writeState(w.directory, state); err != nil {
			return nil, err
		}
		return nil, removeSnapshot(w.directory, request.ID)
	}
	request.Status = StatusPreparing
	claimed := *request
	if err := writeState(w.directory, state); err != nil {
		return nil, err
	}
	return &claimed, nil
}

// Complete 完成一个已认领请求。apply 在状态锁内执行，用于持有 Engine 激活事务。
func (w *Worker) Complete(id uuid.UUID, currentVersion string, accountID *string, apply func() (string, error)) (bool, error) {
	if !validLocalVersion(currentVersion) {
		return false, ErrInvalid
	}
	lock, err := w.stateLock()
	if err != nil {
		return false, err
	}
	defer lock.Release()
	state, err := readJSON(w.directory)
	if err != nil {
		return false, err
	}
	request := state.Request
	if request == nil || request.ID != id || !request.Status.active() {
		return false, ErrConflict
	}
	owned := ownsRequest(request, accountID)
	if owned == nil {
		return false, nil
	}
	if !*owned {
		request.Status = StatusCancelled
		if err := writeState(w.directory, state); err != nil {
			return false, err
		}
		return false, removeSnapshot(w.directory, id)
	}
	if request.ExpectedLocalVersion != currentVersion {
		request.Status = StatusConflict
		state.LocalVersion = &currentVersion
		if err := writeState(w.directory, state); err != nil {
			return false, err
		}
		return false, removeSnapshot(w.directory, id)
	}
	next, err := apply()
	if err != nil {
		return false, err
	}
	if !validLocalVersion(next) {
		return false, ErrInvalid
	}
	request.Status = StatusApplied
	state.LocalVersion = &next
	if err := writeState(w.directory, state); err != nil {
		return false, err
	}
	if err := removeSnapshot(w.directory, id); err != nil {
		return false, err
	}
	return true, nil
}

// Fail 将一个仍在处理的请求置为 failed 并清理快照文件。
func (w *Worker) Fail(id uuid.UUID) error {
	lock, err := w.stateLock()
	if err != nil {
		return err
	}
	defer lock.Release()
	state, err := readJSON(w.directory)
	if err != nil {
		return err
	}
	if state.Request == nil || state.Request.ID != id || !state.Request.Status.active() {
		return nil
	}
	state.Request.Status = StatusFailed
	if err := writeState(w.directory, state); err != nil {
		return err
	}
	return removeSnapshot(w.directory, id)
}

// Enqueue 将外部快照复制到队列，并在状态锁内按本机版本接收一个请求。
func Enqueue(path, source, accountID string, cloudRevision int64, expectedLocalVersion, fileSHA256 string, keepLocalLearning bool) (State, error) {
	if len(path) > maxDirectoryBytes || !pathtrust.IsAbs(path) || !pathtrust.IsAbs(source) ||
		accountID == "" || len(accountID) > 128 || cloudRevision < 0 || !validLocalVersion(expectedLocalVersion) || !isLowerHex(fileSHA256, 64) {
		return State{}, ErrInvalid
	}
	if err := storage.RejectSymlink(source); err != nil {
		return State{}, ErrInvalid
	}
	info, err := os.Lstat(source)
	if err != nil || !info.Mode().IsRegular() {
		return State{}, ErrInvalid
	}
	if _, _, err := ImportAndroidV1(path); err != nil {
		return State{}, err
	}
	if ok, err := storage.CreateDirectoryAndCheck(path); err != nil || !ok {
		if err != nil {
			return State{}, ErrUnavailable
		}
		return State{}, ErrInvalid
	}
	root, err := storage.OpenPrivateDirectory(path)
	if err != nil {
		return State{}, ErrUnavailable
	}
	defer root.Close()
	input, err := storage.OpenPrivateFileIn(source)
	if err != nil {
		return State{}, ErrUnavailable
	}
	defer input.Close()
	staged, err := storage.NewStagedFile(root)
	if err != nil {
		return State{}, ErrUnavailable
	}
	keepStage := true
	defer func() {
		if keepStage {
			staged.Discard()
		}
	}()
	hash := sha256.New()
	buffer := make([]byte, 64*1024)
	var total uint64
	for {
		count, readErr := input.Read(buffer)
		if count > 0 {
			total += uint64(count)
			if total > maxSnapshotBytes {
				return State{}, ErrInvalid
			}
			written, err := staged.File().Write(buffer[:count])
			if err != nil || written != count {
				return State{}, ErrUnavailable
			}
			if _, err := hash.Write(buffer[:count]); err != nil {
				return State{}, ErrUnavailable
			}
		}
		if errors.Is(readErr, io.EOF) {
			break
		}
		if readErr != nil {
			return State{}, ErrUnavailable
		}
	}
	if total == 0 || hex.EncodeToString(hash.Sum(nil)) != fileSHA256 {
		return State{}, ErrInvalid
	}
	id := uuid.New()
	lockFile, err := root.OpenLockFile(lockName)
	if err != nil {
		return State{}, ErrUnavailable
	}
	lock, err := filelock.Exclusive(lockFile)
	if err != nil {
		return State{}, ErrUnavailable
	}
	defer lock.Release()
	state, err := readJSON(root)
	if err != nil {
		return State{}, err
	}
	if state.Request != nil && state.Request.Status.active() {
		return State{}, ErrBusy
	}
	if state.LocalVersion == nil || *state.LocalVersion != expectedLocalVersion {
		return State{}, ErrConflict
	}
	destination := id.String() + ".ndjson"
	if err := staged.Persist(destination); err != nil {
		keepStage = false
		return State{}, ErrUnavailable
	}
	keepStage = false
	previous := state.Request
	request := &Request{ID: id, AccountID: accountID, CloudRevision: cloudRevision, ExpectedLocalVersion: expectedLocalVersion, FileSHA256: fileSHA256, Status: StatusQueued}
	if keepLocalLearning != (accountID != localRestoreOwner) {
		value := keepLocalLearning
		request.KeepLocalLearning = &value
	}
	state.Request = request
	if err := writeState(root, state); err != nil {
		_ = root.RemoveFile(destination)
		return State{}, err
	}
	if previous != nil {
		if err := removeSnapshot(root, previous.ID); err != nil {
			return State{}, err
		}
	}
	return state, nil
}
