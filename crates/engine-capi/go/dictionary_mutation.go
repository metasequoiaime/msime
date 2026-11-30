// SPDX-License-Identifier: MPL-2.0

package msimeengine

import (
	"encoding/json"
	"runtime"
	"sync"
)

type dictionaryMutationFunctions struct {
	entry func(*byte, uintptr, **byte) int32
	open  func(*byte, uintptr, *uintptr) int32
	apply func(uintptr, *byte, uintptr, **byte) int32
	close func(uintptr) int32
}

var dictionaryMutationGroup = registerGroup(&group{name: "dictionary_mutation", minor: 21, table: func() (any, []groupSymbol) {
	table := new(dictionaryMutationFunctions)
	return table, []groupSymbol{{"msime_engine_dictionary_entry", &table.entry}, {"msime_engine_dictionary_writer_open", &table.open}, {"msime_engine_dictionary_writer_apply", &table.apply}, {"msime_engine_dictionary_writer_close", &table.close}}
}})

// DictionaryEntryPrimitive 提供纯校验、完整拼音切分和工作代次读音，不调用 Host API。
func (l *Library) DictionaryEntryPrimitive(request []byte) ([]byte, error) {
	table, err := groupTable[*dictionaryMutationFunctions](l, dictionaryMutationGroup, "msime_engine_dictionary_entry")
	if err != nil {
		return nil, err
	}
	var out *byte
	err = l.call("msime_engine_dictionary_entry", func() int32 { return table.entry(bytesData(request), uintptr(len(request)), &out) })
	runtime.KeepAlive(request)
	if err != nil {
		return nil, err
	}
	return []byte(l.takeString(out)), nil
}

// DictionaryWriter 拥有一个独占维护窗口；Apply 与 Close 串行，不设自动释放的 finalizer。
type DictionaryWriter struct {
	lib    *Library
	table  *dictionaryMutationFunctions
	mu     sync.Mutex
	handle uintptr
}

func (l *Library) OpenDictionaryWriter(paths DictionaryReadPaths) (*DictionaryWriter, error) {
	table, err := groupTable[*dictionaryMutationFunctions](l, dictionaryMutationGroup, "msime_engine_dictionary_writer_open")
	if err != nil {
		return nil, err
	}
	encoded, err := json.Marshal(paths)
	if err != nil {
		return nil, err
	}
	var handle uintptr
	err = l.call("msime_engine_dictionary_writer_open", func() int32 { return table.open(bytesData(encoded), uintptr(len(encoded)), &handle) })
	runtime.KeepAlive(encoded)
	if err != nil {
		return nil, err
	}
	return &DictionaryWriter{lib: l, table: table, handle: handle}, nil
}

func (w *DictionaryWriter) Apply(request []byte) ([]byte, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.handle == 0 {
		return nil, &Error{Function: "msime_engine_dictionary_writer_apply", Status: StatusInvalidArgument, Message: "dictionary writer is closed"}
	}
	var out *byte
	err := w.lib.call("msime_engine_dictionary_writer_apply", func() int32 { return w.table.apply(w.handle, bytesData(request), uintptr(len(request)), &out) })
	runtime.KeepAlive(request)
	if err != nil {
		return nil, err
	}
	return []byte(w.lib.takeString(out)), nil
}

func (w *DictionaryWriter) Close() error {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.handle == 0 {
		return nil
	}
	if err := w.lib.call("msime_engine_dictionary_writer_close", func() int32 { return w.table.close(w.handle) }); err != nil {
		return err
	}
	w.handle = 0
	return nil
}
