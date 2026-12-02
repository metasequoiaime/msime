package cloudsync

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"path/filepath"
	"sort"
	"strconv"
	"time"

	"msime/core/base/filelock"
	"msime/core/base/pathtrust"
	"msime/core/base/storage"
	"msime/core/dictionary/snapshot"
)

// ImportIOSLegacy 导入 iOS 第一版云同步状态。旧状态只包含设置和常用语进度，
// 导入后的词库、皮肤库仍按首次同步处理。
func ImportIOSLegacy(stateDirectory string, record map[string]any, now time.Time) (map[string]any, error) {
	if !pathtrust.IsAbs(stateDirectory) {
		return nil, ErrInvalid
	}
	valid, version := validIOSLegacyRecord(record)
	if !valid || version != 1 {
		return adoptImported(stateDirectory, nil, now)
	}
	accountID, _ := record["accountID"].(string)
	enabled, _ := record["enabled"].(bool)
	imported := map[string]any{
		"version":    2,
		"enabled":    enabled && accountID != "",
		"account_id": accountID,
		"sections":   map[string]any{},
	}
	if value, ok := legacyTimeMillis(record["lastAttempt"]); ok {
		imported["last_attempt_ms"] = value
	}
	if value, ok := legacyTimeMillis(record["lastSynced"]); ok {
		imported["last_synced_ms"] = value
	}
	if value, ok := legacyTimeMillis(record["promptedAt"]); ok {
		imported["prompted_at_ms"] = value
	}
	sections := imported["sections"].(map[string]any)
	cursors, _ := record["cursors"].(map[string]any)
	generations, _ := record["generations"].(map[string]any)
	cleans, _ := record["cleans"].(map[string]any)
	for _, name := range []string{"settings", "phrases"} {
		section := map[string]any{}
		if cursor, ok := cursors[name].(string); ok {
			if value, valid := legacyCursor(cursor); valid {
				section["cursor"] = value
			}
		}
		if value, ok := unsignedInteger(generations[name]); ok {
			section["generation"] = value
		}
		if value, ok := unsignedInteger(cleans[name]); ok {
			section["clean"] = value
		}
		sections[name] = section
	}
	phrases := sections["phrases"].(map[string]any)
	if values, ok := legacyStrings(record["unheldPhrases"]); ok {
		digests := make(map[string]struct{}, len(values))
		for _, value := range values {
			digest := sha256.Sum256([]byte(value))
			digests[hex.EncodeToString(digest[:])] = struct{}{}
		}
		if len(digests) > 0 {
			values := make([]string, 0, len(digests))
			for digest := range digests {
				values = append(values, digest)
			}
			sort.Strings(values)
			unheld := make([]any, len(values))
			for index, value := range values {
				unheld[index] = value
			}
			phrases["unheld"] = unheld
		}
	}
	return adoptImported(stateDirectory, imported, now)
}

// ImportAndroidLegacy 导入 Android 旧版 SharedPreferences 中的云同步状态。
// 快照队列仍未激活的词库请求会把游标改为 activation，避免首次同步错误地覆盖云端。
func ImportAndroidLegacy(stateDirectory string, sync, status map[string]any, snapshotQueueDirectory string, now time.Time) (map[string]any, error) {
	if !pathtrust.IsAbs(stateDirectory) {
		return nil, ErrInvalid
	}
	if sync == nil {
		return adoptImported(stateDirectory, nil, now)
	}
	accountID, _ := sync["account_id"].(string)
	loginKind, _ := sync["login_kind"].(string)
	validLoginKind := loginKind == "google" || loginKind == "apple" || loginKind == "email"
	enabled, _ := sync["enabled"].(bool)
	imported := map[string]any{
		"version":    2,
		"enabled":    enabled && validLoginKind && accountID != "",
		"account_id": accountID,
		"sections":   map[string]any{},
	}
	if value, ok := unsignedInteger(sync["last_synced_at"]); ok && value > 0 {
		imported["last_synced_ms"] = value
	}
	sections := imported["sections"].(map[string]any)
	for _, name := range []string{"settings", "skins", "phrases", "dictionary"} {
		section := map[string]any{}
		if cursor, ok := sync["cursor_"+name].(string); ok {
			if value, valid := legacyCursor(cursor); valid {
				section["cursor"] = value
			}
		}
		if value, ok := unsignedInteger(sync["gen_"+name]); ok {
			section["generation"] = value
		}
		if value, ok := unsignedInteger(sync["clean_"+name]); ok {
			section["clean"] = value
		}
		sections[name] = section
	}
	phrases := sections["phrases"].(map[string]any)
	if values, ok := legacyStrings(sync["phrases_unheld"]); ok {
		digests := make(map[string]struct{}, len(values))
		for _, value := range values {
			digest := sha256.Sum256([]byte(value))
			digests[hex.EncodeToString(digest[:])] = struct{}{}
		}
		if len(digests) > 0 {
			values := make([]string, 0, len(digests))
			for digest := range digests {
				values = append(values, digest)
			}
			sort.Strings(values)
			unheld := make([]any, len(values))
			for index, value := range values {
				unheld[index] = value
			}
			phrases["unheld"] = unheld
		}
	}
	if status != nil {
		if statusGeneration, statusOK := unsignedInteger(status["binding_generation"]); statusOK {
			if syncGeneration, syncOK := unsignedInteger(sync["binding_generation"]); syncOK && statusGeneration == syncGeneration {
				if value, ok := unsignedInteger(status["last_attempt"]); ok && value > 0 {
					imported["last_attempt_ms"] = value
				}
				if value, ok := unsignedInteger(status["prompted_at"]); ok && value > 0 {
					imported["prompted_at_ms"] = value
				}
				if trimmed, ok := status["skins_trimmed"].(bool); ok && trimmed {
					imported["notices"] = map[string]any{"skins_trimmed": true}
				}
			}
		}
	}
	if dictionary, _ := sections["dictionary"].(map[string]any); dictionary["cursor"] != nil {
		activation := ""
		if snapshotQueueDirectory != "" {
			if state, err := snapshot.Read(snapshotQueueDirectory); err == nil && state.Request != nil && state.Request.AccountID == accountID && state.Request.Status != snapshot.StatusApplied {
				activation = state.Request.ID.String()
			}
		}
		if activation == "" {
			delete(dictionary, "cursor")
		} else {
			dictionary["activation"] = activation
		}
	}
	return adoptImported(stateDirectory, imported, now)
}

func validIOSLegacyRecord(record map[string]any) (bool, uint64) {
	version, ok := unsignedInteger(record["version"])
	if !ok {
		return false, 0
	}
	if value, present := record["enabled"]; present {
		if _, ok := value.(bool); !ok {
			return false, version
		}
	}
	if value, present := record["accountID"]; present {
		if _, ok := value.(string); !ok {
			return false, version
		}
	}
	for _, name := range []string{"cursors", "generations", "cleans"} {
		value, present := record[name]
		if !present {
			continue
		}
		entries, ok := value.(map[string]any)
		if !ok {
			return false, version
		}
		for _, entry := range entries {
			switch name {
			case "cursors":
				if _, ok := entry.(string); !ok {
					return false, version
				}
			default:
				if _, ok := unsignedInteger(entry); !ok {
					return false, version
				}
			}
		}
	}
	if value, present := record["unheldPhrases"]; present {
		if _, ok := legacyStrings(value); !ok {
			return false, version
		}
	}
	for _, name := range []string{"lastAttempt", "lastSynced", "promptedAt"} {
		if value, present := record[name]; present && value != nil {
			if _, ok := value.(string); !ok {
				return false, version
			}
		}
	}
	return true, version
}

func legacyStrings(value any) ([]string, bool) {
	switch values := value.(type) {
	case []string:
		return values, true
	case []any:
		texts := make([]string, len(values))
		for index, value := range values {
			text, ok := value.(string)
			if !ok {
				return nil, false
			}
			texts[index] = text
		}
		return texts, true
	default:
		return nil, false
	}
}

func unsignedInteger(value any) (uint64, bool) {
	switch number := value.(type) {
	case uint:
		return uint64(number), true
	case uint8:
		return uint64(number), true
	case uint16:
		return uint64(number), true
	case uint32:
		return uint64(number), true
	case uint64:
		return number, true
	case int:
		return uint64(number), number >= 0
	case int8:
		return uint64(number), number >= 0
	case int16:
		return uint64(number), number >= 0
	case int32:
		return uint64(number), number >= 0
	case int64:
		return uint64(number), number >= 0
	case json.Number:
		parsed, err := strconv.ParseUint(string(number), 10, 64)
		return parsed, err == nil
	default:
		return 0, false
	}
}

func adoptImported(stateDirectory string, imported map[string]any, now time.Time) (map[string]any, error) {
	directory := filepath.Join(stateDirectory, directoryName)
	ok, err := storage.CreateDirectoryAndCheck(directory)
	if err != nil || !ok {
		return nil, ErrStorage
	}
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
	state, err := readState(private)
	if err != nil {
		return nil, err
	}
	accepted := imported != nil && !boolValue(state["import_closed"]) && !boolValue(state["enabled"])
	currentAccount, _ := state["account_id"].(string)
	importedAccount, _ := imported["account_id"].(string)
	accepted = accepted && (currentAccount == "" || currentAccount == importedAccount)
	sections, _ := state["sections"].(map[string]any)
	for _, name := range []string{"settings", "skins", "phrases", "dictionary"} {
		section, _ := sections[name].(map[string]any)
		if section != nil {
			if cursor, exists := section["cursor"]; exists && cursor != nil {
				accepted = false
			}
		}
	}
	if accepted {
		imported["binding_generation"] = numberValue(state["binding_generation"]) + 1
		imported["state_version"] = numberValue(state["state_version"]) + 1
		imported["import_closed"] = true
		if err := writeState(private, imported); err != nil {
			return nil, err
		}
		state = imported
	}
	return map[string]any{
		"imported": accepted,
		"status":   statusValue(state, uint64(maxInt64(now.UnixMilli(), 0))),
	}, nil
}

func legacyCursor(value string) (int64, bool) {
	parsed, err := strconv.ParseInt(value, 10, 64)
	return parsed, err == nil && parsed >= 0
}

func legacyTimeMillis(value any) (uint64, bool) {
	text, ok := value.(string)
	if !ok || text == "" || len(text) > 64 {
		return 0, false
	}
	parsed, err := time.Parse(time.RFC3339Nano, text)
	if err != nil || parsed.UnixMilli() < 0 {
		return 0, false
	}
	return uint64(parsed.UnixMilli()), true
}
