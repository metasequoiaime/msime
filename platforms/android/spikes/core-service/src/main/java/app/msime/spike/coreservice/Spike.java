package app.msime.spike.coreservice;

import android.content.Context;
import android.os.Process;
import android.os.SystemClock;
import android.util.Log;
import java.io.File;
import org.json.JSONException;
import org.json.JSONObject;

/** Shared constants and the one log line format the host-side scripts parse: tag CoreSpike, a JSON object with event, t (elapsedRealtime ms), pid and process. */
final class Spike {
    static final String TAG = "CoreSpike";
    static final String SOCKET = "app.msime.spike.coreservice.core";
    static final String CONTENT_ID = "spike-v1";

    private Spike() {}

    static JSONObject event(String name) {
        JSONObject event = new JSONObject();
        put(event, "event", name);
        put(event, "t", SystemClock.elapsedRealtime());
        put(event, "pid", Process.myPid());
        return event;
    }

    static JSONObject put(JSONObject object, String key, Object value) {
        try {
            object.put(key, value);
        } catch (JSONException error) {
            throw new IllegalArgumentException(key, error);
        }
        return object;
    }

    static JSONObject parse(String json) {
        try {
            return new JSONObject(json);
        } catch (JSONException error) {
            throw new IllegalStateException("not JSON: " + json, error);
        }
    }

    static void log(JSONObject event) {
        Log.i(TAG, event.toString());
    }

    static File resources(Context context) {
        return new File(context.getFilesDir(), "resources");
    }

    static File userData(Context context) {
        return new File(context.getFilesDir(), "user");
    }

    static File cache(Context context) {
        return new File(context.getCacheDir(), "engine");
    }
}
