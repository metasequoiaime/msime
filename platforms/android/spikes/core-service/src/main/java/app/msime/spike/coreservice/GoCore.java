package app.msime.spike.coreservice;

import android.content.Context;
import java.io.File;
import java.nio.charset.StandardCharsets;
import org.json.JSONObject;

/** libmsime_core.so, the Go c-shared library. Loaded in :core by CoreService, or in :ime by InProcessImeService. */
final class GoCore {
    static {
        System.loadLibrary("msime_core");
    }

    private GoCore() {}

    private static native byte[] nativeStart(byte[] request);
    private static native byte[] nativeCall(byte[] request);

    /** Opens the engine, prepares the runtime and, when socket is not null, listens on it. */
    static JSONObject start(Context context, String socket) {
        JSONObject request = new JSONObject();
        Spike.put(request, "library", new File(context.getApplicationInfo().nativeLibraryDir, "libmsime_core.so").getAbsolutePath());
        Spike.put(request, "resources", Spike.resources(context).getAbsolutePath());
        Spike.put(request, "user_data", Spike.userData(context).getAbsolutePath());
        Spike.put(request, "cache", Spike.cache(context).getAbsolutePath());
        Spike.put(request, "content_id", Spike.CONTENT_ID);
        Spike.put(request, "socket", socket == null ? "" : socket);
        Spike.userData(context).mkdirs();
        Spike.cache(context).mkdirs();
        return call(true, request);
    }

    static JSONObject ping(long id) {
        JSONObject request = new JSONObject();
        Spike.put(request, "id", id);
        Spike.put(request, "method", "ping");
        return call(false, request);
    }

    private static JSONObject call(boolean start, JSONObject request) {
        byte[] bytes = request.toString().getBytes(StandardCharsets.UTF_8);
        byte[] reply = start ? nativeStart(bytes) : nativeCall(bytes);
        JSONObject result = Spike.parse(new String(reply, StandardCharsets.UTF_8));
        if (!result.optBoolean("ok")) {
            throw new IllegalStateException(result.optString("error"));
        }
        return result;
    }
}
