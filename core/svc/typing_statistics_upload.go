package svc

import (
	"errors"
	"io/fs"
	"sort"
	"strings"

	"msime/core/base/boundedio"
	"msime/core/base/filelock"
	"msime/core/base/sjson"
	"msime/core/base/storage"
	"uuid"
)

const (
	typingStatisticsUploadStateFile  = "typing-statistics-upload.json"
	typingStatisticsUploadStateLimit = 4096
)

type typingStatisticsUploadState struct {
	Enabled      bool   `json:"enabled"`
	Device       string `json:"device"`
	LastUploadMs uint64 `json:"lastUploadMs"`
}

func typingStatisticsUploadStatus(directory string) []byte {
	state, err := typingStatisticsReadUploadState(directory)
	if err != nil {
		return Err("storage", nil)
	}
	return OK(typingStatisticsUploadStatusValue(state))
}

func typingStatisticsSetUploadEnabled(directory string, enabled bool) []byte {
	state, err := typingStatisticsSetUploadEnabledState(directory, enabled)
	if err != nil {
		return Err("storage", nil)
	}
	return OK(typingStatisticsUploadStatusValue(state))
}

func typingStatisticsSetUploadEnabledState(directory string, enabled bool) (typingStatisticsUploadState, error) {
	return typingStatisticsWithUploadState(directory, func(state *typingStatisticsUploadState) bool {
		state.Enabled = enabled
		if enabled && state.Device == "" {
			state.Device = strings.ReplaceAll(uuid.New().String(), "-", "")
		}
		if !enabled {
			state.LastUploadMs = 0
		}
		return true
	})
}

func typingStatisticsUploadStatusValue(state typingStatisticsUploadState) map[string]any {
	var lastUpload any
	if state.LastUploadMs > 0 {
		lastUpload = state.LastUploadMs
	}
	return map[string]any{"enabled": state.Enabled, "lastUploadMs": lastUpload}
}

func typingStatisticsReadUploadState(directory string) (typingStatisticsUploadState, error) {
	return typingStatisticsWithUploadState(directory, nil)
}

func typingStatisticsWithUploadState(directory string, mutate func(*typingStatisticsUploadState) bool) (typingStatisticsUploadState, error) {
	var state typingStatisticsUploadState
	if err := storage.RejectSymlink(directory); err != nil {
		return state, err
	}
	real, err := storage.CreateDirectoryAndCheck(directory)
	if err != nil || !real {
		return state, errors.New("typing statistics directory is invalid")
	}
	root, err := storage.OpenPrivateDirectory(directory)
	if err != nil {
		return state, err
	}
	defer root.Close()
	lockFile, err := root.OpenLockFile(typingStatisticsEnabledLockName)
	if err != nil {
		return state, err
	}
	lock, err := filelock.Exclusive(lockFile)
	if err != nil {
		return state, err
	}
	defer lock.Release()
	file, err := root.OpenFile(typingStatisticsUploadStateFile)
	if errors.Is(err, fs.ErrNotExist) {
		state = typingStatisticsUploadState{}
	} else if err != nil {
		return state, err
	} else {
		data, readErr := boundedio.ReadBoundedFile(file, typingStatisticsUploadStateLimit, func() error {
			return errors.New("typing statistics upload state too large")
		})
		_ = file.Close()
		if readErr != nil {
			return state, readErr
		}
		if sjson.Unmarshal(data, &state) != nil {
			state = typingStatisticsUploadState{}
		}
	}
	if mutate == nil {
		return state, nil
	}
	if !mutate(&state) {
		return state, nil
	}
	data, err := sjson.Marshal(state)
	if err != nil || len(data) > typingStatisticsUploadStateLimit {
		return state, errors.New("typing statistics upload state is invalid")
	}
	if err := root.WriteFile(typingStatisticsUploadStateFile, data); err != nil {
		return state, err
	}
	return state, nil
}

const (
	typingStatisticsUploadDays       = 7
	typingStatisticsUploadWindowDays = 60
	typingStatisticsUploadIntervalMs = 10 * 60 * 1000
	typingStatisticsUploadMaxDay     = 10_000_000
	typingStatisticsUploadMaxRank    = 1_000_000_000
	typingStatisticsUploadMaxKeys    = 32
)

type typingStatisticsUploadDay struct {
	Day          string            `json:"day"`
	Characters   uint64            `json:"characters"`
	ActiveSecond uint64            `json:"active_seconds"`
	Hours        []uint64          `json:"hours,omitempty"`
	Categories   map[string]uint64 `json:"categories,omitempty"`
	Sources      map[string]uint64 `json:"sources,omitempty"`
}

type typingStatisticsUploadSelections struct {
	Ranks  []uint64 `json:"ranks"`
	Beyond uint64   `json:"beyond"`
}

type typingStatisticsUploadPayload struct {
	Device     string                            `json:"device"`
	Platform   string                            `json:"platform"`
	Days       []typingStatisticsUploadDay       `json:"days"`
	Selections *typingStatisticsUploadSelections `json:"selections,omitempty"`
}

func typingStatisticsUploadRequest(directory, day, platform string, force bool, nowMs uint64) []byte {
	body, device, skip, err := typingStatisticsPrepareUpload(directory, day, platform, force, nowMs)
	if err != nil {
		return Err("storage", nil)
	}
	if skip != "" {
		return OK(map[string]string{"skip": skip})
	}
	var payload typingStatisticsUploadPayload
	if err := sjson.Unmarshal(body, &payload); err != nil {
		return Err("storage", nil)
	}
	return OK(map[string]any{
		"method": "PUT",
		"path":   "/v1/users/me/typing-statistics",
		"device": device,
		"body":   payload,
	})
}

func typingStatisticsPrepareUpload(directory, day, platform string, force bool, nowMs uint64) ([]byte, string, string, error) {
	state, err := typingStatisticsReadUploadState(directory)
	if err != nil {
		return nil, "", "", err
	}
	if !state.Enabled || state.Device == "" {
		return nil, "", "disabled", nil
	}
	if !force && nowMs >= state.LastUploadMs && nowMs-state.LastUploadMs < typingStatisticsUploadIntervalMs {
		return nil, "", "not_due", nil
	}
	statistics, _, _, err := typingStatisticsWithLock(directory, nil)
	if err != nil {
		return nil, "", "", err
	}
	payload, ok := typingStatisticsBuildUpload(statistics, day, state.Device, platform)
	if !ok {
		return nil, "", "nothing", nil
	}
	body, err := sjson.Marshal(payload)
	if err != nil {
		return nil, "", "", err
	}
	return body, state.Device, "", nil
}

func typingStatisticsRecordUpload(directory, device string, nowMs uint64) []byte {
	state, err := typingStatisticsRecordUploadState(directory, device, nowMs)
	if err != nil {
		return Err("storage", nil)
	}
	return OK(typingStatisticsUploadStatusValue(state))
}

func typingStatisticsRecordUploadState(directory, device string, nowMs uint64) (typingStatisticsUploadState, error) {
	return typingStatisticsWithUploadState(directory, func(state *typingStatisticsUploadState) bool {
		if state.Enabled && device != "" && state.Device == device {
			state.LastUploadMs = nowMs
			return true
		}
		return false
	})
}

func typingStatisticsBuildUpload(document map[string]any, day, device, platform string) (typingStatisticsUploadPayload, bool) {
	earliest := typingStatisticsShiftDay(day, -typingStatisticsUploadWindowDays)
	if earliest == "" || !typingStatisticsValidDay(day) {
		return typingStatisticsUploadPayload{}, false
	}
	daysValue, _ := document["days"].(map[string]any)
	dailyActive, _ := document["dailyActiveMs"].(map[string]any)
	dailyHours, _ := document["dailyHours"].(map[string]any)
	dailyDetails, _ := document["dailyDetails"].(map[string]any)
	dayNames := make([]string, 0, len(daysValue))
	for name, rawCount := range daysValue {
		count := typingStatisticsNumber(rawCount)
		if name >= earliest && name <= day && count > 0 && count <= typingStatisticsUploadMaxDay {
			dayNames = append(dayNames, name)
		}
	}
	sort.Strings(dayNames)
	if len(dayNames) > typingStatisticsUploadDays {
		dayNames = dayNames[len(dayNames)-typingStatisticsUploadDays:]
	}
	if len(dayNames) == 0 {
		return typingStatisticsUploadPayload{}, false
	}
	result := typingStatisticsUploadPayload{Device: device, Platform: typingStatisticsUploadPlatform(platform)}
	for _, name := range dayNames {
		item := typingStatisticsUploadDay{Day: name, Characters: typingStatisticsNumber(daysValue[name])}
		item.ActiveSecond = minUint64(typingStatisticsNumber(dailyActive[name])/1000, 24*60*60)
		if hours, ok := typingStatisticsUploadHours(dailyHours[name]); ok {
			item.Hours = hours
		}
		if details, ok := dailyDetails[name].(map[string]any); ok {
			if values, ok := details["characters"].(map[string]any); ok {
				item.Categories = typingStatisticsUploadCounts(values)
			}
			if values, ok := details["sources"].(map[string]any); ok {
				item.Sources = typingStatisticsUploadCounts(values)
			}
		}
		result.Days = append(result.Days, item)
	}
	if selections, ok := typingStatisticsUploadSelection(document["selections"]); ok {
		result.Selections = &selections
	}
	return result, true
}

func typingStatisticsUploadPlatform(platform string) string {
	switch platform {
	case "windows", "macos", "linux", "android", "ios", "harmony":
		return platform
	default:
		return ""
	}
}

func typingStatisticsUploadHours(value any) ([]uint64, bool) {
	values, ok := value.([]any)
	if !ok || len(values) != 24 {
		return nil, false
	}
	hours := make([]uint64, len(values))
	for i, value := range values {
		hours[i] = typingStatisticsNumber(value)
		if hours[i] > typingStatisticsUploadMaxDay {
			return nil, false
		}
	}
	return hours, true
}

func typingStatisticsUploadCounts(values map[string]any) map[string]uint64 {
	type counted struct {
		key   string
		count uint64
	}
	kept := make([]counted, 0, len(values))
	for key, rawCount := range values {
		count := typingStatisticsNumber(rawCount)
		if count == 0 || count > typingStatisticsUploadMaxDay || !typingStatisticsUploadKey(key) {
			continue
		}
		kept = append(kept, counted{key: key, count: count})
	}
	sort.Slice(kept, func(i, j int) bool {
		if kept[i].count != kept[j].count {
			return kept[i].count > kept[j].count
		}
		return kept[i].key < kept[j].key
	})
	if len(kept) > typingStatisticsUploadMaxKeys {
		kept = kept[:typingStatisticsUploadMaxKeys]
	}
	result := make(map[string]uint64, len(kept))
	for _, item := range kept {
		result[item.key] = item.count
	}
	return result
}

func typingStatisticsUploadKey(key string) bool {
	if len(key) == 0 || len(key) > 32 || (key[0] < 'A' || key[0] > 'Z') && (key[0] < 'a' || key[0] > 'z') {
		return false
	}
	for i := 1; i < len(key); i++ {
		value := key[i]
		if (value < 'A' || value > 'Z') && (value < 'a' || value > 'z') && (value < '0' || value > '9') && value != '_' {
			return false
		}
	}
	return true
}

func typingStatisticsUploadSelection(value any) (typingStatisticsUploadSelections, bool) {
	object, ok := value.(map[string]any)
	if !ok {
		return typingStatisticsUploadSelections{}, false
	}
	ranksValue, _ := object["ranks"].([]any)
	beyond := typingStatisticsNumber(object["beyond"])
	ranks := make([]uint64, len(ranksValue))
	var total uint64
	for i, value := range ranksValue {
		ranks[i] = typingStatisticsNumber(value)
		if ranks[i] > typingStatisticsUploadMaxRank || total > ^uint64(0)-ranks[i] {
			return typingStatisticsUploadSelections{}, false
		}
		total += ranks[i]
	}
	if beyond > typingStatisticsUploadMaxRank || total > ^uint64(0)-beyond {
		return typingStatisticsUploadSelections{}, false
	}
	total += beyond
	if total == 0 {
		return typingStatisticsUploadSelections{}, false
	}
	return typingStatisticsUploadSelections{Ranks: ranks, Beyond: beyond}, true
}
