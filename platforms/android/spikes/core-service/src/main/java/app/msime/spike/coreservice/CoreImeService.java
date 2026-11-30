package app.msime.spike.coreservice;

import android.content.ComponentName;
import android.content.Context;
import android.content.Intent;
import android.content.ServiceConnection;
import android.net.Credentials;
import android.net.LocalSocket;
import android.net.LocalSocketAddress;
import android.os.Handler;
import android.os.HandlerThread;
import android.os.IBinder;
import android.os.Process;
import android.os.SystemClock;
import java.io.BufferedReader;
import java.io.File;
import java.io.IOException;
import java.io.InputStreamReader;
import java.io.OutputStream;
import java.nio.charset.StandardCharsets;
import org.json.JSONObject;

/** Variant core: Go runs in :core. onCreate binds CoreService with BIND_AUTO_CREATE; a client thread talks to it over the abstract LocalSocket and measures how long :core takes to answer again after it dies. By default the IME waits for the system to restart the service, which ActivityManager delays (1 s, then 4x for each death within a minute of a restart). When files/rebind-on-disconnect exists, onServiceDisconnected unbinds and binds again at once, so the service has no binding while it is pending restart and the new binding starts it immediately. */
public final class CoreImeService extends SpikeImeBase {
    private HandlerThread clientThread;
    private Handler client;
    private LocalSocket socket;
    private BufferedReader reader;
    private OutputStream writer;
    private long nextId;
    private long bindRequested;
    // elapsedRealtime of the last onServiceDisconnected, 0 while connected; touched only on the client thread.
    private long disconnectedAt;
    private boolean firstConnection = true;
    private boolean rebindOnDisconnect;

    private final ServiceConnection connection = new ServiceConnection() {
        @Override
        public void onServiceConnected(ComponentName name, IBinder service) {
            long connected = SystemClock.elapsedRealtime();
            client.post(() -> connect(connected));
        }

        @Override
        public void onServiceDisconnected(ComponentName name) {
            long disconnected = SystemClock.elapsedRealtime();
            client.post(() -> {
                disconnectedAt = disconnected;
                closeSocket();
                Spike.log(Spike.put(Spike.event("core_disconnected"), "rebind", rebindOnDisconnect));
            });
            if (rebindOnDisconnect) {
                unbindService(this);
                bind();
            }
        }

        @Override
        public void onBindingDied(ComponentName name) {
            Spike.log(Spike.event("core_binding_died"));
            unbindService(this);
            bind();
        }
    };

    @Override
    String variant() {
        return "core";
    }

    @Override
    public void onCreate() {
        super.onCreate();
        clientThread = new HandlerThread("core-client");
        clientThread.start();
        client = new Handler(clientThread.getLooper());
        rebindOnDisconnect = new File(getFilesDir(), "rebind-on-disconnect").exists();
        bind();
    }

    private void bind() {
        bindRequested = SystemClock.elapsedRealtime();
        if (!bindService(new Intent(this, CoreService.class), connection, Context.BIND_AUTO_CREATE)) {
            throw new IllegalStateException("bindService refused CoreService");
        }
    }

    /** Client thread: retries the socket until Go listens, then pings once. */
    private void connect(long connected) {
        long began = SystemClock.elapsedRealtime();
        int attempts = 0;
        while (socket == null) {
            attempts++;
            LocalSocket candidate = new LocalSocket();
            try {
                candidate.connect(new LocalSocketAddress(Spike.SOCKET, LocalSocketAddress.Namespace.ABSTRACT));
                Credentials peer = candidate.getPeerCredentials();
                if (peer.getUid() != Process.myUid()) {
                    candidate.close();
                    throw new IllegalStateException("socket peer uid " + peer.getUid());
                }
                socket = candidate;
                reader = new BufferedReader(new InputStreamReader(candidate.getInputStream(), StandardCharsets.UTF_8));
                writer = candidate.getOutputStream();
            } catch (IOException notListening) {
                closeQuietly(candidate);
                if (SystemClock.elapsedRealtime() - began > 60_000) {
                    Spike.log(Spike.put(Spike.event("core_connect_timeout"), "attempts", attempts));
                    return;
                }
                SystemClock.sleep(5);
            }
        }
        JSONObject reply = ping();
        long answered = SystemClock.elapsedRealtime();
        JSONObject event = Spike.event(firstConnection ? "core_ready" : "core_reconnected");
        Spike.put(event, "connect_attempts", attempts);
        Spike.put(event, "service_connected_to_first_reply_ms", answered - connected);
        if (firstConnection) {
            Spike.put(event, "bind_to_first_reply_ms", answered - bindRequested);
        } else {
            Spike.put(event, "disconnect_to_service_connected_ms", connected - disconnectedAt);
            Spike.put(event, "disconnect_to_first_reply_ms", answered - disconnectedAt);
        }
        Spike.put(event, "reply", reply);
        Spike.log(event);
        firstConnection = false;
        disconnectedAt = 0;
    }

    private JSONObject ping() {
        long id = ++nextId;
        long began = System.nanoTime();
        try {
            writer.write(("{\"id\":" + id + ",\"method\":\"ping\"}\n").getBytes(StandardCharsets.UTF_8));
            writer.flush();
            String line = reader.readLine();
            if (line == null) {
                throw new IOException("core closed the socket");
            }
            JSONObject reply = Spike.parse(line);
            Spike.put(reply, "rtt_us", (System.nanoTime() - began) / 1000);
            return reply;
        } catch (IOException error) {
            closeSocket();
            return Spike.put(Spike.put(new JSONObject(), "ok", false), "error", error.toString());
        }
    }

    @Override
    void onCommitted() {
        client.post(() -> {
            if (socket == null) {
                Spike.log(Spike.event("core_ping_skipped"));
                return;
            }
            JSONObject reply = ping();
            if (reply.optLong("pings") % 50 == 0 || !reply.optBoolean("ok")) {
                Spike.log(Spike.put(Spike.event("core_ping"), "reply", reply));
            }
        });
    }

    @Override
    void onShown() {
        onCommitted();
    }

    private void closeSocket() {
        if (socket != null) {
            closeQuietly(socket);
            socket = null;
            reader = null;
            writer = null;
        }
    }

    private static void closeQuietly(LocalSocket candidate) {
        try {
            candidate.close();
        } catch (IOException ignored) {
            // Closing a socket that never connected or whose peer died has nothing left to report.
        }
    }

    @Override
    public void onDestroy() {
        unbindService(connection);
        client.post(this::closeSocket);
        clientThread.quitSafely();
        super.onDestroy();
    }
}
