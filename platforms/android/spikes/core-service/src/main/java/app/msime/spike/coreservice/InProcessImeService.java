package app.msime.spike.coreservice;

import android.os.Handler;
import android.os.HandlerThread;
import android.os.SystemClock;
import org.json.JSONObject;

/** Variant in-:ime: the IME process loads libmsime_core.so itself; pings are direct JNI calls into Go on a worker thread. */
public final class InProcessImeService extends SpikeImeBase {
    private HandlerThread goThread;
    private Handler go;
    private volatile boolean goReady;
    private long nextId;

    @Override
    String variant() {
        return "inproc";
    }

    @Override
    public void onCreate() {
        super.onCreate();
        goThread = new HandlerThread("go-core");
        goThread.start();
        go = new Handler(goThread.getLooper());
        long began = SystemClock.elapsedRealtime();
        go.post(() -> {
            JSONObject started = GoCore.start(this, null);
            goReady = true;
            JSONObject event = Spike.event("inproc_go_ready");
            Spike.put(event, "load_and_start_ms", SystemClock.elapsedRealtime() - began);
            Spike.put(event, "go", started);
            Spike.log(event);
        });
    }

    @Override
    void onCommitted() {
        go.post(() -> {
            if (!goReady) {
                return;
            }
            long began = System.nanoTime();
            JSONObject reply = GoCore.ping(++nextId);
            Spike.put(reply, "rtt_us", (System.nanoTime() - began) / 1000);
            if (reply.optLong("pings") % 50 == 0) {
                Spike.log(Spike.put(Spike.event("inproc_ping"), "reply", reply));
            }
        });
    }

    @Override
    void onShown() {
        onCommitted();
    }

    @Override
    public void onDestroy() {
        goThread.quitSafely();
        super.onDestroy();
    }
}
