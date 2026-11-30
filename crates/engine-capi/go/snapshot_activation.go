// SPDX-License-Identifier: MPL-2.0

package msimeengine

import (
	"runtime"
	"sync"
	"sync/atomic"
	"unsafe"

	"github.com/ebitengine/purego"
)

type snapshotActivationFunctions struct {
	activate func(*cPaths, *cPaths, *byte, uintptr, uint32, uint8, uintptr, uintptr) int32
}

var snapshotActivationGroup = registerGroup(&group{
	name:  "snapshot_activation",
	minor: 22,
	table: func() (any, []groupSymbol) {
		table := new(snapshotActivationFunctions)
		return table, []groupSymbol{{"msime_engine_snapshot_activate", &table.activate}}
	},
})

type snapshotPublication struct {
	publish func([]byte) error
	err     error
}

var snapshotPublications sync.Map
var snapshotPublicationNext atomic.Uintptr

var snapshotActivationCallback = sync.OnceValue(func() uintptr {
	return purego.NewCallback(snapshotActivationCallbackInvoke)
})

func snapshotActivationCallbackInvoke(_ purego.CDecl, id uintptr, data *byte, size uintptr) (published int32) {
	defer func() {
		if recover() != nil {
			published = 0
		}
	}()
	value, ok := snapshotPublications.Load(id)
	if !ok || data == nil || size == 0 || size > 1<<20 {
		return 0
	}
	call := value.(*snapshotPublication)
	call.err = call.publish(unsafe.Slice(data, int(size)))
	if call.err != nil {
		return 0
	}
	return 1
}

// SnapshotActivate 在 Engine 持有独占租约时合并学习数据并同步调用 publish。
// publish 只在回调内借用目录 JSON 与其中的描述符，不能重入 Engine。
func (l *Library) SnapshotActivate(active, staged Paths, expected string, schemes SchemeSet, keepLocalLearning bool, publish func([]byte) error) error {
	const method = "msime_engine_snapshot_activate"
	table, err := groupTable[*snapshotActivationFunctions](l, snapshotActivationGroup, method)
	if err != nil {
		return err
	}
	if publish == nil {
		return &Error{Function: method, Status: StatusNull, Message: "publish is nil"}
	}
	var keep uint8
	if keepLocalLearning {
		keep = 1
	}
	id := snapshotPublicationNext.Add(1)
	call := &snapshotPublication{publish: publish}
	snapshotPublications.Store(id, call)
	defer snapshotPublications.Delete(id)
	var pinner runtime.Pinner
	defer pinner.Unpin()
	current, replacement := active.c(&pinner), staged.c(&pinner)
	err = l.call(method, func() int32 {
		return table.activate(&current, &replacement, stringData(expected), uintptr(len(expected)),
			uint32(schemes), keep, snapshotActivationCallback(), id)
	})
	runtime.KeepAlive(expected)
	if call.err != nil {
		return call.err
	}
	return err
}
