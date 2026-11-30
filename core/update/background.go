package update

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"msime/core/base/boundedio"
	"msime/core/base/filelock"
	"msime/core/base/pathtrust"
	"msime/core/base/storage"
	"msime/core/netx"
	"msime/core/prefs"
)

const (
	RecordFile            = "update-check.json"
	backgroundLockFile    = "update-check.lock"
	BackgroundInterval    = 24 * time.Hour
	BackgroundRetry       = 6 * time.Hour
	backgroundRecordLimit = 16 * 1024
)

// BackgroundRecord 是状态目录里的后台更新记录。
type BackgroundRecord struct {
	CheckedAt       uint64              `json:"checked_at"`
	AttemptedAt     uint64              `json:"attempted_at"`
	Channel         prefs.UpdateChannel `json:"channel"`
	NotifiedVersion *string             `json:"notified_version"`
	NotifiedRun     *uint64             `json:"notified_run,omitempty"`
	Available       *ReleaseUpdate      `json:"available"`
}

// BackgroundOutcome 是后台检查的结果。
type BackgroundOutcome struct {
	Status string         `json:"status"`
	Notify *ReleaseUpdate `json:"notify"`
}

// BackgroundCheckDue 判断记录是否需要重新联网。
func BackgroundCheckDue(record BackgroundRecord, now time.Time, channel prefs.UpdateChannel) bool {
	if record.Channel != channel {
		return true
	}
	elapsed := func(since uint64, interval time.Duration) bool {
		current := uint64(now.Unix())
		return current < since || current-since >= uint64(interval/time.Second)
	}
	return elapsed(record.CheckedAt, BackgroundInterval) && elapsed(record.AttemptedAt, BackgroundRetry)
}

// BackgroundCheckDisabled 判断构建或运行环境是否关闭后台检查。
func BackgroundCheckDisabled(build, runtime string) bool {
	disabled := func(value string) bool { return value != "" && value != "0" }
	return disabled(build) || disabled(runtime)
}

// BackgroundNotification 返回这次需要提醒的构建，并由调用方写入已提醒字段。
func BackgroundNotification(result CheckResult, record BackgroundRecord) *ReleaseUpdate {
	if result.Status != "available" || result.Update == nil {
		return nil
	}
	version := result.Update.Version.Display
	var run uint64
	if result.Update.BuildRun != nil {
		run = *result.Update.BuildRun
	}
	var notifiedRun uint64
	if record.NotifiedRun != nil {
		notifiedRun = *record.NotifiedRun
	}
	if record.NotifiedVersion != nil && *record.NotifiedVersion == version && notifiedRun == run {
		return nil
	}
	update := *result.Update
	return &update
}

// PendingFromRecord 把仍比当前构建新的记录转成关于页使用的结果。
func PendingFromRecord(record BackgroundRecord, currentVersion string, channel prefs.UpdateChannel, currentRun *uint64) *CheckResult {
	if record.Channel != channel || record.Available == nil {
		return nil
	}
	current, ok := ParseVersion(currentVersion)
	if !ok || !IsNewerBuildResult(*record.Available, current, currentRun) {
		return nil
	}
	update := *record.Available
	return &CheckResult{Status: "available", Update: &update}
}

// RunBackgroundCheck 执行一次带节流、锁和记录写回的后台检查。
func RunBackgroundCheck(ctx context.Context, directory string, request CheckRequest, network *netx.Service, now time.Time, currentRun *uint64, disabled bool) (BackgroundOutcome, error) {
	if _, channel, ok := ValidateRequest(request); !ok || !pathtrust.IsAbs(directory) {
		return BackgroundOutcome{}, ErrBackgroundInvalid
	} else if disabled {
		return BackgroundOutcome{Status: "disabled"}, nil
	} else if network == nil {
		return BackgroundOutcome{}, ErrBackgroundStorage
	} else {
		return runBackgroundCheckWith(ctx, directory, request, channel, now, currentRun, func(ctx context.Context, request CheckRequest) (CheckResult, error) {
			client, err := network.Client(netx.Profile{Endpoint: "https://api.github.com", UserAgent: userAgent, TotalTimeout: 10 * time.Second, RedirectLimit: 10})
			if err != nil {
				return CheckResult{}, ErrUnavailable
			}
			defer client.Close()
			return Check(ctx, client, request, currentRun)
		})
	}
}

var (
	ErrBackgroundInvalid = errors.New("invalid update check request")
	ErrBackgroundStorage = errors.New("the update check record is unavailable")
)

func runBackgroundCheckWith(ctx context.Context, directory string, request CheckRequest, channel prefs.UpdateChannel, now time.Time, currentRun *uint64, check func(context.Context, CheckRequest) (CheckResult, error)) (BackgroundOutcome, error) {
	if ok, err := storage.CreateDirectoryAndCheck(directory); err != nil || !ok {
		return BackgroundOutcome{}, ErrBackgroundStorage
	}
	private, err := storage.OpenPrivateDirectory(directory)
	if err != nil {
		return BackgroundOutcome{}, ErrBackgroundStorage
	}
	defer private.Close()
	lockFile, err := private.OpenLockFile(backgroundLockFile)
	if err != nil {
		return BackgroundOutcome{}, ErrBackgroundStorage
	}
	lock, err := filelock.TryExclusive(lockFile)
	if err != nil {
		return BackgroundOutcome{}, ErrBackgroundStorage
	}
	if lock == nil {
		return BackgroundOutcome{Status: "not_due"}, nil
	}
	defer lock.Release()
	record := readRecord(private)
	if !BackgroundCheckDue(record, now, channel) {
		return BackgroundOutcome{Status: "not_due"}, nil
	}
	base := record
	if record.Channel != channel {
		base = BackgroundRecord{Channel: channel, NotifiedVersion: record.NotifiedVersion, NotifiedRun: record.NotifiedRun}
	}
	write := func(value BackgroundRecord) error {
		data, err := json.Marshal(value)
		if err != nil {
			return ErrBackgroundStorage
		}
		if err := private.WriteFile(RecordFile, data); err != nil {
			return ErrBackgroundStorage
		}
		return nil
	}
	result, err := check(ctx, request)
	if err != nil {
		base.AttemptedAt = uint64(now.Unix())
		if err := write(base); err != nil {
			return BackgroundOutcome{}, err
		}
		return BackgroundOutcome{Status: "unavailable"}, nil
	}
	notify := BackgroundNotification(result, base)
	if notify != nil {
		base.NotifiedVersion = &notify.Version.Display
		base.NotifiedRun = notify.BuildRun
	}
	base.CheckedAt = uint64(now.Unix())
	base.AttemptedAt = uint64(now.Unix())
	base.Channel = channel
	if result.Status == "available" {
		base.Available = result.Update
	} else {
		base.Available = nil
	}
	if err := write(base); err != nil {
		return BackgroundOutcome{}, err
	}
	return BackgroundOutcome{Status: "checked", Notify: notify}, nil
}

func readRecord(directory *storage.Directory) BackgroundRecord {
	file, err := directory.OpenFile(RecordFile)
	if err != nil {
		return BackgroundRecord{}
	}
	defer file.Close()
	data, err := boundedio.ReadBoundedFile(file, backgroundRecordLimit, func() error { return errors.New("record too large") })
	if err != nil {
		return BackgroundRecord{}
	}
	var record BackgroundRecord
	if json.Unmarshal(data, &record) != nil {
		return BackgroundRecord{}
	}
	return record
}

// ReadBackgroundRecord 只读状态记录，不加锁、不联网。
func ReadBackgroundRecord(directory string) BackgroundRecord {
	if !pathtrust.IsAbs(directory) {
		return BackgroundRecord{}
	}
	private, err := storage.OpenPrivateDirectory(directory)
	if err != nil {
		return BackgroundRecord{}
	}
	defer private.Close()
	return readRecord(private)
}

// UnixNow 返回当前 Unix 秒数，供宿主和测试使用。
func UnixNow() time.Time { return time.Unix(time.Now().Unix(), 0) }
