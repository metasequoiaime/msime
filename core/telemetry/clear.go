// Package telemetry 提供匿名遥测本地队列的 Go 存储操作。
package telemetry

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io/fs"
	"strings"
	"unicode"
	"uuid"

	"msime/core/base/boundedio"
	"msime/core/base/filelock"
	"msime/core/base/pathtrust"
	"msime/core/base/storage"
)

const (
	queueFile      = "telemetry.json"
	stateFile      = "telemetry-state.json"
	sessionFile    = "telemetry-session.json"
	crashDirectory = "telemetry-crashes"
	lockFile       = "telemetry.lock"
	stateLimit     = 32 * 1024
)

var (
	ErrInvalid = errors.New("invalid telemetry input")
	ErrStorage = errors.New("telemetry storage is unavailable")
)

// Clear 删除队列、会话标记和崩溃记录，保留匿名安装 id。
func Clear(directory string) error {
	if !pathtrust.IsAbs(directory) {
		return ErrInvalid
	}
	ok, err := storage.CreateDirectoryAndCheck(directory)
	if err != nil || !ok {
		return ErrStorage
	}
	private, err := storage.OpenPrivateDirectory(directory)
	if err != nil {
		return ErrStorage
	}
	defer private.Close()
	lockFileHandle, err := private.OpenLockFile(lockFile)
	if err != nil {
		return ErrStorage
	}
	lock, err := filelock.Exclusive(lockFileHandle)
	if err != nil {
		return ErrStorage
	}
	defer lock.Release()
	for _, name := range []string{queueFile, sessionFile} {
		if err := removeFile(private, name); err != nil {
			return ErrStorage
		}
	}
	if err := removeTree(private, crashDirectory); err != nil {
		return ErrStorage
	}
	state := readState(private)
	if !state.needsReset() {
		return nil
	}
	state.ActiveDay = ""
	state.RetryAfterUnixMS = 0
	state.OpenSessions = nil
	state.CrashedProcesses = nil
	state.ReceivedCrashes = nil
	state.ConsentEpoch = nil
	state.LegacyRecordsEpoch = nil
	if state.InstallID != "" || state.ConsentRequired {
		data, err := json.Marshal(state)
		if err != nil || private.WriteFile(stateFile, data) != nil {
			return ErrStorage
		}
		return nil
	}
	if err := removeFile(private, stateFile); err != nil {
		return ErrStorage
	}
	return nil
}

// End 正常结束一个遥测会话并将 session 事件放入本地队列。
func End(directory string, sessionID *string) (bool, error) {
	if !pathtrust.IsAbs(directory) {
		return false, ErrInvalid
	}
	ok, err := storage.CreateDirectoryAndCheck(directory)
	if err != nil || !ok {
		return false, ErrStorage
	}
	private, err := storage.OpenPrivateDirectory(directory)
	if err != nil {
		return false, ErrStorage
	}
	defer private.Close()
	lockFileHandle, err := private.OpenLockFile(lockFile)
	if err != nil {
		return false, ErrStorage
	}
	lock, err := filelock.Exclusive(lockFileHandle)
	if err != nil {
		return false, ErrStorage
	}
	defer lock.Release()
	marker := readSession(private)
	target := ""
	if sessionID != nil {
		target = *sessionID
	} else if marker != nil {
		target = marker.ID
	}
	if target == "" {
		return false, nil
	}
	value := readState(private)
	var session telemetrySession
	foundInState := false
	for index, candidate := range value.OpenSessions {
		if candidate.ID == target {
			session = candidate
			value.OpenSessions = append(value.OpenSessions[:index], value.OpenSessions[index+1:]...)
			foundInState = true
			break
		}
	}
	if !foundInState {
		if marker == nil || marker.ID != target {
			return false, nil
		}
		session = *marker
	}
	installID := value.InstallID
	installIDChanged := false
	if !validInstallID(installID) {
		installID, err = newInstallID()
		if err != nil {
			return false, ErrStorage
		}
		value.InstallID = installID
		installIDChanged = true
	}
	queue := readQueue(private)
	pushEvent(&queue, telemetryEvent{
		ID:        "session-" + session.ID,
		Kind:      "session",
		Platform:  session.Platform,
		Version:   session.Version,
		InstallID: installID,
	})
	if err := writeQueue(private, queue); err != nil {
		return false, ErrStorage
	}
	if foundInState || installIDChanged {
		data, marshalErr := json.Marshal(value)
		if marshalErr != nil || private.WriteFile(stateFile, data) != nil {
			return false, ErrStorage
		}
	}
	if marker != nil && marker.ID == target {
		if err := removeFile(private, sessionFile); err != nil {
			return false, ErrStorage
		}
	}
	return true, nil
}

func readSession(directory *storage.Directory) *telemetrySession {
	file, err := directory.OpenFile(sessionFile)
	if err != nil {
		return nil
	}
	defer file.Close()
	data, err := boundedio.ReadBoundedFile(file, stateLimit, func() error { return errors.New("telemetry session too large") })
	if err != nil {
		return nil
	}
	var session telemetrySession
	if json.Unmarshal(data, &session) != nil || !validSession(session) {
		return nil
	}
	return &session
}

func readQueue(directory *storage.Directory) []telemetryEvent {
	file, err := directory.OpenFile(queueFile)
	if err != nil {
		return nil
	}
	defer file.Close()
	data, err := boundedio.ReadBoundedFile(file, 1<<20, func() error { return errors.New("telemetry queue too large") })
	if err != nil {
		return nil
	}
	var queue []telemetryEvent
	if json.Unmarshal(data, &queue) != nil {
		return nil
	}
	valid := queue[:0]
	for _, event := range queue {
		if validEvent(event) {
			valid = append(valid, event)
		}
	}
	return valid
}

func validSession(session telemetrySession) bool {
	if _, err := uuid.Parse(session.ID); err != nil || !validPlatform(session.Platform) || !validSingleLine(session.Version, 1, 64) {
		return false
	}
	return true
}

func validEvent(event telemetryEvent) bool {
	if !validSingleLine(event.ID, 16, 128) || !validPlatform(event.Platform) || !validSingleLine(event.Version, 1, 64) {
		return false
	}
	if event.Kind != "active" && event.Kind != "session" && event.Kind != "session_crash" && event.Kind != "crash" {
		return false
	}
	if event.Kind == "active" && !validInstallID(event.InstallID) {
		return false
	}
	return event.InstallID == "" || validInstallID(event.InstallID)
}

func validPlatform(value string) bool {
	switch value {
	case "windows", "macos", "linux", "android", "ios", "harmony":
		return true
	default:
		return false
	}
}

func validSingleLine(value string, minimum, maximum int) bool {
	if len(value) < minimum || len(value) > maximum || strings.TrimSpace(value) == "" {
		return false
	}
	for _, character := range value {
		if unicode.IsControl(character) || unicode.IsSpace(character) {
			return false
		}
	}
	return true
}

func writeQueue(directory *storage.Directory, queue []telemetryEvent) error {
	if len(queue) == 0 {
		return removeFile(directory, queueFile)
	}
	data, err := json.Marshal(queue)
	if err != nil {
		return err
	}
	return directory.WriteFile(queueFile, data)
}

func pushEvent(queue *[]telemetryEvent, event telemetryEvent) {
	for _, queued := range *queue {
		if queued.ID == event.ID {
			return
		}
	}
	if len(*queue) >= 64 {
		for index, queued := range *queue {
			if queued.Kind != "crash" && queued.Kind != "session_crash" {
				*queue = append((*queue)[:index], (*queue)[index+1:]...)
				break
			}
		}
	}
	if len(*queue) < 64 {
		*queue = append(*queue, event)
	}
}

func validInstallID(value string) bool {
	if len(value) < 16 || len(value) > 64 {
		return false
	}
	for i := range len(value) {
		if !(value[i] >= 'a' && value[i] <= 'z' || value[i] >= 'A' && value[i] <= 'Z' || value[i] >= '0' && value[i] <= '9' || value[i] == '_' || value[i] == '-') {
			return false
		}
	}
	return true
}

func newInstallID() (string, error) {
	value := make([]byte, 16)
	if _, err := rand.Read(value); err != nil {
		return "", err
	}
	return hex.EncodeToString(value), nil
}

type state struct {
	ConsentEpoch       *string            `json:"consent_epoch,omitempty"`
	ConsentRequired    bool               `json:"consent_required"`
	LegacyRecordsEpoch *string            `json:"legacy_records_epoch,omitempty"`
	InstallID          string             `json:"install_id"`
	ActiveDay          string             `json:"active_day"`
	RetryAfterUnixMS   uint64             `json:"retry_after_unix_ms"`
	OpenSessions       []telemetrySession `json:"open_sessions,omitempty"`
	CrashedProcesses   []uint32           `json:"crashed_processes,omitempty"`
	ReceivedCrashes    []string           `json:"received_crashes,omitempty"`
}

type telemetrySession struct {
	ID              string          `json:"id"`
	Platform        string          `json:"platform"`
	Version         string          `json:"version"`
	StartedAtUnixMS uint64          `json:"started_at_unix_ms"`
	PID             *uint32         `json:"pid,omitempty"`
	Context         json.RawMessage `json:"context,omitempty"`
}

type telemetryEvent struct {
	ID        string `json:"id"`
	Kind      string `json:"kind"`
	Platform  string `json:"platform"`
	Version   string `json:"version"`
	Message   string `json:"message,omitempty"`
	Stack     string `json:"stack,omitempty"`
	Artifact  string `json:"artifact,omitempty"`
	Channel   string `json:"channel,omitempty"`
	InstallID string `json:"install_id,omitempty"`
}

func (value state) needsReset() bool {
	return value.ActiveDay != "" || value.RetryAfterUnixMS != 0 || len(value.OpenSessions) != 0 || len(value.CrashedProcesses) != 0 || len(value.ReceivedCrashes) != 0 || value.ConsentEpoch != nil || value.LegacyRecordsEpoch != nil
}

func readState(directory *storage.Directory) state {
	file, err := directory.OpenFile(stateFile)
	if err != nil {
		return state{}
	}
	defer file.Close()
	data, err := boundedio.ReadBoundedFile(file, stateLimit, func() error { return errors.New("telemetry state too large") })
	if err != nil {
		return state{}
	}
	var value state
	if json.Unmarshal(data, &value) != nil {
		return state{}
	}
	valid := value.OpenSessions[:0]
	for _, session := range value.OpenSessions {
		if validSession(session) {
			valid = append(valid, session)
		}
	}
	value.OpenSessions = valid
	return value
}

func removeFile(directory *storage.Directory, name string) error {
	err := directory.RemoveFile(name)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	return err
}

func removeTree(directory *storage.Directory, name string) error {
	err := directory.RemoveTree(name)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	return err
}
