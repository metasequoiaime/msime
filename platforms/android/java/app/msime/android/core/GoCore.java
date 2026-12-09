package app.msime.android.core;

import java.nio.charset.StandardCharsets;
import org.json.JSONException;
import org.json.JSONObject;

/** :core 进程里的 Go service 启停入口。业务请求经 {@link CoreClient} 走 abstract socket。 */
final class GoCore {
    static {
        System.loadLibrary("msime_core");
    }

    private GoCore() {}

    private static native byte[] nativeStart(byte[] request);
    private static native boolean nativeStop();

    static JSONObject start(String socket, String engine) {
        try {
            JSONObject request = new JSONObject().put("socket", socket);
            if (engine != null && !engine.isEmpty()) request.put("engine", engine);
            return result(nativeStart(request.toString().getBytes(StandardCharsets.UTF_8)));
        } catch (JSONException error) {
            throw new IllegalStateException("invalid Android core start request", error);
        }
    }

    static void stop() {
        if (!nativeStop()) throw new IllegalStateException("Android core stop failed");
    }

    private static JSONObject result(byte[] bytes) {
        try {
            JSONObject result = new JSONObject(new String(bytes, StandardCharsets.UTF_8));
            if (!Boolean.TRUE.equals(result.opt("ok"))) {
                throw new IllegalStateException(result.optString("error", "Android core start failed"));
            }
            return result;
        } catch (JSONException error) {
            throw new IllegalStateException("invalid Android core start response", error);
        }
    }
}
