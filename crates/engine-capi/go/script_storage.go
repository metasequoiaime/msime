// SPDX-License-Identifier: MPL-2.0

package msimeengine

import (
	"sync"
	"unsafe"

	"github.com/ebitengine/purego"
)

type StorageWriteResult uint32

const (
	StorageSaved StorageWriteResult = iota
	StorageRefused
)

// ScriptStorage 在会话的 owner worker 上同步调用，必须核对授权与 epoch 后写入；Write 收到独立副本，可在返回后保留。错误与 panic 都按失败交给引擎，不把错误内容或存储字节写进诊断。回调内同会话的同步方法返回 StatusBusy。
type ScriptStorage interface {
	Read(pluginID string) (data []byte, epoch uint64, err error)
	Write(pluginID string, epoch uint64, data []byte) (StorageWriteResult, error)
}

type scriptBinding struct {
	id      uintptr
	session *InputSession
	storage ScriptStorage
}

var scriptStorageRegistry = struct {
	sync.RWMutex
	next     uintptr
	bindings map[uintptr]*scriptBinding
}{bindings: make(map[uintptr]*scriptBinding)}

func registerScriptStorage(session *InputSession, storage ScriptStorage) *scriptBinding {
	scriptStorageRegistry.Lock()
	defer scriptStorageRegistry.Unlock()
	for {
		scriptStorageRegistry.next++
		id := scriptStorageRegistry.next
		if id != 0 && scriptStorageRegistry.bindings[id] == nil {
			binding := &scriptBinding{id: id, session: session, storage: storage}
			scriptStorageRegistry.bindings[id] = binding
			return binding
		}
	}
}

func unregisterScriptStorage(binding *scriptBinding) {
	if binding == nil {
		return
	}
	scriptStorageRegistry.Lock()
	delete(scriptStorageRegistry.bindings, binding.id)
	scriptStorageRegistry.Unlock()
}

func lookupScriptStorage(id uintptr) *scriptBinding {
	scriptStorageRegistry.RLock()
	binding := scriptStorageRegistry.bindings[id]
	scriptStorageRegistry.RUnlock()
	return binding
}

// 外国上下文只携带整数句柄；两个永久 trampoline 复用整个进程，避免每次替换耗尽 purego 的固定回调槽。
var scriptReadCallback = sync.OnceValue(func() uintptr { return purego.NewCallback(readScriptStorage) })
var scriptWriteCallback = sync.OnceValue(func() uintptr { return purego.NewCallback(writeScriptStorage) })

func scriptReadAddress() uintptr  { return scriptReadCallback() }
func scriptWriteAddress() uintptr { return scriptWriteCallback() }

const storageCallbackFailed uintptr = 2

func readScriptStorage(_ purego.CDecl, context uintptr, id *byte, idLength uintptr, buffer *byte, capacity uintptr, length *uintptr, epoch *uint64) (status uintptr) {
	status = storageCallbackFailed
	// C 回调是展开边界；调用方的 panic 不能穿过 Rust/C 栈，失败按正式 ABI 的空存储语义处理。
	defer func() {
		if recover() != nil {
			status = storageCallbackFailed
		}
	}()
	binding := lookupScriptStorage(context)
	if binding == nil || idLength > uintptr(^uint(0)>>1) || capacity > uintptr(^uint(0)>>1) || length == nil || epoch == nil {
		return status
	}
	binding.session.callbackDepth.Add(1)
	defer binding.session.callbackDepth.Add(-1)
	data, revision, err := binding.storage.Read(string(unsafe.Slice(id, int(idLength))))
	if err != nil || uintptr(len(data)) > capacity {
		return status
	}
	copy(unsafe.Slice(buffer, int(capacity)), data)
	*length, *epoch = uintptr(len(data)), revision
	return uintptr(StorageSaved)
}

func writeScriptStorage(_ purego.CDecl, context uintptr, id *byte, idLength uintptr, epoch uint64, data *byte, length uintptr) (status uintptr) {
	status = storageCallbackFailed
	defer func() {
		if recover() != nil {
			status = storageCallbackFailed
		}
	}()
	binding := lookupScriptStorage(context)
	if binding == nil || idLength > uintptr(^uint(0)>>1) || length > uintptr(^uint(0)>>1) {
		return status
	}
	binding.session.callbackDepth.Add(1)
	defer binding.session.callbackDepth.Add(-1)
	bytes := append([]byte(nil), unsafe.Slice(data, int(length))...)
	result, err := binding.storage.Write(string(unsafe.Slice(id, int(idLength))), epoch, bytes)
	if err != nil || (result != StorageSaved && result != StorageRefused) {
		return status
	}
	return uintptr(result)
}
