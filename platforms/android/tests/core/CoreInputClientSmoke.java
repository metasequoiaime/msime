package app.msime.android.core;

import java.io.ByteArrayOutputStream;
import java.io.IOException;
import java.io.PipedInputStream;
import java.io.PipedOutputStream;
import java.nio.ByteBuffer;
import java.nio.ByteOrder;
import java.nio.charset.StandardCharsets;

public final class CoreInputClientSmoke {
    public static void main(String[] args) throws Exception {
        ByteArrayOutputStream serverOutput = new ByteArrayOutputStream();
        ByteArrayOutputStream clientOutput = new ByteArrayOutputStream();
        PipedInputStream input = new PipedInputStream();
        PipedOutputStream server = new PipedOutputStream(input);
        writeFrame(server, response(1, "{\"ok\":true,\"value\":{\"abi\":3,\"dispatch\":1}}"));
        Thread delayed = new Thread(() -> {
            try {
                Thread.sleep(50);
                writeFrame(server, response(2, "{\"ok\":true,\"value\":{\"session\":7}}"));
            } catch (Exception ignored) {
            }
        });
        delayed.start();
        CoreInputClient client = CoreInputClient.openForTest(input, clientOutput);
        long session = client.open("{\"api_version\":1}", null);
        check(session == 7, "session id");
        client.close();
        delayed.join(1000);
        check(clientOutput.size() > 0, "requests were written");
        System.out.println("CoreInputClient smoke passed");
    }

    private static Frame response(long id, String envelope) {
        return new Frame(("{\"id\":" + id + ",\"envelope\":" + envelope + "}").getBytes(StandardCharsets.UTF_8));
    }

    private static void check(boolean condition, String message) {
        if (!condition) throw new AssertionError(message);
    }

    private static void writeFrame(PipedOutputStream output, Frame frame) throws IOException {
        output.write(ByteBuffer.allocate(4).order(ByteOrder.LITTLE_ENDIAN).putInt(frame.body.length).array());
        output.write(frame.body);
        output.flush();
    }

    private record Frame(byte[] body) {}
}
