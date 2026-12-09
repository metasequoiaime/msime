package cloudsync

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"time"

	"msime/core/account"
	"msime/core/base/filelock"
	"msime/core/base/pathtrust"
	"msime/core/base/sjson"
	"msime/core/base/storage"
	"msime/core/ioskeyboard"
	"msime/core/prefs"
)

const pendingLimit = 4 * 1024 * 1024

var (
	ErrStaleRun         = errors.New("stale_run")
	ErrHostWriteback    = errors.New("host_writeback_required")
	ErrSettingsConflict = errors.New("conflict")
)

// CommitPending 提交不需要宿主写回的 pending.json 进度。
// 包含 settings_document 的记录仍交给原生边界，因为它需要宿主提供实际保存后的文档。
func CommitPending(stateDirectory, accountID, runID string, now time.Time) (map[string]any, error) {
	return commitPending(stateDirectory, accountID, runID, now, nil)
}

// CommitPendingIOS 应用 iOS 宿主保存后的原生设置，再提交同一份 pending 进度。
func CommitPendingIOS(stateDirectory, preferencesDirectory, accountID, runID string, saved ioskeyboard.Preferences, now time.Time) (map[string]any, error) {
	if !pathtrust.IsAbs(preferencesDirectory) {
		return nil, ErrInvalid
	}
	return commitPending(stateDirectory, accountID, runID, now, func(pending map[string]any) error {
		rawDocument, ok := pending["settings_document"]
		if !ok || rawDocument == nil {
			return ErrHostWriteback
		}
		encoded, err := sjson.Marshal(rawDocument)
		if err != nil {
			return ErrStorage
		}
		var document account.Preferences
		if sjson.Unmarshal(encoded, &document) != nil {
			return ErrStorage
		}
		revision, ok := pending["settings_revision"]
		if !ok {
			return ErrSettingsConflict
		}
		store := prefs.NewPreferencesStore(preferencesDirectory)
		current, err := store.Load()
		if err != nil || current.Revision != numberValue(revision) {
			return ErrSettingsConflict
		}
		plan, err := account.IOSPreferencePlanFromCloud(document)
		if err != nil {
			return ErrStorage
		}
		updated := current.Preferences
		if err := plan.ApplyShared(saved, &updated); err != nil {
			return ErrStorage
		}
		if _, err := store.Save(current.Revision, updated); err != nil {
			return ErrSettingsConflict
		}
		return nil
	})
}

func commitPending(stateDirectory, accountID, runID string, now time.Time, hostWriteback func(map[string]any) error) (map[string]any, error) {
	if !pathtrust.IsAbs(stateDirectory) || accountID == "" || runID == "" {
		return nil, ErrInvalid
	}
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
	pending, err := readPending(private)
	if err != nil {
		return nil, ErrStorage
	}
	if pending == nil || stringValue(pending["run_id"]) != runID || !leaseMatches(state, accountID, runID) {
		return nil, ErrStaleRun
	}
	if pending["settings_document"] != nil {
		if hostWriteback == nil {
			return nil, ErrHostWriteback
		}
		if err := hostWriteback(pending); err != nil {
			return nil, err
		}
	}
	progress, ok := pending["progress"].(map[string]any)
	if !ok {
		return nil, ErrStorage
	}
	applyRoundProgress(state, progress, uint64(maxInt64(now.UnixMilli(), 0)))
	state["run"] = nil
	state["state_version"] = numberValue(state["state_version"]) + 1
	if err := writeState(private, state); err != nil {
		return nil, err
	}
	if err := private.RemoveFile("pending.json"); err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, ErrStorage
	}
	return statusValue(state, uint64(maxInt64(now.UnixMilli(), 0))), nil
}

func readPending(directory *storage.Directory) (map[string]any, error) {
	file, err := directory.OpenFile("pending.json")
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, pendingLimit+1))
	if err != nil || len(data) > pendingLimit {
		return nil, errors.New("pending too large")
	}
	var pending map[string]any
	if sjson.Unmarshal(data, &pending) != nil || pending == nil {
		return nil, errors.New("pending malformed")
	}
	return pending, nil
}

func leaseMatches(state map[string]any, accountID, runID string) bool {
	if stringValue(state["account_id"]) != accountID {
		return false
	}
	run, ok := state["run"].(map[string]any)
	return ok && stringValue(run["id"]) == runID && stringValue(run["user_id"]) == accountID && numberValue(run["state_version"]) == numberValue(state["state_version"])
}

func applyRoundProgress(state, progress map[string]any, now uint64) {
	sections, _ := state["sections"].(map[string]any)
	if sections == nil {
		sections = map[string]any{}
		state["sections"] = sections
	}
	changes, _ := progress["sections"].(map[string]any)
	for name, raw := range changes {
		change, ok := raw.(map[string]any)
		if !ok {
			continue
		}
		section, _ := sections[name].(map[string]any)
		if section == nil {
			section = map[string]any{}
			sections[name] = section
		}
		if cursor, ok := numberOptional(change["cursor"]); ok {
			section["cursor"] = cursor
			section["choice"] = nil
		}
		if clean, ok := numberOptional(change["clean_to"]); ok {
			section["clean"] = clean
		}
		if marked, _ := change["mark_dirty"].(bool); marked {
			section["generation"] = numberValue(section["generation"]) + 1
		}
		applyBaseChange(section, change["base"])
		if unheld, ok := change["unheld"]; ok {
			section["unheld"] = unheld
		}
		if cleared, ok := change["cleared"]; ok {
			section["cleared"] = cleared
		}
		applyActivationChange(section, change["activation"])
		applyStallChange(section, change["stall"])
		if outcome, ok := change["outcome"]; ok {
			section["last_outcome"] = outcome
		}
	}
	synced, _ := progress["synced"].(bool)
	if synced {
		state["last_synced_ms"] = now
	}
	if failure, ok := progress["failure"]; ok {
		state["failure"] = failure
	} else if synced {
		state["failure"] = nil
	}
	if notBefore, ok := numberOptional(progress["not_before_ms"]); ok {
		state["not_before_ms"] = notBefore
	} else if numberValue(state["not_before_ms"]) <= now {
		state["not_before_ms"] = nil
	}
	if trimmed, ok := progress["skins_trimmed"]; ok {
		notices, _ := state["notices"].(map[string]any)
		if notices == nil {
			notices = map[string]any{}
			state["notices"] = notices
		}
		notices["skins_trimmed"] = trimmed
	}
	if prompted, _ := progress["prompted"].(bool); prompted {
		state["prompted_at_ms"] = now
	}
	if consumed, _ := progress["consumed_choice"].(bool); consumed {
		state["pending_choice"] = nil
	}
	if choice, ok := progress["kept_choice"]; ok {
		dictionary, _ := sections["dictionary"].(map[string]any)
		if dictionary == nil {
			dictionary = map[string]any{}
			sections["dictionary"] = dictionary
		}
		dictionary["choice"] = choice
	}
}

func applyBaseChange(section map[string]any, raw any) {
	if raw == nil {
		return
	}
	if value, ok := raw.(string); ok && value == "clear" {
		section["base"] = nil
		return
	}
	if value, ok := raw.(map[string]any); ok {
		if set, exists := value["set"]; exists {
			section["base"] = set
		}
	}
}

func applyActivationChange(section map[string]any, raw any) {
	if value, ok := raw.(string); ok && value == "clear" {
		section["activation"] = nil
		return
	}
	if value, ok := raw.(map[string]any); ok {
		if set, exists := value["set"]; exists {
			section["activation"] = set
		}
	}
}

func applyStallChange(section map[string]any, raw any) {
	if value, ok := raw.(string); ok && value == "clear" {
		section["stall"] = nil
		return
	}
	if value, ok := raw.(map[string]any); ok {
		if set, exists := value["set"]; exists {
			section["stall"] = set
		}
	}
}

func numberOptional(value any) (uint64, bool) {
	if value == nil {
		return 0, false
	}
	return numberValue(value), true
}

func stringValue(value any) string {
	parsed, _ := value.(string)
	return parsed
}
