package cloudsync

import (
	"crypto/sha256"
	"encoding/hex"
	"time"

	"msime/core/base/sjson"
	"msime/core/prefs"
)

const (
	ThrottleMillis      uint64 = 5 * 60 * 1000
	DirtyDebounceMillis uint64 = 30 * 1000
	MaxBackoffMillis    uint64 = 24 * 60 * 60 * 1000
	StallBaseMillis     uint64 = ThrottleMillis
	MaxStallMillis      uint64 = 6 * 60 * 60 * 1000
)

type Mode string

const (
	ModeNone     Mode = "none"
	ModeUpload   Mode = "upload"
	ModeDownload Mode = "download"
	ModeMerge    Mode = "merge"
)

type Choice string

const (
	ChoiceMerge    Choice = "merge"
	ChoiceUseCloud Choice = "use_cloud"
)

func ValidTrigger(value string) bool {
	switch value {
	case "active", "enable", "choice", "manual":
		return true
	default:
		return false
	}
}

func ValidChoice(value string) bool {
	switch value {
	case string(ChoiceMerge), string(ChoiceUseCloud), "disable":
		return true
	default:
		return false
	}
}

func FirstRun(cloudHasData bool, choice *Choice) (Mode, bool) {
	if !cloudHasData {
		return ModeUpload, true
	}
	if choice == nil {
		return ModeNone, false
	}
	if *choice == ChoiceMerge {
		return ModeMerge, true
	}
	return ModeDownload, true
}

func Incremental(cloudChanged, localDirty bool) Mode {
	switch {
	case cloudChanged && localDirty:
		return ModeMerge
	case cloudChanged:
		return ModeDownload
	case localDirty:
		return ModeUpload
	default:
		return ModeNone
	}
}

func CloudChanged(cursor *int64, revision int64) bool {
	return cursor == nil || *cursor != revision
}

func Due(nowMillis uint64, lastAttempt *uint64, anyDirty bool) bool {
	if lastAttempt == nil || *lastAttempt > nowMillis {
		return true
	}
	elapsed := nowMillis - *lastAttempt
	return elapsed >= ThrottleMillis || anyDirty && elapsed >= DirtyDebounceMillis
}

func StallDuration(rounds uint32) time.Duration {
	if rounds == 0 {
		rounds = 1
	}
	shift := rounds - 1
	if shift > 16 {
		shift = 16
	}
	millis := StallBaseMillis << shift
	if millis > MaxStallMillis {
		millis = MaxStallMillis
	}
	return time.Duration(millis) * time.Millisecond
}

func PromptDue(nowMillis uint64, promptedAt *uint64, force bool) bool {
	if promptedAt == nil || force || *promptedAt > nowMillis {
		return true
	}
	return nowMillis-*promptedAt >= ThrottleMillis
}

func UseCloudProtected(cloudRevision int64, cloudHasData, localHasData bool) bool {
	return (cloudRevision == 0 || !cloudHasData) && localHasData
}

func CloudCleared(basePresent bool, cursor *int64, revision int64, cloudEmpty bool) bool {
	return basePresent && cursor != nil && *cursor != revision && cloudEmpty
}

func DictionaryFirstRun(cloudHasData, localHasWords bool, choice *Choice) (Mode, bool) {
	mode, ok := FirstRun(cloudHasData, choice)
	if !ok {
		return ModeNone, false
	}
	if mode == ModeMerge && !localHasWords {
		return ModeDownload, true
	}
	return mode, true
}

func UploadBlocked(pendingQueueCount int, snapshotPending bool) bool {
	return pendingQueueCount > 0 || snapshotPending
}

func PreferenceValueDigest(value prefs.AccountPreferenceValue) string {
	data, err := sjson.Marshal(value)
	if err != nil {
		return ""
	}
	digest := sha256.Sum256(data)
	return hex.EncodeToString(digest[:])
}

func PreferenceDigests(settings map[string]prefs.AccountPreferenceValue) map[string]string {
	digests := make(map[string]string, len(settings))
	for key, value := range settings {
		digests[key] = PreferenceValueDigest(value)
	}
	return digests
}

func MergeSettings(cloud, local map[string]prefs.AccountPreferenceValue, base map[string]string) map[string]prefs.AccountPreferenceValue {
	merged := make(map[string]prefs.AccountPreferenceValue, len(cloud)+len(local))
	for key, value := range cloud {
		merged[key] = value
	}
	for key, value := range local {
		digest := PreferenceValueDigest(value)
		if base == nil || base[key] != digest {
			merged[key] = value
		}
	}
	return merged
}
