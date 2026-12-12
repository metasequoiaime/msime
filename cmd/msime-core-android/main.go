// Command msime-core-android 是由 Android :core 进程加载的 Go c-shared service。
package main

/*
#include <jni.h>
#include <stdlib.h>

void *msime_core_bytes_copy(JNIEnv *env, jbyteArray array, size_t *length);
jbyteArray msime_core_bytes_new(JNIEnv *env, const void *data, size_t length);
*/
import "C"

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"runtime"
	"sync"
	"unsafe"

	"msime/core/androidservice"
	inputdispatch "msime/core/input/dispatch"
	"msime/core/svc"
	"msime/core/wire"
)

type startRequest struct {
	Socket string `json:"socket"`
	Engine string `json:"engine"`
}

var serviceState struct {
	sync.Mutex
	service *androidservice.Service
}

func requestBytes(env *C.JNIEnv, array C.jbyteArray) []byte {
	var length C.size_t
	buffer := C.msime_core_bytes_copy(env, array, &length)
	if buffer == nil {
		return nil
	}
	defer C.free(buffer)
	return C.GoBytes(buffer, C.int(length))
}

func replyBytes(env *C.JNIEnv, value any, err error) C.jbyteArray {
	if err != nil {
		value = map[string]any{"ok": false, "error": err.Error()}
	}
	encoded, marshalErr := json.Marshal(value)
	if marshalErr != nil {
		encoded = []byte(`{"ok":false,"error":"reply did not encode"}`)
	}
	return C.msime_core_bytes_new(env, unsafe.Pointer(&encoded[0]), C.size_t(len(encoded)))
}

func start(raw []byte) (map[string]any, error) {
	var request startRequest
	if err := json.Unmarshal(raw, &request); err != nil || request.Socket == "" {
		return nil, errors.New("invalid Android core start request")
	}
	serviceState.Lock()
	defer serviceState.Unlock()
	if serviceState.service != nil {
		return nil, errors.New("Android core is already started")
	}
	deps := &svc.Deps{MobilePersonalDictionary: true}
	registry, err := configureAndroidEngine(deps, request.Engine)
	if err != nil {
		return nil, err
	}
	var register func(*wire.Core)
	if registry != nil {
		register = func(core *wire.Core) { inputdispatch.Register(core, registry) }
	}
	service, err := androidservice.StartWithDepsAndRegistration(context.Background(), request.Socket, os.Getenv, deps, register)
	if err != nil {
		return nil, err
	}
	serviceState.service = service
	return map[string]any{
		"ok":         true,
		"socket":     request.Socket,
		"pid":        os.Getpid(),
		"go":         runtime.Version(),
		"goos":       runtime.GOOS,
		"goarch":     runtime.GOARCH,
		"goroutines": runtime.NumGoroutine(),
	}, nil
}

func stop() error {
	serviceState.Lock()
	service := serviceState.service
	serviceState.service = nil
	serviceState.Unlock()
	if service == nil {
		return nil
	}
	return service.Close()
}

//export Java_app_msime_android_core_GoCore_nativeStart
func Java_app_msime_android_core_GoCore_nativeStart(env *C.JNIEnv, class C.jclass, request C.jbyteArray) C.jbyteArray {
	_ = class
	value, err := start(requestBytes(env, request))
	return replyBytes(env, value, err)
}

//export Java_app_msime_android_core_GoCore_nativeStop
func Java_app_msime_android_core_GoCore_nativeStop(env *C.JNIEnv, class C.jclass) C.jboolean {
	_ = env
	_ = class
	if err := stop(); err != nil {
		return C.jboolean(0)
	}
	return C.jboolean(1)
}

func main() {}
