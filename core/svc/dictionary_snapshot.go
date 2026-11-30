// 词库快照与输入习惯文件的只读校验和排队（`crates/host-api/src/dictionary.rs` 的 `InspectSnapshot`、`InspectHabits`、`QueueLearningMerge`、`QueueHabitsMerge`）：这几项只读写 `preferences` 下的文件，不碰 Engine，因此由 Go 直接处理。真正把排队下来的文件合并进本机词库仍由 Rust 的 Engine 完成。
package svc

import (
	"encoding/json"

	"msime/core/base/pathtrust"
	"msime/core/base/serde"
	"msime/core/dictionary/snapshot"
)

type dictionaryInspectSnapshotAction struct {
	_         serde.Serde `serde:"InspectSnapshot,deny_unknown_fields"`
	Operation string      `serde:"operation"`
	Source    string      `serde:"source"`
}

type dictionaryQueueLearningMergeAction struct {
	_         serde.Serde `serde:"QueueLearningMerge,deny_unknown_fields"`
	Operation string      `serde:"operation"`
	Source    string      `serde:"source"`
}

type dictionaryInspectHabitsAction struct {
	_         serde.Serde `serde:"InspectHabits,deny_unknown_fields"`
	Operation string      `serde:"operation"`
	Source    string      `serde:"source"`
}

type dictionaryQueueHabitsMergeAction struct {
	_         serde.Serde `serde:"QueueHabitsMerge,deny_unknown_fields"`
	Operation string      `serde:"operation"`
	Source    string      `serde:"source"`
}

// dictionarySnapshotCall 处理快照与输入习惯文件的校验和排队。其余操作返回 false，由后面的处理器或 Rust 接手。
func dictionarySnapshotCall(optionsRaw, actionRaw []byte) ([]byte, bool) {
	var operation struct {
		Operation string `json:"operation"`
	}
	if json.Unmarshal(actionRaw, &operation) != nil {
		return nil, false
	}
	switch operation.Operation {
	case "inspect_snapshot", "queue_learning_merge", "inspect_habits", "queue_habits_merge":
	default:
		return nil, false
	}
	var options dictionaryHostOptions
	var inspectSnapshot dictionaryInspectSnapshotAction
	var queueLearning dictionaryQueueLearningMergeAction
	var inspectHabits dictionaryInspectHabitsAction
	var queueHabits dictionaryQueueHabitsMergeAction
	valid := serde.Parse(optionsRaw, &options) == nil && options.edition() != nil
	switch operation.Operation {
	case "inspect_snapshot":
		valid = valid && serde.Parse(actionRaw, &inspectSnapshot) == nil
	case "queue_learning_merge":
		valid = valid && serde.Parse(actionRaw, &queueLearning) == nil
	case "inspect_habits":
		valid = valid && serde.Parse(actionRaw, &inspectHabits) == nil
	case "queue_habits_merge":
		valid = valid && serde.Parse(actionRaw, &queueHabits) == nil
	}
	if !valid {
		return Err("invalid dictionary request", nil), true
	}
	if options.APIVersion != 1 {
		return Err("unsupported host API version", nil), true
	}
	if options.Preferences.Validate() != nil {
		return Err("invalid dictionary options", nil), true
	}
	preferences := ""
	if options.PreferencesDirectory != nil && pathtrust.IsAbs(*options.PreferencesDirectory) {
		preferences = *options.PreferencesDirectory
	}
	switch operation.Operation {
	case "inspect_snapshot":
		metadata, err := snapshot.Inspect(inspectSnapshot.Source)
		if err != nil {
			return Err(err.Error(), nil), true
		}
		return OK(metadata), true
	case "queue_learning_merge":
		if preferences == "" {
			return Err("personal dictionary shared directory unavailable", nil), true
		}
		value, err := snapshot.QueueLearningMerge(preferences, queueLearning.Source)
		if err != nil {
			return Err(err.Error(), nil), true
		}
		return OK(value), true
	case "inspect_habits":
		habits, err := snapshot.InspectHabits(inspectHabits.Source)
		if err != nil {
			return Err(err.Error(), nil), true
		}
		return OK(map[string]any{"habits": habits}), true
	case "queue_habits_merge":
		if preferences == "" {
			return Err("personal dictionary shared directory unavailable", nil), true
		}
		value, err := snapshot.QueueHabitsMerge(preferences, queueHabits.Source)
		if err != nil {
			return Err(err.Error(), nil), true
		}
		return OK(value), true
	}
	return nil, false
}
