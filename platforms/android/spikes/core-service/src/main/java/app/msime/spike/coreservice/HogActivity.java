package app.msime.spike.coreservice;

import android.app.Activity;
import android.app.ActivityManager;
import android.os.Bundle;
import android.os.Process;
import android.os.SystemClock;
import org.json.JSONObject;

/** One memory-pressure cycle for the kill-rate runs: a foreground app that fills native memory with incompressible data (libspike_ime.so's nativeFill) until ActivityManager's availMem falls under target_mb or cap_mb is reached, holds it for hold_s seconds, then ends its own process so all of it comes back at once. */
public final class HogActivity extends Activity {
    static {
        System.loadLibrary("spike_ime");
    }

    private static native long nativeFill(long length, long seed);

    @Override
    protected void onCreate(Bundle state) {
        super.onCreate(state);
        int targetMb = getIntent().getIntExtra("target_mb", 100);
        int capMb = getIntent().getIntExtra("cap_mb", 1800);
        int stepMb = getIntent().getIntExtra("step_mb", 8);
        int holdSeconds = getIntent().getIntExtra("hold_s", 20);
        new Thread(() -> run(targetMb, capMb, stepMb, holdSeconds), "hog").start();
    }

    private void run(int targetMb, int capMb, int stepMb, int holdSeconds) {
        ActivityManager manager = getSystemService(ActivityManager.class);
        ActivityManager.MemoryInfo info = new ActivityManager.MemoryInfo();
        manager.getMemoryInfo(info);
        JSONObject begin = Spike.event("hog_begin");
        Spike.put(begin, "avail_mb", info.availMem >> 20);
        Spike.put(begin, "threshold_mb", info.threshold >> 20);
        Spike.put(begin, "total_mb", info.totalMem >> 20);
        Spike.put(begin, "target_mb", targetMb);
        Spike.log(begin);
        long seed = 0x9E3779B97F4A7C15L ^ SystemClock.elapsedRealtimeNanos();
        int allocatedMb = 0;
        long began = SystemClock.elapsedRealtime();
        while (allocatedMb < capMb) {
            manager.getMemoryInfo(info);
            if ((info.availMem >> 20) < targetMb) {
                break;
            }
            seed = seed * 6364136223846793005L + 1442695040888963407L;
            if (nativeFill((long) stepMb << 20, seed) == 0) {
                break;
            }
            allocatedMb += stepMb;
        }
        manager.getMemoryInfo(info);
        JSONObject held = Spike.event("hog_hold");
        Spike.put(held, "allocated_mb", allocatedMb);
        Spike.put(held, "avail_mb", info.availMem >> 20);
        Spike.put(held, "low_memory", info.lowMemory);
        Spike.put(held, "ramp_ms", SystemClock.elapsedRealtime() - began);
        Spike.log(held);
        SystemClock.sleep(holdSeconds * 1000L);
        manager.getMemoryInfo(info);
        JSONObject end = Spike.event("hog_end");
        Spike.put(end, "allocated_mb", allocatedMb);
        Spike.put(end, "avail_mb", info.availMem >> 20);
        Spike.log(end);
        Process.killProcess(Process.myPid());
    }
}
