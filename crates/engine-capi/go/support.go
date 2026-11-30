// SPDX-License-Identifier: MPL-2.0

package msimeengine

import (
	"encoding/json"
	"runtime"
)

type supportFunctions struct {
	read    func(*byte, uintptr, **byte) int32
	patch   func(*byte, uintptr, *byte, uintptr, uint64, *uint64) int32
	quiesce func(*byte, uintptr, *int32) int32
	fields  func(**byte) int32
}

var supportGroup = registerGroup(&group{name: "support", minor: 2, table: func() (any, []groupSymbol) {
	table := new(supportFunctions)
	return table, []groupSymbol{
		{"msime_engine_preferences_read", &table.read},
		{"msime_engine_preferences_patch", &table.patch},
		{"msime_engine_quiesce_state", &table.quiesce},
		{"msime_engine_typing_fields", &table.fields},
	}
}})

// ReadPreferences 返回盘上原始 preferences 与读时迁移后的 typing 子集；不会规范化或写回完整偏好。
func (l *Library) ReadPreferences(directory string) (json.RawMessage, error) {
	table, err := groupTable[*supportFunctions](l, supportGroup, "msime_engine_preferences_read")
	if err != nil {
		return nil, err
	}
	var out *byte
	err = l.call("msime_engine_preferences_read", func() int32 { return table.read(stringData(directory), uintptr(len(directory)), &out) })
	runtime.KeepAlive(directory)
	if err != nil {
		return nil, err
	}
	return json.RawMessage(l.takeString(out)), nil
}

// PatchPreferences 由引擎在 preferences.lock 下执行 CAS；冲突返回 StatusStale，任何失败均不修改文档。
func (l *Library) PatchPreferences(directory string, patch []byte, expectedRevision uint64) (uint64, error) {
	table, err := groupTable[*supportFunctions](l, supportGroup, "msime_engine_preferences_patch")
	if err != nil {
		return 0, err
	}
	payload := string(patch)
	var revision uint64
	err = l.call("msime_engine_preferences_patch", func() int32 {
		return table.patch(stringData(directory), uintptr(len(directory)), stringData(payload), uintptr(len(payload)), expectedRevision, &revision)
	})
	runtime.KeepAlive(directory)
	runtime.KeepAlive(payload)
	return revision, err
}

func (l *Library) QuiesceState(directory string) (bool, error) {
	table, err := groupTable[*supportFunctions](l, supportGroup, "msime_engine_quiesce_state")
	if err != nil {
		return false, err
	}
	var quiesced int32
	err = l.call("msime_engine_quiesce_state", func() int32 { return table.quiesce(stringData(directory), uintptr(len(directory)), &quiesced) })
	runtime.KeepAlive(directory)
	return quiesced != 0, err
}

func (l *Library) TypingFields() (json.RawMessage, error) {
	table, err := groupTable[*supportFunctions](l, supportGroup, "msime_engine_typing_fields")
	if err != nil {
		return nil, err
	}
	var out *byte
	err = l.call("msime_engine_typing_fields", func() int32 { return table.fields(&out) })
	if err != nil {
		return nil, err
	}
	return json.RawMessage(l.takeString(out)), nil
}
