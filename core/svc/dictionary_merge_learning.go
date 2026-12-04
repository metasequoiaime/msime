package svc

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strconv"

	"msime/core/base/pathtrust"
	"msime/core/base/serde"
	"msime/core/base/storage"
	"msime/core/dictionary/snapshot"
)

const (
	pendingLearningName  = "pending-learning-merge.ndjson"
	claimedLearningName  = "pending-learning-merge.claimed.ndjson"
	attemptsLearningName = "pending-learning-merge.attempts"
	habitsPendingName    = "pending-habits-merge.ndjson"
	habitsClaimedName    = "pending-habits-merge.claimed.ndjson"
	habitsAttemptsName   = "pending-habits-merge.attempts"
)

func dictionaryMergePendingLearningCall(optionsRaw, actionRaw []byte, d *Deps) ([]byte, bool) {
	var operation struct {
		Operation string `json:"operation"`
	}
	if json.Unmarshal(actionRaw, &operation) != nil || operation.Operation != "merge_pending_learning" {
		return nil, false
	}
	var options dictionaryHostOptions
	if serde.Parse(optionsRaw, &options) != nil || options.APIVersion != 1 || options.Preferences.Validate() != nil || options.edition() == nil {
		return Err("invalid dictionary request", nil), true
	}
	if options.PreferencesDirectory == nil || !pathtrust.IsAbs(*options.PreferencesDirectory) || d.AcquireMaintenanceLease == nil || d.DictionaryStateMergeEngine == nil {
		return nil, false
	}
	preferences := *options.PreferencesDirectory
	// 输入习惯仍由 Rust 处理时保留完整旧路径，避免只合并一半后提前删除习惯文件。
	if hasAnyFile(preferences, habitsPendingName, habitsClaimedName, habitsAttemptsName) {
		return nil, false
	}
	value, handled := mergeLearningFile(options, preferences, d)
	return value, handled
}

func mergeLearningFile(options dictionaryHostOptions, preferences string, d *Deps) ([]byte, bool) {
	pending := filepath.Join(preferences, pendingLearningName)
	claimed := filepath.Join(preferences, claimedLearningName)
	attempts := filepath.Join(preferences, attemptsLearningName)
	claimedPresent := filePresent(claimed)
	if !claimedPresent && !filePresent(pending) {
		return OK(map[string]any{"merged": false}), true
	}
	lease, err := d.AcquireMaintenanceLease(options.UserData, options.Dictionaries, 0)
	if err != nil {
		return Err("dictionary maintenance busy", nil), true
	}
	defer lease.Close()
	if !claimedPresent {
		if err := os.Rename(pending, claimed); err != nil {
			return Err("snapshot file unavailable", nil), true
		}
		_ = os.Remove(attempts)
	}
	lines, metadata, err := snapshot.LearningRecordLines(claimed)
	if err != nil {
		_ = os.Remove(claimed)
		_ = os.Remove(attempts)
		return Err(err.Error(), nil), true
	}
	index := 0
	raw, err := d.DictionaryStateMergeEngine.DictionaryStateMerge(options.Resources, options.UserData, options.Cache, options.Dictionaries, true, uint32(maxInt(metadata.EngineRecords, 1)), func(buffer []byte) int64 {
		if index >= len(lines) {
			return 0
		}
		if len(lines[index]) > len(buffer) {
			return -1
		}
		copy(buffer, lines[index])
		index++
		return int64(len(lines[index-1]))
	})
	if err == nil {
		_ = os.Remove(claimed)
		_ = os.Remove(attempts)
		return OK(json.RawMessage(raw)), true
	}
	failures := readAttempts(attempts) + 1
	if failures >= 3 {
		_ = os.Remove(claimed)
		_ = os.Remove(attempts)
		return Err("learning merge abandoned", nil), true
	}
	if storage.ReplacePrivateFile(attempts, []byte(strconv.Itoa(failures))) != nil {
		return Err("snapshot file unavailable", nil), true
	}
	return Err("learning merge rejected", nil), true
}

func hasAnyFile(directory string, names ...string) bool {
	for _, name := range names {
		if filePresent(filepath.Join(directory, name)) {
			return true
		}
	}
	return false
}
func filePresent(path string) bool { _, err := os.Lstat(path); return err == nil }
func readAttempts(path string) int {
	bytes, err := os.ReadFile(path)
	if err != nil {
		return 0
	}
	value, _ := strconv.Atoi(string(bytes))
	return value
}
func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}
