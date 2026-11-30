package telemetry

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"time"

	"msime/core/base/filelock"
	"msime/core/base/pathtrust"
	"msime/core/base/storage"
	"msime/core/netx"
)

const (
	telemetryEventsURL     = "https://api.msime.app/v1/telemetry/events"
	telemetryMaxEventBytes = 32 * 1024
	telemetryRetryAfter    = time.Minute
)

// FlushResult 是一次遥测投递的结果。
type FlushResult struct {
	Enabled   bool `json:"enabled"`
	Sent      int  `json:"sent,omitempty"`
	Dropped   int  `json:"dropped,omitempty"`
	Remaining int  `json:"remaining,omitempty"`
	Deferred  bool `json:"deferred,omitempty"`
}

// Flush 记录当天 active 并投递本地队列，不携带账号凭据。
func Flush(ctx context.Context, request BeginRequest, network *netx.Service, now time.Time) (FlushResult, error) {
	if !pathtrust.IsAbs(request.Directory) || !validPlatform(request.Platform) || !validSingleLine(request.Version, 1, 64) || !validSingleLine(request.Component, 1, 64) {
		return FlushResult{}, ErrInvalid
	}
	if !request.Enabled {
		if err := Clear(request.Directory); err != nil {
			return FlushResult{}, err
		}
		return FlushResult{Enabled: false}, nil
	}
	if network == nil {
		return FlushResult{}, ErrStorage
	}
	if request.ConsentEpoch != "" && !validConsentEpoch(request.ConsentEpoch) {
		return FlushResult{}, ErrInvalid
	}
	if err := recordActive(request, now); err != nil {
		return FlushResult{}, err
	}
	private, err := openTelemetryDirectory(request.Directory)
	if err != nil {
		return FlushResult{}, err
	}
	state := readState(private)
	queue := readQueue(private)
	_ = private.Close()
	if request.ConsentEpoch != "" && state.ConsentEpoch != nil && *state.ConsentEpoch != request.ConsentEpoch {
		return FlushResult{}, ErrStorage
	}
	nowMS := uint64(maxInt64(now.UnixMilli(), 0))
	if state.RetryAfterUnixMS > nowMS && state.RetryAfterUnixMS-nowMS <= uint64(24*time.Hour/time.Millisecond) {
		return FlushResult{Enabled: true, Remaining: len(queue), Deferred: true}, nil
	}
	client, err := network.Client(netx.Profile{Endpoint: "https://api.msime.app", UserAgent: "msime-client", TotalTimeout: 10 * time.Second, RedirectLimit: 10, HTTPSOnly: true})
	if err != nil {
		return FlushResult{}, ErrStorage
	}
	defer client.Close()
	done := make(map[string]bool)
	result := FlushResult{Enabled: true}
	for _, event := range queue {
		if request.BeforeSend != nil && !request.BeforeSend() {
			break
		}
		body, err := json.Marshal(event)
		if err != nil || len(body) > telemetryMaxEventBytes {
			result.Dropped++
			done[event.ID] = true
			continue
		}
		httpRequest, err := http.NewRequestWithContext(ctx, http.MethodPost, telemetryEventsURL, bytesReader(body))
		if err != nil {
			break
		}
		httpRequest.Header.Set("Accept", "application/json")
		httpRequest.Header.Set("Content-Type", "application/json")
		response, err := client.Do(httpRequest)
		if err != nil {
			break
		}
		status := response.StatusCode
		_, _ = netx.ReadBounded(response, 4096)
		switch {
		case status >= 200 && status < 300:
			result.Sent++
			done[event.ID] = true
		case status == http.StatusBadRequest || status == http.StatusRequestEntityTooLarge || status == http.StatusUnsupportedMediaType || status == http.StatusUnprocessableEntity:
			result.Dropped++
			done[event.ID] = true
		case status == http.StatusTooManyRequests || status == http.StatusServiceUnavailable:
			result.Deferred = true
			goto finish
		default:
			goto finish
		}
	}
finish:
	if err := updateQueueAfterFlush(request.Directory, done, result.Deferred, now); err != nil {
		return FlushResult{}, err
	}
	private, err = openTelemetryDirectory(request.Directory)
	if err != nil {
		return FlushResult{}, err
	}
	result.Remaining = len(readQueue(private))
	_ = private.Close()
	return result, nil
}

func recordActive(request BeginRequest, now time.Time) error {
	private, err := openTelemetryDirectory(request.Directory)
	if err != nil {
		return err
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
	state := readState(private)
	if request.ConsentEpoch != "" {
		state.ConsentEpoch = stringRef(request.ConsentEpoch)
	}
	if !validInstallID(state.InstallID) {
		state.InstallID, err = newInstallID()
		if err != nil {
			return ErrStorage
		}
	}
	queue := readQueue(private)
	if ok, err := storage.CreateDirectoryAndCheck(pathtrust.Join(request.Directory, crashDirectory)); err != nil || !ok {
		return ErrStorage
	}
	crashes, err := private.OpenDirectory(crashDirectory)
	if err != nil {
		return ErrStorage
	}
	defer crashes.Close()
	if marker := readSession(private); marker != nil && !hasSession(state.OpenSessions, marker.ID) {
		state.OpenSessions = append(state.OpenSessions, *marker)
	}
	collected, err := collectCrashRecords(crashes, request, &state, state.InstallID, &queue)
	if err != nil {
		return err
	}
	day := now.UTC().Format("20060102")
	if state.ActiveDay != day && !(len(queue) >= maxQueuedEvents && allCrashEvents(queue)) {
		pushEvent(&queue, telemetryEvent{ID: "active-" + state.InstallID + "-" + day, Kind: "active", Platform: request.Platform, Version: request.Version, InstallID: state.InstallID})
		state.ActiveDay = day
	}
	if err := writeQueue(private, queue); err != nil {
		return ErrStorage
	}
	if err := writeState(private, state); err != nil {
		return err
	}
	return acknowledgeCrashRecords(private, crashes, collected.records, collected.sessions)
}

func updateQueueAfterFlush(directory string, done map[string]bool, deferred bool, now time.Time) error {
	private, err := openTelemetryDirectory(directory)
	if err != nil {
		return err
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
	queue := readQueue(private)
	remaining := queue[:0]
	for _, event := range queue {
		if !done[event.ID] {
			remaining = append(remaining, event)
		}
	}
	if err := writeQueue(private, remaining); err != nil {
		return ErrStorage
	}
	state := readState(private)
	if deferred {
		state.RetryAfterUnixMS = uint64(maxInt64(now.UnixMilli(), 0)) + uint64(telemetryRetryAfter/time.Millisecond)
	} else {
		state.RetryAfterUnixMS = 0
	}
	return writeState(private, state)
}

func openTelemetryDirectory(directory string) (*storage.Directory, error) {
	ok, err := storage.CreateDirectoryAndCheck(directory)
	if err != nil || !ok {
		return nil, ErrStorage
	}
	private, err := storage.OpenPrivateDirectory(directory)
	if err != nil {
		return nil, ErrStorage
	}
	return private, nil
}

func maxInt64(value, minimum int64) int64 {
	if value < minimum {
		return minimum
	}
	return value
}

func bytesReader(value []byte) *bytes.Reader { return bytes.NewReader(value) }
