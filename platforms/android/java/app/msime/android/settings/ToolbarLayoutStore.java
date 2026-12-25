package app.msime.android;

import java.util.Map;
import org.json.JSONException;
import org.json.JSONObject;

public final class ToolbarLayoutStore {
    private static final String TOOLBAR = "touch_toolbar";

    private ToolbarLayoutStore() {}

    public static ToolbarEditPolicy.Layout read(JSONObject preferences, AndroidLocalSettings.Snapshot local) {
        return ToolbarEditPolicy.read(local.text(AndroidLocalSettings.TOOLBAR_ORDER),
            local.choice(AndroidLocalSettings.TOOLBAR_PINNED), local.choice(AndroidLocalSettings.TOOLBAR_SIDE),
            item -> ToolbarEditPolicy.local(item)
                ? local.bool(item.preferenceKey) : shared(preferences, item.preferenceKey));
    }

    public static void apply(JSONObject preferences, Map<String, Boolean> shared) throws JSONException {
        for (Map.Entry<String, Boolean> entry : shared.entrySet()) {
            if (entry.getKey().equals(ToolbarOrderPolicy.VOICE_SHORTCUT_PREFERENCE)) {
                preferences.put(entry.getKey(), (boolean) entry.getValue());
                continue;
            }
            JSONObject toolbar = preferences.optJSONObject(TOOLBAR);
            if (toolbar == null) {
                toolbar = new JSONObject();
                preferences.put(TOOLBAR, toolbar);
            }
            toolbar.put(entry.getKey(), (boolean) entry.getValue());
        }
    }

    public static int sizePercent(AndroidLocalSettings.Snapshot local) {
        return local.has(AndroidLocalSettings.TOOLBAR_SIZE_PERCENT)
            ? local.integer(AndroidLocalSettings.TOOLBAR_SIZE_PERCENT) : ToolbarSizePolicy.DEFAULT_PERCENT;
    }

    private static boolean shared(JSONObject preferences, String key) {
        if (key.equals(ToolbarOrderPolicy.VOICE_SHORTCUT_PREFERENCE)) return preferences.optBoolean(key, false);
        boolean fallback = !key.equals("undo") && !key.equals("redo");
        JSONObject toolbar = preferences.optJSONObject(TOOLBAR);
        return toolbar == null ? fallback : toolbar.optBoolean(key, fallback);
    }
}
