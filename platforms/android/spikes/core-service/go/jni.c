// JNI helpers for the Go exports in main.go. A Go file with //export may only declare C functions in its preamble, so the definitions live here.

#include <jni.h>
#include <stdlib.h>
#include <string.h>

// Copies a Java byte[] into a malloc'd buffer the caller frees; *length receives its size. Returns NULL for a null array.
void *spike_bytes_copy(JNIEnv *env, jbyteArray array, size_t *length) {
	*length = 0;
	if (array == NULL) {
		return NULL;
	}
	jsize size = (*env)->GetArrayLength(env, array);
	void *buffer = malloc(size > 0 ? (size_t)size : 1);
	if (buffer == NULL) {
		return NULL;
	}
	(*env)->GetByteArrayRegion(env, array, 0, size, (jbyte *)buffer);
	*length = (size_t)size;
	return buffer;
}

// Returns a new Java byte[] holding length bytes of data.
jbyteArray spike_bytes_new(JNIEnv *env, const void *data, size_t length) {
	jbyteArray array = (*env)->NewByteArray(env, (jsize)length);
	if (array != NULL && length > 0) {
		(*env)->SetByteArrayRegion(env, array, 0, (jsize)length, (const jbyte *)data);
	}
	return array;
}
