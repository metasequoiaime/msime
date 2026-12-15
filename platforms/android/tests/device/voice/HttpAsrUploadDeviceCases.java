package app.msime.android.test;

import app.msime.android.HttpAsrPolicy;
import app.msime.android.HttpAsrRecognizer;
import app.msime.android.WavAudio;
import java.io.InputStream;
import java.io.OutputStream;
import java.lang.reflect.InvocationTargetException;
import java.lang.reflect.Method;
import java.net.InetAddress;
import java.net.InetSocketAddress;
import java.net.ServerSocket;
import java.net.Socket;
import java.nio.charset.StandardCharsets;
import java.util.Arrays;
import java.util.concurrent.FutureTask;
import java.util.concurrent.TimeUnit;

/** 验证 Android HTTP 实现怎样报告整句录音上传前后的服务回应。 */
public final class HttpAsrUploadDeviceCases {
    private static final String TRANSCRIPT = "synthetic transcript";

    private HttpAsrUploadDeviceCases() {}

    public static void run() throws Exception {
        Method upload = HttpAsrRecognizer.class.getDeclaredMethod("upload",
            String.class, String.class, String.class, byte[].class, boolean.class);
        upload.setAccessible(true);
        byte[] shortBody = body(5);
        byte[] longBody = body(55);
        String reply = "{\"text\":\"" + TRANSCRIPT + "\"}";
        check(upload, shortBody, false, "200 OK", reply, TRANSCRIPT);
        check(upload, longBody, false, "200 OK", reply, TRANSCRIPT);
        check(upload, longBody, false, "200 OK", "", HttpAsrRecognizer.Failure.EMPTY);
        check(upload, longBody, false, "413 Content Too Large", "", HttpAsrRecognizer.Failure.LIMIT);
        check(upload, longBody, false, "408 Request Timeout", "", HttpAsrRecognizer.Failure.SERVICE_TIMEOUT);
        check(upload, longBody, true, "413 Content Too Large", "",
            HttpAsrRecognizer.Failure.UPLOAD_INTERRUPTED, HttpAsrRecognizer.Failure.LIMIT);
        check(upload, longBody, true, "408 Request Timeout", "",
            HttpAsrRecognizer.Failure.UPLOAD_INTERRUPTED, HttpAsrRecognizer.Failure.SERVICE_TIMEOUT);
        check(upload, longBody, false, "", "", HttpAsrRecognizer.Failure.NETWORK);
    }

    private static byte[] body(int seconds) {
        byte[] pcm = new byte[seconds * WavAudio.SAMPLE_RATE * 2];
        byte[] wav = WavAudio.wrap(pcm, pcm.length, WavAudio.SAMPLE_RATE);
        return HttpAsrPolicy.multipartBody("msime", "synthetic", "en", wav);
    }

    private static void check(Method upload, byte[] body, boolean early, String status, String reply,
            Object... expected) throws Exception {
        try (ServerSocket server = new ServerSocket()) {
            // 小接收缓冲确保服务拒绝长请求时客户端仍在写音频。
            server.setReceiveBufferSize(4096);
            server.bind(new InetSocketAddress(InetAddress.getByName("127.0.0.1"), 0));
            server.setSoTimeout(5000);
            int port = server.getLocalPort();
            FutureTask<Void> response = new FutureTask<>(() -> {
                respond(server, body.length, early, status, reply);
                return null;
            });
            new Thread(response, "msime-test-asr-upload").start();
            Object actual;
            try {
                actual = upload.invoke(new HttpAsrRecognizer(),
                    "http://127.0.0.1:" + port + "/asr", "synthetic-placeholder",
                    HttpAsrPolicy.contentType("multipart", "msime"), body, false);
            } catch (InvocationTargetException error) {
                if (!(error.getCause() instanceof HttpAsrRecognizer.Refused refused)) throw error;
                actual = refused.failure();
            }
            response.get(5, TimeUnit.SECONDS);
            if (!Arrays.asList(expected).contains(actual)) {
                throw new AssertionError("语音上传结局不同，预期 " + Arrays.toString(expected));
            }
        }
    }

    private static void respond(ServerSocket listener, int size, boolean early, String status, String reply)
            throws Exception {
        try (Socket socket = listener.accept()) {
            listener.close();
            respondOnSocket(socket, size, early, status, reply);
        }
    }

    private static void respondOnSocket(Socket socket, int size, boolean early, String status, String reply)
            throws Exception {
        socket.setSoTimeout(5000);
        InputStream in = socket.getInputStream();
        int tail = 0;
        do {
            int value = in.read();
            if (value == -1) throw new AssertionError("请求头未传完");
            tail = (tail << 8) | value;
        } while (tail != 0x0d0a0d0a);
        if (!early) {
            byte[] chunk = new byte[8192];
            while (size > 0) {
                int count = in.read(chunk, 0, Math.min(size, chunk.length));
                if (count == -1) throw new AssertionError("音频未传完");
                size -= count;
            }
        }
        if (!status.isEmpty()) {
            byte[] content = reply.getBytes(StandardCharsets.UTF_8);
            OutputStream out = socket.getOutputStream();
            out.write(("HTTP/1.1 " + status + "\r\nContent-Type: application/json\r\nContent-Length: "
                + content.length + "\r\nConnection: close\r\n\r\n").getBytes(StandardCharsets.US_ASCII));
            out.write(content);
            out.flush();
            if (early) socket.shutdownOutput();
        }
    }
}
