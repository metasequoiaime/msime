package app.msime.android;

import android.content.Context;
import app.msime.android.core.CoreClientCalls;
import org.json.JSONException;
import org.json.JSONObject;

/** Resolves one app theme palette through the native host's strict JSON envelope. */
public final class AppThemeResolver {
    private AppThemeResolver() {}

    /** Go Core 不可用或拒绝请求时返回 null。 */
    public static JSONObject resolve(Context context, String theme, int month, boolean dark) {
        try {
            String raw = CoreClientCalls.resolveAppTheme(context, theme, month, dark);
            if (!CoreClientCalls.isEnvelope(raw)) return null;
            return JsonPolicy.objectValue(new JSONObject(raw));
        } catch (java.io.IOException | JSONException | RuntimeException | LinkageError error) {
            return null;
        }
    }
}
