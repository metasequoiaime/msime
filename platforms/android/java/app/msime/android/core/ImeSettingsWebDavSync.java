package app.msime.android;

import android.content.Context;
import android.os.Handler;
import java.util.concurrent.ExecutorService;
import java.util.concurrent.Executors;

/** 键盘服务只负责启动和停止 Rust 的设置同步线程。 */
final class ImeSettingsWebDavSync {
    private static final long RETRY_MILLIS = 30_000;
    // 同一进程里服务可能重建。把旧实例的停止与新实例的启动排在同一条线程上。
    private static final ExecutorService WORKER = Executors.newSingleThreadExecutor(
        ThreadPolicy.namedDaemonFactory("msime-settings-webdav"));

    private final Context application;
    private final Handler main;
    private final Runnable startAttempt = this::start;
    private boolean stopped;

    ImeSettingsWebDavSync(Context context, Handler main) {
        application = context.getApplicationContext();
        this.main = main;
    }

    void start() {
        if (stopped) return;
        WORKER.execute(() -> {
            try {
                if (SettingsWebDavSync.open(application).startBackground()) return;
            } catch (SettingsWebDavSync.Failure unavailable) {
                // 初次准备尚未落盘时，稍后重新读取系统宿主选项。
            }
            main.post(() -> {
                if (!stopped) main.postDelayed(startAttempt, RETRY_MILLIS);
            });
        });
    }

    void stop() {
        stopped = true;
        main.removeCallbacks(startAttempt);
        WORKER.execute(() -> {
            try {
                NativeClient.stopSettingsSync();
            } catch (RuntimeException | LinkageError unavailable) {
                // 共享库不可用时没有同步线程要停止。
            }
        });
    }
}
