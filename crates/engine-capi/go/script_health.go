// SPDX-License-Identifier: MPL-2.0

package msimeengine

import (
	"encoding/json"
	"sync"
	"unsafe"

	"github.com/ebitengine/purego"
)

type scriptHealthFunctions struct {
	adopt func(uintptr, uint32) int32
	flush func(uintptr, uintptr, uintptr) int32
	close func(uintptr, uintptr, uintptr) int32
}

var scriptHealthGroup = registerGroup(&group{name: "script_health", minor: 18, table: func() (any, []groupSymbol) {
	table := new(scriptHealthFunctions)
	return table, []groupSymbol{{"msime_engine_input_scripts_health_adopt", &table.adopt}, {"msime_engine_input_scripts_health_flush", &table.flush}, {"msime_engine_input_free_with_script_health", &table.close}}
}})

// AdoptScriptHealth 只报告旧诊断文件是否存在，不触及文件，不立即发布；仅实际运行脚本的 owner 接管一次。
func (s *InputSession) AdoptScriptHealth(existing bool) error {
	table, err := groupTable[*scriptHealthFunctions](s.lib, scriptHealthGroup, "msime_engine_input_scripts_health_adopt")
	if err != nil {
		return err
	}
	var exists uint32
	if existing {
		exists = 1
	}
	return s.do("msime_engine_input_scripts_health_adopt", func(input uintptr) int32 { return table.adopt(input, exists) })
}

type healthWriter struct {
	session *InputSession
	write   func(json.RawMessage) error
}

var healthWriters = struct {
	sync.RWMutex
	next    uintptr
	entries map[uintptr]healthWriter
}{entries: make(map[uintptr]healthWriter)}

func registerHealthWriter(writer healthWriter) uintptr {
	healthWriters.Lock()
	defer healthWriters.Unlock()
	for {
		healthWriters.next++
		id := healthWriters.next
		if _, found := healthWriters.entries[id]; id != 0 && !found {
			healthWriters.entries[id] = writer
			return id
		}
	}
}

var healthWriteCallback = sync.OnceValue(func() uintptr { return purego.NewCallback(writeScriptHealth) })

// PublishScriptHealth 的回调收到独立 JSON 数组副本，只含 id、hash、disabled；同一会话重入返回 Busy。回调错误和 panic 不越过 C 边界，也不写出错误内容，Engine 保留重试状态。
func (s *InputSession) PublishScriptHealth(write func(json.RawMessage) error) error {
	table, err := groupTable[*scriptHealthFunctions](s.lib, scriptHealthGroup, "msime_engine_input_scripts_health_flush")
	if err != nil {
		return err
	}
	if write == nil {
		return &Error{Function: "msime_engine_input_scripts_health_flush", Status: StatusNull, Message: "health writer is nil"}
	}
	return s.do("msime_engine_input_scripts_health_flush", func(input uintptr) int32 {
		id := registerHealthWriter(healthWriter{session: s, write: write})
		defer func() { healthWriters.Lock(); delete(healthWriters.entries, id); healthWriters.Unlock() }()
		return table.flush(input, healthWriteCallback(), id)
	})
}

func writeScriptHealth(_ purego.CDecl, context uintptr, records *byte, length uintptr) (status uintptr) {
	status = storageCallbackFailed
	defer func() {
		if recover() != nil {
			status = storageCallbackFailed
		}
	}()
	healthWriters.RLock()
	writer, found := healthWriters.entries[context]
	healthWriters.RUnlock()
	if !found || length > uintptr(^uint(0)>>1) {
		return status
	}
	writer.session.callbackDepth.Add(1)
	defer writer.session.callbackDepth.Add(-1)
	data := append(json.RawMessage(nil), unsafe.Slice(records, int(length))...)
	if writer.write(data) == nil {
		return 0
	}
	return status
}

// CloseWithScriptHealth 在 destroy 和存储写回之后发布诊断，全部成功才停止 owner worker；失败必须用此方法重试，不能改用 Close 跳过诊断。
func (s *InputSession) CloseWithScriptHealth(write func(json.RawMessage) error) error {
	table, err := groupTable[*scriptHealthFunctions](s.lib, scriptHealthGroup, "msime_engine_input_free_with_script_health")
	if err != nil {
		return err
	}
	if write == nil {
		return &Error{Function: "msime_engine_input_free_with_script_health", Status: StatusNull, Message: "health writer is nil"}
	}
	return s.closeWith("msime_engine_input_free_with_script_health", func(input uintptr) int32 {
		id := registerHealthWriter(healthWriter{session: s, write: write})
		defer func() { healthWriters.Lock(); delete(healthWriters.entries, id); healthWriters.Unlock() }()
		return table.close(input, healthWriteCallback(), id)
	})
}
