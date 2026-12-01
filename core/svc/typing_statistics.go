package svc

import (
	"encoding/json"
	"errors"
	"io/fs"
	"time"
	"uuid"

	"msime/core/base/boundedio"
	"msime/core/base/filelock"
	"msime/core/base/pathtrust"
	"msime/core/base/sjson"
	"msime/core/base/storage"
	"msime/core/base/text"
	"msime/core/wire"
)

const (
	typingStatisticsDirectoryLimit = 16 * 1024
	typingStatisticsRequestLimit   = 64 * 1024
	typingStatisticsDocumentLimit  = 64 * 1024 * 1024
)

func init() { addArea("typing_statistics", typingStatisticsRegister) }

func typingStatisticsRegister(c *wire.Core, d *Deps) {
	Handle(c, Spec{Name: "typing_statistics", Shape: wire.ShapeBuf, Args: []wire.Arg{{Name: "request", Enc: wire.EncJSON}}}, func(r *Request) []byte {
		return typingStatistics(r, d)
	})
}

func typingStatistics(r *Request, d *Deps) []byte {
	if len(r.Params) == 0 || len(r.Params) > typingStatisticsRequestLimit {
		return Err("invalid typing statistics buffer", nil)
	}
	var request struct {
		sjson.DenyUnknownFields
		Directory string          `json:"directory"`
		Action    json.RawMessage `json:"action"`
		Status    bool            `json:"status"`
	}
	if err := sjson.Unmarshal(r.Params, &request); err != nil {
		return Err("invalid typing statistics request", nil)
	}
	var members map[string]json.RawMessage
	if err := sjson.Unmarshal(r.Params, &members); err != nil {
		return Err("invalid typing statistics request", nil)
	}
	if _, ok := members["directory"]; !ok {
		return Err("invalid typing statistics request", nil)
	}
	if len(request.Directory) > typingStatisticsDirectoryLimit || !pathtrust.IsAbs(request.Directory) {
		return Err("invalid typing statistics directory", nil)
	}
	var operation struct {
		Operation string `json:"operation"`
	}
	if err := sjson.Unmarshal(request.Action, &operation); err != nil {
		return Err("invalid typing statistics request", nil)
	}
	if operation.Operation == "" {
		return Err("invalid typing statistics request", nil)
	}
	if request.Status {
		switch operation.Operation {
		case "load", "set_enabled", "set_retention", "reset":
		case "record", "flush", "record_keys", "summary", "record_voice", "record_skin", "upload_status", "set_upload_enabled", "upload_request", "upload_succeeded":
			return Err("typing statistics status applies to load, set_enabled, set_retention and reset", nil)
		default:
			return Err("invalid typing statistics request", nil)
		}
	}
	switch operation.Operation {
	case "load":
		var action struct {
			sjson.DenyUnknownFields
			Operation string `json:"operation"`
		}
		if err := sjson.Unmarshal(request.Action, &action); err != nil || action.Operation != "load" {
			return Err("invalid typing statistics request", nil)
		}
		return typingStatisticsRead(request.Directory, request.Status)
	case "set_enabled":
		var action struct {
			sjson.DenyUnknownFields
			Operation string `json:"operation"`
			Enabled   *bool  `json:"enabled"`
		}
		if err := sjson.Unmarshal(request.Action, &action); err != nil || action.Operation != "set_enabled" || action.Enabled == nil {
			return Err("invalid typing statistics request", nil)
		}
		return typingStatisticsUpdate(request.Directory, request.Status, func(document map[string]any) bool { document["enabled"] = *action.Enabled; return true })
	case "reset":
		var action struct {
			sjson.DenyUnknownFields
			Operation string `json:"operation"`
		}
		if err := sjson.Unmarshal(request.Action, &action); err != nil || action.Operation != "reset" {
			return Err("invalid typing statistics request", nil)
		}
		return typingStatisticsUpdate(request.Directory, request.Status, func(document map[string]any) bool {
			enabled, _ := document["enabled"].(bool)
			fresh := typingStatisticsDefault()
			fresh["enabled"] = enabled
			fresh["generation"] = typingStatisticsNewGeneration(typingStatisticsNumber(document["generation"]))
			for key := range document {
				delete(document, key)
			}
			for key, value := range fresh {
				document[key] = value
			}
			return true
		})
	case "set_retention":
		var action struct {
			sjson.DenyUnknownFields
			Operation string  `json:"operation"`
			Retention *string `json:"retention"`
			Day       *string `json:"day"`
		}
		if err := sjson.Unmarshal(request.Action, &action); err != nil || action.Operation != "set_retention" || action.Retention == nil || action.Day == nil {
			return Err("invalid typing statistics request", nil)
		}
		if !typingStatisticsValidDay(*action.Day) {
			return Err("invalid typing statistics day", nil)
		}
		return typingStatisticsUpdate(request.Directory, request.Status, func(document map[string]any) bool {
			typingStatisticsApplyRetention(document, *action.Retention, *action.Day)
			return true
		})
	case "record":
		var action struct {
			sjson.DenyUnknownFields
			Operation string `json:"operation"`
			Text      string `json:"text"`
			Source    string `json:"source"`
			Day       string `json:"day"`
			Hour      *uint8 `json:"hour"`
			Quiet     bool   `json:"quiet"`
		}
		if err := sjson.Unmarshal(request.Action, &action); err != nil || action.Operation != "record" || !typingStatisticsActionHasFields(request.Action, "text", "source", "day") {
			return Err("invalid typing statistics request", nil)
		}
		if !typingStatisticsValidDay(action.Day) {
			return Err("invalid typing statistics day", nil)
		}
		if !typingStatisticsValidSource(action.Source) {
			return Err("invalid typing statistics request", nil)
		}
		recorded, _, err := typingStatisticsRecord(request.Directory, action.Text, action.Source, action.Day, action.Hour)
		if err != nil {
			return Err(typingStatisticsRecordErrorCode(err), nil)
		}
		return OK(map[string]any{"recorded": recorded, "milestone": nil})
	case "flush":
		var action struct {
			sjson.DenyUnknownFields
			Operation string `json:"operation"`
		}
		if err := sjson.Unmarshal(request.Action, &action); err != nil || action.Operation != "flush" {
			return Err("invalid typing statistics request", nil)
		}
		if err := typingStatisticsFlushPending(request.Directory); err != nil {
			return Err("storage", nil)
		}
		return OK(nil)
	case "summary":
		var action struct {
			sjson.DenyUnknownFields
			Operation string  `json:"operation"`
			Day       string  `json:"day"`
			UserWords *uint64 `json:"user_words"`
		}
		if err := sjson.Unmarshal(request.Action, &action); err != nil || action.Operation != "summary" {
			return Err("invalid typing statistics request", nil)
		}
		if !typingStatisticsValidDay(action.Day) {
			return Err("invalid typing statistics day", nil)
		}
		var summary typingStatisticsSummary
		var buildErr error
		response := typingStatisticsUpdate(request.Directory, false, func(document map[string]any) bool {
			summary, buildErr = typingStatisticsBuildSummary(document, action.Day, typingStatisticsSummaryInputs{UserWords: action.UserWords})
			if buildErr != nil {
				return false
			}
			enabled, _ := document["enabled"].(bool)
			if !enabled {
				return false
			}
			achievements, ok := document["achievements"].(map[string]any)
			if !ok {
				achievements = map[string]any{}
				document["achievements"] = achievements
			}
			changed := false
			for _, achievement := range summary.Achievements {
				if achievement.UnlockedDay != nil {
					if _, exists := achievements[achievement.ID]; !exists {
						achievements[achievement.ID] = *achievement.UnlockedDay
						changed = true
					}
				}
			}
			return changed
		})
		if !typingStatisticsResponseOK(response) {
			return response
		}
		if buildErr != nil {
			return Err("storage", nil)
		}
		return OK(summary)
	case "record_voice":
		var action struct {
			sjson.DenyUnknownFields
			Operation    string `json:"operation"`
			Day          string `json:"day"`
			Milliseconds uint64 `json:"milliseconds"`
		}
		if err := sjson.Unmarshal(request.Action, &action); err != nil || action.Operation != "record_voice" {
			return Err("invalid typing statistics request", nil)
		}
		if !typingStatisticsValidDay(action.Day) {
			return Err("invalid typing statistics day", nil)
		}
		if action.Milliseconds == 0 || action.Milliseconds > 600000 {
			return Err("typing statistics voice duration is zero or longer than one call may record", nil)
		}
		var recorded uint64
		response := typingStatisticsUpdate(request.Directory, false, func(document map[string]any) bool {
			enabled, _ := document["enabled"].(bool)
			if !enabled {
				return false
			}
			daily, ok := document["dailyVoiceMs"].(map[string]any)
			if !ok {
				daily = map[string]any{}
				document["dailyVoiceMs"] = daily
			}
			before := typingStatisticsNumber(daily[action.Day])
			after := before
			if before >= 86400000 || action.Milliseconds > 86400000-before {
				after = 86400000
			} else {
				after += action.Milliseconds
			}
			recorded = after - before
			daily[action.Day] = after
			changed := recorded > 0
			lastPrunedDay, _ := document["lastPrunedDay"].(string)
			if lastPrunedDay != action.Day {
				retention, _ := document["retention"].(string)
				typingStatisticsApplyRetention(document, retention, action.Day)
				changed = true
			}
			return changed
		})
		if !typingStatisticsResponseOK(response) {
			return response
		}
		return OK(map[string]any{"recorded": recorded})
	case "record_skin":
		var action struct {
			sjson.DenyUnknownFields
			Operation string `json:"operation"`
			ID        string `json:"id"`
		}
		if err := sjson.Unmarshal(request.Action, &action); err != nil || action.Operation != "record_skin" {
			return Err("invalid typing statistics request", nil)
		}
		_, uuidErr := uuid.Parse(action.ID)
		if !text.SafeID(action.ID) && !(len(action.ID) == 36 && uuidErr == nil) {
			return Err("typing statistics skin id is not a skin id", nil)
		}
		var recorded bool
		response := typingStatisticsUpdate(request.Directory, false, func(document map[string]any) bool {
			enabled, _ := document["enabled"].(bool)
			if !enabled {
				return false
			}
			tried, ok := document["skinsTried"].([]any)
			if !ok {
				tried = []any{}
				document["skinsTried"] = tried
			}
			for _, value := range tried {
				if value == action.ID {
					return false
				}
			}
			if len(tried) >= 64 {
				return false
			}
			document["skinsTried"] = append(tried, action.ID)
			recorded = true
			return true
		})
		if !typingStatisticsResponseOK(response) {
			return response
		}
		return OK(map[string]any{"recorded": recorded})
	case "upload_status":
		var action struct {
			sjson.DenyUnknownFields
			Operation string `json:"operation"`
		}
		if err := sjson.Unmarshal(request.Action, &action); err != nil || action.Operation != "upload_status" {
			return Err("invalid typing statistics request", nil)
		}
		return typingStatisticsUploadStatus(request.Directory)
	case "set_upload_enabled":
		var action struct {
			sjson.DenyUnknownFields
			Operation string `json:"operation"`
			Enabled   *bool  `json:"enabled"`
		}
		if err := sjson.Unmarshal(request.Action, &action); err != nil || action.Operation != "set_upload_enabled" || action.Enabled == nil {
			return Err("invalid typing statistics request", nil)
		}
		return typingStatisticsSetUploadEnabled(request.Directory, *action.Enabled)
	case "upload_request":
		var action struct {
			sjson.DenyUnknownFields
			Operation string `json:"operation"`
			Day       string `json:"day"`
			Platform  string `json:"platform"`
			Force     bool   `json:"force"`
		}
		if err := sjson.Unmarshal(request.Action, &action); err != nil || action.Operation != "upload_request" || !typingStatisticsValidDay(action.Day) {
			return Err("invalid typing statistics request", nil)
		}
		return typingStatisticsUploadRequest(request.Directory, action.Day, action.Platform, action.Force, uint64(time.Now().UnixMilli()))
	case "upload_succeeded":
		var action struct {
			sjson.DenyUnknownFields
			Operation string `json:"operation"`
			Device    string `json:"device"`
		}
		if err := sjson.Unmarshal(request.Action, &action); err != nil || action.Operation != "upload_succeeded" {
			return Err("invalid typing statistics request", nil)
		}
		return typingStatisticsRecordUpload(request.Directory, action.Device, uint64(time.Now().UnixMilli()))
	case "record_keys":
		var action struct {
			sjson.DenyUnknownFields
			Operation string            `json:"operation"`
			Day       string            `json:"day"`
			Keys      map[string]uint64 `json:"keys"`
		}
		if err := sjson.Unmarshal(request.Action, &action); err != nil || action.Operation != "record_keys" || action.Keys == nil {
			return Err("invalid typing statistics request", nil)
		}
		if !typingStatisticsValidDay(action.Day) {
			return Err("invalid typing statistics day", nil)
		}
		var presses uint64
		for key, count := range action.Keys {
			if _, ok := typingStatisticsKnownKeys[key]; !ok || count == 0 {
				return Err("typing statistics key id is unknown or its count is zero", nil)
			}
			if count > 9000000000000000-presses {
				return Err("typing statistics count exhausted", nil)
			}
			presses += count
		}
		if presses == 0 {
			return OK(map[string]any{"recorded": uint64(0)})
		}
		var recorded uint64
		var mutationError bool
		response := typingStatisticsUpdate(request.Directory, false, func(document map[string]any) bool {
			enabled, _ := document["enabled"].(bool)
			if !enabled {
				return false
			}
			daily, ok := document["dailyKeys"].(map[string]any)
			if !ok {
				daily = map[string]any{}
				document["dailyKeys"] = daily
			}
			dayKeys, ok := daily[action.Day].(map[string]any)
			if !ok {
				dayKeys = map[string]any{}
				daily[action.Day] = dayKeys
			}
			for key, count := range action.Keys {
				before := typingStatisticsNumber(dayKeys[key])
				if before > 9000000000000000-count {
					mutationError = true
					return false
				}
				dayKeys[key] = before + count
				recorded += count
			}
			lastPrunedDay, _ := document["lastPrunedDay"].(string)
			if lastPrunedDay != action.Day {
				retention, _ := document["retention"].(string)
				typingStatisticsApplyRetention(document, retention, action.Day)
			}
			return recorded > 0
		})
		if !typingStatisticsResponseOK(response) {
			return response
		}
		if mutationError {
			return Err("typing statistics count exhausted", nil)
		}
		return OK(map[string]any{"recorded": recorded})
	default:
		return Err("invalid typing statistics request", nil)
	}
}

func typingStatisticsValidDay(day string) bool {
	parsed, err := time.Parse("2006-01-02", day)
	return err == nil && parsed.Format("2006-01-02") == day
}

func typingStatisticsApplyRetention(document map[string]any, retention, today string) {
	daysToKeep := map[string]int{"30d": 30, "90d": 90, "180d": 180, "365d": 365}[retention]
	if daysToKeep == 0 {
		retention = "forever"
	}
	if daysToKeep > 0 {
		boundary := time.Date(0, 1, 1, 0, 0, 0, 0, time.UTC)
		if parsed, err := time.Parse("2006-01-02", today); err == nil {
			boundary = parsed.AddDate(0, 0, -daysToKeep)
		}
		boundaryDay := boundary.Format("2006-01-02")
		prunedCount := typingStatisticsDeleteOldDays(document, "days", boundaryDay)
		removedDetails := typingStatisticsRemoveOldBreakdowns(document, boundaryDay)
		typingStatisticsSubtractBreakdown(document, removedDetails)
		typingStatisticsDeleteOldDays(document, "dailyDetails", boundaryDay)
		typingStatisticsDeleteOldDays(document, "dailyActiveMs", boundaryDay)
		typingStatisticsDeleteOldDays(document, "dailyHours", boundaryDay)
		typingStatisticsDeleteOldDays(document, "dailyKeys", boundaryDay)
		typingStatisticsDeleteOldDays(document, "dailyVoiceMs", boundaryDay)
		if prunedCount > 0 {
			total := typingStatisticsNumber(document["total"])
			document["total"] = total - minUint64(total, prunedCount)
		}
	}
	document["retention"] = retention
	document["lastPrunedDay"] = today
}

func typingStatisticsRemoveOldBreakdowns(document map[string]any, boundary string) map[string]uint64 {
	removed := map[string]uint64{}
	values, ok := document["dailyDetails"].(map[string]any)
	if !ok {
		return removed
	}
	for day, value := range values {
		if day >= boundary {
			continue
		}
		breakdown, ok := value.(map[string]any)
		if !ok {
			continue
		}
		for _, field := range []string{"characters", "sources"} {
			entries, ok := breakdown[field].(map[string]any)
			if !ok {
				continue
			}
			for key, count := range entries {
				removed[field+"\x00"+key] += typingStatisticsNumber(count)
			}
		}
	}
	return removed
}

func typingStatisticsSubtractBreakdown(document map[string]any, removed map[string]uint64) {
	breakdown, ok := document["detail"].(map[string]any)
	if !ok {
		return
	}
	for _, field := range []string{"characters", "sources"} {
		entries, ok := breakdown[field].(map[string]any)
		if !ok {
			continue
		}
		for key, value := range entries {
			amount := removed[field+"\x00"+key]
			current := typingStatisticsNumber(value)
			if amount >= current {
				entries[key] = uint64(0)
			} else if amount > 0 {
				entries[key] = current - amount
			}
		}
	}
}

func typingStatisticsDeleteOldDays(document map[string]any, field, boundary string) uint64 {
	values, ok := document[field].(map[string]any)
	if !ok {
		return 0
	}
	var removed uint64
	for day, value := range values {
		if day < boundary {
			if field == "days" {
				removed += typingStatisticsNumber(value)
			}
			delete(values, day)
		}
	}
	return removed
}

func typingStatisticsNumber(value any) uint64 {
	switch number := value.(type) {
	case json.Number:
		parsed, err := number.Int64()
		if err == nil && parsed > 0 {
			return uint64(parsed)
		}
	case uint64:
		return number
	case uint32:
		return uint64(number)
	case int:
		if number > 0 {
			return uint64(number)
		}
	case int64:
		if number > 0 {
			return uint64(number)
		}
	case float64:
		if number > 0 {
			return uint64(number)
		}
	}
	return 0
}

func minUint64(left, right uint64) uint64 {
	if left < right {
		return left
	}
	return right
}

func typingStatisticsDefault() map[string]any {
	return map[string]any{
		"enabled": false, "total": 0, "days": map[string]any{},
		"detail":       map[string]any{"characters": map[string]any{}, "sources": map[string]any{}},
		"dailyDetails": map[string]any{}, "selections": map[string]any{"ranks": []any{}, "beyond": 0},
		"dailyActiveMs": map[string]any{}, "dailyHours": map[string]any{}, "lastCommitMs": 0,
		"dailyKeys": map[string]any{}, "retention": "forever", "lastPrunedDay": "",
	}
}

type typingStatisticsDocumentShape struct {
	Enabled       bool                                      `json:"enabled"`
	Total         uint64                                    `json:"total"`
	Days          map[string]uint64                         `json:"days"`
	Detail        typingStatisticsBreakdownShape            `json:"detail"`
	DailyDetails  map[string]typingStatisticsBreakdownShape `json:"dailyDetails"`
	Selections    typingStatisticsSelectionsShape           `json:"selections"`
	DailyActiveMs map[string]uint64                         `json:"dailyActiveMs"`
	DailyHours    map[string][]uint64                       `json:"dailyHours"`
	LastCommitMs  uint64                                    `json:"lastCommitMs"`
	DailyKeys     map[string]map[string]uint64              `json:"dailyKeys"`
	Retention     string                                    `json:"retention"`
	LastPrunedDay string                                    `json:"lastPrunedDay"`
	Generation    uint64                                    `json:"generation"`
	DailyVoiceMs  map[string]uint64                         `json:"dailyVoiceMs"`
	SkinsTried    []string                                  `json:"skinsTried"`
}

type typingStatisticsBreakdownShape struct {
	Characters map[string]uint64 `json:"characters"`
	Sources    map[string]uint64 `json:"sources"`
}

type typingStatisticsSelectionsShape struct {
	Ranks  []uint64 `json:"ranks"`
	Beyond uint64   `json:"beyond"`
}

func typingStatisticsDecode(data []byte, document *map[string]any) error {
	if err := sjson.Unmarshal(data, document); err != nil {
		return err
	}
	var shape typingStatisticsDocumentShape
	return sjson.Unmarshal(data, &shape)
}

func typingStatisticsResponseOK(response []byte) bool {
	var envelope struct {
		OK bool `json:"ok"`
	}
	return json.Unmarshal(response, &envelope) == nil && envelope.OK
}

func typingStatisticsRead(directory string, status bool) []byte {
	result, written, lastWrittenMs, err := typingStatisticsWithLock(directory, nil)
	if err != nil {
		return Err("storage", nil)
	}
	return typingStatisticsEnvelope(result, written, lastWrittenMs, status)
}

func typingStatisticsUpdate(directory string, status bool, mutate func(map[string]any) bool) []byte {
	result, written, lastWrittenMs, err := typingStatisticsWithLock(directory, mutate)
	if err != nil {
		return Err("storage", nil)
	}
	return typingStatisticsEnvelope(result, written, lastWrittenMs, status)
}

func typingStatisticsEnvelope(document map[string]any, written bool, lastWrittenMs *uint64, status bool) []byte {
	if !status {
		return OK(document)
	}
	availability := "neverWritten"
	if written {
		availability = "ready"
	}
	return OK(map[string]any{"statistics": document, "availability": availability, "lastWrittenMs": lastWrittenMs})
}

func typingStatisticsWithLock(directory string, mutate func(map[string]any) bool) (map[string]any, bool, *uint64, error) {
	if err := typingStatisticsFlushPending(directory); err != nil {
		return nil, false, nil, err
	}
	return typingStatisticsWithLockRaw(directory, mutate)
}

func typingStatisticsWithLockRaw(directory string, mutate func(map[string]any) bool) (map[string]any, bool, *uint64, error) {
	if err := storage.RejectSymlink(directory); err != nil {
		return nil, false, nil, err
	}
	real, err := storage.CreateDirectoryAndCheck(directory)
	if err != nil || !real {
		return nil, false, nil, errors.New("typing statistics directory is invalid")
	}
	root, err := storage.OpenPrivateDirectory(directory)
	if err != nil {
		return nil, false, nil, err
	}
	defer root.Close()
	lockFile, err := root.OpenLockFile("typing-statistics.lock")
	if err != nil {
		return nil, false, nil, err
	}
	lock, err := filelock.Exclusive(lockFile)
	if err != nil {
		return nil, false, nil, err
	}
	defer lock.Release()
	file, err := root.OpenFile("typing-statistics.json")
	written := err == nil
	var lastWrittenMs *uint64
	document := typingStatisticsDefault()
	if err == nil {
		lastWrittenMs = typingStatisticsFileMtime(file)
		data, readErr := boundedio.ReadBoundedFile(file, typingStatisticsDocumentLimit, func() error { return errors.New("typing statistics document is too large") })
		_ = file.Close()
		if readErr != nil || typingStatisticsDecode(data, &document) != nil {
			return nil, false, nil, errors.New("typing statistics document is invalid")
		}
	} else if !errors.Is(err, fs.ErrNotExist) {
		return nil, false, nil, err
	}
	if mutate != nil && mutate(document) {
		data, err := sjson.Marshal(document)
		if err != nil || len(data) > typingStatisticsDocumentLimit {
			return nil, false, nil, errors.New("typing statistics document is invalid")
		}
		if err := root.WriteFile("typing-statistics.json", data); err != nil {
			return nil, false, nil, err
		}
		written = true
		file, err := root.OpenFile("typing-statistics.json")
		if err == nil {
			lastWrittenMs = typingStatisticsFileMtime(file)
			_ = file.Close()
		}
	}
	return document, written, lastWrittenMs, nil
}

func typingStatisticsFileMtime(file interface{ Stat() (fs.FileInfo, error) }) *uint64 {
	info, err := file.Stat()
	if err != nil {
		return nil
	}
	modified := info.ModTime()
	if modified.Before(time.Unix(0, 0)) {
		return nil
	}
	value := uint64(modified.UnixNano() / int64(time.Millisecond))
	return &value
}
