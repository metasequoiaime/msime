package app.msime.android.core;

import android.app.Service;
import android.content.Intent;
import android.os.Binder;
import android.os.IBinder;
import android.util.Log;
import java.io.File;

/** Android :core 的 Service 外壳，绑定期间持有 Go Core 和 abstract socket。 */
public final class CoreService extends Service {
    private static final String TAG = "MSIMECore";
    private final Binder binder = new Binder();

    @Override
    public void onCreate() {
        super.onCreate();
        String socket = CoreSocketName.forPackage(getPackageName());
        try {
            String engine = new File(getApplicationInfo().nativeLibraryDir, "libmsime_engine.so").getAbsolutePath();
            if (!new File(engine).isFile()) engine = "";
            GoCore.start(socket, engine);
        } catch (RuntimeException error) {
            Log.e(TAG, "failed to start Go Core", error);
            stopSelf();
        }
    }

    @Override
    public IBinder onBind(Intent intent) {
        return binder;
    }

    @Override
    public void onDestroy() {
        try {
            GoCore.stop();
        } catch (RuntimeException error) {
            Log.w(TAG, "failed to stop Go Core", error);
        }
        super.onDestroy();
    }
}
