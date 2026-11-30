// libspike_ime.so: the keystroke path of the WP0-F spike's :ime. Like the design's JNI shim (design 1, Android :ime row), it calls libmsime_engine.so directly, so typing never goes through Go or a socket in either variant; only the process that hosts Go differs. One session, used from the IME's main thread only.

#include <jni.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>

#include "msime_engine.h"

static msime_engine_session *session;
static char resources[1024];
static char user_data[1024];
static char cache[1024];
static char dictionaries[1024];

static msime_engine_str borrowed(const char *text) {
	msime_engine_str value = {text, strlen(text)};
	return value;
}

static jbyteArray bytes(JNIEnv *env, const char *data, size_t length) {
	jbyteArray array = (*env)->NewByteArray(env, (jsize)length);
	if (array != NULL && length > 0) {
		(*env)->SetByteArrayRegion(env, array, 0, (jsize)length, (const jbyte *)data);
	}
	return array;
}

static jbyteArray failure(JNIEnv *env, const char *function, int32_t status) {
	char message[1200];
	const char *detail = msime_engine_last_error();
	int length = snprintf(message, sizeof message, "!%s: %d %s", function, status, detail != NULL ? detail : "");
	return bytes(env, message, length > 0 ? (size_t)length : 0);
}

static void copy_path(JNIEnv *env, jstring from, char *to, size_t size) {
	const char *text = (*env)->GetStringUTFChars(env, from, NULL);
	snprintf(to, size, "%s", text);
	(*env)->ReleaseStringUTFChars(env, from, text);
}

// Prepares the quanpin runtime and opens the session. Returns the generation directory, or "!" and the error.
JNIEXPORT jbyteArray JNICALL Java_app_msime_spike_coreservice_ImeEngine_nativeOpen(JNIEnv *env, jclass class, jstring resources_dir, jstring user_data_dir, jstring cache_dir, jstring content_id) {
	(void)class;
	copy_path(env, resources_dir, resources, sizeof resources);
	copy_path(env, user_data_dir, user_data, sizeof user_data);
	copy_path(env, cache_dir, cache, sizeof cache);
	char content[160];
	copy_path(env, content_id, content, sizeof content);
	msime_engine_paths paths = {sizeof(msime_engine_paths), borrowed(resources), borrowed(user_data), borrowed(cache), borrowed("")};
	char *generation = NULL;
	int32_t status = msime_engine_prepare_runtime_for(&paths, content, strlen(content), 1u << MSIME_ENGINE_SCHEME_QUANPIN, &generation);
	if (status != MSIME_ENGINE_OK) {
		return failure(env, "prepare_runtime_for", status);
	}
	snprintf(dictionaries, sizeof dictionaries, "%s", generation);
	msime_engine_string_free(generation);
	char options[5000];
	int length = snprintf(options, sizeof options, "{\"version\":1,\"paths\":{\"resources\":\"%s\",\"user_data\":\"%s\",\"cache\":\"%s\",\"dictionaries\":\"%s\"},\"scheme\":\"quanpin\",\"enabled_schemes\":[\"quanpin\"]}", resources, user_data, cache, dictionaries);
	status = msime_engine_session_new(options, (size_t)length, &session);
	if (status != MSIME_ENGINE_OK) {
		return failure(env, "session_new", status);
	}
	return bytes(env, dictionaries, strlen(dictionaries));
}

// After a keystroke: the preedit, a newline and the first candidate, or "!" and the error.
static jbyteArray composition(JNIEnv *env) {
	msime_engine_state state;
	memset(&state, 0, sizeof state);
	state.struct_size = sizeof state;
	int32_t status = msime_engine_state_get(session, &state);
	if (status != MSIME_ENGINE_OK) {
		return failure(env, "state_get", status);
	}
	char text[1024];
	size_t length = 0;
	length += (size_t)snprintf(text, sizeof text, "%.*s\n", (int)state.preedit.len, state.preedit.ptr);
	if (state.candidate_count > 0) {
		msime_engine_candidate candidate;
		memset(&candidate, 0, sizeof candidate);
		candidate.struct_size = sizeof candidate;
		status = msime_engine_candidate_get(session, state.revision, 0, &candidate);
		if (status != MSIME_ENGINE_OK) {
			return failure(env, "candidate_get", status);
		}
		length += (size_t)snprintf(text + length, sizeof text - length, "%.*s", (int)candidate.word.len, candidate.word.ptr);
	}
	return bytes(env, text, length < sizeof text ? length : sizeof text - 1);
}

JNIEXPORT jbyteArray JNICALL Java_app_msime_spike_coreservice_ImeEngine_nativeKey(JNIEnv *env, jclass class, jint character) {
	(void)class;
	msime_engine_result result;
	memset(&result, 0, sizeof result);
	result.struct_size = sizeof result;
	int32_t status = msime_engine_key_char(session, (uint8_t)character, 0, &result);
	if (status != MSIME_ENGINE_OK) {
		return failure(env, "key_char", status);
	}
	return composition(env);
}

JNIEXPORT jbyteArray JNICALL Java_app_msime_spike_coreservice_ImeEngine_nativeBackspace(JNIEnv *env, jclass class) {
	(void)class;
	msime_engine_result result;
	memset(&result, 0, sizeof result);
	result.struct_size = sizeof result;
	int32_t status = msime_engine_command(session, MSIME_ENGINE_COMMAND_BACKSPACE, &result);
	if (status != MSIME_ENGINE_OK) {
		return failure(env, "command", status);
	}
	return composition(env);
}

// Space: selects the first candidate and returns the committed text, empty when nothing was composing.
JNIEXPORT jbyteArray JNICALL Java_app_msime_spike_coreservice_ImeEngine_nativeSelectFirst(JNIEnv *env, jclass class) {
	(void)class;
	msime_engine_state state;
	memset(&state, 0, sizeof state);
	state.struct_size = sizeof state;
	int32_t status = msime_engine_state_get(session, &state);
	if (status != MSIME_ENGINE_OK) {
		return failure(env, "state_get", status);
	}
	if (state.candidate_count == 0 || (state.flags & MSIME_ENGINE_STATE_PREDICTION) != 0) {
		msime_engine_result cleared;
		memset(&cleared, 0, sizeof cleared);
		cleared.struct_size = sizeof cleared;
		if (state.editing_text.len > 0) {
			status = msime_engine_command(session, MSIME_ENGINE_COMMAND_COMMIT_RAW, &cleared);
			if (status != MSIME_ENGINE_OK) {
				return failure(env, "command", status);
			}
			return bytes(env, cleared.commit.ptr, cleared.has_commit ? cleared.commit.len : 0);
		}
		return bytes(env, "", 0);
	}
	msime_engine_result result;
	memset(&result, 0, sizeof result);
	result.struct_size = sizeof result;
	status = msime_engine_select(session, state.revision, 0, &result);
	if (status != MSIME_ENGINE_OK) {
		return failure(env, "select", status);
	}
	return bytes(env, result.commit.ptr, result.has_commit ? result.commit.len : 0);
}

// HogActivity's allocator: length bytes of malloc'd memory filled with xorshift output, so every page is resident and incompressible (zram stores constant pages for free). Direct ByteBuffers cannot do this on ART, which places them in the Java heap and stops at its limit. The memory is never freed; the hog process ends itself.
JNIEXPORT jlong JNICALL Java_app_msime_spike_coreservice_HogActivity_nativeFill(JNIEnv *env, jclass class, jlong length, jlong seed) {
	(void)env;
	(void)class;
	uint64_t *block = malloc((size_t)length);
	if (block == NULL) {
		return 0;
	}
	uint64_t state = (uint64_t)seed | 1u;
	for (size_t i = 0; i < (size_t)length / sizeof *block; i++) {
		state ^= state << 13;
		state ^= state >> 7;
		state ^= state << 17;
		block[i] = state;
	}
	return (jlong)(intptr_t)block;
}
