// libmsime_core.so for the WP0-F spike: GOOS=android CGO_ENABLED=1 -buildmode=c-shared -tags msime_engine_static with NDK clang, linked against libmsime_engine.so. Java reaches it through the two JNI exports below (app.msime.spike.coreservice.GoCore); requests and replies are UTF-8 JSON in byte arrays, so no modified-UTF-8 conversion is involved.

package main

/*
#include <jni.h>
#include <stdlib.h>

void *spike_bytes_copy(JNIEnv *env, jbyteArray array, size_t *length);
jbyteArray spike_bytes_new(JNIEnv *env, const void *data, size_t length);
*/
import "C"

import (
	"encoding/json"
	"unsafe"
)

func requestBytes(env *C.JNIEnv, array C.jbyteArray) []byte {
	var length C.size_t
	buffer := C.spike_bytes_copy(env, array, &length)
	if buffer == nil {
		return nil
	}
	defer C.free(buffer)
	return C.GoBytes(buffer, C.int(length))
}

func replyBytes(env *C.JNIEnv, reply map[string]any, err error) C.jbyteArray {
	if err != nil {
		reply = map[string]any{"ok": false, "error": err.Error()}
	}
	encoded, marshalErr := json.Marshal(reply)
	if marshalErr != nil {
		encoded = []byte(`{"ok":false,"error":"reply did not encode"}`)
	}
	return C.spike_bytes_new(env, unsafe.Pointer(&encoded[0]), C.size_t(len(encoded)))
}

//export Java_app_msime_spike_coreservice_GoCore_nativeStart
func Java_app_msime_spike_coreservice_GoCore_nativeStart(env *C.JNIEnv, class C.jclass, request C.jbyteArray) C.jbyteArray {
	reply, err := start(requestBytes(env, request))
	return replyBytes(env, reply, err)
}

//export Java_app_msime_spike_coreservice_GoCore_nativeCall
func Java_app_msime_spike_coreservice_GoCore_nativeCall(env *C.JNIEnv, class C.jclass, request C.jbyteArray) C.jbyteArray {
	reply, err := call(requestBytes(env, request))
	return replyBytes(env, reply, err)
}

func main() {}
