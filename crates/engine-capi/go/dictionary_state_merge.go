// SPDX-License-Identifier: MPL-2.0

package msimeengine

import "runtime"

type dictionaryStateMergeFunctions struct {
	merge func(*cPaths, uint32, uint32, uintptr, uintptr, **byte) int32
}

var dictionaryStateMergeGroup = registerGroup(&group{
	name:  "dictionary_state_merge",
	minor: 25,
	table: func() (any, []groupSymbol) {
		table := new(dictionaryStateMergeFunctions)
		return table, []groupSymbol{{"msime_engine_dictionary_state_merge", &table.merge}}
	},
})

// DictionaryStateMerge 通过 Engine 合并一份快照中的学习状态。
func (l *Library) DictionaryStateMerge(paths Paths, mainDictionary bool, maximumRecords uint32, stream SnapshotRecordStream) (string, error) {
	table, err := groupTable[*dictionaryStateMergeFunctions](l, dictionaryStateMergeGroup, "msime_engine_dictionary_state_merge")
	if err != nil {
		return "", err
	}
	if stream == nil {
		return "", &Error{Function: "msime_engine_dictionary_state_merge", Status: StatusNull, Message: "stream is nil"}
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
	err = l.call("msime_engine_dictionary_state_merge", func() int32 {
		flag := uint32(0)
		if mainDictionary {
			flag = 1
		}
		return table.merge(&c, flag, maximumRecords, snapshotStageCallback(), context, &output)
	})
	if err != nil {
		return "", err
	}
	return l.takeString(output), nil
}
