package telemetry

import (
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"time"
	"uuid"

	"msime/core/base/filelock"
	"msime/core/base/pathtrust"
	"msime/core/base/sjson"
	"msime/core/base/storage"
)

const crashRecordPrefix = "MSIME-CRASH/1 "

// BeginRequest 是桌面遥测会话开始所需的构建身份和授权结果。
type BeginRequest struct {
	Directory    string
	Platform     string
	Version      string
	Component    string
	CaptureOnly  bool
	Enabled      bool
	ConsentEpoch string
	// BeforeSend 在每条网络事件发送前核对持续授权，返回 false 时保留剩余队列。
	BeforeSend func() bool
}

// BeginResult 是 begin 返回给宿主的会话和崩溃采集信息。
type BeginResult struct {
	Enabled                bool   `json:"enabled"`
	CrashRecordPath        string `json:"crash_record_path"`
	CrashRecordHeader      string `json:"crash_record_header"`
	SessionID              string `json:"session_id"`
	PreviousSessionCrashed bool   `json:"previous_session_crashed"`
	Crashes                int    `json:"crashes"`
}

// Begin 开始一个桌面遥测会话，或为独立进程准备崩溃采集位置。
func Begin(request BeginRequest, now time.Time) (BeginResult, error) {
	if !pathtrust.IsAbs(request.Directory) || !validPlatform(request.Platform) || !validSingleLine(request.Version, 1, 64) || !validSingleLine(request.Component, 1, 64) {
		return BeginResult{}, ErrInvalid
	}
	if request.ConsentEpoch != "" && !validConsentEpoch(request.ConsentEpoch) {
		return BeginResult{}, ErrInvalid
	}
	if !request.Enabled {
		if err := Clear(request.Directory); err != nil {
			return BeginResult{}, err
		}
		return BeginResult{Enabled: false}, nil
	}
	ok, err := storage.CreateDirectoryAndCheck(request.Directory)
	if err != nil || !ok {
		return BeginResult{}, ErrStorage
	}
	crashesDirectory := filepath.Join(request.Directory, crashDirectory)
	if ok, err := storage.CreateDirectoryAndCheck(crashesDirectory); err != nil || !ok {
		return BeginResult{}, ErrStorage
	}
	private, err := storage.OpenPrivateDirectory(request.Directory)
	if err != nil {
		return BeginResult{}, ErrStorage
	}
	defer private.Close()
	lockFileHandle, err := private.OpenLockFile(lockFile)
	if err != nil {
		return BeginResult{}, ErrStorage
	}
	lock, err := filelock.Exclusive(lockFileHandle)
	if err != nil {
		return BeginResult{}, ErrStorage
	}
	defer lock.Release()
	state := readState(private)
	if request.ConsentEpoch != "" {
		if state.ConsentEpoch != nil && *state.ConsentEpoch != request.ConsentEpoch {
			state.ActiveDay = ""
			state.RetryAfterUnixMS = 0
			state.OpenSessions = nil
			state.CrashedProcesses = nil
			state.ReceivedCrashes = nil
			state.ConsentEpoch = nil
			state.LegacyRecordsEpoch = nil
			if err := removeFile(private, queueFile); err != nil {
				return BeginResult{}, ErrStorage
			}
			if err := removeFile(private, sessionFile); err != nil {
				return BeginResult{}, ErrStorage
			}
			if err := removeTree(private, crashDirectory); err != nil {
				return BeginResult{}, ErrStorage
			}
			if ok, err := storage.CreateDirectoryAndCheck(crashesDirectory); err != nil || !ok {
				return BeginResult{}, ErrStorage
			}
		}
		if state.ConsentEpoch == nil && !state.ConsentRequired {
			if err := removeFile(private, queueFile); err != nil {
				return BeginResult{}, ErrStorage
			}
			state.ActiveDay = ""
			state.RetryAfterUnixMS = 0
			state.CrashedProcesses = nil
			state.ReceivedCrashes = nil
			state.LegacyRecordsEpoch = stringRef(request.ConsentEpoch)
		}
		state.ConsentEpoch = stringRef(request.ConsentEpoch)
		state.ConsentRequired = true
	}
	installID := state.InstallID
	if !validInstallID(installID) {
		installID, err = newInstallID()
		if err != nil {
			return BeginResult{}, ErrStorage
		}
		state.InstallID = installID
	}
	if request.ConsentEpoch != "" {
		state.ConsentEpoch = stringRef(request.ConsentEpoch)
	}
	queue := readQueue(private)
	crashes, err := private.OpenDirectory(crashDirectory)
	if err != nil {
		return BeginResult{}, ErrStorage
	}
	defer crashes.Close()
	collected := collectedCrashRecords{}
	if !request.CaptureOnly {
		if marker := readSession(private); marker != nil && !hasSession(state.OpenSessions, marker.ID) {
			state.OpenSessions = append(state.OpenSessions, *marker)
		}
		collected, err = collectCrashRecords(crashes, request, &state, installID, &queue)
		if err != nil {
			return BeginResult{}, err
		}
	}
	day := now.UTC().Format("20060102")
	if state.ActiveDay != day && !(len(queue) >= maxQueuedEvents && allCrashEvents(queue)) {
		pushEvent(&queue, telemetryEvent{ID: "active-" + installID + "-" + day, Kind: "active", Platform: request.Platform, Version: request.Version, InstallID: installID})
		state.ActiveDay = day
	}
	if request.CaptureOnly {
		if err := writeQueue(private, queue); err != nil {
			return BeginResult{}, ErrStorage
		}
		if err := writeState(private, state); err != nil {
			return BeginResult{}, ErrStorage
		}
		if err := acknowledgeCrashRecords(private, crashes, collected.records, collected.sessions); err != nil {
			return BeginResult{}, err
		}
		captureID := newSessionID()
		return BeginResult{Enabled: true, CrashRecordPath: crashRecordPath(request.Directory, captureID), CrashRecordHeader: crashHeader(request, request.ConsentEpoch), SessionID: captureID, PreviousSessionCrashed: collected.sessionCrashed, Crashes: collected.crashes}, nil
	}
	sessionID := newSessionID()
	startedAt := now.UnixMilli()
	if startedAt < 0 {
		startedAt = 0
	}
	pid := uint32(os.Getpid())
	session := telemetrySession{ID: sessionID, Platform: request.Platform, Version: request.Version, StartedAtUnixMS: uint64(startedAt), PID: &pid, Context: crashContextJSON(request, request.ConsentEpoch)}
	state.OpenSessions = append(state.OpenSessions, session)
	state.OpenSessions = trimOpenSessions(state.OpenSessions)
	if err := writeQueue(private, queue); err != nil {
		return BeginResult{}, ErrStorage
	}
	if err := writeState(private, state); err != nil {
		return BeginResult{}, ErrStorage
	}
	if err := private.WriteFile(sessionFile, mustJSON(session)); err != nil {
		return BeginResult{}, ErrStorage
	}
	if err := acknowledgeCrashRecords(private, crashes, collected.records, collected.sessions); err != nil {
		return BeginResult{}, err
	}
	return BeginResult{Enabled: true, CrashRecordPath: crashRecordPath(request.Directory, sessionID), CrashRecordHeader: crashHeader(request, request.ConsentEpoch), SessionID: sessionID, PreviousSessionCrashed: collected.sessionCrashed, Crashes: collected.crashes}, nil
}

func trimOpenSessions(sessions []telemetrySession) []telemetrySession {
	if len(sessions) <= maxOpenSessions {
		return sessions
	}
	return sessions[len(sessions)-maxOpenSessions:]
}

func acknowledgeCrashRecords(root, crashes *storage.Directory, records, sessions []string) error {
	if marker := readSession(root); marker != nil && containsString(sessions, marker.ID) {
		if err := removeFile(root, sessionFile); err != nil {
			return ErrStorage
		}
	}
	for _, name := range records {
		if err := removeFile(crashes, name); err != nil {
			return ErrStorage
		}
	}
	return nil
}

// HasCrashRecords 报告是否存在待处理的原生崩溃记录。
func HasCrashRecords(directory string) bool {
	private, err := storage.OpenPrivateDirectory(filepath.Join(directory, crashDirectory))
	if err != nil {
		return false
	}
	defer private.Close()
	names, err := private.ReadNames()
	return err == nil && len(names) != 0
}

func writeState(directory *storage.Directory, value state) error {
	data, err := json.Marshal(value)
	if err != nil {
		return ErrStorage
	}
	if err := directory.WriteFile(stateFile, data); err != nil {
		return ErrStorage
	}
	return nil
}

func hasSession(sessions []telemetrySession, id string) bool {
	for _, session := range sessions {
		if session.ID == id {
			return true
		}
	}
	return false
}

func newSessionID() string { return uuid.New().String() }

func crashRecordPath(directory, sessionID string) string {
	return filepath.Join(directory, crashDirectory, sessionID+".crash")
}

func crashHeader(request BeginRequest, epoch string) string {
	return crashRecordPrefix + string(crashContextJSON(request, epoch)) + "\n"
}

type crashContext struct {
	_            sjson.DenyUnknownFields
	Platform     string  `json:"platform"`
	Version      string  `json:"version"`
	Revision     string  `json:"revision"`
	Run          string  `json:"run"`
	Attempt      string  `json:"attempt"`
	Arch         string  `json:"arch"`
	Component    string  `json:"component"`
	ConsentEpoch *string `json:"consent_epoch,omitempty"`
}

func crashContextJSON(request BeginRequest, epoch string) []byte {
	context := crashContext{Platform: request.Platform, Version: request.Version, Revision: "go", Run: "", Attempt: "", Arch: runtime.GOARCH, Component: request.Component}
	if epoch != "" {
		context.ConsentEpoch = &epoch
	}
	return mustJSON(context)
}

func mustJSON(value any) []byte {
	data, err := json.Marshal(value)
	if err != nil {
		panic(err)
	}
	return data
}

func validConsentEpoch(value string) bool {
	_, err := uuid.Parse(value)
	return err == nil
}

func stringRef(value string) *string { return &value }
