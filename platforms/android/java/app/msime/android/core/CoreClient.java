package app.msime.android.core;

import android.net.Credentials;
import android.net.LocalSocket;
import android.net.LocalSocketAddress;
import android.os.Process;
import app.msime.android.TextPolicy;
import java.io.Closeable;
import java.io.EOFException;
import java.io.IOException;
import java.io.InputStream;
import java.io.OutputStream;
import java.nio.ByteBuffer;
import java.nio.ByteOrder;
import java.util.HashMap;
import java.util.Map;
import java.util.concurrent.ArrayBlockingQueue;
import java.util.concurrent.TimeUnit;

/** Android 端的 core-ipc/v1 客户端，主进程和 {@code :ime} 共用这一份实现。 */
public final class CoreClient implements Closeable {
    public static final int ABI = 3;
    public static final int DISPATCH = 1;
    public static final int MAX_FRAME_BYTES = 1 << 20;
    public static final int MAX_PENDING_CALLS = 64;
    public static final int MAX_EVENTS = 64;
    public static final long DEFAULT_TIMEOUT_MILLIS = 30_000L;
    private static final long MAX_U53 = (1L << 53) - 1;

    /** 一条已完成握手的本地 socket。测试用内存流，产品用 {@link LocalSocketChannel}。 */
    interface Channel extends Closeable {
        InputStream input() throws IOException;

        OutputStream output() throws IOException;
    }

    /** 服务端主动推送的事件。data 保留为 JSON 文本，调用方自行按方法契约解析。 */
    public record Event(String type, String data) {}

    /** 对端发送了不符合 core-ipc/v1 的内容。 */
    public static final class ProtocolException extends IOException {
        private static final long serialVersionUID = 1L;

        ProtocolException(String message) {
            super(message);
        }
    }

    /** 本地通道繁忙，调用方可以稍后重试。 */
    public static final class BusyException extends IOException {
        private static final long serialVersionUID = 1L;

        BusyException(String message) {
            super(message);
        }
    }

    private static final class Waiter {
        private final Object monitor = new Object();
        private String value;
        private IOException failure;
        private boolean done;

        private void resolve(String result) {
            synchronized (monitor) {
                if (done) return;
                value = result;
                done = true;
                monitor.notifyAll();
            }
        }

        private void reject(IOException error) {
            synchronized (monitor) {
                if (done) return;
                failure = error;
                done = true;
                monitor.notifyAll();
            }
        }

        private String await(long timeoutMillis) throws IOException, InterruptedException {
            synchronized (monitor) {
                if (!done) {
                    if (timeoutMillis < 0) {
                        while (!done) monitor.wait();
                    } else {
                        long deadline = System.nanoTime() + TimeUnit.MILLISECONDS.toNanos(timeoutMillis);
                        long remaining;
                        while (!done && (remaining = deadline - System.nanoTime()) > 0) {
                            long millis = TimeUnit.NANOSECONDS.toMillis(remaining);
                            int nanos = (int) (remaining - TimeUnit.MILLISECONDS.toNanos(millis));
                            monitor.wait(millis, nanos);
                        }
                    }
                }
                if (!done) throw new IOException("core ipc: call timed out");
                if (failure != null) throw failure;
                return value;
            }
        }
    }

    private record Outgoing(long id, byte[] body) {}

    private final Channel channel;
    private final Object stateLock = new Object();
    private final Map<Long, Waiter> pending = new HashMap<>();
    private final ArrayBlockingQueue<Outgoing> outgoing = new ArrayBlockingQueue<>(MAX_PENDING_CALLS);
    private final ArrayBlockingQueue<Event> events = new ArrayBlockingQueue<>(MAX_EVENTS);
    private final Thread readerThread;
    private final Thread writerThread;
    private long nextId;
    private IOException failure;
    private boolean closed;

    private CoreClient(Channel channel) throws IOException {
        this.channel = channel;
        readerThread = new Thread(this::readLoop, "msime-core-reader");
        writerThread = new Thread(this::writeLoop, "msime-core-writer");
        readerThread.setDaemon(true);
        writerThread.setDaemon(true);
        readerThread.start();
        writerThread.start();
        try {
            String describe = call("dispatch.describe", null, DEFAULT_TIMEOUT_MILLIS);
            verifyDescription(describe);
        } catch (IOException | RuntimeException error) {
            closeWith(error instanceof IOException ? (IOException) error
                : new ProtocolException("core ipc: invalid dispatch description"));
            throw error instanceof IOException
                ? (IOException) error
                : new ProtocolException("core ipc: invalid dispatch description");
        }
    }

    /** 连接 Android abstract namespace socket，并核对服务端 UID。 */
    public static CoreClient connect(String socketName) throws IOException {
        if (socketName == null || socketName.isEmpty() || !TextPolicy.validUnicode(socketName)) {
            throw new ProtocolException("core ipc: invalid socket name");
        }
        LocalSocket socket = new LocalSocket();
        try {
            socket.connect(new LocalSocketAddress(socketName, LocalSocketAddress.Namespace.ABSTRACT));
            Credentials peer = socket.getPeerCredentials();
            if (peer == null || peer.getUid() != Process.myUid()) {
                throw new ProtocolException("core ipc: socket peer is not the current user");
            }
            return new CoreClient(new LocalSocketChannel(socket));
        } catch (IOException | RuntimeException error) {
            closeQuietly(socket);
            throw error;
        }
    }

    /** 只供同包测试使用，避免 JVM 冒烟依赖 Android socket 实现。 */
    static CoreClient openForTest(InputStream input, OutputStream output) throws IOException {
        if (input == null || output == null) throw new IllegalArgumentException("null core ipc stream");
        return new CoreClient(new StreamChannel(input, output));
    }

    /** 调用一个方法，返回 wire v1 envelope 的 JSON 文本。params 缺省时发送 JSON null。 */
    public String call(String method, String params) throws IOException {
        return call(method, params, DEFAULT_TIMEOUT_MILLIS);
    }

    /** timeoutMillis 为负数时一直等待，0 表示不等待并立即超时。 */
    public String call(String method, String params, long timeoutMillis) throws IOException {
        Waiter waiter;
        long id;
        synchronized (stateLock) {
            ensureOpen();
            if (pending.size() >= MAX_PENDING_CALLS) throw new BusyException("core ipc: too many pending calls");
            if (nextId >= MAX_U53) throw new ProtocolException("core ipc: request id exhausted");
            id = ++nextId;
            waiter = new Waiter();
            pending.put(id, waiter);
            byte[] body;
            try {
                body = encodeRequest(id, method, params);
            } catch (IOException error) {
                pending.remove(id);
                throw error;
            }
            if (!outgoing.offer(new Outgoing(id, body))) {
                pending.remove(id);
                throw new BusyException("core ipc: request queue is full");
            }
        }
        try {
            return waiter.await(timeoutMillis);
        } catch (InterruptedException interrupted) {
            synchronized (stateLock) {
                pending.remove(id);
            }
            Thread.currentThread().interrupt();
            throw new IOException("core ipc: call interrupted", interrupted);
        } catch (IOException timeoutOrFailure) {
            synchronized (stateLock) {
                pending.remove(id);
            }
            throw timeoutOrFailure;
        }
    }

    /** 等待一个推送事件，超时返回 null。连接关闭或协议失败时抛出 IOException。 */
    public Event awaitEvent(long timeoutMillis) throws IOException, InterruptedException {
        long deadline = timeoutMillis < 0 ? Long.MAX_VALUE
            : System.nanoTime() + TimeUnit.MILLISECONDS.toNanos(timeoutMillis);
        while (true) {
            synchronized (stateLock) {
                if (failure != null) throw failure;
                if (closed) throw new IOException("core ipc: connection closed");
            }
            long waitMillis = timeoutMillis < 0 ? 100L
                : Math.min(100L, Math.max(0L, TimeUnit.NANOSECONDS.toMillis(deadline - System.nanoTime())));
            Event event = events.poll(waitMillis, TimeUnit.MILLISECONDS);
            if (event != null) return event;
            if (timeoutMillis >= 0 && System.nanoTime() >= deadline) return null;
        }
    }

    @Override
    public void close() {
        closeWith(new IOException("core ipc: connection closed"));
    }

    private void writeLoop() {
        try {
            while (true) {
                Outgoing request = outgoing.take();
                synchronized (stateLock) {
                    if (closed) return;
                }
                writeFrame(channel.output(), request.body());
            }
        } catch (InterruptedException interrupted) {
            Thread.currentThread().interrupt();
        } catch (IOException error) {
            closeWith(error);
        }
    }

    private void readLoop() {
        try {
            while (true) {
                byte[] frame = readFrame(channel.input());
                dispatch(frame);
            }
        } catch (IOException error) {
            closeWith(error);
        }
    }

    private void dispatch(byte[] frame) throws IOException {
        CoreJson.ObjectValue root = strictObject(frame);
        Map<String, String> fields = root.fields;
        if (fields.containsKey("id")) {
            if (!fields.keySet().equals(java.util.Set.of("id", "envelope"))) {
                throw new ProtocolException("core ipc: invalid response fields");
            }
            Long id = CoreJson.strictLong(fields.get("id"));
            if (id == null || id <= 0 || id > MAX_U53) throw new ProtocolException("core ipc: invalid response id");
            CoreJson.ObjectValue envelope = CoreJson.object(fields.get("envelope"), false);
            validateEnvelope(envelope);
            synchronized (stateLock) {
                if (id > nextId) throw new ProtocolException("core ipc: response id was not issued");
                Waiter waiter = pending.remove(id);
                if (waiter != null) waiter.resolve(fields.get("envelope"));
            }
            return;
        }
        if (!fields.keySet().equals(java.util.Set.of("event", "data"))) {
            throw new ProtocolException("core ipc: invalid push fields");
        }
        String event = CoreJson.strictString(fields.get("event"));
        if (event.isEmpty()) throw new ProtocolException("core ipc: invalid event name");
        Event value = new Event(event, fields.get("data"));
        if (!events.offer(value)) throw new ProtocolException("core ipc: event queue is full");
    }

    private void closeWith(IOException error) {
        Map<Long, Waiter> waiters;
        synchronized (stateLock) {
            if (closed) return;
            closed = true;
            failure = error;
            waiters = new HashMap<>(pending);
            pending.clear();
        }
        for (Waiter waiter : waiters.values()) waiter.reject(error);
        closeQuietly(channel);
        readerThread.interrupt();
        writerThread.interrupt();
    }

    private void ensureOpen() throws IOException {
        if (failure != null) throw failure;
        if (closed) throw new IOException("core ipc: connection closed");
    }

    private static byte[] encodeRequest(long id, String method, String params) throws IOException {
        if (method == null || method.isEmpty() || !TextPolicy.validUnicode(method)) {
            throw new ProtocolException("core ipc: invalid method");
        }
        String body = params == null ? "null" : params;
        validateJson(body);
        byte[] methodBytes;
        try {
            methodBytes = TextPolicy.utf8StrictBytes(method);
        } catch (Exception malformed) {
            throw new ProtocolException("core ipc: invalid method UTF-8");
        }
        String request = "{\"id\":" + id + ",\"method\":" + CoreJson.quote(method)
            + ",\"params\":" + body + "}";
        byte[] encoded;
        try {
            encoded = TextPolicy.utf8StrictBytes(request);
        } catch (Exception malformed) {
            throw new ProtocolException("core ipc: invalid request UTF-8");
        }
        if (methodBytes.length == 0 || encoded.length > MAX_FRAME_BYTES) {
            throw new ProtocolException("core ipc: request exceeds 1 MiB");
        }
        return encoded;
    }

    private static byte[] readFrame(InputStream input) throws IOException {
        byte[] header = readFully(input, 4);
        int length = (header[0] & 0xff) | ((header[1] & 0xff) << 8)
            | ((header[2] & 0xff) << 16) | ((header[3] & 0xff) << 24);
        if (length <= 0) throw new ProtocolException("core ipc: invalid frame length");
        if (length > MAX_FRAME_BYTES) throw new ProtocolException("core ipc: frame exceeds 1 MiB");
        byte[] body = readFully(input, length);
        try {
            TextPolicy.utf8Strict(body);
        } catch (Exception malformed) {
            throw new ProtocolException("core ipc: frame is not UTF-8");
        }
        validateJson(new String(body, java.nio.charset.StandardCharsets.UTF_8));
        return body;
    }

    private static void writeFrame(OutputStream output, byte[] body) throws IOException {
        if (body.length == 0 || body.length > MAX_FRAME_BYTES) throw new ProtocolException("core ipc: invalid frame");
        byte[] header = ByteBuffer.allocate(4).order(ByteOrder.LITTLE_ENDIAN).putInt(body.length).array();
        output.write(header);
        output.write(body);
        output.flush();
    }

    private static byte[] readFully(InputStream input, int length) throws IOException {
        byte[] result = new byte[length];
        int offset = 0;
        while (offset < length) {
            int count = input.read(result, offset, length - offset);
            if (count < 0) throw new EOFException("core ipc: connection closed");
            if (count == 0) continue;
            offset += count;
        }
        return result;
    }

    private static CoreJson.ObjectValue strictObject(byte[] raw) throws IOException {
        String text;
        try {
            text = TextPolicy.utf8Strict(raw);
        } catch (Exception malformed) {
            throw new ProtocolException("core ipc: invalid UTF-8 JSON");
        }
        return CoreJson.object(text, true);
    }

    private static void validateJson(String text) throws ProtocolException {
        CoreJson.validate(text);
    }

    private static void validateEnvelope(CoreJson.ObjectValue envelope) throws IOException {
        String ok = envelope.fields.get("ok");
        if (ok == null || (!CoreJson.isTrue(ok) && !CoreJson.isFalse(ok))) {
            throw new ProtocolException("core ipc: envelope ok is not boolean");
        }
        String error = envelope.fields.get("error");
        if (CoreJson.isFalse(ok) && error != null && !"null".equals(error)) CoreJson.strictString(error);
    }

    private static void closeQuietly(Closeable closeable) {
        try {
            closeable.close();
        } catch (IOException ignored) {
            // 连接已经失败时，关闭本地资源的错误没有可交付的调用方。
        }
    }

    private static void verifyDescription(String envelopeText) throws IOException {
        CoreJson.ObjectValue envelope = CoreJson.object(envelopeText, false);
        if (!CoreJson.isTrue(envelope.fields.get("ok"))) throw new ProtocolException("core ipc: describe failed");
        CoreJson.ObjectValue value = CoreJson.object(envelope.fields.get("value"), false);
        Integer abi = CoreJson.strictInteger(value.fields.get("abi"));
        Integer dispatch = CoreJson.strictInteger(value.fields.get("dispatch"));
        if (abi == null || dispatch == null || abi != ABI || dispatch != DISPATCH) {
            throw new ProtocolException("core ipc: incompatible dispatch versions");
        }
    }

    private static final class StreamChannel implements Channel {
        private final InputStream input;
        private final OutputStream output;

        StreamChannel(InputStream input, OutputStream output) {
            this.input = input;
            this.output = output;
        }

        @Override public InputStream input() { return input; }
        @Override public OutputStream output() { return output; }
        @Override public void close() throws IOException {
            try {
                input.close();
            } finally {
                output.close();
            }
        }
    }

    private static final class LocalSocketChannel implements Channel {
        private final LocalSocket socket;

        LocalSocketChannel(LocalSocket socket) {
            this.socket = socket;
        }

        @Override public InputStream input() throws IOException { return socket.getInputStream(); }
        @Override public OutputStream output() throws IOException { return socket.getOutputStream(); }
        @Override public void close() throws IOException { socket.close(); }
    }
}
