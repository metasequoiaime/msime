#include "VoiceProviders.h"
#include <cassert>
#include <type_traits>

int main() {
    for (const auto *provider : {"openai", "groq"}) {
        assert(msime::windows::transcription_language(provider, "zh-CN") == "zh");
        assert(msime::windows::transcription_language(provider, "zh-cn") == "zh");
        assert(msime::windows::transcription_language(provider, "en-US") == "en");
        assert(msime::windows::transcription_language(provider, "ja_JP") == "ja");
        assert(msime::windows::transcription_language(provider, "zh-Hant-TW") == "zh");
        assert(msime::windows::transcription_language(provider, "en") == "en");
        assert(msime::windows::transcription_language(provider, "AUTO").empty());
        assert(msime::windows::transcription_language(provider, "").empty());
    }
    assert(msime::windows::transcription_language("siliconflow", "zh-CN").empty());
    assert(msime::windows::transcription_language("SILICONFLOW", "en-US").empty());
    using namespace msime::voice;
    // What the language field of a request carries is checked on the wire by tests/transport.py.
    static_assert(std::is_same_v<decltype(&recognize_cloud_asr), decltype(&msime::windows::recognize_cloud_asr)>);
    assert(normalize_voice_provider("SILICONFLOW") == "siliconflow");
    // 方舟上的豆包 Seed 润色关思考；方舟上的别的模型、接入点 ID、别家网关上的同名模型不动。
    constexpr const char *ark = "https://ark.cn-beijing.volces.com/api/v3/chat/completions";
    assert(disables_ark_seed_thinking("volcengine", ark, "doubao-seed-2-0-mini-260428"));
    assert(disables_ark_seed_thinking("custom", "https://ark.cn-shanghai.volces.com/api/v3/chat/completions", "Doubao-Seed-2-0-lite-260428"));
    assert(disables_ark_seed_thinking("volcengine", "", "doubao-seed-2-0-mini-260428"));
    assert(!disables_ark_seed_thinking("volcengine", ark, "glm-5-3-flash-260828"));
    assert(!disables_ark_seed_thinking("volcengine", ark, "ep-20261105123456-abcde"));
    assert(!disables_ark_seed_thinking("volcengine", "https://gateway.example/v1/chat/completions", "doubao-seed-2-0-mini-260428"));
    assert(!disables_ark_seed_thinking("custom", "https://volces.com.example/v1/chat/completions", "doubao-seed-2-0-mini-260428"));
    // 旧的 `cloud` 别名已删除（#2830），它只是一个未知的服务商名，不再当作硅基流动。
    assert(normalize_voice_provider("CLOUD") == "cloud");
    assert(is_doubao_asr_provider("DOUBAO"));
    assert(!is_doubao_asr_provider("openai"));
    assert(resolved_asr_endpoint("openai", default_asr_endpoint("doubao")) == default_asr_endpoint("openai"));
    assert(resolved_asr_endpoint("doubao", default_asr_endpoint("groq")) == default_asr_endpoint("doubao"));
    assert(!voice_endpoint_is_websocket(default_asr_endpoint("legacy-unknown")));
    assert(default_asr_model("legacy-unknown") == "FunAudioLLM/SenseVoiceSmall");
    assert(default_asr_model("groq") == "whisper-large-v3-turbo");
    // The two transcription services carried over from the Apple provider catalogue. Both are
    // batch HTTPS, so a websocket default here would route them through the Doubao client.
    assert(default_asr_endpoint("everyapi") == "https://api.everyapi.ai/v1/audio/transcriptions");
    assert(default_asr_model("everyapi") == "volc.seedasr.sauc.duration");
    assert(default_asr_endpoint("mistral") == "https://api.mistral.ai/v1/audio/transcriptions");
    assert(default_asr_model("mistral") == "voxtral-mini-latest");
    for (const auto *provider : {"everyapi", "mistral"}) {
        assert(!is_doubao_asr_provider(provider));
        assert(!voice_endpoint_is_websocket(default_asr_endpoint(provider)));
        assert(resolved_asr_endpoint(provider, default_asr_endpoint("doubao")) ==
               default_asr_endpoint(provider));
        assert(transcription_language(provider, "zh-CN") == "zh");
    }
    // 阿里云百炼（#6017）：整句识别走 Chat Completions 带音频输入，请求格式与 client-providers 相同。
    assert(default_asr_endpoint("bailian") ==
           "https://dashscope.aliyuncs.com/compatible-mode/v1/chat/completions");
    assert(default_asr_model("bailian") == "qwen3-asr-flash");
    assert(!is_doubao_asr_provider("bailian"));
    assert(resolved_asr_endpoint("bailian", default_asr_endpoint("doubao")) ==
           default_asr_endpoint("bailian"));
    assert(asr_request_format("BAILIAN") == "chat_audio");
    assert(asr_request_format("GEMINI") == "chat_audio_wav");
    assert(default_asr_endpoint("gemini") == "https://generativelanguage.googleapis.com/v1beta/openai/chat/completions");
    assert(default_asr_model("gemini") == "gemini-4-hydrogen");
    assert(batch_capture_sample_limit_for("gemini") == batch_capture_sample_limit_for("bailian"));
    for (const auto *provider : {"openai", "groq", "siliconflow", "everyapi", "mistral"})
        assert(asr_request_format(provider) == "multipart");
    // Windows v0.11.1 目录里的三家：智谱与 MiniMax 是 OpenAI 兼容表单上传，自定义由用户填地址。
    assert(default_asr_endpoint("zhipu") == "https://open.bigmodel.cn/api/paas/v4/audio/transcriptions");
    assert(default_asr_model("zhipu") == "glm-asr");
    assert(default_asr_endpoint("minimax") == "https://api.minimax.cn/v1/speech_to_text");
    assert(default_asr_model("minimax") == "asr-1.0");
    assert(default_asr_endpoint("custom").empty());
    assert(default_asr_model("custom").empty());
    for (const auto *provider : {"zhipu", "minimax", "custom"})
        assert(asr_request_format(provider) == "multipart");
    assert(asr_request_format("doubao") == "doubao_websocket");
    assert(asr_request_format("local") == "local");
    assert(asr_request_format("system").empty());
    // 百炼的录音按 chat_audio 上限截取，录满的录音编码后正好不超过上限；其余服务仍是整句上传的上限。
    assert(batch_capture_sample_limit_for("bailian") == (chat_audio_max_wav_bytes - 44u) / 2u);
    assert(batch_capture_sample_limit_for("bailian") * 2u + 44u <= chat_audio_max_wav_bytes);
    assert(batch_capture_sample_limit_for("openai") == batch_capture_sample_limit);
    assert(batch_capture_sample_limit_for("siliconflow") == batch_capture_sample_limit);
    assert(default_polish_model("openai") == "gpt-4o-mini");
    auto cancelled = std::make_shared<std::atomic_bool>(true);
    bool rejected = false;
    try { recognize_cloud_asr({0.0f}, "openai", "https://example.invalid/asr", "fixture", "fixture", "en", cancelled); }
    catch (const std::exception &) { rejected = true; }
    assert(rejected);
}
