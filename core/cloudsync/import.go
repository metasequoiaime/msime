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
