import app.msime.android.HttpAsrPolicy;
import app.msime.android.WavAudio;
import java.lang.reflect.Method;
import java.nio.charset.StandardCharsets;

/** Which request formats this host can send, and the exact bytes it uploads. */
public final class HttpAsrPolicySmoke {
    static void check(boolean condition, String message) {
        if (!condition) throw new AssertionError(message);
    }

    static int read32(byte[] data, int offset) {
        return (data[offset] & 0xff) | (data[offset + 1] & 0xff) << 8
            | (data[offset + 2] & 0xff) << 16 | (data[offset + 3] & 0xff) << 24;
    }

    public static void main(String[] args) {
        // 服务已经返回 HTTP 状态时，容量限制和等待超时不能再提示为设备断网。
        check(HttpAsrPolicy.statusFailure(413) == HttpAsrPolicy.StatusFailure.TOO_LARGE,
            "413 reports the provider's request-size limit");
        check(HttpAsrPolicy.statusFailure(408) == HttpAsrPolicy.StatusFailure.TIMED_OUT
                && HttpAsrPolicy.statusFailure(504) == HttpAsrPolicy.StatusFailure.TIMED_OUT,
            "408 and 504 report a timeout rather than a network outage");
        for (int status : new int[] {400, 401, 429, 500, 503}) {
            check(HttpAsrPolicy.statusFailure(status) == HttpAsrPolicy.StatusFailure.REJECTED,
                "other HTTP failures stay distinguishable from a transport error");
        }

        // 读超时按请求体放宽（#9886）：60 秒底线，按 16 KiB/s 的最慢上行速率加余量，4 分钟封顶。
        check(HttpAsrPolicy.readTimeoutMillis(0) == 60_000
                && HttpAsrPolicy.readTimeoutMillis(-1) == 60_000,
            "an empty body keeps the 60 s floor");
        check(HttpAsrPolicy.readTimeoutMillis(16 * 1024) == 61_000,
            "each 16 KiB of body adds one second");
        int secondOfPcm = WavAudio.SAMPLE_RATE * 2;
        byte[] shortClip = WavAudio.wrap(new byte[5 * secondOfPcm], 5 * secondOfPcm, WavAudio.SAMPLE_RATE);
        int shortTimeout = HttpAsrPolicy.readTimeoutMillis(
            HttpAsrPolicy.multipartBody("msime", "whisper-1", "zh-CN", shortClip).length);
        check(shortTimeout > 60_000 && shortTimeout < 70_000,
            "a five-second phrase waits only a few seconds longer than before");
        byte[] fullClip = WavAudio.wrap(new byte[60 * secondOfPcm], 60 * secondOfPcm, WavAudio.SAMPLE_RATE);
        int fullMultipart = HttpAsrPolicy.readTimeoutMillis(
            HttpAsrPolicy.multipartBody("msime", "whisper-1", "zh-CN", fullClip).length);
        check(fullMultipart > 170_000 && fullMultipart < 180_000,
            "a full 60 s multipart upload waits almost three minutes, still below the ceiling");
        int fullChat = HttpAsrPolicy.readTimeoutMillis(
            HttpAsrPolicy.chatAudioBody("qwen3-asr-flash", fullClip).length);
        check(fullChat > fullMultipart && fullChat > 210_000 && fullChat < 240_000,
            "the larger base64 chat body keeps the full floor plus its drain time, below the ceiling");
        check(HttpAsrPolicy.readTimeoutMillis(HttpAsrPolicy.MAX_AUDIO_BYTES) == 240_000
                && HttpAsrPolicy.readTimeoutMillis(Integer.MAX_VALUE) == 240_000,
            "the ceiling holds without overflow for the largest bodies");
        int previous = 0;
        for (int bytes = 0; bytes <= 4 * 1024 * 1024; bytes += 64 * 1024) {
            int timeout = HttpAsrPolicy.readTimeoutMillis(bytes);
            check(timeout >= previous, "a larger body never gets a shorter read timeout");
            previous = timeout;
        }

        // 按共享层给出的请求格式判断，不再看 provider 名字（#6017）。
        check(HttpAsrPolicy.supported("multipart"), "multipart is the OpenAI-compatible upload");
        check(HttpAsrPolicy.supported("chat_audio"), "chat_audio is the Bailian chat upload");
        // Doubao is the streaming WebSocket protocol. Reporting it unsupported is what sends the
        // caller to the platform recognizer, so a user who configured it still has voice input.
        check(!HttpAsrPolicy.supported("doubao") && !HttpAsrPolicy.supported("doubao_websocket"),
            "doubao is not an upload format");
        check(!HttpAsrPolicy.supported("") && !HttpAsrPolicy.supported(null)
                && !HttpAsrPolicy.supported("openai") && !HttpAsrPolicy.supported("local"),
            "an unset format or a provider name is unsupported");

        String endpoint = "https://api.openai.com/v1/audio/transcriptions";
        check(HttpAsrPolicy.usable("multipart", endpoint, "whisper-1", "token"),
            "a complete configuration is usable");
        // This host opens the connection, so the scheme is its responsibility: http would put the
        // user's token on the wire in clear text.
        check(!HttpAsrPolicy.usable("multipart", "http://api.openai.com/v1/audio/transcriptions",
            "whisper-1", "token"),
            "a plaintext endpoint is refused");
        check(!HttpAsrPolicy.usable("multipart", "https:///audio/transcriptions",
            "whisper-1", "token"), "an endpoint without an authority is refused");
        check(!HttpAsrPolicy.usable("multipart", endpoint, "", "token")
                && !HttpAsrPolicy.usable("multipart", endpoint, "   ", "token"),
            "an empty model is refused");
        check(!HttpAsrPolicy.usable("multipart", endpoint, "whisper-1", "")
                && !HttpAsrPolicy.usable("multipart", endpoint, "whisper-1", "  "),
            "an empty token is refused");
        check(!HttpAsrPolicy.usable("multipart", endpoint, "whisper\n1", "token")
                && !HttpAsrPolicy.usable("multipart", endpoint + "\r", "whisper-1", "token"),
            "a control character is refused rather than smuggled into a header");
        check(!HttpAsrPolicy.usable("multipart", endpoint + "\uD800", "whisper-1", "token"),
            "malformed Unicode in an endpoint is refused");
        check(!HttpAsrPolicy.usable("multipart", endpoint, "whisper-1\uD800", "token")
                && !HttpAsrPolicy.usable("multipart", endpoint, "whisper-1", "token\uD800"),
            "malformed Unicode in model and token is refused");
        check(!HttpAsrPolicy.usable("doubao_websocket", endpoint, "whisper-1", "token"),
            "an unsupported provider is not usable however complete it looks");
        check(!HttpAsrPolicy.usable("multipart", null, "whisper-1", "token"),
            "a missing endpoint is refused rather than throwing");
        check(!HttpAsrPolicy.usable("multipart", endpoint, "😀".repeat(200), "token")
                && !HttpAsrPolicy.usable("multipart", endpoint, "whisper-1", "😀".repeat(5_000)),
            "model and token use UTF-8 byte bounds");

        // zh-CN and zh-TW are both zh to these APIs; which script comes back is this client's own
        // 简繁 setting, not the transcriber's to decide.
        check("zh".equals(HttpAsrPolicy.isoLanguage("zh-CN"))
                && "zh".equals(HttpAsrPolicy.isoLanguage("zh-TW"))
                && "zh".equals(HttpAsrPolicy.isoLanguage("zh_CN"))
                && "en".equals(HttpAsrPolicy.isoLanguage("en-US"))
                && "en".equals(HttpAsrPolicy.isoLanguage("en_US"))
                && "ja".equals(HttpAsrPolicy.isoLanguage("ja")),
            "a BCP 47 tag is reduced to its primary subtag");
        check("".equals(HttpAsrPolicy.isoLanguage(null))
                && "".equals(HttpAsrPolicy.isoLanguage("   ")),
            "an absent language stays absent");

        String boundary = HttpAsrPolicy.boundary("ime-abc-123");
        check(boundary.startsWith("msime") && boundary.contains("ime-abc-123"),
            "the boundary is derived from the request id");
        check(HttpAsrPolicy.boundary("a\r\nContent-Disposition: x").equals("msimeaContent-Dispositionx"),
            "anything that could break out of the body is dropped from the boundary");
        check(HttpAsrPolicy.boundary(null).equals("msime"), "a missing id still yields a boundary");

        byte[] wav = WavAudio.wrap(new byte[] {1, 2, 3, 4}, 4, WavAudio.SAMPLE_RATE);
        check(wav != null && wav.length == WavAudio.HEADER_BYTES + 4, "the WAV wraps the samples");
        check(new String(wav, 0, 4, StandardCharsets.US_ASCII).equals("RIFF")
                && new String(wav, 8, 4, StandardCharsets.US_ASCII).equals("WAVE")
                && new String(wav, 36, 4, StandardCharsets.US_ASCII).equals("data"),
            "the container has the chunks a decoder looks for");
        check(read32(wav, 4) == 40 && read32(wav, 40) == 4,
            "the declared sizes match the samples actually present");
        check(read32(wav, 24) == WavAudio.SAMPLE_RATE && read32(wav, 28) == WavAudio.SAMPLE_RATE * 2,
            "the sample and byte rates describe 16-bit mono");
        // An odd byte count cannot be whole samples; declaring a size the data does not have is
        // what makes a decoder read past the end.
        byte[] odd = WavAudio.wrap(new byte[] {1, 2, 3}, 3, WavAudio.SAMPLE_RATE);
        check(odd != null && odd.length == WavAudio.HEADER_BYTES + 2 && read32(odd, 40) == 2,
            "a trailing half sample is dropped rather than declared");
        check(WavAudio.wrap(new byte[] {1, 2}, 0, WavAudio.SAMPLE_RATE) == null
                && WavAudio.wrap(null, 4, WavAudio.SAMPLE_RATE) == null
                && WavAudio.wrap(new byte[] {1, 2}, 4, WavAudio.SAMPLE_RATE) == null
                && WavAudio.wrap(new byte[] {1, 2}, 2, 0) == null,
            "nothing to send yields nothing rather than a malformed file");

        byte[] body = HttpAsrPolicy.multipartBody(boundary, "whisper-1", "zh-CN", wav);
        String text = new String(body, StandardCharsets.ISO_8859_1);
        check(text.startsWith("--" + boundary + "\r\n"), "the body opens with the boundary");
        check(text.contains("name=\"model\"\r\n\r\nwhisper-1\r\n"), "the model is a field");
        check(text.contains("name=\"language\"\r\n\r\nzh\r\n"), "the language is sent reduced");
        check(text.contains("filename=\"audio.wav\"") && text.contains("Content-Type: audio/wav"),
            "the recording is the file part");
        check(text.endsWith("\r\n--" + boundary + "--\r\n"), "the body closes the multipart");
        check(body.length > wav.length, "the audio is carried whole inside the body");

        check(HttpAsrPolicy.contentType("multipart", boundary)
                .equals("multipart/form-data; boundary=" + boundary)
                && HttpAsrPolicy.contentType("chat_audio", boundary).equals("application/json"),
            "each format declares its own content type");
        String gemini = new String(HttpAsrPolicy.chatAudioWavBody("fixture", new byte[] {'R', 'I', 'F', 'F'}),
            java.nio.charset.StandardCharsets.UTF_8);
        check(HttpAsrPolicy.supported("chat_audio_wav")
                && HttpAsrPolicy.contentType("chat_audio_wav", boundary).equals("application/json")
                && gemini.contains("转写") && gemini.contains("\"format\":\"wav\",\"data\":\"UklGRg==\"")
                && !gemini.contains("data:audio/"), "Gemini 需要纯 Base64 和 WAV 格式");
        String chat = new String(HttpAsrPolicy.chatAudioBody("qwen3-asr-flash", new byte[] {'R', 'I', 'F', 'F'}),
            StandardCharsets.UTF_8);
        check(chat.equals("{\"model\":\"qwen3-asr-flash\",\"stream\":false,\"messages\":[{\"role\":\"user\","
                + "\"content\":[{\"type\":\"input_audio\",\"input_audio\":{\"data\":"
                + "\"data:audio/wav;base64,UklGRg==\"}}]}]}"),
            "the chat body carries the recording as a base64 data URL in one user message");

        byte[] without = HttpAsrPolicy.multipartBody(boundary, "whisper-1", "  ", wav);
        check(!new String(without, StandardCharsets.ISO_8859_1).contains("name=\"language\""),
            "no language field is sent when there is none, which is how these APIs detect one");
        try {
            Method strictText = HttpAsrPolicy.class.getDeclaredMethod("strictText", Object.class);
            strictText.setAccessible(true);
            check("synthetic transcript".equals(strictText.invoke(null, "synthetic transcript")),
                "HTTP ASR accepts string transcripts");
            check("".equals(strictText.invoke(null, 42)),
                "HTTP ASR rejects numeric transcripts instead of coercing them");
            check("".equals(strictText.invoke(null, "字".repeat(2001))),
                "HTTP ASR rejects an oversized transcript before display");
            check("".equals(strictText.invoke(null, "好\u0000")),
                "HTTP ASR rejects control characters before display");
            check("".equals(strictText.invoke(null, "好\uD800")),
                "HTTP ASR rejects unpaired surrogates before display");
        } catch (ReflectiveOperationException error) {
            throw new AssertionError("HTTP ASR response parser unavailable", error);
        }
        try {
            Method responseAllowed = HttpAsrPolicy.class.getDeclaredMethod(
                "responseAllowed", boolean.class, String.class);
            responseAllowed.setAccessible(true);
            check((Boolean) responseAllowed.invoke(null, false, null),
                "a null error keeps a complete transcription response valid");
            check(!(Boolean) responseAllowed.invoke(null, true, null),
                "an error object refuses the response");
            check(!(Boolean) responseAllowed.invoke(null, false, "length"),
                "length refuses a partial chat response");
            check(!(Boolean) responseAllowed.invoke(null, false, "content_filter"),
                "content_filter refuses a filtered chat response");
            check((Boolean) responseAllowed.invoke(null, false, "stop"),
                "stop keeps a complete chat response valid");
            check((Boolean) responseAllowed.invoke(null, false, "unknown"),
                "an unknown finish reason stays compatible");
        } catch (ReflectiveOperationException error) {
            throw new AssertionError("HTTP ASR response status policy unavailable", error);
        }
        System.out.println("Android HTTP ASR policy passed");
    }
}
