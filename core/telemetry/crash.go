package telemetry

import (
	"crypto/sha256"
	"errors"
	"strings"
	"uuid"

	"msime/core/base/filelock"
	"msime/core/base/pathtrust"
	"msime/core/base/sjson"
	"msime/core/base/storage"
)

var errCrashConsentMismatch = errors.New("crash record consent epoch mismatch")

// CrashRequest 是普通会话故障记录的请求。
type CrashRequest struct {
	Directory         string
	Message           string
	Stack             string
	Session           *string
	CrashRecordHeader string
}

// DiagnosedCrashRequest 是系统事后诊断或强制结束记录的请求。
type DiagnosedCrashRequest struct {
	Directory         string
	Message           string
	Stack             string
	PID               *uint32
	OutsideSession    bool
	CrashRecordHeader string
	DiagnosticID      *string
	ConsentEpoch      string
}

// DiagnosedCaptureRequest 是带有预先分配捕获身份的系统诊断请求。
type DiagnosedCaptureRequest struct {
	Directory         string
	Capture           string
	Message           string
	Stack             string
	CrashRecordHeader string
	ConsentEpoch      string
}

// RecordCrash 原子创建一个会话故障记录，已有记录时保留第一份并返回 false。
func RecordCrash(request CrashRequest) (bool, error) {
	if !pathtrust.IsAbs(request.Directory) {
		return false, ErrInvalid
	}
	if request.CrashRecordHeader != "" && !validCrashHeader(request.CrashRecordHeader) {
		return false, ErrInvalid
	}
	if request.Session != nil {
		if _, err := uuid.Parse(*request.Session); err != nil {
			return false, ErrInvalid
		}
	}
	if ok, err := storage.CreateDirectoryAndCheck(request.Directory); err != nil || !ok {
		return false, ErrStorage
	}
	private, err := storage.OpenPrivateDirectory(request.Directory)
	if err != nil {
		return false, ErrStorage
	}
	defer private.Close()
	marker := readSession(private)
	target := ""
	if request.Session != nil {
		target = *request.Session
	} else if marker != nil {
		target = marker.ID
	}
	if target == "" {
		return false, nil
	}
	state := readState(private)
	var session *telemetrySession
	for index := range state.OpenSessions {
		if state.OpenSessions[index].ID == target {
			session = &state.OpenSessions[index]
			break
		}
	}
	if session == nil && (marker == nil || marker.ID != target) {
		return false, nil
	}
	if _, err := storage.CreateDirectoryAndCheck(pathtrust.Join(request.Directory, crashDirectory)); err != nil {
		return false, ErrStorage
	}
	name := target + ".crash"
	header := request.CrashRecordHeader
	if header == "" {
		context := session
		if context == nil {
			context = marker
		}
		if context != nil && len(context.Context) != 0 {
			header = crashRecordPrefix + string(context.Context) + "\n"
		}
	}
	message := firstLine(request.Message)
	contents := header + message + "\n" + request.Stack
	crashes, err := storage.OpenPrivateDirectory(pathtrust.Join(request.Directory, crashDirectory))
	if err != nil {
		return false, ErrStorage
	}
	defer crashes.Close()
	created, err := crashes.WriteFileNoClobber(name, []byte(contents))
	if err != nil {
		return false, ErrStorage
	}
	return created, nil
}

// RecordDiagnosedCrash 按进程未结束会话或诊断身份写入一次崩溃记录。
func RecordDiagnosedCrash(request DiagnosedCrashRequest) (bool, error) {
	if !pathtrust.IsAbs(request.Directory) || (request.PID != nil) == request.OutsideSession {
		return false, ErrInvalid
	}
	header, err := normalizedCrashHeader(request.CrashRecordHeader, request.ConsentEpoch)
	if err != nil {
		if err == errCrashConsentMismatch {
			return false, nil
		}
		return false, err
	}
	if request.DiagnosticID != nil && (len(*request.DiagnosticID) == 0 || len(*request.DiagnosticID) > 256) {
		return false, ErrInvalid
	}
	private, lock, err := openTelemetryWriteLock(request.Directory)
	if err != nil {
		return false, err
	}
	defer private.Close()
	defer lock.Release()
	state := readState(private)
	marker := readSession(private)
	if request.PID != nil {
		if containsUint32(state.CrashedProcesses, *request.PID) {
			return false, nil
		}
		open := append([]telemetrySession(nil), state.OpenSessions...)
		if marker != nil && !hasSession(open, marker.ID) {
			open = append(open, *marker)
		}
		var selected *telemetrySession
		for index := range open {
			candidate := &open[index]
			if candidate.PID != nil && *candidate.PID == *request.PID && (selected == nil || candidate.StartedAtUnixMS > selected.StartedAtUnixMS) {
				selected = candidate
			}
		}
		if selected != nil {
			return recordCrashInPrivate(private, request.Directory, selected.ID, header, selected, request.Message, request.Stack)
		}
	}
	identity := uuid.New()
	if request.DiagnosticID != nil {
		digest := sha256.Sum256([]byte(*request.DiagnosticID))
		copy(identity[:], digest[:16])
	}
	if containsString(state.ReceivedCrashes, identity.String()) {
		return false, nil
	}
	return recordCrashInPrivate(private, request.Directory, identity.String(), header, nil, request.Message, request.Stack)
}

// RecordDiagnosedCapture 使用预分配的捕获 UUID 写入崩溃记录。
func RecordDiagnosedCapture(request DiagnosedCaptureRequest) (bool, error) {
	if !pathtrust.IsAbs(request.Directory) {
		return false, ErrInvalid
	}
	identity, err := uuid.Parse(request.Capture)
	if err != nil {
		return false, ErrInvalid
	}
	header, err := normalizedCrashHeader(request.CrashRecordHeader, request.ConsentEpoch)
	if err != nil {
		if err == errCrashConsentMismatch {
			return false, nil
		}
		return false, err
	}
	private, lock, err := openTelemetryWriteLock(request.Directory)
	if err != nil {
		return false, err
	}
	defer private.Close()
	defer lock.Release()
	state := readState(private)
	if containsString(state.ReceivedCrashes, identity.String()) {
		return false, nil
	}
	return recordCrashInPrivate(private, request.Directory, identity.String(), header, nil, request.Message, request.Stack)
}

func openTelemetryWriteLock(directory string) (*storage.Directory, *filelock.Scoped, error) {
	if ok, err := storage.CreateDirectoryAndCheck(directory); err != nil || !ok {
		return nil, nil, ErrStorage
	}
	private, err := storage.OpenPrivateDirectory(directory)
	if err != nil {
		return nil, nil, ErrStorage
	}
	file, err := private.OpenLockFile(lockFile)
	if err != nil {
		private.Close()
		return nil, nil, ErrStorage
	}
	lock, err := filelock.Exclusive(file)
	if err != nil {
		private.Close()
		return nil, nil, ErrStorage
	}
	return private, lock, nil
}

func recordCrashInPrivate(private *storage.Directory, directory, target, header string, session *telemetrySession, message, stack string) (bool, error) {
	if header == "" && session != nil && len(session.Context) != 0 {
		header = crashRecordPrefix + string(session.Context) + "\n"
	}
	if ok, err := storage.CreateDirectoryAndCheck(pathtrust.Join(directory, crashDirectory)); err != nil || !ok {
		return false, ErrStorage
	}
	crashes, err := storage.OpenPrivateDirectory(pathtrust.Join(directory, crashDirectory))
	if err != nil {
		return false, ErrStorage
	}
	defer crashes.Close()
	contents := header + firstLine(message) + "\n" + stack
	created, err := crashes.WriteFileNoClobber(target+".crash", []byte(contents))
	if err != nil {
		return false, ErrStorage
	}
	return created, nil
}

func normalizedCrashHeader(header, epoch string) (string, error) {
	if header == "" {
		return "", nil
	}
	if !validCrashHeader(header) {
		return "", ErrInvalid
	}
	if epoch == "" {
		return header, nil
	}
	requested, err := uuid.Parse(epoch)
	if err != nil {
		return "", ErrInvalid
	}
	var context crashContext
	if sjson.Unmarshal([]byte(strings.TrimRight(header[len(crashRecordPrefix):], "\r\n")), &context) != nil {
		return "", ErrInvalid
	}
	if context.ConsentEpoch != nil {
		actual, err := uuid.Parse(*context.ConsentEpoch)
		if err != nil || actual != requested {
			return "", errCrashConsentMismatch
		}
	}
	canonical := requested.String()
	context.ConsentEpoch = &canonical
	return crashRecordPrefix + string(mustJSON(context)) + "\n", nil
}

func containsUint32(values []uint32, target uint32) bool {
	for _, value := range values {
		if value == target {
			return true
		}
	}
	return false
}

func validCrashHeader(value string) bool {
	if len(value) > 1024 || !strings.HasPrefix(value, crashRecordPrefix) {
		return false
	}
	var context crashContext
	if sjson.Unmarshal([]byte(strings.TrimRight(value[len(crashRecordPrefix):], "\r\n")), &context) != nil {
		return false
	}
	return context.valid()
}

func firstLine(value string) string {
	if index := strings.IndexAny(value, "\r\n"); index >= 0 {
		return value[:index]
	}
	return value
}
