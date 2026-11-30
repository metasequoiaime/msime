// SPDX-License-Identifier: MPL-2.0

package msimeengine

import "runtime"

type SpoolKind uint32

const (
	SpoolTypingSelections SpoolKind = iota + 1
	SpoolTypingEfficiency
	SpoolTelemetryActive
	SpoolTelemetryCrash
)

type spoolFunctions struct {
	open   func(*byte, uintptr) int32
	record func(uint32, *byte, uintptr) int32
	flush  func() int32
}

var spoolGroup = registerGroup(&group{name: "spool", minor: 2, table: func() (any, []groupSymbol) {
	table := new(spoolFunctions)
	return table, []groupSymbol{
		{"msime_engine_spool_open", &table.open},
		{"msime_engine_spool_record", &table.record},
		{"msime_engine_spool_flush", &table.flush},
	}
}})

// OpenSpool 接受 {dir,preferences_dir?,statistics?}；进程级写线程、段上限及同意规则都由 runtime 处理。
func (l *Library) OpenSpool(document []byte) error {
	table, err := groupTable[*spoolFunctions](l, spoolGroup, "msime_engine_spool_open")
	if err != nil {
		return err
	}
	payload := string(document)
	err = l.call("msime_engine_spool_open", func() int32 { return table.open(stringData(payload), uintptr(len(payload))) })
	runtime.KeepAlive(payload)
	return err
}

func (l *Library) RecordSpool(kind SpoolKind, document []byte) error {
	table, err := groupTable[*spoolFunctions](l, spoolGroup, "msime_engine_spool_record")
	if err != nil {
		return err
	}
	payload := string(document)
	err = l.call("msime_engine_spool_record", func() int32 { return table.record(uint32(kind), stringData(payload), uintptr(len(payload))) })
	runtime.KeepAlive(payload)
	return err
}

func (l *Library) FlushSpool() error {
	table, err := groupTable[*spoolFunctions](l, spoolGroup, "msime_engine_spool_flush")
	if err != nil {
		return err
	}
	return l.call("msime_engine_spool_flush", table.flush)
}
