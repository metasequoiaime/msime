// SPDX-License-Identifier: MPL-2.0

package msimeengine

import "runtime"

type dictionaryHabitsMergeFunctions struct {
	merge func(*cPaths, uint32, uintptr, uintptr, **byte) int32
}

var dictionaryHabitsMergeGroup = registerGroup(&group{
	name:  "dictionary_habits_merge",
	minor: 26,
	table: func() (any, []groupSymbol) {
		table := new(dictionaryHabitsMergeFunctions)
		return table, []groupSymbol{{"msime_engine_dictionary_learning_habits_merge", &table.merge}}
	},
})

// DictionaryHabitsMerge 合并一份输入习惯备份并返回 Engine 统计。
func (l *Library) DictionaryHabitsMerge(paths Paths, maximumRecords uint32, stream SnapshotRecordStream) (string, error) {
	table, err := groupTable[*dictionaryHabitsMergeFunctions](l, dictionaryHabitsMergeGroup, "msime_engine_dictionary_learning_habits_merge")
	if err != nil {
		return "", err
	}
	if stream == nil {
		return "", &Error{Function: "msime_engine_dictionary_learning_habits_merge", Status: StatusNull, Message: "stream is nil"}
	}
	context := snapshotStageCallbacks.next.Add(1)
	snapshotStageCallbacks.Lock()
	snapshotStageCallbacks.items[context] = stream
	snapshotStageCallbacks.Unlock()
	defer func() {
		snapshotStageCallbacks.Lock()
		delete(snapshotStageCallbacks.items, context)
		snapshotStageCallbacks.Unlock()
	}()
	var pinner runtime.Pinner
	defer pinner.Unpin()
	c := paths.c(&pinner)
	var output *byte
	err = l.call("msime_engine_dictionary_learning_habits_merge", func() int32 {
		return table.merge(&c, maximumRecords, snapshotStageCallback(), context, &output)
	})
	if err != nil {
		return "", err
	}
	return l.takeString(output), nil
}
