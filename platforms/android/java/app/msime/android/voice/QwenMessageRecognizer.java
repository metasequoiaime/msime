package app.msime.android;

import android.media.AudioRecord;
import java.io.ByteArrayOutputStream;
import java.io.IOException;
import java.io.InputStream;
import java.io.OutputStream;
import java.net.SocketTimeoutException;
import java.nio.charset.StandardCharsets;
import java.security.SecureRandom;
import java.util.Arrays;
import java.util.Base64;
import java.util.TreeMap;
import java.util.UUID;
import java.util.concurrent.CountDownLatch;
import java.util.concurrent.TimeUnit;
import java.util.concurrent.atomic.AtomicBoolean;
import javax.net.ssl.HttpsURLConnection;
import javax.net.ssl.SSLParameters;
import javax.net.ssl.SSLPeerUnverifiedException;
import javax.net.ssl.SSLSocket;
import javax.net.ssl.SSLSocketFactory;
import org.json.JSONException;
import org.json.JSONObject;

/**
 * 阿里云百炼 qwen-audio-3.1-asr-flash-message 的流式识别：WebSocket 文本帧发指令和收事件，
 * 二进制帧发 16 kHz 单声道 16 位 PCM。只处理这一种协议，其他服务仍走各自的识别器。
 *
 * <p>会话流程与官方文档一致：连接并带上 {@code Authorization: Bearer <API Key>} 握手 →
 * 文本帧发 {@code run-task} → 收到 {@code task-started} 后开始采集并发送音频 →
 * 停止时发 {@code finish-task} → 持续读 {@code result-generated}（{@code sentence_end=true}
 * 的句子是最终结果）直到 {@code task-finished}，失败时读 {@code task-failed}。
 */
public final class QwenMessageRecognizer {
    private static final int CONNECT_TIMEOUT_MILLIS = 10_000;
    /** 发出 finish-task 之后等最终结果的时限，也是握手回应的读超时。 */
    private static final int READ_TIMEOUT_MILLIS = 30_000;
    /** 等 task-started 的时限。 */
    private static final int START_TIMEOUT_MILLIS = 15_000;
    public static final int MAX_MILLIS = DoubaoRecognizer.MAX_MILLIS;
    /** 约 100 ms 的 16 kHz 单声道 PCM。 */
    private static final int CHUNK_BYTES = 3200;
    private static final int MAX_INBOUND_FRAME_BYTES = 1_048_576 + 10;
    private static final int MAX_MESSAGE_BYTES = 8 * 1024 * 1024;
    private static final long RETAIN_LIMIT_BYTES =
        (long) WavAudio.SAMPLE_RATE * 2 * VoiceContributionApi.MAX_DURATION_MILLIS / 1000;

    public interface Listener {
        void onUpdate(String text, boolean finalResult);
    }

    private final AtomicBoolean stopped = new AtomicBoolean();
    private final AtomicBoolean cancelled = new AtomicBoolean();
    private final SecureRandom random = new SecureRandom();
    private volatile java.net.Socket transport;
    private volatile boolean capped;
    private volatile HttpAsrRecognizer.Failure interruption;
    private volatile ByteArrayOutputStream retained;
    private volatile java.util.function.Consumer<Float> levels = level -> { };

    /** 一次 recognize 对应一个实例：下面的会话状态只在同一次识别里使用。 */
    private final CountDownLatch started = new CountDownLatch(1);
    private final CountDownLatch done = new CountDownLatch(1);
    private final Object lock = new Object();
    private final TreeMap<Integer, String> finals = new TreeMap<>();
    private final TreeMap<Integer, String> partials = new TreeMap<>();
    private volatile Throwable crash;
    private String transcript;
    private HttpAsrRecognizer.Failure failure;

    public void retainAudio(boolean value) {
        retained = value ? new ByteArrayOutputStream(WavAudio.SAMPLE_RATE * 2 * 4) : null;
    }

    public byte[] retainedAudio() {
        ByteArrayOutputStream value = retained;
        retained = null;
        if (value == null) return null;
        synchronized (value) {
            return value.toByteArray();
        }
    }

    public void levels(java.util.function.Consumer<Float> sink) {
        levels = sink == null ? level -> { } : sink;
    }

    public boolean capped() {
        return capped;
    }

    public HttpAsrRecognizer.Failure interruption() {
        return interruption;
    }

    public void stop() {
        stopped.set(true);
    }

    public void cancel() {
        cancelled.set(true);
        stopped.set(true);
        closeTransport();
    }

    private void closeTransport() {
        java.net.Socket active = transport;
        if (active != null) {
            try {
                active.close();
            } catch (IOException | RuntimeException ignored) {
                // 阻塞的读写反正都会失败，这正是要的结果。
            }
        }
    }

    /**
     * 跑一次流式识别，返回识别出的文字；没有文字时抛出 {@link HttpAsrRecognizer.Refused}。
     * 识别到一半断开时已经识别出的文字照样返回，原因经 {@link #interruption()} 取。
     * 阻塞，不能在主线程调用。
     */
    public String recognize(String endpoint, String[] headers, boolean itn, boolean punctuation,
                            boolean ddc, String boostingTableId, Listener listener)
            throws HttpAsrRecognizer.Refused {
        capped = false;
        interruption = null;
        Endpoint descriptor = Endpoint.parse(endpoint);
        if (descriptor == null) throw new HttpAsrRecognizer.Refused(HttpAsrRecognizer.Failure.SERVICE);
        String taskId = UUID.randomUUID().toString();
        byte[] runTask = runTask(taskId).getBytes(StandardCharsets.UTF_8);
        byte[] finishTask = finishTask(taskId).getBytes(StandardCharsets.UTF_8);
        AudioRecord recorder = null;
        SSLSocket socket = null;
        try {
            socket = connect(descriptor, headers);
            if (cancelled.get()) throw new HttpAsrRecognizer.Refused(HttpAsrRecognizer.Failure.CANCELLED);
            socket.setSoTimeout(0);
            OutputStream out = socket.getOutputStream();
            sendFrame(out, WebSocketFrames.OPCODE_TEXT, runTask);
            final InputStream in = socket.getInputStream();
            final OutputStream output = out;
            Thread reader = new Thread(() -> receive(in, output, listener), "msime-qwen-reader");
            reader.setDaemon(true);
            reader.start();
            await(started, START_TIMEOUT_MILLIS);
            if (cancelled.get()) {
                throw new HttpAsrRecognizer.Refused(HttpAsrRecognizer.Failure.CANCELLED);
            }
            if (done.getCount() == 0) {
                return transcript(outcome(false));
            }
            if (started.getCount() != 0) {
                finish(HttpAsrRecognizer.Failure.TIMEOUT);
                return transcript(outcome(false));
            }
            recorder = record();
            long limit = (long) WavAudio.SAMPLE_RATE * 2 * MAX_MILLIS / 1000;
            HttpAsrRecognizer.Failure sending = sendAudio(out, recorder, limit);
            if (sending == null && done.getCount() != 0) {
                try {
                    sendFrame(out, WebSocketFrames.OPCODE_TEXT, finishTask);
                } catch (IOException error) {
                    finish(cancelled.get() ? HttpAsrRecognizer.Failure.CANCELLED
                        : HttpAsrRecognizer.Failure.NETWORK);
                }
                await(done, READ_TIMEOUT_MILLIS);
                if (done.getCount() != 0) finish(HttpAsrRecognizer.Failure.TIMEOUT);
            }
            Throwable error = crash;
            if (error instanceof RuntimeException runtime) throw runtime;
            if (error instanceof LinkageError linkage) throw linkage;
            return transcript(outcome(capped));
        } catch (SocketTimeoutException error) {
            throw new HttpAsrRecognizer.Refused(cancelled.get()
                ? HttpAsrRecognizer.Failure.CANCELLED : HttpAsrRecognizer.Failure.TIMEOUT);
        } catch (IOException error) {
            throw new HttpAsrRecognizer.Refused(cancelled.get()
                ? HttpAsrRecognizer.Failure.CANCELLED : HttpAsrRecognizer.Failure.NETWORK);
        } finally {
            if (recorder != null) {
                VoicePcmRecorder.stopIfRecording(recorder);
                recorder.release();
            }
            transport = null;
            if (socket != null) {
                try {
                    socket.close();
                } catch (IOException ignored) {
                    // 会话已经结束。
                }
            }
        }
    }

    private String transcript(Outcome outcome) throws HttpAsrRecognizer.Refused {
        capped = outcome.capped();
        if (outcome.failure() == HttpAsrRecognizer.Failure.CANCELLED) {
            throw new HttpAsrRecognizer.Refused(HttpAsrRecognizer.Failure.CANCELLED);
        }
        String text = outcome.text();
        if (text == null || text.isEmpty()) {
            throw new HttpAsrRecognizer.Refused(outcome.failure() == null
                ? HttpAsrRecognizer.Failure.EMPTY : outcome.failure());
        }
        interruption = outcome.failure();
        return text;
    }

    /** 采集并发送音频，直到用户停下（stopped）或到了上限；返回非 null 表示会话已经失败。 */
    private HttpAsrRecognizer.Failure sendAudio(OutputStream out, AudioRecord recorder, long limit) {
        byte[] chunk = new byte[CHUNK_BYTES];
        long sent = 0;
        while (true) {
            if (cancelled.get()) return HttpAsrRecognizer.Failure.CANCELLED;
            if (done.getCount() == 0) return null;
            boolean stopping = stopped.get();
            boolean full = sent >= limit;
            if (stopping || full) {
                capped = full && !stopping;
                VoicePcmRecorder.stopIfRecording(recorder);
                return null;
            }
            int requested = VoiceCapturePolicy.readLength(limit, sent, chunk.length);
            if (requested <= 0) {
                capped = true;
                VoicePcmRecorder.stopIfRecording(recorder);
                return null;
            }
            int read = recorder.read(chunk, 0, requested);
            if (read < 0) {
                finish(HttpAsrRecognizer.Failure.UNAVAILABLE);
                return HttpAsrRecognizer.Failure.UNAVAILABLE;
            }
            if (read == 0) continue;
            sent += read;
            levels.accept(VoiceAudioLevel.fromPcm16le(chunk, read));
            retain(chunk, read);
            try {
                sendFrame(out, WebSocketFrames.OPCODE_BINARY, Arrays.copyOf(chunk, read));
            } catch (IOException error) {
                finish(cancelled.get() ? HttpAsrRecognizer.Failure.CANCELLED
                    : HttpAsrRecognizer.Failure.NETWORK);
                return cancelled.get() ? HttpAsrRecognizer.Failure.CANCELLED
                    : HttpAsrRecognizer.Failure.NETWORK;
            }
        }
    }

    /** 读线程：一直读服务端事件，直到 task-finished、task-failed 或连接断开。 */
    private void receive(InputStream in, OutputStream out, Listener listener) {
        byte[] inbound = new byte[MAX_INBOUND_FRAME_BYTES];
        int pending = 0;
        ByteArrayOutputStream fragmented = null;
        try {
            while (true) {
                if (pending == inbound.length) {
                    fail(HttpAsrRecognizer.Failure.SERVICE);
                    return;
                }
                int got = in.read(inbound, pending, inbound.length - pending);
                if (got < 0) {
                    fail(cancelled.get() ? HttpAsrRecognizer.Failure.CANCELLED
                        : HttpAsrRecognizer.Failure.NETWORK);
                    return;
                }
                pending += got;
                WebSocketFrames.Frame decoded;
                while ((decoded = WebSocketFrames.decode(inbound, pending)) != null) {
                    System.arraycopy(inbound, decoded.consumed(), inbound, 0, pending - decoded.consumed());
                    pending -= decoded.consumed();
                    int opcode = decoded.opcode();
                    if (opcode == WebSocketFrames.OPCODE_CLOSE) {
                        fail(VoiceFailurePolicy.closed(WebSocketFrames.closeStatus(decoded.payload())));
                        return;
                    }
                    if (opcode == WebSocketFrames.OPCODE_PING) {
                        try {
                            sendFrame(out, WebSocketFrames.OPCODE_PONG, decoded.payload());
                        } catch (IOException error) {
                            fail(HttpAsrRecognizer.Failure.NETWORK);
                            return;
                        }
                        continue;
                    }
                    if (opcode != WebSocketFrames.OPCODE_TEXT && opcode != WebSocketFrames.OPCODE_CONTINUATION) {
                        continue;
                    }
                    byte[] payload;
                    if (opcode == WebSocketFrames.OPCODE_TEXT) {
                        if (fragmented != null) {
                            fail(HttpAsrRecognizer.Failure.SERVICE);
                            return;
                        }
                        if (decoded.fin()) {
                            payload = decoded.payload();
                        } else {
                            fragmented = new ByteArrayOutputStream(decoded.payload().length);
                            if (!append(fragmented, decoded.payload())) {
                                fail(HttpAsrRecognizer.Failure.SERVICE);
                                return;
                            }
                            continue;
                        }
                    } else {
                        if (fragmented == null || !append(fragmented, decoded.payload())) {
                            fail(HttpAsrRecognizer.Failure.SERVICE);
                            return;
                        }
                        if (!decoded.fin()) continue;
                        payload = fragmented.toByteArray();
                        fragmented = null;
                    }
                    if (!onEvent(new String(payload, StandardCharsets.UTF_8), listener)) return;
                }
            }
        } catch (IOException error) {
            fail(cancelled.get() ? HttpAsrRecognizer.Failure.CANCELLED : HttpAsrRecognizer.Failure.NETWORK);
        } catch (RuntimeException | LinkageError error) {
            crash = error;
            fail(HttpAsrRecognizer.Failure.SERVICE);
        }
    }

    /** 处理一条服务端事件；返回 false 表示会话已经结束或失败。 */
    private boolean onEvent(String json, Listener listener) {
        try {
            JSONObject message = new JSONObject(json);
            JSONObject header = message.optJSONObject("header");
            if (header == null) return false;
            String event = JsonPolicy.strictStringOrEmpty(header.opt("event"));
            switch (event) {
                case "task-started" -> {
                    started.countDown();
                    return true;
                }
                case "task-failed" -> {
                    fail(HttpAsrRecognizer.Failure.SERVICE);
                    return false;
                }
                case "task-finished" -> {
                    complete();
                    return false;
                }
                case "result-generated" -> {
                    JSONObject payload = message.optJSONObject("payload");
                    JSONObject output = payload == null ? null : payload.optJSONObject("output");
                    JSONObject sentence = output == null ? null : output.optJSONObject("sentence");
                    if (sentence == null) return true;
                    if (JsonPolicy.strictTrue(sentence.opt("heartbeat"))) return true;
                    String text = JsonPolicy.strictStringOrEmpty(sentence.opt("text"));
                    Integer id = JsonPolicy.strictInteger(sentence.opt("sentence_id"));
                    Boolean end = JsonPolicy.strictBoolean(sentence.opt("sentence_end"));
                    if (id == null || end == null) return true;
                    String display;
                    synchronized (lock) {
                        if (end) {
                            partials.remove(id);
                            finals.put(id, text);
                        } else {
                            partials.put(id, text);
                        }
                        display = combinedLocked();
                        transcript = display;
                    }
                    if (!display.isEmpty() && listener != null) listener.onUpdate(display, false);
                    return true;
                }
                default -> {
                    return true;
                }
            }
        } catch (JSONException error) {
            return false;
        }
    }

    private String combinedLocked() {
        StringBuilder joined = new StringBuilder();
        for (String value : finals.values()) joined.append(value);
        for (Integer id : partials.keySet()) {
            if (!finals.containsKey(id)) joined.append(partials.get(id));
        }
        return joined.toString();
    }

    private void complete() {
        synchronized (lock) {
            transcript = combinedLocked();
        }
        finish(null);
    }

    private static boolean append(ByteArrayOutputStream message, byte[] payload) {
        if (payload.length > MAX_MESSAGE_BYTES - message.size()) return false;
        message.write(payload, 0, payload.length);
        return true;
    }

    private void finish(HttpAsrRecognizer.Failure reason) {
        synchronized (lock) {
            if (done.getCount() == 0) return;
            failure = reason;
            done.countDown();
        }
        started.countDown();
    }

    private void fail(HttpAsrRecognizer.Failure reason) {
        finish(reason);
        closeTransport();
    }

    private boolean await(CountDownLatch latch, long millis) {
        try {
            return latch.await(millis, TimeUnit.MILLISECONDS);
        } catch (InterruptedException error) {
            Thread.currentThread().interrupt();
            finish(HttpAsrRecognizer.Failure.CANCELLED);
            return latch.getCount() == 0;
        }
    }

    record Outcome(String text, HttpAsrRecognizer.Failure failure, boolean capped) {}

    private Outcome outcome(boolean capped) {
        if (cancelled.get()) return new Outcome(null, HttpAsrRecognizer.Failure.CANCELLED, false);
        synchronized (lock) {
            HttpAsrRecognizer.Failure reason = failure;
            if (reason == null && (transcript == null || transcript.isEmpty())) {
                reason = HttpAsrRecognizer.Failure.EMPTY;
            }
            return new Outcome(transcript, reason, capped);
        }
    }

    private void retain(byte[] chunk, int length) {
        ByteArrayOutputStream keep = retained;
        if (keep == null) return;
        synchronized (keep) {
            if (keep.size() + (long) length > RETAIN_LIMIT_BYTES) {
                retained = null;
                return;
            }
            keep.write(chunk, 0, length);
        }
    }

    private static String runTask(String taskId) {
        try {
            JSONObject header = new JSONObject();
            header.put("action", "run-task");
            header.put("task_id", taskId);
            header.put("streaming", "duplex");
            JSONObject parameters = new JSONObject();
            parameters.put("format", "pcm");
            parameters.put("sample_rate", 16000);
            parameters.put("intermediate_result_enabled", true);
            parameters.put("vad_model", "near_meeting_16k");
            JSONObject payload = new JSONObject();
            payload.put("task_group", "audio");
            payload.put("task", "asr");
            payload.put("function", "recognition");
            payload.put("model", QwenAsrPolicy.MODEL);
            payload.put("parameters", parameters);
            payload.put("input", new JSONObject());
            JSONObject root = new JSONObject();
            root.put("header", header);
            root.put("payload", payload);
            return root.toString();
        } catch (JSONException error) {
            throw new IllegalStateException(error);
        }
    }

    private static String finishTask(String taskId) {
        try {
            JSONObject header = new JSONObject();
            header.put("action", "finish-task");
            header.put("task_id", taskId);
            header.put("streaming", "duplex");
            JSONObject payload = new JSONObject();
            payload.put("input", new JSONObject());
            JSONObject root = new JSONObject();
            root.put("header", header);
            root.put("payload", payload);
            return root.toString();
        } catch (JSONException error) {
            throw new IllegalStateException(error);
        }
    }

    private SSLSocket connect(Endpoint endpoint, String[] headers)
            throws IOException, HttpAsrRecognizer.Refused {
        int port = endpoint.port;
        java.net.Socket plain = new java.net.Socket();
        transport = plain;
        SSLSocket socket = null;
        try {
            plain.connect(new java.net.InetSocketAddress(endpoint.socketHost, port), CONNECT_TIMEOUT_MILLIS);
            SSLSocketFactory factory = (SSLSocketFactory) SSLSocketFactory.getDefault();
            socket = (SSLSocket) factory.createSocket(plain, endpoint.socketHost, port, true);
            SSLParameters parameters = socket.getSSLParameters();
            parameters.setEndpointIdentificationAlgorithm("HTTPS");
            socket.setSSLParameters(parameters);
            socket.setSoTimeout(READ_TIMEOUT_MILLIS);
            socket.startHandshake();
            if (!HttpsURLConnection.getDefaultHostnameVerifier()
                    .verify(endpoint.socketHost, socket.getSession())) {
                throw new SSLPeerUnverifiedException("certificate does not match " + endpoint.socketHost);
            }
            String key = Base64.getEncoder().encodeToString(randomBytes(16));
            socket.getOutputStream().write(WebSocketFrames
                .handshakeRequest(endpoint.hostHeader, endpoint.requestTarget, key, headers)
                .getBytes(StandardCharsets.US_ASCII));
            socket.getOutputStream().flush();
            String response = readHandshake(socket.getInputStream());
            if (!WebSocketFrames.handshakeAccepted(response, key)) {
                HttpAsrRecognizer.Failure failure = VoiceFailurePolicy.handshake(response);
                socket.close();
                throw new HttpAsrRecognizer.Refused(failure);
            }
            return socket;
        } catch (IOException | RuntimeException error) {
            try {
                if (socket != null) {
                    socket.close();
                } else {
                    plain.close();
                }
            } catch (IOException ignored) {
                // 已在失败路径，原始错误更值得报告。
            }
            throw error;
        }
    }

    private static String readHandshake(InputStream in) throws IOException {
        StringBuilder head = new StringBuilder(8192);
        int matched = 0;
        while (head.length() < 8192) {
            int value = in.read();
            if (value < 0) break;
            head.append((char) value);
            char expected = "\r\n\r\n".charAt(matched);
            matched = value == expected ? matched + 1 : value == '\r' ? 1 : 0;
            if (matched == 4) break;
        }
        return head.toString();
    }

    private AudioRecord record() throws HttpAsrRecognizer.Refused {
        int minimum = VoicePcmRecorder.minimumBufferBytes();
        if (minimum <= 0) throw new HttpAsrRecognizer.Refused(HttpAsrRecognizer.Failure.UNAVAILABLE);
        AudioRecord recorder;
        try {
            recorder = VoicePcmRecorder.create(BoundsPolicy.atLeast(CHUNK_BYTES * 4, minimum));
        } catch (IllegalArgumentException | SecurityException error) {
            throw new HttpAsrRecognizer.Refused(HttpAsrRecognizer.Failure.PERMISSION);
        }
        if (recorder.getState() != AudioRecord.STATE_INITIALIZED) {
            recorder.release();
            throw new HttpAsrRecognizer.Refused(HttpAsrRecognizer.Failure.PERMISSION);
        }
        try {
            recorder.startRecording();
        } catch (IllegalStateException error) {
            recorder.release();
            throw new HttpAsrRecognizer.Refused(HttpAsrRecognizer.Failure.UNAVAILABLE);
        }
        if (recorder.getRecordingState() != AudioRecord.RECORDSTATE_RECORDING) {
            recorder.release();
            throw new HttpAsrRecognizer.Refused(HttpAsrRecognizer.Failure.UNAVAILABLE);
        }
        return recorder;
    }

    private void sendFrame(OutputStream out, int opcode, byte[] payload) throws IOException {
        byte[] frame = WebSocketFrames.clientFrame(opcode, payload, payload.length, randomBytes(4));
        synchronized (out) {
            out.write(frame);
            out.flush();
        }
    }

    private byte[] randomBytes(int count) {
        byte[] bytes = new byte[count];
        random.nextBytes(bytes);
        return bytes;
    }

    private static final class Endpoint {
        private final String socketHost;
        private final int port;
        private final String hostHeader;
        private final String requestTarget;

        private Endpoint(String socketHost, int port, String hostHeader, String requestTarget) {
            this.socketHost = socketHost;
            this.port = port;
            this.hostHeader = hostHeader;
            this.requestTarget = requestTarget;
        }

        private static Endpoint parse(String endpoint) {
            try {
                String response = NativeClient.voiceWebSocketEndpoint(endpoint);
                if (response == null || response.length() > 32768
                        || TextPolicy.utf8Length(response) > 32768) return null;
                JSONObject root = new JSONObject(response);
                JSONObject value = JsonPolicy.objectValue(root);
                if (value == null) return null;
                String socketHost = JsonPolicy.strictString(value.opt("socket_host"));
                Integer port = JsonPolicy.strictInteger(value.opt("port"));
                String hostHeader = JsonPolicy.strictString(value.opt("host_header"));
                String requestTarget = JsonPolicy.strictString(value.opt("request_target"));
                if (!validField(socketHost, 8192) || port == null || port < 0 || port > 65535
                        || !validField(hostHeader, 8192) || !validField(requestTarget, 8192)
                        || !requestTarget.startsWith("/")) return null;
                return new Endpoint(socketHost, port, hostHeader, requestTarget);
            } catch (JSONException | RuntimeException | LinkageError error) {
                return null;
            }
        }

        private static boolean validField(String value, int maximumBytes) {
            if (value == null || value.isEmpty() || TextPolicy.utf8Length(value) > maximumBytes) return false;
            for (int index = 0; index < value.length(); index++) {
                char unit = value.charAt(index);
                if (unit > 0x7e || unit < 0x21) return false;
            }
            return true;
        }
    }
}
