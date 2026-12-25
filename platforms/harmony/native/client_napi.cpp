#include "msime_client.h"
#include "../../common/HostApiString.h"
#include "../../common/CrashRecorder.h"
#include "key_sound_render.h"
#include "skin_folder_copy.h"
#include <hilog/log.h>
#include <napi/native_api.h>
#include <zlib.h>
#include <cerrno>
#include <cmath>
#include <cstring>
#include <fcntl.h>
#include <limits>
#include <sys/stat.h>
#include <string>
#include <thread>
#include <unistd.h>
#include <vector>

// Mirrors platforms/android/native/client_jni.cpp. The shared C ABI takes UTF-8 JSON in and returns
// UTF-8 JSON out, so every binding here is the same three steps: read the arguments, call one
// msime_client_* entry point, hand the response back and free it.

struct SnapshotReader {
    explicit SnapshotReader(const std::string &path)
        : descriptor(::open(path.c_str(), O_RDONLY | O_CLOEXEC | O_NOFOLLOW | O_NONBLOCK)) {
        struct stat metadata{};
        if (descriptor < 0 || ::fstat(descriptor, &metadata) != 0 || !S_ISREG(metadata.st_mode)) {
            if (descriptor >= 0) ::close(descriptor);
            descriptor = -1;
        }
    }
    ~SnapshotReader() { if (descriptor >= 0) ::close(descriptor); }
    SnapshotReader(const SnapshotReader &) = delete;
    SnapshotReader &operator=(const SnapshotReader &) = delete;

    int next() noexcept {
        if (pending != kNoPending) {
            const int value = pending;
            pending = kNoPending;
            return value;
        }
        for (;;) {
            if (offset < available) return buffer[offset++];
            const ssize_t count = ::read(descriptor, buffer, sizeof(buffer));
            if (count > 0) {
                offset = 0;
                available = static_cast<size_t>(count);
                continue;
            }
            if (count == 0) return kEof;
            if (errno == EINTR) continue;
            return kError;
        }
    }

    int peek() noexcept {
        if (pending == kNoPending) pending = next();
        return pending;
    }

    static constexpr int kNoPending = -3;
    static constexpr int kEof = -1;
    static constexpr int kError = -2;
    int descriptor = -1;
    unsigned char buffer[4096]{};
    size_t offset = 0;
    size_t available = 0;
    int pending = kNoPending;
};

static intptr_t snapshotNext(void *context, uint8_t *buffer, size_t capacity) noexcept {
    auto *reader = static_cast<SnapshotReader *>(context);
    if (!reader || !buffer || capacity == 0) return -1;
    for (;;) {
        size_t length = 0;
        bool ended = false;
        // Reserve one byte for the NUL terminator used by the lightweight record discriminator.
        // A full buffer is still a malformed overlong line, never a reason to write past it.
        while (length + 1 < capacity) {
            const int value = reader->next();
            if (value == SnapshotReader::kEof) {
                ended = true;
                break;
            }
            if (value == SnapshotReader::kError) return -1;
            if (value == '\n') {
                ended = true;
                break;
            }
            if (value == '\r' && reader->peek() == '\n') {
                reader->next();
                ended = true;
                break;
            }
            buffer[length++] = static_cast<uint8_t>(value);
        }
        if (!ended || length == 0) return ended && length == 0 ? 0 : -1;
        buffer[length] = 0;
        const char *type = std::strstr(reinterpret_cast<const char *>(buffer), "\"type\":\"");
        if (!type) return -1;
        type += 8;
        const bool engine_record = std::strncmp(type, "overlay\"", 8) == 0
            || std::strncmp(type, "position\"", 9) == 0
            || std::strncmp(type, "selection\"", 10) == 0;
        if (engine_record) return static_cast<intptr_t>(length);
        if (std::strncmp(type, "header\"", 7) == 0
                || std::strncmp(type, "entry\"", 6) == 0
                || std::strncmp(type, "footer\"", 7) == 0) continue;
        return -1;
    }
}

// The Rust side owns the response buffer until it is handed back, so every exit path frees it.
static napi_value response(napi_env env, char *value) {
    auto owned = msime::host_api::own_string(value);
    if (!owned) return nullptr;
    const size_t length = std::strlen(owned.get());
    napi_value output = nullptr;
    const napi_status status = napi_create_string_utf8(env, owned.get(), length, &output);
    return status == napi_ok ? output : nullptr;
}

// Arguments arrive as ArkTS strings holding UTF-8 JSON. napi_create/get_string_utf8 is plain UTF-8,
// unlike JNI's modified form, so supplementary characters in candidates and resource paths cross
// unchanged without a byte-array detour.
// Keep the bridge from copying an attacker-controlled ArkTS string before the
// shared C ABI can apply the per-operation request limit.  The largest JSON
// request accepted by that ABI is dictionary collections (17 MiB); larger
// inputs are malformed for every N-API entry point and are forwarded as the
// same empty buffer used for other argument failures.
constexpr size_t kMaxTextArgumentBytes = 17 * 1024 * 1024;

static bool argumentText(napi_env env, napi_value value, std::string &out) {
    size_t length = 0;
    if (napi_get_value_string_utf8(env, value, nullptr, 0, &length) != napi_ok) return false;
    if (length > kMaxTextArgumentBytes) return false;
    out.assign(length, '\0');
    size_t written = 0;
    if (napi_get_value_string_utf8(env, value, out.data(), length + 1, &written) != napi_ok) {
        return false;
    }
    out.resize(written);
    return true;
}

static bool argumentHandle(napi_env env, napi_value value, uint64_t &out) {
    int64_t handle = 0;
    if (napi_get_value_int64(env, value, &handle) != napi_ok || handle < 0) return false;
    out = static_cast<uint64_t>(handle);
    return true;
}

static bool argumentFlag(napi_env env, napi_value value, bool &out) {
    return napi_get_value_bool(env, value, &out) == napi_ok;
}

static bool argumentIndex(napi_env env, napi_value value, size_t &out) {
    int64_t index = 0;
    if (napi_get_value_int64(env, value, &index) != napi_ok) return false;
    if (index < 0 || static_cast<uint64_t>(index) > std::numeric_limits<size_t>::max()) return false;
    out = static_cast<size_t>(index);
    return true;
}

static bool argumentInt32(napi_env env, napi_value value, int32_t &out) {
    return napi_get_value_int32(env, value, &out) == napi_ok;
}

// 触点坐标：ArkTS 的 number 是双精度，C ABI 收 float。超出 float 范围的双精度转 float 是未定义行为，所以不是有限数或超界时交 NaN，Rust 那边把它当作没有触点（等同 msime_client_character）。
static bool argumentCoordinate(napi_env env, napi_value value, float &out) {
    double number = 0;
    if (napi_get_value_double(env, value, &number) != napi_ok) return false;
    out = std::isfinite(number) && std::fabs(number) <= static_cast<double>(std::numeric_limits<float>::max())
        ? static_cast<float>(number) : std::numeric_limits<float>::quiet_NaN();
    return true;
}

// 几何代次是 u32；napi_get_value_uint32 会把负数和超界的值悄悄折回范围内，所以按 int64 读再查范围。
static bool argumentUint32(napi_env env, napi_value value, uint32_t &out) {
    int64_t number = 0;
    if (napi_get_value_int64(env, value, &number) != napi_ok) return false;
    if (number < 0 || number > static_cast<int64_t>(std::numeric_limits<uint32_t>::max())) return false;
    out = static_cast<uint32_t>(number);
    return true;
}

static bool argumentArrayBuffer(napi_env env, napi_value value, std::vector<uint8_t> &out,
                               size_t maximum = std::numeric_limits<size_t>::max()) {
    bool is_array_buffer = false;
    if (napi_is_arraybuffer(env, value, &is_array_buffer) != napi_ok || !is_array_buffer) return false;
    void *data = nullptr;
    size_t length = 0;
    if (napi_get_arraybuffer_info(env, value, &data, &length) != napi_ok) return false;
    // N-API may expose a zero-length ArrayBuffer with a null data pointer. Empty PCM is a
    // legitimate final audio frame, so only require storage when there are bytes to copy.
    // Check the byte length before copying.  The callers that decode provider frames have a
    // one-megabyte protocol limit; copying an untrusted ArrayBuffer first would let a malformed
    // bridge call allocate an arbitrary amount of native memory before it is rejected.
    if (length > maximum) return false;
    if (length == 0) {
        out.clear();
        return true;
    }
    if (!data) return false;
    out.assign(static_cast<const uint8_t *>(data), static_cast<const uint8_t *>(data) + length);
    return true;
}

static bool gzipCompress(const std::vector<uint8_t> &input, std::vector<uint8_t> &output) {
    if (input.size() > static_cast<size_t>(std::numeric_limits<uInt>::max())) return false;
    z_stream stream{};
    if (deflateInit2(&stream, Z_DEFAULT_COMPRESSION, Z_DEFLATED, 15 + 16, 8,
            Z_DEFAULT_STRATEGY) != Z_OK) return false;
    const size_t capacity = compressBound(static_cast<uLong>(input.size())) + 32;
    output.assign(capacity, 0);
    stream.next_in = const_cast<Bytef *>(reinterpret_cast<const Bytef *>(input.data()));
    stream.avail_in = static_cast<uInt>(input.size());
    stream.next_out = reinterpret_cast<Bytef *>(output.data());
    stream.avail_out = static_cast<uInt>(output.size());
    const int status = deflate(&stream, Z_FINISH);
    const bool ok = status == Z_STREAM_END;
    if (ok) output.resize(stream.total_out);
    deflateEnd(&stream);
    return ok;
}

static bool gzipDecompress(const uint8_t *input, size_t input_length, std::vector<uint8_t> &output) {
    constexpr size_t max_output = 1024 * 1024;
    if (!input || input_length == 0 || input_length > max_output) return false;
    z_stream stream{};
    if (inflateInit2(&stream, 15 + 16) != Z_OK) return false;
    output.assign(max_output, 0);
    stream.next_in = const_cast<Bytef *>(reinterpret_cast<const Bytef *>(input));
    stream.avail_in = static_cast<uInt>(input_length);
    stream.next_out = reinterpret_cast<Bytef *>(output.data());
    stream.avail_out = static_cast<uInt>(output.size());
    const int status = inflate(&stream, Z_FINISH);
    const bool ok = status == Z_STREAM_END && stream.avail_in == 0;
    if (ok) output.resize(stream.total_out);
    inflateEnd(&stream);
    return ok;
}

static bool arguments(napi_env env, napi_callback_info info, size_t expected,
                      std::vector<napi_value> &out) {
    size_t count = expected;
    out.assign(expected, nullptr);
    if (napi_get_cb_info(env, info, &count, out.data(), nullptr, nullptr) != napi_ok) return false;
    return count >= expected;
}

static napi_value invalid(napi_env env, const char *message) {
    napi_throw_error(env, nullptr, message);
    return nullptr;
}

// A malformed document reaches the Rust side as an empty buffer, which answers with the same
// structured error every other host sees rather than a native crash.
#define TEXT_ENTRY(name, call)                                                                     \
    static napi_value name(napi_env env, napi_callback_info info) {                                 \
        std::vector<napi_value> argv;                                                               \
        std::string text;                                                                           \
        if (!arguments(env, info, 1, argv) || !argumentText(env, argv[0], text)) {                  \
            return response(env, call(nullptr, 0));                                                 \
        }                                                                                           \
        return response(env,                                                                        \
            call(reinterpret_cast<const uint8_t *>(text.data()), text.size()));                     \
    }

TEXT_ENTRY(LoadPreferences, msime_client_load_preferences)
TEXT_ENTRY(SkinCatalog, msime_client_skin_catalog)
TEXT_ENTRY(ResolveTheme, msime_client_resolve_theme)
// 按宿主本地月份和深色模式给出应用主题的颜色；它是纯函数，所以设置页和键盘都在主线程上解析。
TEXT_ENTRY(ResolveAppTheme, msime_client_resolve_app_theme)
TEXT_ENTRY(DictionaryManifest, msime_client_dictionary_manifest)
// 九键双拼的表、问题和键面；请求与 Android、iOS 共用同一份 JSON 契约。
TEXT_ENTRY(NineKeyShuangpinLayout, msime_client_nine_key_shuangpin_layout)
// 26 键双拼的表、问题和键位提示；请求与 Android、iOS 共用同一份 JSON 契约。
TEXT_ENTRY(ShuangpinCustomLayout, msime_client_shuangpin_custom_layout)
TEXT_ENTRY(TouchShuangpinSettings, msime_client_touch_shuangpin_settings)
TEXT_ENTRY(QuanpinAutocorrect, msime_client_quanpin_autocorrect)
TEXT_ENTRY(CustomShuangpinSettings, msime_client_custom_shuangpin_settings)
TEXT_ENTRY(SkinResource, msime_client_skin_resource)
TEXT_ENTRY(SkinToolbarStylesheet, msime_client_skin_toolbar_stylesheet)
TEXT_ENTRY(SkinToolbarImageLayout, msime_client_skin_toolbar_image_layout)
TEXT_ENTRY(KeyboardSkinTrial, msime_client_keyboard_skin_trial)
TEXT_ENTRY(Dictionary, msime_client_dictionary)
// 固定为不联网的本机清除，不能把通用账号操作暴露成同步请求。
TEXT_ENTRY(DictionaryLearningReset, msime_client_learning_reset_settings)
TEXT_ENTRY(TypingStatistics, msime_client_typing_statistics)
TEXT_ENTRY(PersonalWordbookMerge, msime_client_personal_wordbook_merge)
TEXT_ENTRY(PersonalWordbookDrain, msime_client_personal_wordbook_drain)
// 长按菜单的「朗读」和背单词卡片的喇叭要读的英文：纯函数，不读写文件，打开菜单时在主线程上调用。
TEXT_ENTRY(ReadAloudText, msime_client_read_aloud_text)
TEXT_ENTRY(MobileClipboardHistory, msime_client_mobile_clipboard_history)
TEXT_ENTRY(PersonalDictionarySync, msime_client_personal_dictionary_sync)
TEXT_ENTRY(PersonalDictionaryRequest, msime_client_personal_dictionary_request)
// The keyboard's flush after each personal-dictionary drain: it moves at most one queue batch, so it stays synchronous on the keyboard's own thread like the drain it follows.
TEXT_ENTRY(DictionaryCollections, msime_client_dictionary_collections)
// 键盘建会话之前的「我的词条」交换：最多写一批（128 项），和前面的个人词库排空一样同步地在键盘自己的线程上做。
TEXT_ENTRY(UserWordsMirror, msime_client_user_words_mirror)
TEXT_ENTRY(PrepareHost, msime_client_prepare_host)
TEXT_ENTRY(SnapshotVersion, msime_client_snapshot_version)
TEXT_ENTRY(SnapshotInspect, msime_client_snapshot_inspect)
TEXT_ENTRY(SnapshotQueue, msime_client_snapshot_queue)
TEXT_ENTRY(CloudRequestUrl, msime_client_cloud_request_url)
// AI 辅助接口地址的规则只在 Rust：纯函数、不做 I/O，设置页和键盘都在主线程上同步调用。
TEXT_ENTRY(AiEndpointCheck, msime_client_ai_endpoint_check)
TEXT_ENTRY(KeySoundPack, msime_client_key_sound_pack)
TEXT_ENTRY(MusicPack, msime_client_music_pack)
TEXT_ENTRY(Plugins, msime_client_plugins)
TEXT_ENTRY(Create, msime_client_create)
// Usage reporting without the network: each touches a few small files under the telemetry directory, so the crash observer can call record_crash before the process goes.
TEXT_ENTRY(TelemetryBegin, msime_client_telemetry_begin)
TEXT_ENTRY(TelemetryConsent, msime_client_telemetry_consent)
TEXT_ENTRY(TelemetryEnd, msime_client_telemetry_end)
TEXT_ENTRY(TelemetryRecordCrash, msime_client_telemetry_record_crash)
TEXT_ENTRY(TelemetryClear, msime_client_telemetry_clear)

// 只在正常主线程路径准备共享层返回的路径和原构建头；信号回调不调用 NAPI 或 Rust。
static napi_value TelemetryNativeCapture(napi_env env, napi_callback_info info) {
    msime::crash::disarm();
    size_t count = 2;
    napi_value args[2]{};
    bool enabled = false;
    try {
        std::string path;
        std::string header;
        if (napi_get_cb_info(env, info, &count, args, nullptr, nullptr) == napi_ok
                && count == 2 && argumentText(env, args[0], path)
                && argumentText(env, args[1], header)
                && !path.empty() && path.size() < 4096 && header.size() < 1024
                && path.find('\0') == std::string::npos && header.find('\0') == std::string::npos
                && header.compare(0, 14, "MSIME-CRASH/1 ") == 0) {
            msime::crash::install_crash_handlers();
            msime::crash::arm(path, header);
            enabled = msime::crash::is_armed();
        }
    } catch (...) { msime::crash::disarm(); }
    napi_value result = nullptr;
    if (napi_get_boolean(env, enabled, &result) != napi_ok) {
        msime::crash::disarm();
        return nullptr;
    }
    return result;
}

// 按需加载 sherpa-onnx HAR 的原生库后刷新崩溃记录器模块快照。
static napi_value TelemetryNativeRefreshModules(napi_env env, napi_callback_info) {
    msime_native_crash_refresh_modules();
    napi_value result = nullptr;
    return napi_get_undefined(env, &result) == napi_ok ? result : nullptr;
}
TEXT_ENTRY(NoticeDismiss, msime_client_notice_dismiss)
// 宿主自报的 User-Agent 由 Rust 拼装和清洗（#8201 的 P11）：纯函数，不联网、不读文件。
TEXT_ENTRY(ClientAgent, msime_client_client_agent)
// 昵称草稿的纯计算入口，与其他宿主共享规范化、校验和控件上限。
TEXT_ENTRY(AccountName, msime_client_account_name)
// 取消一次 AI 皮肤生成：立即返回，可以在任意线程上调用。
TEXT_ENTRY(AiSkinCancel, msime_client_ai_skin_cancel)

struct SnapshotRestoreWork {
    napi_async_work work = nullptr;
    napi_deferred deferred = nullptr;
    std::string request;
    std::string file;
    char *result = nullptr;
};

static void executeSnapshotRestore(napi_env, void *data) {
    auto *work = static_cast<SnapshotRestoreWork *>(data);
    work->result = msime_client_snapshot_restore(
        reinterpret_cast<const uint8_t *>(work->request.data()), work->request.size(),
        reinterpret_cast<const uint8_t *>(work->file.data()), work->file.size());
}

static void completeSnapshotRestore(napi_env env, napi_status status, void *data) {
    auto *work = static_cast<SnapshotRestoreWork *>(data);
    auto owned = msime::host_api::own_string(work->result);
    napi_value value = nullptr;
    bool resolved = status == napi_ok && owned
        && napi_create_string_utf8(env, owned.get(), std::strlen(owned.get()), &value) == napi_ok;
    if (resolved) {
        napi_resolve_deferred(env, work->deferred, value);
    } else {
        napi_value message = nullptr;
        napi_value error = nullptr;
        if (napi_create_string_utf8(env, "Snapshot restore worker failed", NAPI_AUTO_LENGTH,
                &message) == napi_ok
                && napi_create_error(env, nullptr, message, &error) == napi_ok) {
            napi_reject_deferred(env, work->deferred, error);
        } else {
            napi_get_undefined(env, &error);
            napi_reject_deferred(env, work->deferred, error);
        }
    }
    napi_delete_async_work(env, work->work);
    delete work;
}

static napi_value SnapshotRestore(napi_env env, napi_callback_info info) {
    std::vector<napi_value> argv;
    auto *work = new SnapshotRestoreWork();
    if (!arguments(env, info, 2, argv) || !argumentText(env, argv[0], work->request)
            || !argumentText(env, argv[1], work->file)) {
        delete work;
        return invalid(env, "Expected a snapshot restore request and private file path");
    }
    napi_value promise = nullptr;
    napi_value resource = nullptr;
    if (napi_create_promise(env, &work->deferred, &promise) != napi_ok
            || napi_create_string_utf8(env, "MSIME snapshot restore", NAPI_AUTO_LENGTH,
                &resource) != napi_ok
            || napi_create_async_work(env, nullptr, resource, executeSnapshotRestore,
                completeSnapshotRestore, work, &work->work) != napi_ok) {
        delete work;
        return invalid(env, "Unable to create snapshot restore worker");
    }
    if (napi_queue_async_work(env, work->work) != napi_ok) {
        napi_delete_async_work(env, work->work);
        delete work;
        return invalid(env, "Unable to queue snapshot restore worker");
    }
    return promise;
}

TEXT_ENTRY(VoiceHotwordCorrect, msime_client_voice_hotword_correct)
// 本地模型最终文本里的汉字数字改写成数字；纯函数，只改写不自带 ITN 的 kind。
TEXT_ENTRY(VoiceNormalizeNumbers, msime_client_voice_normalize_numbers)
// 识别结果上屏前按共享偏好处理标点；只由最终结果路径调用。
TEXT_ENTRY(VoicePunctuation, msime_client_voice_punctuation)
TEXT_ENTRY(VoiceLocalModels, msime_client_voice_local_models)
TEXT_ENTRY(VoiceLocalModelCancel, msime_client_voice_local_model_cancel)
TEXT_ENTRY(ResourcePacks, msime_client_resource_packs)
TEXT_ENTRY(ResourcePackRemove, msime_client_resource_pack_remove)

static void rejectWith(napi_env env, napi_deferred deferred, const char *text) {
    napi_value message = nullptr;
    napi_value error = nullptr;
    if (napi_create_string_utf8(env, text, NAPI_AUTO_LENGTH, &message) != napi_ok
            || napi_create_error(env, nullptr, message, &error) != napi_ok) {
        napi_get_undefined(env, &error);
    }
    napi_reject_deferred(env, deferred, error);
}

// Settles a voice promise with the Rust response and frees it; a missing response is the only rejection, every refusal arrives as {"ok":false} like the synchronous calls.
static void settleVoicePromise(napi_env env, napi_status status, napi_deferred deferred, char *result,
                               const char *failure) {
    auto owned = msime::host_api::own_string(result);
    napi_value value = nullptr;
    const bool resolved = status == napi_ok && owned
        && napi_create_string_utf8(env, owned.get(), std::strlen(owned.get()), &value) == napi_ok;
    if (resolved) {
        napi_resolve_deferred(env, deferred, value);
    } else {
        rejectWith(env, deferred, failure);
    }
}

// The hotword read touches the user dictionary store, which the host API refuses on the UI thread, so it runs as async work and answers through a promise.
struct VoiceHotwordsWork {
    napi_async_work work = nullptr;
    napi_deferred deferred = nullptr;
    std::string request;
    char *result = nullptr;
};

static void executeVoiceHotwords(napi_env, void *data) {
    auto *work = static_cast<VoiceHotwordsWork *>(data);
    work->result = msime_client_voice_hotwords(
        reinterpret_cast<const uint8_t *>(work->request.data()), work->request.size());
}

static void completeVoiceHotwords(napi_env env, napi_status status, void *data) {
    auto *work = static_cast<VoiceHotwordsWork *>(data);
    settleVoicePromise(env, status, work->deferred, work->result, "Voice hotword worker failed");
    napi_delete_async_work(env, work->work);
    delete work;
}

static napi_value VoiceHotwords(napi_env env, napi_callback_info info) {
    std::vector<napi_value> argv;
    auto *work = new VoiceHotwordsWork();
    if (!arguments(env, info, 1, argv) || !argumentText(env, argv[0], work->request)) {
        delete work;
        return invalid(env, "Expected a voice hotword request");
    }
    napi_value promise = nullptr;
    napi_value resource = nullptr;
    if (napi_create_promise(env, &work->deferred, &promise) != napi_ok
            || napi_create_string_utf8(env, "MSIME voice hotwords", NAPI_AUTO_LENGTH,
                &resource) != napi_ok
            || napi_create_async_work(env, nullptr, resource, executeVoiceHotwords,
                completeVoiceHotwords, work, &work->work) != napi_ok) {
        delete work;
        return invalid(env, "Unable to create voice hotword worker");
    }
    if (napi_queue_async_work(env, work->work) != napi_ok) {
        napi_delete_async_work(env, work->work);
        delete work;
        return invalid(env, "Unable to queue voice hotword worker");
    }
    return promise;
}

// Registering the anonymous account waits on the network, so it runs as async work and answers through a promise; a refusal or a failed request arrives as {"ok":false}.
struct AnonymousAccountWork {
    napi_async_work work = nullptr;
    napi_deferred deferred = nullptr;
    std::string directory;
    char *result = nullptr;
};

static void executeAnonymousAccount(napi_env, void *data) {
    auto *work = static_cast<AnonymousAccountWork *>(data);
    work->result = msime_client_ensure_anonymous_account(
        reinterpret_cast<const uint8_t *>(work->directory.data()), work->directory.size());
}

static void completeAnonymousAccount(napi_env env, napi_status status, void *data) {
    auto *work = static_cast<AnonymousAccountWork *>(data);
    settleVoicePromise(env, status, work->deferred, work->result, "Anonymous account worker failed");
    napi_delete_async_work(env, work->work);
    delete work;
}

static napi_value EnsureAnonymousAccount(napi_env env, napi_callback_info info) {
    std::vector<napi_value> argv;
    auto *work = new AnonymousAccountWork();
    if (!arguments(env, info, 1, argv) || !argumentText(env, argv[0], work->directory)) {
        delete work;
        return invalid(env, "Expected an account directory");
    }
    napi_value promise = nullptr;
    napi_value resource = nullptr;
    if (napi_create_promise(env, &work->deferred, &promise) != napi_ok
            || napi_create_string_utf8(env, "MSIME anonymous account", NAPI_AUTO_LENGTH,
                &resource) != napi_ok
            || napi_create_async_work(env, nullptr, resource, executeAnonymousAccount,
                completeAnonymousAccount, work, &work->work) != napi_ok) {
        delete work;
        return invalid(env, "Unable to create anonymous account worker");
    }
    if (napi_queue_async_work(env, work->work) != napi_ok) {
        napi_delete_async_work(env, work->work);
        delete work;
        return invalid(env, "Unable to queue anonymous account worker");
    }
    return promise;
}

// 较慢的单文档请求共用一个工作线程：上报、公告和检查更新要等网络，自定义皮肤库要在锁内读写有上限的数 MB 文件。
using RequestCall = char *(*)(const uint8_t *, size_t);

struct RequestWork {
    napi_async_work work = nullptr;
    napi_deferred deferred = nullptr;
    RequestCall call = nullptr;
    std::string request;
    char *result = nullptr;
};

static void executeRequest(napi_env, void *data) {
    auto *work = static_cast<RequestWork *>(data);
    work->result = work->call(
        reinterpret_cast<const uint8_t *>(work->request.data()), work->request.size());
}

static void completeRequest(napi_env env, napi_status status, void *data) {
    auto *work = static_cast<RequestWork *>(data);
    settleVoicePromise(env, status, work->deferred, work->result, "Request worker failed");
    napi_delete_async_work(env, work->work);
    delete work;
}

static napi_value queueRequest(napi_env env, napi_callback_info info, RequestCall call,
                               const char *name) {
    std::vector<napi_value> argv;
    auto *work = new RequestWork();
    work->call = call;
    if (!arguments(env, info, 1, argv) || !argumentText(env, argv[0], work->request)) {
        delete work;
        return invalid(env, "Expected a request document");
    }
    napi_value promise = nullptr;
    napi_value resource = nullptr;
    if (napi_create_promise(env, &work->deferred, &promise) != napi_ok
            || napi_create_string_utf8(env, name, NAPI_AUTO_LENGTH, &resource) != napi_ok
            || napi_create_async_work(env, nullptr, resource, executeRequest,
                completeRequest, work, &work->work) != napi_ok) {
        delete work;
        return invalid(env, "Unable to create request worker");
    }
    if (napi_queue_async_work(env, work->work) != napi_ok) {
        napi_delete_async_work(env, work->work);
        delete work;
        return invalid(env, "Unable to queue request worker");
    }
    return promise;
}

// 目录 fd 在同步入口复制；选择器授权和原 File 对象的生命周期不影响工作线程。
struct SkinFolderWork {
    napi_async_work work = nullptr;
    napi_deferred deferred = nullptr;
    int source = -1;
    int destination = -1;
    bool copied = false;
    ~SkinFolderWork() {
        if (source >= 0) close(source);
        if (destination >= 0) close(destination);
    }
};

static void executeSkinFolder(napi_env, void *data) {
    auto *work = static_cast<SkinFolderWork *>(data);
    work->copied = copySkinFolderByFd(work->source, work->destination);
}

static void completeSkinFolder(napi_env env, napi_status status, void *data) {
    auto *work = static_cast<SkinFolderWork *>(data);
    napi_value value = nullptr;
    if (status == napi_ok && napi_get_boolean(env, work->copied, &value) == napi_ok) {
        napi_resolve_deferred(env, work->deferred, value);
    } else {
        rejectWith(env, work->deferred, "Skin folder staging failed");
    }
    napi_delete_async_work(env, work->work);
    delete work;
}

static napi_value StageSkinFolder(napi_env env, napi_callback_info info) {
    std::vector<napi_value> argv;
    int32_t source = -1;
    int32_t destination = -1;
    if (!arguments(env, info, 2, argv) || !argumentInt32(env, argv[0], source)
            || !argumentInt32(env, argv[1], destination) || source < 0 || destination < 0) {
        return invalid(env, "Expected source and destination directory descriptors");
    }
    auto *work = new SkinFolderWork();
    work->source = fcntl(source, F_DUPFD_CLOEXEC, 0);
    work->destination = fcntl(destination, F_DUPFD_CLOEXEC, 0);
    if (work->source < 0 || work->destination < 0) {
        delete work;
        return invalid(env, "Cannot retain directory descriptors");
    }
    napi_value promise = nullptr;
    napi_value resource = nullptr;
    if (napi_create_promise(env, &work->deferred, &promise) != napi_ok
            || napi_create_string_utf8(env, "MSIME skin folder staging", NAPI_AUTO_LENGTH,
                &resource) != napi_ok
            || napi_create_async_work(env, nullptr, resource, executeSkinFolder,
                completeSkinFolder, work, &work->work) != napi_ok) {
        delete work;
        return invalid(env, "Unable to create skin folder worker");
    }
    if (napi_queue_async_work(env, work->work) != napi_ok) {
        napi_delete_async_work(env, work->work);
        delete work;
        return invalid(env, "Unable to queue skin folder worker");
    }
    return promise;
}

static napi_value ResourcePackAdopt(napi_env env, napi_callback_info info) {
    return queueRequest(env, info, msime_client_resource_pack_adopt, "MSIME resource pack adoption");
}

static napi_value TelemetryFlush(napi_env env, napi_callback_info info) {
    return queueRequest(env, info, msime_client_telemetry_flush, "MSIME telemetry flush");
}

static napi_value Notices(napi_env env, napi_callback_info info) {
    return queueRequest(env, info, msime_client_notices, "MSIME notices");
}

// 笔画模型的读取和分类在工作线程执行，避免阻塞正在书写的界面。
static napi_value Handwriting(napi_env env, napi_callback_info info) {
    return queueRequest(env, info, msime_client_handwriting, "MSIME handwriting");
}

// 「关于」页的检查更新：读取 GitHub 发布列表最多要十秒，所以绝不能在 UI 线程上执行。
static napi_value UpdateCheck(napi_env env, napi_callback_info info) {
    return queueRequest(env, info, msime_client_update_check, "MSIME update check");
}

// A named design can carry a photo, so both reading and mutating the library can parse and
// serialize megabytes while holding its file lock. The settings page awaits this worker.
static napi_value CustomSkinLibrary(napi_env env, napi_callback_info info) {
    return queueRequest(env, info, msime_client_custom_skin_library, "MSIME custom skin library");
}

// Reply templates are bounded but can still occupy several megabytes across the saved library;
// keep validation, locking and atomic replacement off the ArkTS thread as well.
static napi_value CommunityResourceLibrary(napi_env env, napi_callback_info info) {
    return queueRequest(env, info, msime_client_community_resource_library,
        "MSIME community resource library");
}

// Wordbook imports are bounded at several megabytes and rewrite the selected book and review
// progress. Keep parsing, file locks and atomic replacement off the ArkTS thread.
static napi_value VocabularyReview(napi_env env, napi_callback_info info) {
    return queueRequest(env, info, msime_client_vocabulary_review, "MSIME vocabulary review");
}

// 键盘长按菜单的「加入生词本」写进键盘自己沙箱里的生词本：要取词书目录的文件锁、读写整本生词本，不在 ArkTS 线程上做。设置应用导入键盘发布的那本时的合并（personalWordbookMerge）和键盘清走交过的词（personalWordbookDrain）是同步的，因为共享沙箱的导入本身就在主线程上同步进行（SharedStateMirror），和统计的合并一样；请求里只有文件路径，生词本平常很小，代价是工作线程正拿着词书目录的锁（例如导入一份大词表）时主线程要等它做完。
static napi_value PersonalWordbookAdd(napi_env env, napi_callback_info info) {
    return queueRequest(env, info, msime_client_personal_wordbook_add, "MSIME personal wordbook add");
}

// 「统计」标签页的概览要读取整份统计文档、推导每个时间窗口，并在键盘进程同样会获取的文件锁下写入新达成的徽章，所以设置应用把它放到 ArkTS 线程之外运行，就像 Android 放在 worker 上运行一样。键盘的记录量小，继续使用同步的 `typingStatistics`。
static napi_value TypingStatisticsAsync(napi_env env, napi_callback_info info) {
    return queueRequest(env, info, msime_client_typing_statistics, "MSIME typing statistics");
}

// Picked skins are checked against the manifest and copied with a bounded tree budget. Run that
// validation and replacement off the ArkTS thread so a large folder cannot freeze settings.
static napi_value SkinImport(napi_env env, napi_callback_info info) {
    return queueRequest(env, info, msime_client_skin_import, "MSIME skin import");
}

// 「制作皮肤」要解码最多 2 MiB 的图片、在临时目录或皮肤目录里写包并整体替换，放到 ArkTS 线程之外运行。
static napi_value CandidateSkinEditor(napi_env env, napi_callback_info info) {
    return queueRequest(env, info, msime_client_candidate_skin_editor, "MSIME candidate skin editor");
}

// Named dictionaries: an import parses up to 16 MiB of text and every operation rewrites the collection files under their lock, so the settings page runs them on a worker and awaits the promise. The keyboard's small flush uses the synchronous `dictionaryCollections`.
static napi_value DictionaryCollectionsAsync(napi_env env, napi_callback_info info) {
    return queueRequest(env, info, msime_client_dictionary_collections,
        "MSIME dictionary collections");
}

// 搜狗细胞词库转成标准文本（`msime_client_dictionary_scel_text`）：纯函数，但请求是整个文件的 base64，解码和转换放在工作线程上，设置页等 promise。
// 设置应用自己排空它的个人词库队列（导入的个人词库文件、云词库下载、命名词库）：每次取维护权写一小批，放在工作线程上。
static napi_value PersonalDictionarySyncAsync(napi_env env, napi_callback_info info) {
    return queueRequest(env, info, msime_client_personal_dictionary_sync, "MSIME personal dictionary sync");
}

// 设置应用的「我的词条」交换和键盘失去焦点时的发布：要读整份日志，设置应用那边还要写词库，放在工作线程上。
static napi_value UserWordsMirrorAsync(napi_env env, napi_callback_info info) {
    return queueRequest(env, info, msime_client_user_words_mirror, "MSIME user words mirror");
}

static napi_value DictionaryScelTextAsync(napi_env env, napi_callback_info info) {
    return queueRequest(env, info, msime_client_dictionary_scel_text, "MSIME dictionary scel text");
}

// The settings page's 修复配置文件: copies the unreadable document aside and rewrites it under the preferences writer lock, so it runs on a worker like every other call that may wait on that lock.
static napi_value RepairPreferences(napi_env env, napi_callback_info info) {
    return queueRequest(env, info, msime_client_repair_preferences, "MSIME repair preferences");
}

// 键盘的常用语存放在一个文件里，设置进程和键盘进程都会在锁下重写它，装上短语包后文档可达数 MB，所以每个操作都在 ArkTS 线程之外运行。
static napi_value CommonPhrases(napi_env env, napi_callback_info info) {
    return queueRequest(env, info, msime_client_common_phrases, "MSIME common phrases");
}

// 账号与云端业务（#8201 第 2 步）：会话、刷新令牌和全部 HTTP 都在 Rust 的目录模式里，这些入口会阻塞网络、或要等另一个线程的刷新放开 account-refresh.lock，所以和上面的慢请求一样在工作线程上调用、经 promise 回答。几分钟级的长任务（对话、整份快照、AI 皮肤）不走这里，见下面的 startThreadRequest。
static napi_value Account(napi_env env, napi_callback_info info) {
    return queueRequest(env, info, msime_client_account, "MSIME account");
}

static napi_value Community(napi_env env, napi_callback_info info) {
    return queueRequest(env, info, msime_client_community, "MSIME community");
}

static napi_value CloudDictionary(napi_env env, napi_callback_info info) {
    return queueRequest(env, info, msime_client_cloud_dictionary, "MSIME cloud dictionary");
}

static napi_value AccountCloudClipboard(napi_env env, napi_callback_info info) {
    return queueRequest(env, info, msime_client_account_cloud_clipboard,
        "MSIME account cloud clipboard");
}

// 自建中继和 WebDAV 网盘（docs/cloud-clipboard-relay.md、docs/cloud-clipboard-webdav.md）：驱动、密钥串和网盘日志都在 Rust 里，会阻塞网络，与账号的云剪贴板一样在工作线程上调用。
static napi_value RelayCloudClipboard(napi_env env, napi_callback_info info) {
    return queueRequest(env, info, msime_client_relay_cloud_clipboard,
        "MSIME relay cloud clipboard");
}

static napi_value CloudClipboardWebDavProbe(napi_env env, napi_callback_info info) {
    return queueRequest(env, info, msime_client_cloud_clipboard_webdav_probe,
        "MSIME cloud clipboard webdav probe");
}

// 「我的词条」经 WebDAV 网盘同步（docs/dictionary-webdav-sync.md）：除 status 外都会阻塞网络，整次同步还持有一把文件锁，所以在工作线程上调用。只有设置应用调它：键盘扩展在自己的沙箱里调会登记成另一台设备（scripts/test-harmony-dictionary-sync.py 守着）。
static napi_value DictionarySync(napi_env env, napi_callback_info info) {
    return queueRequest(env, info, msime_client_dictionary_sync, "MSIME dictionary sync");
}

// 只有设置应用调用，偏好文件操作和网盘请求在工作线程上完成。
static napi_value SettingsWebDavSync(napi_env env, napi_callback_info info) {
    return queueRequest(env, info, msime_client_settings_sync, "MSIME WebDAV settings sync");
}

// 云剪贴板该走哪条路：头文件规定它只读偏好、不联网，所以同步调用，键盘在主线程上核对列表的绑定时也读它。参数是偏好目录的绝对路径本身（不是 JSON），与 accountStatus 一样。
static napi_value CloudClipboardSource(napi_env env, napi_callback_info info) {
    std::vector<napi_value> argv;
    std::string directory;
    if (!arguments(env, info, 1, argv) || !argumentText(env, argv[0], directory)) {
        return response(env, msime_client_cloud_clipboard_source(nullptr, 0));
    }
    return response(env, msime_client_cloud_clipboard_source(
        reinterpret_cast<const uint8_t *>(directory.data()), directory.size()));
}

static napi_value EnsureAnonymousAccountWithAgent(napi_env env, napi_callback_info info) {
    return queueRequest(env, info, msime_client_ensure_anonymous_account_with_agent,
        "MSIME anonymous account with agent");
}

// 设置同步的导出与应用：导出要读共享偏好，应用要在偏好存储的锁里比较并交换写回，与 repairPreferences 一样可能等那把锁。
static napi_value HarmonySettingsExport(napi_env env, napi_callback_info info) {
    return queueRequest(env, info, msime_client_account_harmony_settings_export,
        "MSIME harmony settings export");
}

static napi_value HarmonySettingsApply(napi_env env, napi_callback_info info) {
    return queueRequest(env, info, msime_client_account_harmony_settings_apply,
        "MSIME harmony settings apply");
}

// 把字符串写成 JSON 字符串字面量。只给 AccountStatus 拼目录用：ArkTS 交来的是普通文本，不是 JSON。
static void appendJsonString(std::string &out, const std::string &text) {
    static const char kHex[] = "0123456789abcdef";
    out.push_back('"');
    for (const char raw : text) {
        const auto byte = static_cast<unsigned char>(raw);
        if (byte == '"' || byte == '\\') {
            out.push_back('\\');
            out.push_back(raw);
        } else if (byte < 0x20) {
            out.append("\\u00");
            out.push_back(kHex[byte >> 4]);
            out.push_back(kHex[byte & 0x0f]);
        } else {
            out.push_back(raw);
        }
    }
    out.push_back('"');
}

// 目录模式的 {operation:"status"}：头文件规定它只读本地会话文件、不联网，所以同步调用，键盘在准备词库快照时、云剪贴板面板在核对账号时直接读。只接受一个目录参数、自己拼出请求，这样同步入口不会被拿去发要联网的操作。
static napi_value AccountStatus(napi_env env, napi_callback_info info) {
    std::vector<napi_value> argv;
    std::string directory;
    if (!arguments(env, info, 1, argv) || !argumentText(env, argv[0], directory)) {
        return response(env, msime_client_account(nullptr, 0));
    }
    std::string request = "{\"directory\":";
    appendJsonString(request, directory);
    request.append(",\"action\":{\"operation\":\"status\"}}");
    return response(env, msime_client_account(
        reinterpret_cast<const uint8_t *>(request.data()), request.size()));
}

// 几分钟级的长任务（对话最长 125 秒、整份快照最多 512 MiB、AI 皮肤约 5 分钟）各起一个线程，不占 uv 线程池：那几个线程还要跑偏好、词库和上面的账号请求，被三张插画占满时设置页的其他操作都会卡住。结果经线程安全函数回到 ArkTS 线程兑现 promise；AI 皮肤的进度也经同一种通道送回。
struct ThreadRequestWork {
    napi_deferred deferred = nullptr;
    napi_threadsafe_function done = nullptr;
    napi_threadsafe_function progress = nullptr;
    RequestCall call = nullptr;
    bool ai_skin = false;
    std::string request;
    char *result = nullptr;
    const char *failure = "Thread request failed";
};

static void callAiSkinProgress(napi_env env, napi_value callback, void *, void *data) {
    auto *completed = static_cast<uint32_t *>(data);
    if (env != nullptr && callback != nullptr) {
        napi_value argument = nullptr;
        napi_value receiver = nullptr;
        if (napi_create_uint32(env, *completed, &argument) == napi_ok
                && napi_get_undefined(env, &receiver) == napi_ok) {
            napi_call_function(env, receiver, callback, 1, &argument, nullptr);
        }
    }
    delete completed;
}

static void reportAiSkinProgress(void *context, uint32_t completed) {
    auto *work = static_cast<ThreadRequestWork *>(context);
    if (work->progress == nullptr) return;
    auto *value = new uint32_t(completed);
    if (napi_call_threadsafe_function(work->progress, value, napi_tsfn_nonblocking) != napi_ok) {
        delete value;
    }
}

static void settleThreadRequest(napi_env env, napi_value, void *, void *data) {
    auto *work = static_cast<ThreadRequestWork *>(data);
    if (env != nullptr) {
        settleVoicePromise(env, napi_ok, work->deferred, work->result, work->failure);
    } else {
        // 环境已经关闭，没有人再等这个 promise，只把 Rust 的回复还回去。
        msime::host_api::own_string(work->result);
    }
    delete work;
}

static void runThreadRequest(ThreadRequestWork *work) noexcept {
    const auto *bytes = reinterpret_cast<const uint8_t *>(work->request.data());
    if (work->ai_skin) {
        work->result = msime_client_ai_skin_generate(bytes, work->request.size(),
            work->progress != nullptr ? reportAiSkinProgress : nullptr, work);
    } else {
        work->result = work->call(bytes, work->request.size());
    }
    // 生成返回以后不会再有进度；先放掉进度通道，再交出结果，之后 work 可能随时被 ArkTS 线程删掉。
    if (work->progress != nullptr) {
        napi_release_threadsafe_function(work->progress, napi_tsfn_release);
        work->progress = nullptr;
    }
    napi_threadsafe_function done = work->done;
    if (napi_call_threadsafe_function(done, work, napi_tsfn_blocking) != napi_ok) {
        msime::host_api::own_string(work->result);
        delete work;
    }
    napi_release_threadsafe_function(done, napi_tsfn_release);
}

static napi_value noOperation(napi_env, napi_callback_info) {
    return nullptr;
}

static void releaseThreadChannels(ThreadRequestWork *work) {
    if (work->progress != nullptr) napi_release_threadsafe_function(work->progress, napi_tsfn_release);
    if (work->done != nullptr) napi_release_threadsafe_function(work->done, napi_tsfn_release);
}

static napi_value startThreadRequest(napi_env env, napi_callback_info info, RequestCall call,
                                     bool aiSkin, const char *name) {
    size_t count = 2;
    napi_value argv[2] = { nullptr, nullptr };
    if (napi_get_cb_info(env, info, &count, argv, nullptr, nullptr) != napi_ok || count < 1) {
        return invalid(env, "Expected a request document");
    }
    auto *work = new ThreadRequestWork();
    work->call = call;
    work->ai_skin = aiSkin;
    if (!argumentText(env, argv[0], work->request)) {
        delete work;
        return invalid(env, "Expected a request document");
    }
    napi_value resource = nullptr;
    napi_value placeholder = nullptr;
    if (napi_create_string_utf8(env, name, NAPI_AUTO_LENGTH, &resource) != napi_ok
            || napi_create_function(env, "done", NAPI_AUTO_LENGTH, noOperation, nullptr,
                &placeholder) != napi_ok
            || napi_create_threadsafe_function(env, placeholder, nullptr, resource, 0, 1, nullptr,
                nullptr, nullptr, settleThreadRequest, &work->done) != napi_ok) {
        delete work;
        return invalid(env, "Unable to create request channel");
    }
    napi_valuetype callbackType = napi_undefined;
    if (aiSkin && count >= 2 && napi_typeof(env, argv[1], &callbackType) == napi_ok
            && callbackType == napi_function
            && napi_create_threadsafe_function(env, argv[1], nullptr, resource, 0, 1, nullptr,
                nullptr, nullptr, callAiSkinProgress, &work->progress) != napi_ok) {
        releaseThreadChannels(work);
        delete work;
        return invalid(env, "Unable to create progress channel");
    }
    napi_value promise = nullptr;
    if (napi_create_promise(env, &work->deferred, &promise) != napi_ok) {
        releaseThreadChannels(work);
        delete work;
        return invalid(env, "Unable to create request promise");
    }
    try {
        std::thread(runThreadRequest, work).detach();
    } catch (...) {
        // 起不了线程时 promise 照样要有答案，与其他入口的工作线程失败一样以拒绝结束。
        rejectWith(env, work->deferred, "Unable to start request thread");
        releaseThreadChannels(work);
        delete work;
    }
    return promise;
}

// 对话的 chat 最长阻塞 125 秒；其余账号请求仍走 account。
static napi_value AccountThread(napi_env env, napi_callback_info info) {
    return startThreadRequest(env, info, msime_client_account, false, "MSIME account thread");
}

// 整份快照的预览、导出和恢复要下载或上传最多 512 MiB；列表、目录这些短请求仍走 cloudDictionary。
static napi_value CloudDictionarySnapshot(napi_env env, napi_callback_info info) {
    return startThreadRequest(env, info, msime_client_cloud_dictionary, false,
        "MSIME cloud dictionary snapshot");
}

// 第二个参数是可选的进度回调，每完成一张插画收到一次已完成的张数。
static napi_value AiSkinGenerate(napi_env env, napi_callback_info info) {
    return startThreadRequest(env, info, nullptr, true, "MSIME AI skin generate");
}

// A pack import extracts or copies up to a music pack's size and validates it before swapping it into place, which the header says belongs on a worker thread, so it runs as async work and answers through a promise. The small catalog, remove and name-list calls stay on the synchronous `plugins` entry.
struct PluginsWork {
    napi_async_work work = nullptr;
    napi_deferred deferred = nullptr;
    std::string request;
    char *result = nullptr;
};

static void executePlugins(napi_env, void *data) {
    auto *work = static_cast<PluginsWork *>(data);
    work->result = msime_client_plugins(
        reinterpret_cast<const uint8_t *>(work->request.data()), work->request.size());
}

static void completePlugins(napi_env env, napi_status status, void *data) {
    auto *work = static_cast<PluginsWork *>(data);
    settleVoicePromise(env, status, work->deferred, work->result, "Plugin worker failed");
    napi_delete_async_work(env, work->work);
    delete work;
}

static napi_value PluginsAsync(napi_env env, napi_callback_info info) {
    std::vector<napi_value> argv;
    auto *work = new PluginsWork();
    if (!arguments(env, info, 1, argv) || !argumentText(env, argv[0], work->request)) {
        delete work;
        return invalid(env, "Expected a plugins request");
    }
    napi_value promise = nullptr;
    napi_value resource = nullptr;
    if (napi_create_promise(env, &work->deferred, &promise) != napi_ok
            || napi_create_string_utf8(env, "MSIME plugins", NAPI_AUTO_LENGTH, &resource) != napi_ok
            || napi_create_async_work(env, nullptr, resource, executePlugins, completePlugins, work,
                &work->work) != napi_ok) {
        delete work;
        return invalid(env, "Unable to create plugin worker");
    }
    if (napi_queue_async_work(env, work->work) != napi_ok) {
        napi_delete_async_work(env, work->work);
        delete work;
        return invalid(env, "Unable to queue plugin worker");
    }
    return promise;
}

// A model install blocks for the whole download, so it runs as async work; progress is reported on that worker thread and crosses to the JS thread through a thread-safe function holding a copy of each document.
struct VoiceModelInstallWork {
    napi_async_work work = nullptr;
    napi_deferred deferred = nullptr;
    napi_threadsafe_function progress = nullptr;
    std::string request;
    char *result = nullptr;
};

static void callVoiceModelProgress(napi_env env, napi_value callback, void *, void *data) {
    auto *document = static_cast<std::string *>(data);
    if (env != nullptr && callback != nullptr) {
        napi_value argument = nullptr;
        napi_value receiver = nullptr;
        if (napi_create_string_utf8(env, document->data(), document->size(), &argument) == napi_ok
                && napi_get_undefined(env, &receiver) == napi_ok) {
            napi_call_function(env, receiver, callback, 1, &argument, nullptr);
        }
    }
    delete document;
}

static void reportVoiceModelProgress(const uint8_t *json, size_t length, void *context) {
    auto *work = static_cast<VoiceModelInstallWork *>(context);
    if (work->progress == nullptr || json == nullptr) return;
    // The buffer belongs to the caller only for the duration of this call.
    auto *document = new std::string(reinterpret_cast<const char *>(json), length);
    if (napi_call_threadsafe_function(work->progress, document, napi_tsfn_nonblocking) != napi_ok) {
        delete document;
    }
}

static void executeVoiceModelInstall(napi_env, void *data) {
    auto *work = static_cast<VoiceModelInstallWork *>(data);
    work->result = msime_client_voice_local_model_install(
        reinterpret_cast<const uint8_t *>(work->request.data()), work->request.size(),
        work->progress != nullptr ? reportVoiceModelProgress : nullptr, work);
}

static void completeVoiceModelInstall(napi_env env, napi_status status, void *data) {
    auto *work = static_cast<VoiceModelInstallWork *>(data);
    if (work->progress != nullptr) {
        napi_release_threadsafe_function(work->progress, napi_tsfn_release);
        work->progress = nullptr;
    }
    settleVoicePromise(env, status, work->deferred, work->result, "Voice model install worker failed");
    napi_delete_async_work(env, work->work);
    delete work;
}

static napi_value VoiceLocalModelInstall(napi_env env, napi_callback_info info) {
    size_t count = 2;
    napi_value argv[2] = { nullptr, nullptr };
    if (napi_get_cb_info(env, info, &count, argv, nullptr, nullptr) != napi_ok || count < 1) {
        return invalid(env, "Expected a voice model install request");
    }
    auto *work = new VoiceModelInstallWork();
    if (!argumentText(env, argv[0], work->request)) {
        delete work;
        return invalid(env, "Expected a voice model install request");
    }
    napi_value resource = nullptr;
    if (napi_create_string_utf8(env, "MSIME voice model install", NAPI_AUTO_LENGTH, &resource)
            != napi_ok) {
        delete work;
        return invalid(env, "Unable to create voice model install worker");
    }
    napi_valuetype callbackType = napi_undefined;
    if (count >= 2 && napi_typeof(env, argv[1], &callbackType) == napi_ok
            && callbackType == napi_function
            && napi_create_threadsafe_function(env, argv[1], nullptr, resource, 0, 1, nullptr,
                nullptr, nullptr, callVoiceModelProgress, &work->progress) != napi_ok) {
        delete work;
        return invalid(env, "Unable to create voice model progress channel");
    }
    napi_value promise = nullptr;
    if (napi_create_promise(env, &work->deferred, &promise) != napi_ok
            || napi_create_async_work(env, nullptr, resource, executeVoiceModelInstall,
                completeVoiceModelInstall, work, &work->work) != napi_ok) {
        if (work->progress != nullptr) napi_release_threadsafe_function(work->progress, napi_tsfn_release);
        delete work;
        return invalid(env, "Unable to create voice model install worker");
    }
    if (napi_queue_async_work(env, work->work) != napi_ok) {
        napi_delete_async_work(env, work->work);
        if (work->progress != nullptr) napi_release_threadsafe_function(work->progress, napi_tsfn_release);
        delete work;
        return invalid(env, "Unable to queue voice model install worker");
    }
    return promise;
}

// 资源包进度和本地语音模型共用同一条 ArkWeb 回调通道，但 C ABI 的回调把阶段作为单独
// 参数传入。资源包 id 只允许固定的 ASCII 名字，安装请求里的值因此可以安全地取出用于
// 组成页面事件；真正的校验仍由 Rust 入口完成。
static std::string resourcePackId(const std::string &request) {
    const std::string key = "\"pack\":\"";
    const size_t begin = request.find(key);
    if (begin == std::string::npos) return {};
    const size_t start = begin + key.size();
    const size_t end = request.find('"', start);
    if (end == std::string::npos || end - start > 128) return {};
    return request.substr(start, end - start);
}

struct ResourcePackInstallWork {
    napi_async_work work = nullptr;
    napi_deferred deferred = nullptr;
    napi_threadsafe_function progress = nullptr;
    std::string request;
    std::string pack;
    char *result = nullptr;
};

static void callResourcePackProgress(napi_env env, napi_value callback, void *, void *data) {
    auto *document = static_cast<std::string *>(data);
    if (env != nullptr && callback != nullptr) {
        napi_value argument = nullptr;
        napi_value receiver = nullptr;
        if (napi_create_string_utf8(env, document->data(), document->size(), &argument) == napi_ok
                && napi_get_undefined(env, &receiver) == napi_ok) {
            napi_call_function(env, receiver, callback, 1, &argument, nullptr);
        }
    }
    delete document;
}

static void reportResourcePackProgress(void *context, const char *phase, uint64_t downloaded,
                                       uint64_t total) {
    auto *work = static_cast<ResourcePackInstallWork *>(context);
    if (work->progress == nullptr || phase == nullptr) return;
    const std::string document = "{\"id\":\"" + work->pack + "\",\"stage\":\""
        + phase + "\",\"downloaded\":" + std::to_string(downloaded)
        + ",\"total\":" + std::to_string(total) + "}";
    auto *owned = new std::string(document);
    if (napi_call_threadsafe_function(work->progress, owned, napi_tsfn_nonblocking) != napi_ok) {
        delete owned;
    }
}

static void executeResourcePackInstall(napi_env, void *data) {
    auto *work = static_cast<ResourcePackInstallWork *>(data);
    work->result = msime_client_resource_pack_install(
        reinterpret_cast<const uint8_t *>(work->request.data()), work->request.size(),
        work->progress != nullptr ? reportResourcePackProgress : nullptr, work);
}

static void completeResourcePackInstall(napi_env env, napi_status status, void *data) {
    auto *work = static_cast<ResourcePackInstallWork *>(data);
    if (work->progress != nullptr) {
        napi_release_threadsafe_function(work->progress, napi_tsfn_release);
        work->progress = nullptr;
    }
    settleVoicePromise(env, status, work->deferred, work->result,
        "Resource pack install worker failed");
    napi_delete_async_work(env, work->work);
    delete work;
}

static napi_value ResourcePackInstall(napi_env env, napi_callback_info info) {
    size_t count = 2;
    napi_value argv[2] = { nullptr, nullptr };
    if (napi_get_cb_info(env, info, &count, argv, nullptr, nullptr) != napi_ok || count < 1) {
        return invalid(env, "Expected a resource pack install request");
    }
    auto *work = new ResourcePackInstallWork();
    if (!argumentText(env, argv[0], work->request)) {
        delete work;
        return invalid(env, "Expected a resource pack install request");
    }
    work->pack = resourcePackId(work->request);
    napi_value resource = nullptr;
    if (napi_create_string_utf8(env, "MSIME resource pack install", NAPI_AUTO_LENGTH,
            &resource) != napi_ok) {
        delete work;
        return invalid(env, "Unable to create resource pack install worker");
    }
    napi_valuetype callbackType = napi_undefined;
    if (count >= 2 && napi_typeof(env, argv[1], &callbackType) == napi_ok
            && callbackType == napi_function
            && napi_create_threadsafe_function(env, argv[1], nullptr, resource, 0, 1, nullptr,
                nullptr, nullptr, callResourcePackProgress, &work->progress) != napi_ok) {
        delete work;
        return invalid(env, "Unable to create resource pack progress channel");
    }
    napi_value promise = nullptr;
    if (napi_create_promise(env, &work->deferred, &promise) != napi_ok
            || napi_create_async_work(env, nullptr, resource, executeResourcePackInstall,
                completeResourcePackInstall, work, &work->work) != napi_ok) {
        if (work->progress != nullptr) napi_release_threadsafe_function(work->progress, napi_tsfn_release);
        delete work;
        return invalid(env, "Unable to create resource pack install worker");
    }
    if (napi_queue_async_work(env, work->work) != napi_ok) {
        napi_delete_async_work(env, work->work);
        if (work->progress != nullptr) napi_release_threadsafe_function(work->progress, napi_tsfn_release);
        delete work;
        return invalid(env, "Unable to queue resource pack install worker");
    }
    return promise;
}

static napi_value ResourcePackCancel(napi_env env, napi_callback_info info) {
    std::vector<napi_value> argv;
    std::string pack;
    if (!arguments(env, info, 1, argv) || !argumentText(env, argv[0], pack)
            || pack.size() > 256) {
        napi_value result = nullptr;
        return napi_get_undefined(env, &result) == napi_ok ? result : nullptr;
    }
    msime_client_resource_pack_cancel(reinterpret_cast<const uint8_t *>(pack.data()), pack.size());
    napi_value result = nullptr;
    return napi_get_undefined(env, &result) == napi_ok ? result : nullptr;
}

// Removing a model recursively deletes a user-downloaded directory that can be larger than a
// gigabyte. Keep the filesystem walk off the ArkTS thread just like installation; the short
// cancel call remains synchronous so it can set the native cancellation flag immediately.
struct VoiceLocalModelRemoveWork {
    napi_async_work work = nullptr;
    napi_deferred deferred = nullptr;
    std::string request;
    char *result = nullptr;
};

static void executeVoiceLocalModelRemove(napi_env, void *data) {
    auto *work = static_cast<VoiceLocalModelRemoveWork *>(data);
    work->result = msime_client_voice_local_model_remove(
        reinterpret_cast<const uint8_t *>(work->request.data()), work->request.size());
}

static void completeVoiceLocalModelRemove(napi_env env, napi_status status, void *data) {
    auto *work = static_cast<VoiceLocalModelRemoveWork *>(data);
    settleVoicePromise(env, status, work->deferred, work->result,
        "Voice model removal worker failed");
    napi_delete_async_work(env, work->work);
    delete work;
}

static napi_value VoiceLocalModelRemove(napi_env env, napi_callback_info info) {
    std::vector<napi_value> argv;
    auto *work = new VoiceLocalModelRemoveWork();
    if (!arguments(env, info, 1, argv) || !argumentText(env, argv[0], work->request)) {
        delete work;
        return invalid(env, "Expected a local voice model removal request");
    }
    napi_value promise = nullptr;
    napi_value resource = nullptr;
    if (napi_create_promise(env, &work->deferred, &promise) != napi_ok
            || napi_create_string_utf8(env, "MSIME voice model removal", NAPI_AUTO_LENGTH,
                &resource) != napi_ok
            || napi_create_async_work(env, nullptr, resource, executeVoiceLocalModelRemove,
                completeVoiceLocalModelRemove, work, &work->work) != napi_ok) {
        delete work;
        return invalid(env, "Unable to create voice model removal worker");
    }
    if (napi_queue_async_work(env, work->work) != napi_ok) {
        napi_delete_async_work(env, work->work);
        delete work;
        return invalid(env, "Unable to queue voice model removal worker");
    }
    return promise;
}

#define PAIR_ENTRY(name, call)                                                                     \
    static napi_value name(napi_env env, napi_callback_info info) {                                 \
        std::vector<napi_value> argv;                                                               \
        std::string first;                                                                          \
        std::string second;                                                                         \
        if (!arguments(env, info, 2, argv) || !argumentText(env, argv[0], first)                    \
                || !argumentText(env, argv[1], second)) {                                           \
            return response(env, call(nullptr, 0, nullptr, 0));                                     \
        }                                                                                           \
        return response(env,                                                                        \
            call(reinterpret_cast<const uint8_t *>(first.data()), first.size(),                     \
                 reinterpret_cast<const uint8_t *>(second.data()), second.size()));                 \
    }

PAIR_ENTRY(EmojiCatalog, msime_client_emoji_catalog_request)
PAIR_ENTRY(CandidateGlosses, msime_client_candidate_gloss_request)
PAIR_ENTRY(CandidatePronunciations, msime_client_pronunciation_request)
PAIR_ENTRY(EnglishCompletions, msime_client_english_completions_request)
PAIR_ENTRY(TranslationGlossSave, msime_client_translation_gloss_save)
TEXT_ENTRY(TranslationPlan, msime_client_custom_translation_plan)
TEXT_ENTRY(GoogleLoopback, msime_client_google_loopback)
TEXT_ENTRY(TencentTranslationHttpRequest, msime_client_tencent_translation_http_request)
TEXT_ENTRY(NiuTransTranslationHttpRequest, msime_client_niutrans_translation_http_request)
TEXT_ENTRY(CustomTranslationHttpRequest, msime_client_custom_translation_http_request)
TEXT_ENTRY(AiTranslationHttpRequest, msime_client_ai_translation_http_request)
TEXT_ENTRY(ParseNiuTransTranslationResponse, msime_client_parse_niutrans_translation_response)
TEXT_ENTRY(ParseCustomTranslationResponse, msime_client_parse_custom_translation_response)
TEXT_ENTRY(ParseAiTranslationResponse, msime_client_parse_ai_translation_response)

static napi_value ParseTencentTranslationResponse(napi_env env, napi_callback_info info) {
    std::vector<napi_value> argv;
    std::string body;
    size_t expected = 0;
    if (!arguments(env, info, 2, argv) || !argumentText(env, argv[0], body)
            || !argumentIndex(env, argv[1], expected)) {
        return response(env, msime_client_parse_tencent_translation_response(nullptr, 0, 0));
    }
    return response(env, msime_client_parse_tencent_translation_response(
        reinterpret_cast<const uint8_t *>(body.data()), body.size(), expected));
}

static napi_value OnlineQuery(napi_env env, napi_callback_info info) {
    std::vector<napi_value> argv;
    uint64_t handle = 0;
    if (!arguments(env, info, 1, argv) || !argumentHandle(env, argv[0], handle)) {
        return response(env, msime_client_online_query(0));
    }
    return response(env, msime_client_online_query(handle));
}

static napi_value AiRequestForQuery(napi_env env, napi_callback_info info) {
    std::vector<napi_value> argv;
    uint64_t handle = 0;
    std::string query;
    if (!arguments(env, info, 2, argv) || !argumentHandle(env, argv[0], handle)
            || !argumentText(env, argv[1], query)) {
        return response(env, msime_client_ai_request_for_query(0, nullptr, 0));
    }
    return response(env, msime_client_ai_request_for_query(
        handle, reinterpret_cast<const uint8_t *>(query.data()), query.size()));
}

static napi_value AiHttpRequest(napi_env env, napi_callback_info info) {
    std::vector<napi_value> argv;
    std::string request;
    if (!arguments(env, info, 1, argv) || !argumentText(env, argv[0], request)) {
        return response(env, msime_client_ai_http_request(nullptr, 0));
    }
    return response(env, msime_client_ai_http_request(
        reinterpret_cast<const uint8_t *>(request.data()), request.size()));
}

static napi_value AiCandidateProtocol(napi_env env, napi_callback_info info) {
    std::vector<napi_value> argv;
    std::string request;
    if (!arguments(env, info, 1, argv) || !argumentText(env, argv[0], request)) {
        return response(env, msime_client_ai_candidate_protocol(nullptr, 0));
    }
    return response(env, msime_client_ai_candidate_protocol(
        reinterpret_cast<const uint8_t *>(request.data()), request.size()));
}

static napi_value ParseAiResponse(napi_env env, napi_callback_info info) {
    std::vector<napi_value> argv;
    std::string body;
    size_t limit = 0;
    if (!arguments(env, info, 2, argv) || !argumentText(env, argv[0], body)
            || !argumentIndex(env, argv[1], limit) || limit > 255) {
        return response(env, msime_client_parse_ai_response(nullptr, 0, 0));
    }
    return response(env, msime_client_parse_ai_response(
        reinterpret_cast<const uint8_t *>(body.data()), body.size(), static_cast<uint8_t>(limit)));
}

static napi_value ApplyCloudResponse(napi_env env, napi_callback_info info) {
    std::vector<napi_value> argv;
    uint64_t handle = 0;
    std::string query;
    std::string body;
    if (!arguments(env, info, 3, argv) || !argumentHandle(env, argv[0], handle)
            || !argumentText(env, argv[1], query) || !argumentText(env, argv[2], body)) {
        return response(env, msime_client_apply_cloud_response(0, nullptr, 0, nullptr, 0));
    }
    return response(env, msime_client_apply_cloud_response(
        handle, reinterpret_cast<const uint8_t *>(query.data()), query.size(),
        reinterpret_cast<const uint8_t *>(body.data()), body.size()));
}

static napi_value ApplyOnlineCandidates(napi_env env, napi_callback_info info) {
    std::vector<napi_value> argv;
    uint64_t handle = 0;
    size_t source = 0;
    std::string query;
    std::string candidates;
    if (!arguments(env, info, 4, argv) || !argumentHandle(env, argv[0], handle)
            || !argumentText(env, argv[1], query) || !argumentText(env, argv[2], candidates)
            || !argumentIndex(env, argv[3], source) || source > 1) {
        return response(env, msime_client_apply_online_candidates(
            0, nullptr, 0, nullptr, 0, 2));
    }
    return response(env, msime_client_apply_online_candidates(
        handle, reinterpret_cast<const uint8_t *>(query.data()), query.size(),
        reinterpret_cast<const uint8_t *>(candidates.data()), candidates.size(),
        static_cast<uint8_t>(source)));
}

// AI 回答为空、失败或被拒时调用。共享内核已经不放 AI 占位行，这个调用答 applied:false、不改候选列表；调用和接口留着不变（#6888）。
static napi_value ResolveOnlineCandidates(napi_env env, napi_callback_info info) {
    std::vector<napi_value> argv;
    uint64_t handle = 0;
    size_t source = 0;
    std::string query;
    if (!arguments(env, info, 3, argv) || !argumentHandle(env, argv[0], handle)
            || !argumentText(env, argv[1], query) || !argumentIndex(env, argv[2], source)
            || source > 1) {
        return response(env, msime_client_resolve_online_candidates(0, nullptr, 0, 2));
    }
    return response(env, msime_client_resolve_online_candidates(
        handle, reinterpret_cast<const uint8_t *>(query.data()), query.size(),
        static_cast<uint8_t>(source)));
}

#define HANDLE_ENTRY(name, call)                                                                   \
    static napi_value name(napi_env env, napi_callback_info info) {                                 \
        std::vector<napi_value> argv;                                                               \
        uint64_t handle = 0;                                                                        \
        if (!arguments(env, info, 1, argv) || !argumentHandle(env, argv[0], handle)) {              \
            return invalid(env, "Session handle must be a non-negative integer");                    \
        }                                                                                           \
        return response(env, call(handle));                                                         \
    }

static napi_value PollSettledRerank(napi_env env, napi_callback_info info) {
    std::vector<napi_value> argv;
    uint64_t handle = 0;
    uint64_t token = 0;
    bool accept = false;
    if (!arguments(env, info, 3, argv) || !argumentHandle(env, argv[0], handle)
            || !argumentHandle(env, argv[1], token) || !argumentFlag(env, argv[2], accept)) {
        return invalid(env, "Expected a session handle, a rerank token and a boolean");
    }
    return response(env, msime_client_poll_settled_rerank(handle, token, accept));
}

HANDLE_ENTRY(SnapshotDiscard, msime_client_snapshot_discard)
HANDLE_ENTRY(View, msime_client_view)
HANDLE_ENTRY(ResetCache, msime_client_reset_cache)
HANDLE_ENTRY(StartSettledRerank, msime_client_start_settled_rerank)
HANDLE_ENTRY(AllCandidates, msime_client_all_candidates)
HANDLE_ENTRY(TranslationQuery, msime_client_translation_query)
HANDLE_ENTRY(Destroy, msime_client_destroy)
HANDLE_ENTRY(VoiceStart, msime_client_voice_start)
HANDLE_ENTRY(VoiceCancel, msime_client_voice_cancel)

#define FLAG_ENTRY(name, call)                                                                      \
    static napi_value name(napi_env env, napi_callback_info info) {                                 \
        std::vector<napi_value> argv;                                                               \
        uint64_t handle = 0;                                                                        \
        bool enabled = false;                                                                       \
        if (!arguments(env, info, 2, argv) || !argumentHandle(env, argv[0], handle)                 \
                || !argumentFlag(env, argv[1], enabled)) {                                          \
            return invalid(env, "Expected a session handle and a boolean");                          \
        }                                                                                           \
        return response(env, call(handle, enabled));                                                \
    }

FLAG_ENTRY(Focus, msime_client_focus)
FLAG_ENTRY(SetNineKeyMode, msime_client_set_nine_key_mode)
FLAG_ENTRY(SetEnglishMode, msime_client_set_english_mode)
FLAG_ENTRY(SetCharacterWidth, msime_client_set_character_width)
FLAG_ENTRY(SetPrivateSession, msime_client_set_private_session)

// Candidate identity is the generation plus the index, so a stale page cannot act on a fresh one.
#define CANDIDATE_ENTRY(name, call, message)                                                        \
    static napi_value name(napi_env env, napi_callback_info info) {                                 \
        std::vector<napi_value> argv;                                                               \
        uint64_t handle = 0;                                                                        \
        uint64_t generation = 0;                                                                    \
        size_t index = 0;                                                                           \
        if (!arguments(env, info, 3, argv) || !argumentHandle(env, argv[0], handle)                 \
                || !argumentHandle(env, argv[1], generation)                                        \
                || !argumentIndex(env, argv[2], index)) {                                           \
            return invalid(env, message);                                                           \
        }                                                                                           \
        return response(env, call(handle, generation, index));                                      \
    }

CANDIDATE_ENTRY(Select, msime_client_select, "Invalid candidate index")

// 校验使用画出候选时的原始 UTF-8 词面和来源，长度按字节传给共享内核。
static napi_value selectCheckedCandidate(napi_env env, napi_callback_info info,
                                         decltype(&msime_client_select_checked) select) {
    std::vector<napi_value> argv;
    uint64_t handle = 0;
    uint64_t generation = 0;
    size_t index = 0;
    std::string text;
    uint32_t source = 0;
    if (!arguments(env, info, 5, argv) || !argumentHandle(env, argv[0], handle)
            || !argumentHandle(env, argv[1], generation) || !argumentIndex(env, argv[2], index)
            || !argumentText(env, argv[3], text) || !argumentUint32(env, argv[4], source)
            || source > std::numeric_limits<uint8_t>::max()) {
        return invalid(env, "Invalid candidate selection");
    }
    return response(env, select(handle, generation, index,
        reinterpret_cast<const uint8_t *>(text.data()), text.size(), static_cast<uint8_t>(source)));
}

static napi_value SelectChecked(napi_env env, napi_callback_info info) {
    return selectCheckedCandidate(env, info, msime_client_select_checked);
}

static napi_value SelectAnyCandidateChecked(napi_env env, napi_callback_info info) {
    return selectCheckedCandidate(env, info, msime_client_select_any_candidate_checked);
}

static napi_value SelectEdge(napi_env env, napi_callback_info info) {
    std::vector<napi_value> argv;
    uint64_t handle = 0;
    uint64_t generation = 0;
    size_t index = 0;
    int32_t edge = 0;
    if (!arguments(env, info, 4, argv) || !argumentHandle(env, argv[0], handle)
            || !argumentHandle(env, argv[1], generation) || !argumentIndex(env, argv[2], index)
            || napi_get_value_int32(env, argv[3], &edge) != napi_ok) {
        return invalid(env, "Invalid candidate edge");
    }
    if (edge < 0 || edge > 1) return invalid(env, "Invalid candidate edge");
    return response(env, msime_client_select_edge(
        handle, generation, index, static_cast<uint8_t>(edge)));
}

CANDIDATE_ENTRY(SelectAnyCandidate, msime_client_select_any_candidate, "Invalid candidate index")
CANDIDATE_ENTRY(PinCandidate, msime_client_pin_candidate, "Invalid candidate index")
CANDIDATE_ENTRY(ClearCandidatePosition, msime_client_clear_candidate_position,
                "Invalid candidate index")
CANDIDATE_ENTRY(RemoveCandidate, msime_client_remove_candidate, "Invalid candidate index")
CANDIDATE_ENTRY(ChooseNineKeySpelling, msime_client_choose_nine_key_spelling,
                "Invalid nine-key spelling index")

// 九宫格候选筛选。笔画前缀以 ASCII 字符串传入，长度和字节是否都是 hspnz 由 C ABI 校验，这里只转发。
static napi_value SetNineKeyFilter(napi_env env, napi_callback_info info) {
    std::vector<napi_value> argv;
    uint64_t handle = 0;
    bool single_character = false;
    std::string strokes;
    if (!arguments(env, info, 3, argv) || !argumentHandle(env, argv[0], handle)
            || !argumentFlag(env, argv[1], single_character)
            || !argumentText(env, argv[2], strokes)) {
        return invalid(env, "Expected a session handle, a boolean and a stroke string");
    }
    return response(env, msime_client_set_nine_key_filter(handle, single_character,
        reinterpret_cast<const uint8_t *>(strokes.data()), strokes.size()));
}

// 换引擎的组码网格：0 关，1 九键，2 全拼 14 键。取值由 C ABI 校验，超出 uint8 的数在这里就拒绝，不截断成另一种网格。FLAG_ENTRY 只收布尔，所以单独写。
static napi_value SetKeyGrid(napi_env env, napi_callback_info info) {
    std::vector<napi_value> argv;
    uint64_t handle = 0;
    int32_t grid = 0;
    if (!arguments(env, info, 2, argv) || !argumentHandle(env, argv[0], handle)
            || napi_get_value_int32(env, argv[1], &grid) != napi_ok) {
        return invalid(env, "Expected a session handle and a key grid");
    }
    if (grid < 0 || grid > 255) return invalid(env, "Key grid must fit in one byte");
    return response(env, msime_client_set_key_grid(handle, static_cast<uint8_t>(grid)));
}

// 14 键的一键：送这一组的任一小写字母（约定是首字母），引擎归成组码。不属于当前网格时 C ABI 答 handled=false，这里只拒绝不是 ASCII 的值。
static napi_value GridKey(napi_env env, napi_callback_info info) {
    std::vector<napi_value> argv;
    uint64_t handle = 0;
    int32_t letter = 0;
    if (!arguments(env, info, 2, argv) || !argumentHandle(env, argv[0], handle)
            || napi_get_value_int32(env, argv[1], &letter) != napi_ok) {
        return invalid(env, "Expected a session handle and an ASCII letter");
    }
    if (letter < 0 || letter > 127) return invalid(env, "Grid key must be ASCII");
    return response(env, msime_client_grid_key(handle, static_cast<uint8_t>(letter)));
}

static napi_value SavePreferences(napi_env env, napi_callback_info info) {
    std::vector<napi_value> argv;
    std::string directory;
    std::string snapshot;
    uint64_t revision = 0;
    if (!arguments(env, info, 3, argv) || !argumentText(env, argv[0], directory)
            || !argumentHandle(env, argv[1], revision)
            || !argumentText(env, argv[2], snapshot)) {
        return response(env, msime_client_save_preferences(nullptr, 0, 0, nullptr, 0));
    }
    return response(env, msime_client_save_preferences(
        reinterpret_cast<const uint8_t *>(directory.data()), directory.size(), revision,
        reinterpret_cast<const uint8_t *>(snapshot.data()), snapshot.size()));
}

static napi_value SnapshotPrepare(napi_env env, napi_callback_info info) {
    std::vector<napi_value> argv;
    std::string request;
    std::string file;
    if (!arguments(env, info, 2, argv) || !argumentText(env, argv[0], request)
            || !argumentText(env, argv[1], file)) {
        return response(env, msime_client_snapshot_prepare(nullptr, 0, nullptr, nullptr));
    }
    SnapshotReader reader(file);
    return response(env, msime_client_snapshot_prepare(
        reinterpret_cast<const uint8_t *>(request.data()), request.size(), snapshotNext, &reader));
}

static napi_value SnapshotActivate(napi_env env, napi_callback_info info) {
    std::vector<napi_value> argv;
    uint64_t handle = 0;
    std::string expected;
    if (!arguments(env, info, 2, argv) || !argumentHandle(env, argv[0], handle)
            || !argumentText(env, argv[1], expected)) {
        return response(env, msime_client_snapshot_activate(0, nullptr, 0));
    }
    return response(env, msime_client_snapshot_activate(
        handle, reinterpret_cast<const uint8_t *>(expected.data()), expected.size()));
}

static napi_value UpdatePreferences(napi_env env, napi_callback_info info) {
    std::vector<napi_value> argv;
    uint64_t handle = 0;
    std::string snapshot;
    if (!arguments(env, info, 2, argv) || !argumentHandle(env, argv[0], handle)) {
        return invalid(env, "Session handle must be a non-negative integer");
    }
    if (!argumentText(env, argv[1], snapshot)) {
        return response(env, msime_client_update_preferences(handle, nullptr, 0));
    }
    return response(env, msime_client_update_preferences(
        handle, reinterpret_cast<const uint8_t *>(snapshot.data()), snapshot.size()));
}

static napi_value Character(napi_env env, napi_callback_info info) {
    std::vector<napi_value> argv;
    uint64_t handle = 0;
    int32_t ascii = 0;
    bool shift = false;
    if (!arguments(env, info, 3, argv) || !argumentHandle(env, argv[0], handle)
            || napi_get_value_int32(env, argv[1], &ascii) != napi_ok
            || !argumentFlag(env, argv[2], shift)) {
        return invalid(env, "Expected a session handle, an ASCII code and a boolean");
    }
    if (ascii < 0 || ascii > 127) return invalid(env, "Engine character must be ASCII");
    return response(env,
        msime_client_character(handle, static_cast<uint8_t>(ascii), shift));
}

// 触屏 26 键双拼的键位几何（msime_client_set_key_geometry）。不是字符串或长到无法拷贝的请求按空缓冲交给 Rust，等同清除几何。
static napi_value SetKeyGeometry(napi_env env, napi_callback_info info) {
    std::vector<napi_value> argv;
    uint64_t handle = 0;
    std::string geometry;
    if (!arguments(env, info, 2, argv) || !argumentHandle(env, argv[0], handle)) {
        return invalid(env, "Session handle must be a non-negative integer");
    }
    if (!argumentText(env, argv[1], geometry)) {
        return response(env, msime_client_set_key_geometry(handle, nullptr, 0));
    }
    return response(env, msime_client_set_key_geometry(
        handle, reinterpret_cast<const uint8_t *>(geometry.data()), geometry.size()));
}

// 带按下点的一键（msime_client_touch_character），参数同 Character 再加几何代次和按下点。
static napi_value TouchCharacter(napi_env env, napi_callback_info info) {
    std::vector<napi_value> argv;
    uint64_t handle = 0;
    int32_t ascii = 0;
    bool shift = false;
    uint32_t geometry = 0;
    float x = 0;
    float y = 0;
    if (!arguments(env, info, 6, argv) || !argumentHandle(env, argv[0], handle)
            || napi_get_value_int32(env, argv[1], &ascii) != napi_ok
            || !argumentFlag(env, argv[2], shift)
            || !argumentUint32(env, argv[3], geometry)
            || !argumentCoordinate(env, argv[4], x)
            || !argumentCoordinate(env, argv[5], y)) {
        return invalid(env, "Expected a session handle, an ASCII code, a boolean, a geometry id and a point");
    }
    if (ascii < 0 || ascii > 127) return invalid(env, "Engine character must be ASCII");
    return response(env, msime_client_touch_character(handle, static_cast<uint8_t>(ascii), shift, geometry, x, y));
}

// One glide stroke (滑行输入) as the JSON request msime_client_glide reads. A request that is not a string, or is too long to copy, reaches the Rust side as an empty buffer and is refused there with the same structured error as a malformed one.
static napi_value Glide(napi_env env, napi_callback_info info) {
    std::vector<napi_value> argv;
    uint64_t handle = 0;
    std::string request;
    if (!arguments(env, info, 2, argv) || !argumentHandle(env, argv[0], handle)) {
        return invalid(env, "Session handle must be a non-negative integer");
    }
    if (!argumentText(env, argv[1], request)) {
        return response(env, msime_client_glide(handle, nullptr, 0));
    }
    return response(env, msime_client_glide(
        handle, reinterpret_cast<const uint8_t *>(request.data()), request.size()));
}

static napi_value DoubleSpacePeriod(napi_env env, napi_callback_info info) {
    std::vector<napi_value> argv;
    uint32_t elapsed = 0;
    uint32_t preceding = 0;
    bool english = false;
    if (!arguments(env, info, 3, argv) || !argumentUint32(env, argv[0], elapsed)
            || !argumentUint32(env, argv[1], preceding) || !argumentFlag(env, argv[2], english)) {
        return invalid(env, "Invalid double-space context");
    }
    return response(env, msime_client_double_space_period(elapsed, preceding, english));
}

static napi_value PunctuationWithContext(napi_env env, napi_callback_info info) {
    std::vector<napi_value> argv;
    uint64_t handle = 0;
    int32_t ascii = 0;
    int32_t preceding = 0;
    if (!arguments(env, info, 3, argv) || !argumentHandle(env, argv[0], handle)
            || napi_get_value_int32(env, argv[1], &ascii) != napi_ok
            || napi_get_value_int32(env, argv[2], &preceding) != napi_ok) {
        return invalid(env, "Expected a session handle, an ASCII code and a preceding code point");
    }
    if (ascii < 0 || ascii > 127 || preceding < 0) {
        return invalid(env, "Invalid punctuation context");
    }
    return response(env, msime_client_punctuation_with_context(
        handle, static_cast<uint8_t>(ascii), static_cast<uint32_t>(preceding)));
}

static napi_value BalancePairedPunctuationAfterAutoClose(napi_env env, napi_callback_info info) {
    std::vector<napi_value> argv;
    uint64_t handle = 0;
    int32_t opening = 0;
    if (!arguments(env, info, 2, argv) || !argumentHandle(env, argv[0], handle)
            || napi_get_value_int32(env, argv[1], &opening) != napi_ok) {
        return invalid(env, "Expected a session handle and an ASCII opening mark");
    }
    if (opening < 0 || opening > 127) return invalid(env, "Invalid punctuation opening");
    return response(env, msime_client_balance_paired_punctuation_after_auto_close(
        handle, static_cast<uint8_t>(opening)));
}

static napi_value Command(napi_env env, napi_callback_info info) {
    std::vector<napi_value> argv;
    uint64_t handle = 0;
    uint32_t command = 0;
    if (!arguments(env, info, 2, argv) || !argumentHandle(env, argv[0], handle)
            || napi_get_value_uint32(env, argv[1], &command) != napi_ok) {
        return invalid(env, "Expected a session handle and a command code");
    }
    return response(env, msime_client_command(handle, command));
}

// The typing effect of one key or commit: the packed integer msime_client.h documents. Called on the key path, so it allocates nothing beyond the returned number.
static napi_value TypingEffect(napi_env env, napi_callback_info info) {
    std::vector<napi_value> argv;
    uint64_t handle = 0;
    uint32_t event = 0;
    if (!arguments(env, info, 2, argv) || !argumentHandle(env, argv[0], handle)
            || napi_get_value_uint32(env, argv[1], &event) != napi_ok) {
        return invalid(env, "Expected a session handle and a typing effect event");
    }
    napi_value output = nullptr;
    if (napi_create_uint32(env, msime_client_typing_effect(handle, event), &output) != napi_ok) return nullptr;
    return output;
}

// The session's resolved typing effect as JSON: read after the preferences change or a field gains focus, never per key.
static napi_value TypingEffectSettings(napi_env env, napi_callback_info info) {
    std::vector<napi_value> argv;
    uint64_t handle = 0;
    if (!arguments(env, info, 1, argv) || !argumentHandle(env, argv[0], handle)) {
        return invalid(env, "Expected a session handle");
    }
    return response(env, msime_client_typing_effect_settings(handle));
}

static napi_value FixCandidatePosition(napi_env env, napi_callback_info info) {
    std::vector<napi_value> argv;
    uint64_t handle = 0;
    uint64_t generation = 0;
    size_t index = 0;
    int32_t position = 0;
    if (!arguments(env, info, 4, argv) || !argumentHandle(env, argv[0], handle)
            || !argumentHandle(env, argv[1], generation) || !argumentIndex(env, argv[2], index)
            || napi_get_value_int32(env, argv[3], &position) != napi_ok) {
        return invalid(env, "Invalid candidate index");
    }
    if (position < 1 || position > 5) {
        return invalid(env, "Candidate position must be between 1 and 5");
    }
    return response(env, msime_client_fix_candidate_position(
        handle, generation, index, static_cast<uint8_t>(position)));
}

static napi_value ApplyTranslations(napi_env env, napi_callback_info info) {
    std::vector<napi_value> argv;
    uint64_t handle = 0;
    uint64_t generation = 0;
    std::string translations;
    if (!arguments(env, info, 3, argv) || !argumentHandle(env, argv[0], handle)
            || !argumentHandle(env, argv[1], generation)
            || !argumentText(env, argv[2], translations)) {
        return response(env, msime_client_apply_translations(0, 0, nullptr, 0));
    }
    return response(env, msime_client_apply_translations(handle, generation,
        reinterpret_cast<const uint8_t *>(translations.data()), translations.size()));
}

static napi_value VoiceApply(napi_env env, napi_callback_info info) {
    std::vector<napi_value> argv;
    uint64_t handle = 0;
    uint64_t generation = 0;
    std::string text;
    if (!arguments(env, info, 3, argv) || !argumentHandle(env, argv[0], handle)
            || !argumentHandle(env, argv[1], generation) || !argumentText(env, argv[2], text)) {
        return response(env, msime_client_voice_apply(0, 0, nullptr, 0));
    }
    return response(env, msime_client_voice_apply(handle, generation,
        reinterpret_cast<const uint8_t *>(text.data()), text.size()));
}

// The statistics master switch as a number, not a JSON reply: the keyboard asks on every focus and needs only the one bit. A missing or non-text argument reads as an invalid directory, -1.
static napi_value TypingStatisticsEnabled(napi_env env, napi_callback_info info) {
    std::vector<napi_value> argv;
    std::string directory;
    int32_t enabled = -1;
    if (arguments(env, info, 1, argv) && argumentText(env, argv[0], directory)) {
        enabled = msime_client_typing_statistics_enabled(
            reinterpret_cast<const uint8_t *>(directory.data()), directory.size());
    }
    napi_value output = nullptr;
    if (napi_create_int32(env, enabled, &output) != napi_ok) return nullptr;
    return output;
}

static napi_value AbiVersion(napi_env env, napi_callback_info) {
    napi_value output = nullptr;
    if (napi_create_uint32(env, msime_client_abi_version(), &output) != napi_ok) return nullptr;
    return output;
}

// 键盘收起时关掉 UI 线程缓存的候选释义词库连接和读好的自定义译文；释义只在 UI 线程上查，所以也只在 UI 线程上调。
static napi_value ReleaseGlossCaches(napi_env, napi_callback_info) {
    msime_client_release_gloss_caches();
    return nullptr;
}

// The global theme picker takes no argument: the ids, titles and palettes all come from the shared catalog.
static napi_value ThemeCatalog(napi_env env, napi_callback_info) {
    return response(env, msime_client_theme_catalog());
}

// 应用主题选择器同样不接受参数：五个 id、标题、季节和两套配色都来自共享目录，其中「四季」画成「秋杉」，不随时间变化。
static napi_value AppThemeCatalog(napi_env env, napi_callback_info) {
    return response(env, msime_client_app_theme_catalog());
}

static napi_value HostCapabilities(napi_env env, napi_callback_info info) {
    std::vector<napi_value> argv;
    std::string platform;
    if (!arguments(env, info, 1, argv) || !argumentText(env, argv[0], platform)) {
        return response(env, msime_client_host_capabilities(nullptr, 0));
    }
    return response(env, msime_client_host_capabilities(
        reinterpret_cast<const uint8_t *>(platform.data()), platform.size()));
}

// The shared OpenCC s2t conversion every other host uses. Unlike the JSON entry points this one answers with the converted text itself, and with null when the C ABI refuses the input, so the caller keeps its own text.
static napi_value SimplifiedToTraditional(napi_env env, napi_callback_info info) {
    std::vector<napi_value> argv;
    std::string text;
    char *converted = nullptr;
    if (arguments(env, info, 1, argv) && argumentText(env, argv[0], text)) {
        converted = msime_client_simplified_to_traditional(
            reinterpret_cast<const uint8_t *>(text.data()), text.size());
    }
    if (!converted) {
        napi_value none = nullptr;
        napi_get_null(env, &none);
        return none;
    }
    return response(env, converted);
}

// 鸿蒙注音输出开关使用的共享 OpenCC t2s 转换。与上面的反向转换一样，这里直接返回文本；
// C ABI 拒绝输入时返回 null。
static napi_value TraditionalToSimplified(napi_env env, napi_callback_info info) {
    std::vector<napi_value> argv;
    std::string text;
    char *converted = nullptr;
    if (arguments(env, info, 1, argv) && argumentText(env, argv[0], text)) {
        converted = msime_client_traditional_to_simplified(
            reinterpret_cast<const uint8_t *>(text.data()), text.size());
    }
    if (!converted) {
        napi_value none = nullptr;
        napi_get_null(env, &none);
        return none;
    }
    return response(env, converted);
}

static napi_value DoubaoEncodeFrame(napi_env env, napi_callback_info info) {
    std::vector<napi_value> argv;
    int32_t message_type = 0;
    int32_t flags = 0;
    int32_t sequence = 0;
    std::vector<uint8_t> payload;
    constexpr size_t kMaxFramePayload = 1024 * 1024;
    if (!arguments(env, info, 4, argv) || !argumentInt32(env, argv[0], message_type)
            || !argumentInt32(env, argv[1], flags) || !argumentInt32(env, argv[2], sequence)
            || !argumentArrayBuffer(env, argv[3], payload, kMaxFramePayload)
            || message_type < 0 || message_type > 15 || flags < 0 || flags > 15
            || payload.size() > kMaxFramePayload) {
        return invalid(env, "Invalid Doubao frame");
    }
    std::vector<uint8_t> compressed;
    if (!gzipCompress(payload, compressed)
            || compressed.size() > static_cast<size_t>(std::numeric_limits<int32_t>::max())) {
        return invalid(env, "Unable to encode Doubao frame");
    }
    std::vector<uint8_t> frame(12 + compressed.size());
    frame[0] = 0x11;
    frame[1] = static_cast<uint8_t>((message_type << 4) | flags);
    frame[2] = 0x11;
    frame[3] = 0;
    const uint32_t sequence_bits = static_cast<uint32_t>(sequence);
    const uint32_t compressed_size = static_cast<uint32_t>(compressed.size());
    for (size_t index = 0; index < 4; ++index) {
        frame[4 + index] = static_cast<uint8_t>(sequence_bits >> (24 - index * 8));
        frame[8 + index] = static_cast<uint8_t>(compressed_size >> (24 - index * 8));
    }
    std::memcpy(frame.data() + 12, compressed.data(), compressed.size());
    napi_value output = nullptr;
    void *data = nullptr;
    if (napi_create_arraybuffer(env, frame.size(), &data, &output) != napi_ok || !data) return nullptr;
    std::memcpy(data, frame.data(), frame.size());
    return output;
}

// ArkTS sees a NULL napi_value as undefined; the d.ts promises null on refusal.
static napi_value nullValue(napi_env env) {
    napi_value none = nullptr;
    napi_get_null(env, &none);
    return none;
}

static napi_value DoubaoDecodeFrame(napi_env env, napi_callback_info info) {
    std::vector<napi_value> argv;
    std::vector<uint8_t> frame;
    constexpr size_t kMaxFrameBytes = 1024 * 1024;
    if (!arguments(env, info, 1, argv) || !argumentArrayBuffer(env, argv[0], frame, kMaxFrameBytes)
            || frame.size() < 12 || frame.size() > 1024 * 1024 || frame[0] != 0x11
            || (frame[1] >> 4) != 0x09 || frame[2] != 0x11) return nullValue(env);
    const uint8_t flags = frame[1] & 0x0f;
    size_t offset = 4;
    if ((flags & 0x01) != 0) offset += 4;
    if ((flags & 0x04) != 0) offset += 4;
    if (offset + 4 > frame.size()) return nullValue(env);
    uint32_t compressed_size = 0;
    for (size_t index = 0; index < 4; ++index) {
        compressed_size = (compressed_size << 8) | frame[offset + index];
    }
    offset += 4;
    if (compressed_size != frame.size() - offset) return nullValue(env);
    std::vector<uint8_t> payload;
    if (!gzipDecompress(frame.data() + offset, compressed_size, payload)) return nullValue(env);
    std::string text(reinterpret_cast<const char *>(payload.data()), payload.size());
    napi_value result = nullptr;
    napi_value last = nullptr;
    napi_value body = nullptr;
    if (napi_create_object(env, &result) != napi_ok
            || napi_get_boolean(env, (flags & 0x02) != 0, &last) != napi_ok
            || napi_create_string_utf8(env, text.data(), text.size(), &body) != napi_ok
            || napi_set_named_property(env, result, "last", last) != napi_ok
            || napi_set_named_property(env, result, "payload", body) != napi_ok) return nullValue(env);
    return result;
}

// 错误帧（类型 0xF）不是压缩的 JSON，上面一律返回 null；错误码由共享解帧读出，返回它的 JSON 应答。
static napi_value DoubaoDecodeError(napi_env env, napi_callback_info info) {
    std::vector<napi_value> argv;
    std::vector<uint8_t> frame;
    constexpr size_t kMaxFrameBytes = 1024 * 1024;
    if (!arguments(env, info, 1, argv) || !argumentArrayBuffer(env, argv[0], frame, kMaxFrameBytes)) {
        return response(env, msime_client_doubao_decode_frame(nullptr, 0));
    }
    return response(env, msime_client_doubao_decode_frame(frame.data(), frame.size()));
}

// Decoding and pitching a pack's WAV samples reads files and runs a sample-rate converter, so it runs as async work and answers through a promise: the paths of the notes it wrote, or a rejection naming what was wrong with the sample.
struct KeySoundRenderWork {
    napi_async_work work = nullptr;
    napi_deferred deferred = nullptr;
    std::string sample;
    std::vector<int32_t> semitones;
    std::string directory;
    uint32_t max_millis = 0;
    KeySoundRender result;
};

static void executeKeySoundRender(napi_env, void *data) {
    auto *work = static_cast<KeySoundRenderWork *>(data);
    work->result = renderKeySoundNotes(work->sample, work->semitones, work->directory,
        work->max_millis);
}

static void completeKeySoundRender(napi_env env, napi_status status, void *data) {
    auto *work = static_cast<KeySoundRenderWork *>(data);
    napi_value files = nullptr;
    bool resolved = status == napi_ok && work->result.ok
        && napi_create_array_with_length(env, work->result.files.size(), &files) == napi_ok;
    for (size_t index = 0; resolved && index < work->result.files.size(); ++index) {
        napi_value file = nullptr;
        const std::string &path = work->result.files[index];
        resolved = napi_create_string_utf8(env, path.data(), path.size(), &file) == napi_ok
            && napi_set_element(env, files, static_cast<uint32_t>(index), file) == napi_ok;
    }
    if (resolved) {
        napi_resolve_deferred(env, work->deferred, files);
    } else {
        rejectWith(env, work->deferred, work->result.error.empty()
            ? "Key sound render worker failed" : work->result.error.c_str());
    }
    napi_delete_async_work(env, work->work);
    delete work;
}

static napi_value KeySoundRenderNotes(napi_env env, napi_callback_info info) {
    std::vector<napi_value> argv;
    auto *work = new KeySoundRenderWork();
    uint32_t count = 0;
    bool is_array = false;
    if (!arguments(env, info, 4, argv) || !argumentText(env, argv[0], work->sample)
            || napi_is_array(env, argv[1], &is_array) != napi_ok || !is_array
            || napi_get_array_length(env, argv[1], &count) != napi_ok
            || count == 0 || count > kKeySoundMaxNotes
            || !argumentText(env, argv[2], work->directory)
            || napi_get_value_uint32(env, argv[3], &work->max_millis) != napi_ok) {
        delete work;
        return invalid(env, "Expected a sample path, semitones, a directory and a length bound");
    }
    for (uint32_t index = 0; index < count; ++index) {
        napi_value element = nullptr;
        int32_t semitone = 0;
        if (napi_get_element(env, argv[1], index, &element) != napi_ok
                || !argumentInt32(env, element, semitone)) {
            delete work;
            return invalid(env, "Semitones must be integers");
        }
        work->semitones.push_back(semitone);
    }
    napi_value promise = nullptr;
    napi_value resource = nullptr;
    if (napi_create_promise(env, &work->deferred, &promise) != napi_ok
            || napi_create_string_utf8(env, "MSIME key sound render", NAPI_AUTO_LENGTH,
                &resource) != napi_ok
            || napi_create_async_work(env, nullptr, resource, executeKeySoundRender,
                completeKeySoundRender, work, &work->work) != napi_ok) {
        delete work;
        return invalid(env, "Unable to create key sound render worker");
    }
    if (napi_queue_async_work(env, work->work) != napi_ok) {
        napi_delete_async_work(env, work->work);
        delete work;
        return invalid(env, "Unable to queue key sound render worker");
    }
    return promise;
}

#define ENTRY(exported, function)                                                                  \
    { exported, nullptr, function, nullptr, nullptr, nullptr, napi_default, nullptr }

static napi_value Init(napi_env env, napi_value exports) {
    napi_property_descriptor properties[] = {
        ENTRY("abiVersion", AbiVersion),
        ENTRY("handwriting", Handwriting),
        ENTRY("hostCapabilities", HostCapabilities),
        ENTRY("simplifiedToTraditional", SimplifiedToTraditional),
        ENTRY("traditionalToSimplified", TraditionalToSimplified),
        ENTRY("loadPreferences", LoadPreferences),
        ENTRY("skinCatalog", SkinCatalog),
        ENTRY("themeCatalog", ThemeCatalog),
        ENTRY("resolveTheme", ResolveTheme),
        ENTRY("appThemeCatalog", AppThemeCatalog),
        ENTRY("resolveAppTheme", ResolveAppTheme),
        ENTRY("dictionaryManifest", DictionaryManifest),
        ENTRY("nineKeyShuangpinLayout", NineKeyShuangpinLayout),
        ENTRY("shuangpinCustomLayout", ShuangpinCustomLayout),
        ENTRY("touchShuangpinSettings", TouchShuangpinSettings),
        ENTRY("quanpinAutocorrect", QuanpinAutocorrect),
        ENTRY("customShuangpinSettings", CustomShuangpinSettings),
        ENTRY("skinResource", SkinResource),
        ENTRY("skinToolbarImageLayout", SkinToolbarImageLayout),
        ENTRY("skinToolbarStylesheet", SkinToolbarStylesheet),
        ENTRY("skinImport", SkinImport),
        ENTRY("stageSkinFolder", StageSkinFolder),
        ENTRY("candidateSkinEditor", CandidateSkinEditor),
        ENTRY("customSkinLibrary", CustomSkinLibrary),
        ENTRY("keyboardSkinTrial", KeyboardSkinTrial),
        ENTRY("communityResourceLibrary", CommunityResourceLibrary),
        ENTRY("dictionary", Dictionary),
        ENTRY("dictionaryLearningReset", DictionaryLearningReset),
        ENTRY("savePreferences", SavePreferences),
        ENTRY("updatePreferences", UpdatePreferences),
        ENTRY("typingStatistics", TypingStatistics),
        ENTRY("typingStatisticsEnabled", TypingStatisticsEnabled),
        ENTRY("typingStatisticsAsync", TypingStatisticsAsync),
        ENTRY("vocabularyReview", VocabularyReview),
        ENTRY("personalWordbookAdd", PersonalWordbookAdd),
        ENTRY("personalWordbookMerge", PersonalWordbookMerge),
        ENTRY("readAloudText", ReadAloudText),
        ENTRY("personalWordbookDrain", PersonalWordbookDrain),
        ENTRY("mobileClipboardHistory", MobileClipboardHistory),
        ENTRY("emojiCatalog", EmojiCatalog),
        ENTRY("candidateGlosses", CandidateGlosses),
        ENTRY("candidatePronunciations", CandidatePronunciations),
        ENTRY("releaseGlossCaches", ReleaseGlossCaches),
        ENTRY("englishCompletions", EnglishCompletions),
        ENTRY("resetCache", ResetCache),
        ENTRY("startSettledRerank", StartSettledRerank),
        ENTRY("pollSettledRerank", PollSettledRerank),
        ENTRY("translationGlossSave", TranslationGlossSave),
        ENTRY("translationPlan", TranslationPlan),
        ENTRY("googleLoopback", GoogleLoopback),
        ENTRY("tencentTranslationHttpRequest", TencentTranslationHttpRequest),
        ENTRY("niuTransTranslationHttpRequest", NiuTransTranslationHttpRequest),
        ENTRY("customTranslationHttpRequest", CustomTranslationHttpRequest),
        ENTRY("aiTranslationHttpRequest", AiTranslationHttpRequest),
        ENTRY("parseTencentTranslationResponse", ParseTencentTranslationResponse),
        ENTRY("parseNiuTransTranslationResponse", ParseNiuTransTranslationResponse),
        ENTRY("parseCustomTranslationResponse", ParseCustomTranslationResponse),
        ENTRY("parseAiTranslationResponse", ParseAiTranslationResponse),
        ENTRY("onlineQuery", OnlineQuery),
        ENTRY("cloudRequestUrl", CloudRequestUrl),
        ENTRY("aiEndpointCheck", AiEndpointCheck),
        ENTRY("keySoundPack", KeySoundPack),
        ENTRY("musicPack", MusicPack),
        ENTRY("plugins", Plugins),
        ENTRY("pluginsAsync", PluginsAsync),
        ENTRY("commonPhrases", CommonPhrases),
        ENTRY("repairPreferences", RepairPreferences),
        ENTRY("ensureAnonymousAccount", EnsureAnonymousAccount),
        ENTRY("ensureAnonymousAccountWithAgent", EnsureAnonymousAccountWithAgent),
        ENTRY("clientAgent", ClientAgent),
        ENTRY("accountName", AccountName),
        ENTRY("account", Account),
        ENTRY("accountThread", AccountThread),
        ENTRY("accountStatus", AccountStatus),
        ENTRY("community", Community),
        ENTRY("cloudDictionary", CloudDictionary),
        ENTRY("cloudDictionarySnapshot", CloudDictionarySnapshot),
        ENTRY("accountCloudClipboard", AccountCloudClipboard),
        ENTRY("cloudClipboardSource", CloudClipboardSource),
        ENTRY("relayCloudClipboard", RelayCloudClipboard),
        ENTRY("cloudClipboardWebDavProbe", CloudClipboardWebDavProbe),
        ENTRY("dictionarySync", DictionarySync),
        ENTRY("settingsWebDavSync", SettingsWebDavSync),
        ENTRY("harmonySettingsExport", HarmonySettingsExport),
        ENTRY("harmonySettingsApply", HarmonySettingsApply),
        ENTRY("aiSkinGenerate", AiSkinGenerate),
        ENTRY("aiSkinCancel", AiSkinCancel),
        ENTRY("telemetryBegin", TelemetryBegin),
        ENTRY("telemetryConsent", TelemetryConsent),
        ENTRY("telemetryEnd", TelemetryEnd),
        ENTRY("telemetryRecordCrash", TelemetryRecordCrash),
        ENTRY("telemetryFlush", TelemetryFlush),
        ENTRY("telemetryClear", TelemetryClear),
        ENTRY("telemetryNativeCapture", TelemetryNativeCapture),
        ENTRY("telemetryNativeRefreshModules", TelemetryNativeRefreshModules),
        ENTRY("notices", Notices),
        ENTRY("updateCheck", UpdateCheck),
        ENTRY("noticeDismiss", NoticeDismiss),
        ENTRY("keySoundRenderNotes", KeySoundRenderNotes),
        ENTRY("aiRequestForQuery", AiRequestForQuery),
        ENTRY("aiHttpRequest", AiHttpRequest),
        ENTRY("parseAiResponse", ParseAiResponse),
        ENTRY("aiCandidateProtocol", AiCandidateProtocol),
        ENTRY("applyCloudResponse", ApplyCloudResponse),
        ENTRY("applyOnlineCandidates", ApplyOnlineCandidates),
        ENTRY("resolveOnlineCandidates", ResolveOnlineCandidates),
        ENTRY("personalDictionarySync", PersonalDictionarySync),
        ENTRY("personalDictionarySyncAsync", PersonalDictionarySyncAsync),
        ENTRY("personalDictionaryRequest", PersonalDictionaryRequest),
        ENTRY("dictionaryCollections", DictionaryCollections),
        ENTRY("dictionaryCollectionsAsync", DictionaryCollectionsAsync),
        ENTRY("dictionaryScelTextAsync", DictionaryScelTextAsync),
        ENTRY("userWordsMirror", UserWordsMirror),
        ENTRY("userWordsMirrorAsync", UserWordsMirrorAsync),
        ENTRY("prepareHost", PrepareHost),
        ENTRY("snapshotVersion", SnapshotVersion),
        ENTRY("snapshotInspect", SnapshotInspect),
        ENTRY("snapshotQueue", SnapshotQueue),
        ENTRY("snapshotRestore", SnapshotRestore),
        ENTRY("snapshotPrepare", SnapshotPrepare),
        ENTRY("snapshotDiscard", SnapshotDiscard),
        ENTRY("snapshotActivate", SnapshotActivate),
        ENTRY("create", Create),
        ENTRY("destroy", Destroy),
        ENTRY("focus", Focus),
        ENTRY("setNineKeyMode", SetNineKeyMode),
        ENTRY("setKeyGrid", SetKeyGrid),
        ENTRY("setEnglishMode", SetEnglishMode),
        ENTRY("setCharacterWidth", SetCharacterWidth),
        ENTRY("setPrivateSession", SetPrivateSession),
        ENTRY("character", Character),
        ENTRY("setKeyGeometry", SetKeyGeometry),
        ENTRY("touchCharacter", TouchCharacter),
        ENTRY("gridKey", GridKey),
        ENTRY("glide", Glide),
        ENTRY("doubleSpacePeriod", DoubleSpacePeriod),
        ENTRY("punctuationWithContext", PunctuationWithContext),
        ENTRY("balancePairedPunctuationAfterAutoClose", BalancePairedPunctuationAfterAutoClose),
        ENTRY("command", Command),
        ENTRY("typingEffect", TypingEffect),
        ENTRY("typingEffectSettings", TypingEffectSettings),
        ENTRY("select", Select),
        ENTRY("selectChecked", SelectChecked),
        ENTRY("selectEdge", SelectEdge),
        ENTRY("selectAnyCandidate", SelectAnyCandidate),
        ENTRY("selectAnyCandidateChecked", SelectAnyCandidateChecked),
        ENTRY("pinCandidate", PinCandidate),
        ENTRY("fixCandidatePosition", FixCandidatePosition),
        ENTRY("clearCandidatePosition", ClearCandidatePosition),
        ENTRY("removeCandidate", RemoveCandidate),
        ENTRY("chooseNineKeySpelling", ChooseNineKeySpelling),
        ENTRY("setNineKeyFilter", SetNineKeyFilter),
        ENTRY("view", View),
        ENTRY("allCandidates", AllCandidates),
        ENTRY("translationQuery", TranslationQuery),
        ENTRY("applyTranslations", ApplyTranslations),
        ENTRY("voiceStart", VoiceStart),
        ENTRY("voiceCancel", VoiceCancel),
        ENTRY("voiceApply", VoiceApply),
        ENTRY("voiceHotwords", VoiceHotwords),
        ENTRY("voiceHotwordCorrect", VoiceHotwordCorrect),
        ENTRY("voiceNormalizeNumbers", VoiceNormalizeNumbers),
        ENTRY("voicePunctuation", VoicePunctuation),
        ENTRY("voiceLocalModels", VoiceLocalModels),
        ENTRY("voiceLocalModelInstall", VoiceLocalModelInstall),
        ENTRY("voiceLocalModelCancel", VoiceLocalModelCancel),
        ENTRY("voiceLocalModelRemove", VoiceLocalModelRemove),
        ENTRY("resourcePacks", ResourcePacks),
        ENTRY("resourcePackInstall", ResourcePackInstall),
        ENTRY("resourcePackAdopt", ResourcePackAdopt),
        ENTRY("resourcePackCancel", ResourcePackCancel),
        ENTRY("resourcePackRemove", ResourcePackRemove),
        ENTRY("doubaoEncodeFrame", DoubaoEncodeFrame),
        ENTRY("doubaoDecodeFrame", DoubaoDecodeFrame),
        ENTRY("doubaoDecodeError", DoubaoDecodeError),
    };
    if (napi_define_properties(env, exports,
            sizeof(properties) / sizeof(properties[0]), properties) != napi_ok) {
        return nullptr;
    }
    return exports;
}

static napi_module client_module = {
    .nm_version = 1,
    .nm_flags = 0,
    .nm_filename = nullptr,
    .nm_register_func = Init,
    .nm_modname = "msimeclient",
    .nm_priv = nullptr,
    .reserved = { nullptr },
};

// host-api 自己恢复的失败（音效包、整句模型读不了等）和整句联想「增强」挂上的是哪一档逐键重排（`keyboard reranker onnx small`、`keyboard reranker bundled model`、`keyboard reranker over budget` 等）没有出口时写 stderr，鸿蒙应用进程的 stderr 没人读，装好以后看不出键盘用的是哪个模型。这里转进 hilog（domain 与 ArkTS 侧 KeyboardLog 相同，标签 MSIMEHost），写成 `host_api: <类别>: <细节>`：类别是冒号前固定的英文短语，按 %{public} 写；细节可能带路径和错误原文，按 %{private} 写，正式设备上 hilog 把它记成 <private>，与 Android、iOS 只留类别相同，只有关掉 hilog 隐私开关的调试设备才看得到自测的毫秒数。按 msime_client.h 的约定，这个出口可能在任何线程上被调用，不阻塞、不回调 host-api。
static void ForwardHostDiagnostic(const char *line) {
    if (line == nullptr) return;
    const char *colon = std::strchr(line, ':');
    size_t length = colon != nullptr ? static_cast<size_t>(colon - line) : std::strlen(line);
    if (length == 0 || length > 200) return;
    const std::string category(line, length);
    const char *detail = colon != nullptr ? colon + 1 : "";
    while (*detail == ' ') ++detail;
    OH_LOG_Print(LOG_APP, LOG_INFO, 0x0051, "MSIMEHost", "host_api: %{public}s: %{private}s", category.c_str(), detail);
}

extern "C" __attribute__((constructor)) void RegisterClientModule(void) {
    // 在第一个会话之前登记，会话建立时写的那一行也收得到；设置应用和键盘扩展各自加载这个模块，各登记一次。
    msime_client_set_diagnostic_sink(ForwardHostDiagnostic);
    napi_module_register(&client_module);
}
