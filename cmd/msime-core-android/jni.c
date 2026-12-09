#include <jni.h>
#include <stdlib.h>

void *msime_core_bytes_copy(JNIEnv *env, jbyteArray array, size_t *length) {
	*length = 0;
	if (array == NULL) return NULL;
	jsize size = (*env)->GetArrayLength(env, array);
	void *buffer = malloc(size > 0 ? (size_t)size : 1);
	if (buffer == NULL) return NULL;
	(*env)->GetByteArrayRegion(env, array, 0, size, (jbyte *)buffer);
	*length = (size_t)size;
	return buffer;
}

jbyteArray msime_core_bytes_new(JNIEnv *env, const void *data, size_t length) {
	jbyteArray array = (*env)->NewByteArray(env, (jsize)length);
	if (array != NULL && length > 0) {
		(*env)->SetByteArrayRegion(env, array, 0, (jsize)length, (const jbyte *)data);
	}
	return array;
}
