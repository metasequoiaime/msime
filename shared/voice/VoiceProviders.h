#pragma once
// Platform-independent provider adaptation. Preserve historical Windows ABI;
// new hosts use the platform-neutral aliases below.

#include <string>
#include <string_view>
#include <atomic>
#include <cstddef>
#include <memory>
#include <stdexcept>
#include <utility>
#include <vector>

namespace msime::windows {
// MSIME-Windows voice_batch_protocol.cpp caps a batch upload at upload_sample_limit = (maximum_encoded_audio_bytes - 44) / 2: the 20 MiB encoded-audio budget less the 44-byte WAV header, counted in 16-bit mono samples of the 16 kHz stream (about 655 s). Batch providers are always sent 16-bit WAV, whatever sample format the host captured in, so this is the budget of the bytes actually uploaded. VoiceProviders.cpp checks it against the encoder's own constants.
inline constexpr std::size_t batch_upload_sample_limit = (20u * 1024u * 1024u - 44u) / 2u;
// Longest recording a batch host keeps: the upload limit less the 0.2 s of silence SiliconFlow gets on each side, so a recording that reached the cap still encodes for every batch provider.
inline constexpr std::size_t batch_capture_sample_limit = batch_upload_sample_limit - 2u * (16000u / 5u);
// The longest recording the on-device path takes in one piece: 60 seconds, the bound msime-voice-local puts on a `--wav` file and the macOS host puts on a batch local request.
inline constexpr std::size_t local_asr_sample_limit = 16000u * 60u;
std::string transcription_language(std::string_view provider, std::string_view language);
std::string normalize_voice_provider(std::string_view provider);
std::string default_asr_endpoint(std::string_view provider);
std::string default_asr_model(std::string_view provider);
// 云端识别的请求格式，与 client-providers 的 `voice::provider::asr_request_format` 相同："multipart"（OpenAI 兼容的 /audio/transcriptions）、"chat_audio"（Chat Completions 带 input_audio，阿里云百炼）、"chat_audio_wav"（纯 Base64 和 WAV 格式分开传）、"doubao_websocket"、"local"，不认识的 provider 为空串。recognize_cloud_asr 按它挑请求构造。
std::string asr_request_format(std::string_view provider);
// chat_audio 一次最多上传的 WAV 字节数（与 client-providers 的 CHAT_AUDIO_MAX_WAV_BYTES 相同）：百炼限制请求里的音频含 Base64 编码不超过 10 MB，16 kHz 单声道 16 位约 218 秒。
inline constexpr std::size_t chat_audio_max_wav_bytes = 7000000u;
// 整句录音最多留多少个 16 位样本：chat_audio（阿里云百炼）按 chat_audio_max_wav_bytes 算，约 218 秒；其余服务是 batch_capture_sample_limit。宿主录到这里就结束录音并提交，不让超出的录音在上传时被整段拒绝。
std::size_t batch_capture_sample_limit_for(std::string_view provider);
std::string default_polish_endpoint(std::string_view provider);
std::string default_polish_model(std::string_view provider);
// True when the configured provider is Doubao. Deliberately ignores the
// endpoint: see the definition for why trusting it leaked tokens.
bool is_doubao_asr_provider(std::string_view provider);
// ws:// or wss://. Used to spot an endpoint left over from another provider.
bool voice_endpoint_is_websocket(std::string_view endpoint);
// Windows sends bearer credentials directly from the native host. Only the
// provider's encrypted transport may carry them; reject userinfo, fragments,
// whitespace and malformed authorities before libcurl/WinHTTP sees the URL.
bool secure_voice_endpoint(std::string_view endpoint, bool websocket);
std::string resolved_asr_endpoint(std::string_view provider,
                                  std::string_view configured_endpoint);
// What recognize_cloud_asr throws when the request is built, sent or answered badly. what() keeps the terse English diagnostic hosts already log; user_message() is the sentence MSIME-Windows voice_input_service.cpp Recognize() shows the person dictating - the provider's own JSON message or the HTTP status, and for SiliconFlow the trace id its support asks for. It never carries the token or the request body.
class CloudAsrError : public std::runtime_error {
public:
  CloudAsrError(const std::string &diagnostic, std::string user_message)
      : std::runtime_error(diagnostic), user_message_(std::move(user_message)) {}
  const std::string &user_message() const noexcept { return user_message_; }

private:
  std::string user_message_;
};
// MSIME-Windows JsonErrorMessage: the provider's error text from a failed response body - error (string or object.message), else message with its code and data - or, when the body is not such JSON, the body itself cut to 240 bytes. The cut never splits a UTF-8 sequence.
std::string cloud_asr_error_detail(std::string_view body);
// The message for a non-2xx answer: "语音识别失败：" and the detail above, "HTTP <status>" when there is none, plus the SiliconFlow 5xx explanation and trace id.
std::string cloud_asr_status_message(long status, std::string_view body,
                                     std::string_view provider,
                                     std::string_view model,
                                     std::string_view trace_id);
// The message for a request that never got an HTTP answer; `detail` is the transport's own error text.
std::string cloud_asr_transport_message(std::string_view detail);
std::string recognize_cloud_asr(
    const std::vector<float> &samples, std::string_view provider,
    std::string_view endpoint, std::string_view model, std::string_view token,
    std::string_view language,
    const std::shared_ptr<std::atomic_bool> &cancelled);
// DeepSeek 思考强度档位：disabled | low | high | max；后三档在请求体里写成 reasoning_effort。其余值一律按 disabled 处理。
bool valid_thinking_level(std::string_view level);
// 火山方舟上的豆包 Seed 默认开着深度思考，润色要显式发 thinking.type = disabled。方舟深度思考文档（docs.volcengine.com/docs/82379/1449737，2026-11-05 查）列出的 doubao-seed-* 全部支持 disabled，同平台的别的模型不一定（glm-5-3-flash-260828 只支持 enabled），所以接口地址属于 volces.com（地址缺失时看 volcengine 标签）且模型属于这个系列才算；规则与 client-providers 的 disables_ark_seed_thinking 一致。
bool disables_ark_seed_thinking(std::string_view provider, std::string_view endpoint,
                                std::string_view model);
// timeout_ms is the whole request budget - connection, upload and response - not a connect timeout. The default is the Windows one; a host that needs longer states its own. Getting this wrong is silent: callers keep the ASR text when polish fails, so a budget the service cannot meet means the transcript was uploaded and the answer thrown away with nothing shown. `thinking` 是 voice_input.polish_thinking 的档位，只有接口地址属于 DeepSeek 才写进请求体。
std::string polish_cloud_text(
    std::string_view text, std::string_view provider, std::string_view endpoint,
    std::string_view model, std::string_view token, std::string_view prompt,
    std::string_view thinking,
    const std::shared_ptr<std::atomic_bool> &cancelled, long timeout_ms = 3000);
// Whether this host can recognize on-device: the sherpa-onnx runtime loads (LocalAsr.h). Hosts offer the "local" provider only when it answers true; without it the recognizer below always throws, and a host that advertised the option anyway would fall back to the platform recognizer without saying so.
bool local_asr_available();
// Transcribe on this machine. `model_path` is an installed catalog model directory (LocalAsr.h). Nothing leaves the process. `language` is the host's language tag; "auto" asks the model to detect. `hotwords` are the user's words for models that take them natively. Throws VoiceError when the path is not an installed model, the model cannot be loaded, or the request was cancelled.
std::string recognize_local_asr(
    const std::vector<float> &samples, std::string_view model_path,
    std::string_view language,
    const std::shared_ptr<std::atomic_bool> &cancelled,
    const std::vector<std::string> &hotwords = {});
}
namespace msime::voice {
using windows::batch_upload_sample_limit;
using windows::batch_capture_sample_limit;
using windows::local_asr_sample_limit;
using windows::transcription_language;
using windows::normalize_voice_provider;
using windows::default_asr_endpoint;
using windows::default_asr_model;
using windows::asr_request_format;
using windows::chat_audio_max_wav_bytes;
using windows::batch_capture_sample_limit_for;
using windows::default_polish_endpoint;
using windows::default_polish_model;
using windows::is_doubao_asr_provider;
using windows::voice_endpoint_is_websocket;
using windows::secure_voice_endpoint;
using windows::resolved_asr_endpoint;
using windows::CloudAsrError;
using windows::cloud_asr_error_detail;
using windows::cloud_asr_status_message;
using windows::cloud_asr_transport_message;
using windows::recognize_cloud_asr;
using windows::polish_cloud_text;
using windows::disables_ark_seed_thinking;
using windows::local_asr_available;
using windows::recognize_local_asr;
}
