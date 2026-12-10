package app.msime.android;

import android.content.Context;
import app.msime.android.core.CoreClientCalls;
import org.json.JSONException;
import org.json.JSONObject;

/** Resolves one app theme palette through the native host's strict JSON envelope. */
public final class AppThemeResolver {
    private AppThemeResolver() {}

    /** Returns the resolved palette, or null when the native host is unavailable or rejects it. */
    public static JSONObject resolve(String theme, int month, boolean dark) {
        try {
            JSONObject root = new JSONObject(NativeClient.resolveAppTheme(theme, month, dark));
            return JsonPolicy.objectValue(root);
        } catch (JSONException | RuntimeException | LinkageError error) {
            return null;
        }
    }

    public static JSONObject resolve(Context context, String theme, int month, boolean dark) {
        try {
            String raw = CoreClientCalls.resolveAppTheme(context, theme, month, dark);
            if (!CoreClientCalls.isEnvelope(raw)) raw = NativeClient.resolveAppTheme(theme, month, dark);
            return JsonPolicy.objectValue(new JSONObject(raw));
        } catch (java.io.IOException | JSONException | RuntimeException | LinkageError error) {
            return resolve(theme, month, dark);
        }
    }
}
