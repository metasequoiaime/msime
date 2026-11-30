// SPDX-License-Identifier: MPL-2.0

package msimeengine

import (
	"encoding/json"
	"runtime"
	"sync"
	"sync/atomic"
	"unsafe"

	"github.com/ebitengine/purego"
)

type snapshotStageFunctions struct {
	stage func(*cPaths, *byte, uintptr, *byte, uintptr, uint32, uint32, uintptr, uintptr, **byte) int32
}

var snapshotStageGroup = registerGroup(&group{
	name:  "snapshot_stage",
	minor: 5,
	table: func() (any, []groupSymbol) {
		table := new(snapshotStageFunctions)
		return table, []groupSymbol{{"msime_engine_snapshot_stage", &table.stage}}
	},
})

// SnapshotRecordStream 向 Engine 交付一行记录。返回 0 表示 EOF，负数表示流失败，正数必须是 buffer 中的 JSON 字节数。
type SnapshotRecordStream func(buffer []byte) int64

var snapshotStageCallbacks struct {
	sync.Mutex
	next  atomic.Uintptr
	items map[uintptr]SnapshotRecordStream
}

func init() { snapshotStageCallbacks.items = make(map[uintptr]SnapshotRecordStream) }

var snapshotStageCallback = sync.OnceValue(func() uintptr {
	return purego.NewCallback(snapshotStageCallbackInvoke)
})

func snapshotStageCallbackInvoke(_ purego.CDecl, context uintptr, buffer *byte, capacity uintptr) (length int64) {
	defer func() {
		if recover() != nil {
			length = -1
		}
	}()
	if buffer == nil || capacity == 0 || capacity > uintptr(^uint(0)>>1) {
		return -1
	}
	snapshotStageCallbacks.Lock()
	stream := snapshotStageCallbacks.items[context]
	snapshotStageCallbacks.Unlock()
	if stream == nil {
		return -1
	}
	return stream(unsafe.Slice(buffer, int(capacity)))
}

func (l *Library) SnapshotStage(paths Paths, generation, contentID string, maximumRecords uint32, schemes SchemeSet, stream SnapshotRecordStream) (Paths, error) {
	table, err := groupTable[*snapshotStageFunctions](l, snapshotStageGroup, "msime_engine_snapshot_stage")
	if err != nil {
		return Paths{}, err
	}
	if stream == nil {
		return Paths{}, &Error{Function: "msime_engine_snapshot_stage", Status: StatusNull, Message: "stream is nil"}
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
	var out *byte
	err = l.call("msime_engine_snapshot_stage", func() int32 {
		return table.stage(&c, stringData(generation), uintptr(len(generation)), stringData(contentID), uintptr(len(contentID)), maximumRecords, uint32(schemes), snapshotStageCallback(), context, &out)
	})
	runtime.KeepAlive(generation)
	runtime.KeepAlive(contentID)
	if err != nil {
		return Paths{}, err
	}
	var staged Paths
	if err := json.Unmarshal([]byte(l.takeString(out)), &staged); err != nil {
		return Paths{}, err
	}
	return staged, nil
}
