package app.msime.android.core;

import java.io.ByteArrayInputStream;
import java.io.ByteArrayOutputStream;
import java.io.EOFException;
import java.io.IOException;
import java.io.InputStream;
import java.io.OutputStream;
import java.nio.ByteBuffer;
import java.nio.ByteOrder;
import java.nio.charset.StandardCharsets;

/** core-ipc/v1 的帧、握手、复用和推送边界。服务端只使用合成响应。 */
public final class CoreClientSmoke {
    public static void main(String[] args) throws Exception {
        roundTripAndEvent();
        rejectsIncompatibleDescription();
        rejectsDuplicateResponseFields();
        rejectsOversizedFrame();
        System.out.println("Android CoreClient IPC smoke passed");
    }

    private static void roundTripAndEvent() throws Exception {
        Duplex duplex = new Duplex();
        Thread server = new Thread(() -> {
            try {
                require("{\"id\":1,\"method\":\"dispatch.describe\",\"params\":null}".equals(read(duplex.serverInput())));
                write(duplex.serverOutput(), "{\"id\":1,\"envelope\":{\"ok\":true,\"value\":{\"abi\":3,\"dispatch\":1}}}");
                require("{\"id\":2,\"method\":\"echo\",\"params\":{\"text\":\"树\"}}".equals(read(duplex.serverInput())));
                write(duplex.serverOutput(), "{\"event\":\"config.changed\",\"data\":{\"generation\":7}}");
                write(duplex.serverOutput(), "{\"id\":2,\"envelope\":{\"ok\":true,\"value\":{\"accepted\":true}}}");
            } catch (Exception error) {
                throw new AssertionError(error);
            }
        }, "core-client-smoke-server");
        server.start();
        CoreClient client = CoreClient.openForTest(duplex.clientInput(), duplex.clientOutput());
        try {
            check(client.call("echo", "{\"text\":\"树\"}", 2_000).contains("\"accepted\":true"),
                "echo response was not returned");
            CoreClient.Event event = client.awaitEvent(2_000);
            check(event != null && "config.changed".equals(event.type())
                    && event.data().contains("\"generation\":7"), "event was not delivered");
        } finally {
            client.close();
            server.join(2_000);
        }
        check(!server.isAlive(), "fake core did not stop");
    }

    private static void rejectsIncompatibleDescription() throws Exception {
        Duplex duplex = new Duplex();
        Thread server = new Thread(() -> {
            try {
                read(duplex.serverInput());
                write(duplex.serverOutput(), "{\"id\":1,\"envelope\":{\"ok\":true,\"value\":{\"abi\":2,\"dispatch\":1}}}");
            } catch (Exception error) {
                throw new AssertionError(error);
            }
        });
        server.start();
        try {
            CoreClient.openForTest(duplex.clientInput(), duplex.clientOutput());
            throw new AssertionError("incompatible dispatch was accepted");
        } catch (CoreClient.ProtocolException expected) {
            // 预期拒绝
        }
        server.join(2_000);
    }

    private static void rejectsDuplicateResponseFields() throws Exception {
        Duplex duplex = new Duplex();
        Thread server = new Thread(() -> {
            try {
                read(duplex.serverInput());
                write(duplex.serverOutput(), "{\"id\":1,\"id\":1,\"envelope\":{\"ok\":true,\"value\":{\"abi\":3,\"dispatch\":1}}}");
            } catch (Exception error) {
                throw new AssertionError(error);
            }
        });
        server.start();
        try {
            CoreClient.openForTest(duplex.clientInput(), duplex.clientOutput());
            throw new AssertionError("duplicate response field was accepted");
        } catch (CoreClient.ProtocolException expected) {
            // 预期拒绝
        }
        server.join(2_000);
    }

    private static void rejectsOversizedFrame() throws Exception {
        byte[] oversized = new byte[CoreClient.MAX_FRAME_BYTES + 1];
        ByteArrayOutputStream bytes = new ByteArrayOutputStream();
        bytes.write(ByteBuffer.allocate(4).order(ByteOrder.LITTLE_ENDIAN).putInt(oversized.length).array());
        bytes.write(oversized);
        try {
            CoreClient.openForTest(new ByteArrayInputStream(bytes.toByteArray()), new ByteArrayOutputStream());
            throw new AssertionError("oversized frame was accepted");
        } catch (CoreClient.ProtocolException expected) {
            // 预期拒绝
        }
    }

    private static String read(InputStream input) throws IOException {
        byte[] header = input.readNBytes(4);
        if (header.length != 4) throw new EOFException("short frame header");
        int length = ByteBuffer.wrap(header).order(ByteOrder.LITTLE_ENDIAN).getInt();
        byte[] body = input.readNBytes(length);
        if (body.length != length) throw new EOFException("short frame body");
        return new String(body, StandardCharsets.UTF_8);
    }

    private static void write(OutputStream output, String value) throws IOException {
        byte[] body = value.getBytes(StandardCharsets.UTF_8);
        output.write(ByteBuffer.allocate(4).order(ByteOrder.LITTLE_ENDIAN).putInt(body.length).array());
        output.write(body);
        output.flush();
    }

    private static void require(boolean condition) {
        if (!condition) throw new AssertionError("fake core received an unexpected request");
    }

    private static void check(boolean condition, String message) {
        if (!condition) throw new AssertionError(message);
    }

    private static final class Duplex {
        private final QueueInput clientInput = new QueueInput();
        private final QueueOutput serverOutput = new QueueOutput(clientInput);
        private final QueueInput serverInput = new QueueInput();
        private final QueueOutput clientOutput = new QueueOutput(serverInput);

        InputStream clientInput() { return clientInput; }
        OutputStream clientOutput() { return clientOutput; }
        InputStream serverInput() { return serverInput; }
        OutputStream serverOutput() { return serverOutput; }
    }

    private static final class QueueInput extends InputStream {
        private static final byte[] END = new byte[0];
        private final java.util.concurrent.BlockingQueue<byte[]> chunks = new java.util.concurrent.LinkedBlockingQueue<>();
        private byte[] current;
        private int offset;

        @Override public int read() throws IOException {
            byte[] one = new byte[1];
            return read(one, 0, 1) < 0 ? -1 : one[0] & 0xff;
        }

        @Override public int read(byte[] bytes, int start, int length) throws IOException {
            if (length == 0) return 0;
            while (current == null || offset == current.length) {
                try {
                    current = chunks.take();
                } catch (InterruptedException interrupted) {
                    Thread.currentThread().interrupt();
                    throw new IOException("queue input interrupted", interrupted);
                }
                offset = 0;
                if (current == END) return -1;
            }
            int count = Math.min(length, current.length - offset);
            System.arraycopy(current, offset, bytes, start, count);
            offset += count;
            return count;
        }

        void add(byte[] bytes) { chunks.add(bytes); }
        void end() { chunks.add(END); }
    }

    private static final class QueueOutput extends OutputStream {
        private final QueueInput target;

        QueueOutput(QueueInput target) { this.target = target; }

        @Override public void write(int value) { target.add(new byte[] {(byte) value}); }

        @Override public void write(byte[] bytes, int start, int length) {
            target.add(java.util.Arrays.copyOfRange(bytes, start, start + length));
        }

        @Override public void close() { target.end(); }
    }
}
