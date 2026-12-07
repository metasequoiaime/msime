// SPDX-License-Identifier: MPL-2.0

package msimeengine

import (
	"runtime"
	"unsafe"
)

type cScriptStorage struct {
	structSize           uint32
	context, read, write uintptr
}

type tablesFunctions struct {
	newWithTables func(*byte, uintptr, *byte, uintptr, *uintptr) int32
	setTables     func(uintptr, *byte, uintptr) int32
	setScripts    func(uintptr, *byte, uintptr, *cScriptStorage) int32
	enableScripts func(uint32, *uint32) int32
}

var tablesGroup = registerGroup(&group{name: "tables", minor: 2, table: func() (any, []groupSymbol) {
	table := new(tablesFunctions)
	return table, []groupSymbol{
		{"msime_engine_input_new_with_tables", &table.newWithTables},
		{"msime_engine_input_tables_set", &table.setTables},
		{"msime_engine_input_scripts_set", &table.setScripts},
		{"msime_engine_scripts_enable", &table.enableScripts},
	}
}})

// NewInputSessionWithTables 在 Runtime 构造前安装独立 G5 表快照，首帧代次为 0；宿主文档与表的长度边界分别由引擎校验。
func (l *Library) NewInputSessionWithTables(hostJSON, tablesJSON []byte) (*InputSession, error) {
	input, err := groupTable[*inputFunctions](l, inputGroup, "msime_engine_input_new_with_tables")
	if err != nil {
		return nil, err
	}
	table, err := groupTable[*tablesFunctions](l, tablesGroup, "msime_engine_input_new_with_tables")
	if err != nil {
		return nil, err
	}
	session := &InputSession{lib: l, functions: input, worker: newWorker()}
	host, tables := string(hostJSON), string(tablesJSON)
	var callErr error
	err = session.worker.do(func() {
		callErr = l.call("msime_engine_input_new_with_tables", func() int32 {
			return table.newWithTables(stringData(host), uintptr(len(host)), stringData(tables), uintptr(len(tables)), &session.handle)
		})
	})
	runtime.KeepAlive(host)
	runtime.KeepAlive(tables)
	if err == nil {
		err = callErr
	}
	if err != nil {
		_ = session.worker.close(nil)
		return nil, err
	}
	if settings, _, ok := decodeTypingEffect([]byte(host)); ok {
		session.typingEffect = settings
	} else {
		session.nativeTyping = true
	}
	if settings, present, ok := decodeTypingEffect([]byte(tables)); ok {
		if present {
			session.typingEffect = settings
		}
	} else {
		session.nativeTyping = true
	}
	return session, nil
}

// SetTables 只替换 JSON 中出现的表；省略、空数组与 helpcode_table:null 的语义交给正式 G5 解码器。
func (s *InputSession) SetTables(document []byte) error {
	table, err := groupTable[*tablesFunctions](s.lib, tablesGroup, "msime_engine_input_tables_set")
	if err != nil {
		return err
	}
	payload := string(document)
	settings, present, valid := decodeTypingEffect(document)
	err = s.do("msime_engine_input_tables_set", func(handle uintptr) int32 {
		status := table.setTables(handle, stringData(payload), uintptr(len(payload)))
		if status == int32(StatusOK) && valid && present {
			s.typingEffect = settings
			s.typingCombo = typingEffectCombo{}
			s.nativeTyping = false
		}
		return status
	})
	runtime.KeepAlive(payload)
	return err
}

// Flush 在本会话 owner 上显式写回脏存储，可用于 closing 句柄的释放重试；Library.FlushAll 不会代其它 owner 执行存储回调。
func (s *InputSession) Flush() error {
	return s.do("msime_engine_flush_all", func(uintptr) int32 { return s.functions.flushAll() })
}

// EnableScripts 切换进程开关并返回原值；未编入桌面解释器时返回 StatusUnsupported。
func (l *Library) EnableScripts(enabled bool) (bool, error) {
	table, err := groupTable[*tablesFunctions](l, tablesGroup, "msime_engine_scripts_enable")
	if err != nil {
		return false, err
	}
	var next, previous uint32
	if enabled {
		next = 1
	}
	err = l.call("msime_engine_scripts_enable", func() int32 { return table.enableScripts(next, &previous) })
	return previous != 0, err
}

// SetScripts 的 module/data 使用 JSON 整数字节数组；只接收已解析模块，不解析 WAT 或读插件目录。成功后才释放旧存储上下文，失败继续保留旧绑定；storage=nil 仅在插件没有 persist_data 授权时可用。
func (s *InputSession) SetScripts(document []byte, storage ScriptStorage) error {
	table, err := groupTable[*tablesFunctions](s.lib, tablesGroup, "msime_engine_input_scripts_set")
	if err != nil {
		return err
	}
	payload := string(document)
	err = s.do("msime_engine_input_scripts_set", func(handle uintptr) int32 {
		var next *scriptBinding
		var callbacks *cScriptStorage
		if storage != nil {
			read, write := scriptReadAddress(), scriptWriteAddress()
			next = registerScriptStorage(s, storage)
			callbacks = &cScriptStorage{structSize: uint32(unsafe.Sizeof(cScriptStorage{})), context: next.id, read: read, write: write}
		}
		status := table.setScripts(handle, stringData(payload), uintptr(len(payload)), callbacks)
		if status == int32(StatusOK) {
			unregisterScriptStorage(s.scripts)
			s.scripts = next
		} else {
			unregisterScriptStorage(next)
		}
		return status
	})
	runtime.KeepAlive(payload)
	return err
}
