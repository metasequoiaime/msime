package app.msime.android.core;

import android.content.ComponentName;
import android.content.Context;
import android.content.Intent;
import android.content.ServiceConnection;
import android.os.IBinder;
import android.util.Log;
import java.util.concurrent.ExecutorService;
import java.util.concurrent.Executors;
import java.util.concurrent.RejectedExecutionException;

/** 键盘进程绑定 :core，并在绑定完成后验证一次共享 CoreClient 握手。 */
public final class CoreBinding implements AutoCloseable {
    private static final String TAG = "MSIMECore";
    private final Context context;
    private final ExecutorService handshake = Executors.newSingleThreadExecutor(runnable -> {
        Thread thread = new Thread(runnable, "msime-core-handshake");
        thread.setDaemon(true);
        return thread;
    });
    private boolean bound;

    private final ServiceConnection connection = new ServiceConnection() {
        @Override public void onServiceConnected(ComponentName name, IBinder service) {
            try {
                handshake.execute(() -> {
                    try (CoreClient client = CoreClient.connect(CoreSocketName.forPackage(context.getPackageName()))) {
                        // connect 已经完成 dispatch.describe 握手，零等待检查只验证连接仍可用。
                        client.awaitEvent(0);
                    } catch (Exception error) {
                        Log.w(TAG, "Go Core handshake failed", error);
                    }
                });
            } catch (RejectedExecutionException ignored) {
                // 服务销毁后晚到的连接回调不再启动新的握手。
            }
        }

        @Override public void onServiceDisconnected(ComponentName name) {
            Log.i(TAG, "Go Core disconnected");
        }
    };

    public CoreBinding(Context context) {
        this.context = context.getApplicationContext();
    }

    /** 绑定失败只记录日志，输入法仍可走现有的进程内 Engine 路径。 */
    public void start() {
        if (bound) return;
        bound = context.bindService(new Intent(context, CoreService.class), connection, Context.BIND_AUTO_CREATE);
        if (!bound) Log.w(TAG, "unable to bind Go Core service");
    }

    @Override public void close() {
        if (bound) {
            context.unbindService(connection);
            bound = false;
        }
        handshake.shutdownNow();
    }
}
