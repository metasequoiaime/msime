package app.msime.spike.coreservice;

import android.app.Service;
import android.content.Intent;
import android.os.Binder;
import android.os.IBinder;
import android.os.SystemClock;
import org.json.JSONObject;

/** The :core process: loads Go, which opens the engine and answers pings on the abstract socket. The binder carries nothing; the binding exists so :core inherits the IME's priority and the system restarts it while the IME is bound. */
public final class CoreService extends Service {
    private final Binder binder = new Binder();

    @Override
    public void onCreate() {
        super.onCreate();
        long created = SystemClock.elapsedRealtime();
        Spike.log(Spike.event("core_create"));
        Thread starter = new Thread(() -> {
            long loading = SystemClock.elapsedRealtime();
            JSONObject started = GoCore.start(this, Spike.SOCKET);
            JSONObject event = Spike.event("core_go_ready");
            Spike.put(event, "since_create_ms", SystemClock.elapsedRealtime() - created);
            Spike.put(event, "load_and_start_ms", SystemClock.elapsedRealtime() - loading);
            Spike.put(event, "go", started);
            Spike.log(event);
        }, "core-start");
        starter.start();
    }

    @Override
    public IBinder onBind(Intent intent) {
        return binder;
    }

    @Override
    public void onTrimMemory(int level) {
        Spike.log(Spike.put(Spike.event("core_trim"), "level", level));
    }

    @Override
    public void onDestroy() {
        Spike.log(Spike.event("core_destroy"));
        super.onDestroy();
    }
}
