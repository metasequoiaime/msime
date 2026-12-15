package app.msime.android;

import android.media.AudioRecord;
import java.io.ByteArrayOutputStream;
import java.io.IOException;
import java.io.InputStream;
import java.io.OutputStream;
import java.net.HttpURLConnection;
import java.net.SocketTimeoutException;
import java.net.URL;
import java.nio.charset.StandardCharsets;
import java.util.concurrent.atomic.AtomicBoolean;
import org.json.JSONArray;
import org.json.JSONException;
import org.json.JSONObject;

/**
 * Records with the microphone this host owns and uploads it to the configured provider.
 *
 * <p>This is the path the platform recognizer cannot take: it keeps its audio inside the system
 * service and transcribes with whatever engine the device ships. A user who has configured a
 * provider has chosen a different transcriber, and reaching it means holding the audio here.
 *
 * <p>Nothing about the provider is decided here. The shared layer resolved the endpoint, model and
 * token from the settings document and validated them; {@link HttpAsrPolicy} says whether this
 * host can speak that protocol and builds the body. What is left is the recording, the request and
 * the one field read back out of the response.
 */
public final class HttpAsrRecognizer {
    /** 整句上传单次录音的上限：够说一段话，又不让忘了关的录音占满内存。整段音频一次上传，还受服务端请求体大小和读超时限制，所以不像豆包流式那样放宽；到点时提示用户（#9886）。 */
    public static final int MAX_MILLIS = 60_000;
    /** 建立连接的时限与录音长短无关；读超时按请求体大小由 {@link HttpAsrPolicy#readTimeoutMillis} 算。 */
    private static final int CONNECT_TIMEOUT_MILLIS = 15_000;
    private static final int MAX_RESPONSE_BYTES = 1024 * 1024;

    /**
     * Why a recognition did not produce text. The caller maps these onto its own outcomes.
     *
     * <p>{@code BUSY} 和 {@code ENDED} 只由豆包流式给出：{@code BUSY} 是服务端自己的故障或过载（豆包错误码 550xxxxx、关闭帧 1011–1014），改配置没有用；{@code ENDED} 是服务端在最终结果之前没有报错就正常关闭了会话，多半是它那一侧的会话时长或空闲限制（#9886）。
     */
    public enum Failure {
        PERMISSION, UNAVAILABLE, CANCELLED, NETWORK, UPLOAD_INTERRUPTED,
        TIMEOUT, SERVICE_TIMEOUT, LIMIT, SERVICE, BUSY, ENDED, EMPTY
    }

    /** Thrown rather than returning null so a caller cannot mistake a failure for silence. */
    public static final class Refused extends Exception {
        private static final long serialVersionUID = 1L;
        private final Failure failure;

        Refused(Failure failure) {
            super(failure.name());
            this.failure = failure;
        }

        public Failure failure() {
            return failure;
        }
    }

    private final AtomicBoolean stopped = new AtomicBoolean();
    private final AtomicBoolean cancelled = new AtomicBoolean();
    /** The in-flight upload, if recording has already finished. Cancel must unblock its read. */
    private volatile HttpURLConnection connection;
    /** 这次录音是否到了 {@link #MAX_MILLIS} 由识别器自己结束。 */
    private volatile boolean capped;

    /** 约 100 ms 的 16 kHz 单声道 PCM：采集按这个粒度读，聆听面板的音量光圈才跟得上说话。 */
    private static final int LEVEL_CHUNK_BYTES = 3200;
    /** 每读到一块 PCM 在录音线程回传 0–1 音量（{@link VoiceAudioLevel#fromPcm16le}）；界面更新由调用方切回主线程。 */
    private volatile java.util.function.Consumer<Float> levels = level -> { };

    public void levels(java.util.function.Consumer<Float> sink) {
        levels = sink == null ? level -> { } : sink;
    }

    /** 录音是否到了单次上限、由识别器自己结束；{@link #recognize} 返回后读取。 */
    public boolean capped() {
        return capped;
    }

    /** Stop recording and transcribe what has been captured so far. */
    public void stop() {
        stopped.set(true);
    }

    /** Abandon the recording; nothing is uploaded and no text is produced. */
    public void cancel() {
        cancelled.set(true);
        stopped.set(true);
        HttpURLConnection active = connection;
        if (active != null) active.disconnect();
    }

    /**
     * Record until {@link #stop()} and return the provider's transcription.
     *
     * <p>Blocking, and never called on the main thread: it holds the microphone for as long as the
     * user is speaking and then waits on a network round trip.
     */
    public String recognize(String requestId, String language, String requestFormat,
                            String endpoint, String model, String token) throws Refused {
        byte[] pcm = record();
        if (cancelled.get()) throw new Refused(Failure.CANCELLED);
        byte[] wav = WavAudio.wrap(pcm, pcm.length, WavAudio.SAMPLE_RATE);
        if (wav == null) throw new Refused(Failure.EMPTY);
        String boundary = HttpAsrPolicy.boundary(requestId);
        boolean chat = HttpAsrPolicy.chat(requestFormat);
        byte[] body = HttpAsrPolicy.CHAT_AUDIO_WAV.equals(requestFormat)
            ? HttpAsrPolicy.chatAudioWavBody(model, wav)
            : chat
            ? HttpAsrPolicy.chatAudioBody(model, wav)
            : HttpAsrPolicy.multipartBody(boundary, model, language, wav);
        if (body.length > HttpAsrPolicy.MAX_AUDIO_BYTES) throw new Refused(Failure.EMPTY);
        return upload(endpoint, token, HttpAsrPolicy.contentType(requestFormat, boundary), body, chat);
    }

    private byte[] record() throws Refused {
        int minimum = VoicePcmRecorder.minimumBufferBytes();
        if (minimum <= 0) throw new Refused(Failure.UNAVAILABLE);
        int buffer = BoundsPolicy.atLeast(WavAudio.SAMPLE_RATE, minimum);
        AudioRecord recorder;
        try {
            recorder = VoicePcmRecorder.create(buffer);
        } catch (IllegalArgumentException | SecurityException error) {
            throw new Refused(Failure.PERMISSION);
        }
        try {
            if (recorder.getState() != AudioRecord.STATE_INITIALIZED) {
                // An uninitialised recorder here is almost always the missing runtime permission;
                // the constructor does not throw for it on every release.
                throw new Refused(Failure.PERMISSION);
            }
            try {
                recorder.startRecording();
            } catch (IllegalStateException error) {
                throw new Refused(Failure.UNAVAILABLE);
            }
            if (recorder.getRecordingState() != AudioRecord.RECORDSTATE_RECORDING) {
                throw new Refused(Failure.UNAVAILABLE);
            }
            ByteArrayOutputStream captured = new ByteArrayOutputStream();
            byte[] chunk = new byte[buffer];
            // Two bytes per sample: the byte budget is the time budget.
            int limit = WavAudio.SAMPLE_RATE * 2 / 1000 * MAX_MILLIS;
            while (!stopped.get() && captured.size() < limit) {
                // 录音缓冲仍按系统最小值开，只是每次读得少一些。
                int requested = VoiceCapturePolicy.readLength(limit, captured.size(),
                    Math.min(chunk.length, LEVEL_CHUNK_BYTES));
                if (requested == 0) break;
                int read = recorder.read(chunk, 0, requested);
                if (read < 0) throw new Refused(Failure.UNAVAILABLE);
                if (read > 0) levels.accept(VoiceAudioLevel.fromPcm16le(chunk, read));
                captured.write(chunk, 0, read);
            }
            capped = captured.size() >= limit;
            return captured.toByteArray();
        } finally {
            VoicePcmRecorder.stopIfRecording(recorder);
            recorder.release();
        }
    }

    private String upload(String endpoint, String token, String contentType, byte[] body,
                          boolean chat) throws Refused {
        HttpURLConnection opened = null;
        boolean writingAudio = false;
        try {
            opened = (HttpURLConnection) new URL(endpoint).openConnection();
            connection = opened;
            if (cancelled.get()) throw new Refused(Failure.CANCELLED);
            // The bearer token belongs to this configured origin. Never let HttpURLConnection
            // replay it after a redirect to another host or protocol.
            HttpConnectionPolicy.rejectRedirects(opened);
            HttpConnectionPolicy.setTimeouts(opened, CONNECT_TIMEOUT_MILLIS,
                HttpAsrPolicy.readTimeoutMillis(body.length));
            opened.setRequestMethod("POST");
            opened.setDoOutput(true);
            opened.setFixedLengthStreamingMode(body.length);
            opened.setRequestProperty("Authorization", "Bearer " + token);
            opened.setRequestProperty("Content-Type", contentType);
            opened.setRequestProperty("Accept", "application/json");
            try (OutputStream out = opened.getOutputStream()) {
                writingAudio = true;
                out.write(body);
            }
            writingAudio = false;
            if (cancelled.get()) throw new Refused(Failure.CANCELLED);
            int status = opened.getResponseCode();
            if (!HttpConnectionPolicy.isSuccessful(status)) {
                throw new Refused(VoiceFailurePolicy.status(status));
            }
            String text;
            try (InputStream input = opened.getInputStream()) {
                String response = TextPolicy.utf8(
                    HttpBodyPolicy.readRequired(input, MAX_RESPONSE_BYTES));
                if (!responseAllowed(response)) throw new Refused(Failure.EMPTY);
                text = chat ? chatText(response) : text(response);
            }
            if (text.isEmpty()) throw new Refused(Failure.EMPTY);
            return text;
        } catch (SocketTimeoutException error) {
            throw new Refused(cancelled.get() ? Failure.CANCELLED : Failure.TIMEOUT);
        } catch (IOException error) {
            if (cancelled.get()) throw new Refused(Failure.CANCELLED);
            // 服务可能在收完音频前就拒绝请求。写入失败时，Android 可能拿不到状态码。
            throw new Refused(writingAudio ? Failure.UPLOAD_INTERRUPTED : Failure.NETWORK);
        } finally {
            if (connection == opened) connection = null;
            if (opened != null) opened.disconnect();
        }
    }

    /** chat_audio 的回答：`choices[0].message.content`。 */
    private static String chatText(String response) {
        try {
            JSONArray choices = new JSONObject(response).optJSONArray("choices");
            JSONObject choice = choices == null ? null : choices.optJSONObject(0);
            JSONObject message = choice == null ? null : choice.optJSONObject("message");
            return message == null ? ""
                : TextPolicy.trimmed(HttpAsrPolicy.strictText(message.opt("content")));
        } catch (JSONException error) {
            return "";
        }
    }

    /** 明确失败或未完成的 JSON 回复不能作为转写正文。 */
    private static boolean responseAllowed(String response) {
        return HttpAsrResponsePolicy.responseAllowed(response);
    }

    /** The one field these APIs agree on. Anything else in the response is ignored. */
    private static String text(String response) {
        try {
            return TextPolicy.trimmed(HttpAsrPolicy.strictText(new JSONObject(response).opt("text")));
        } catch (JSONException error) {
            return "";
        }
    }

}
