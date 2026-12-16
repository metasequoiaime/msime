package app.msime.android;

import org.json.JSONException;
import org.json.JSONObject;

public record FloatingKeyboardAppearance(int widthDp, int heightPercent, int transparencyPercent) {
    public static final String KEY = "android_floating_keyboard";
    public static final String WIDTH = "width_dp";
    public static final String HEIGHT = "height_percent";
    public static final String TRANSPARENCY = "transparency_percent";
    public static final FloatingKeyboardAppearance DEFAULT = new FloatingKeyboardAppearance(0, 0, 0);

    public record Range(int min, int max) {
        static Range from(JSONObject options, String key) throws JSONException {
            JSONObject range = options.getJSONObject(key);
            return new Range(range.getInt("minimum"), range.getInt("maximum"));
        }
    }

    public record Controls(Range width, Range height, Range transparency) {
        public static Controls from(JSONObject options) {
            if (options == null) return null;
            try {
                return new Controls(Range.from(options, WIDTH), Range.from(options, HEIGHT),
                    Range.from(options, TRANSPARENCY));
            } catch (JSONException error) {
                return null;
            }
        }
    }

    public static FloatingKeyboardAppearance from(JSONObject preferences) {
        JSONObject value = preferences == null ? null : preferences.optJSONObject(KEY);
        if (value == null) return DEFAULT;
        return new FloatingKeyboardAppearance(NumberPolicy.strictInt(value, WIDTH, 0),
            NumberPolicy.strictInt(value, HEIGHT, 0),
            NumberPolicy.strictInt(value, TRANSPARENCY, 0));
    }

    void writeChanges(JSONObject preferences, FloatingKeyboardAppearance before) throws JSONException {
        JSONObject value = preferences.optJSONObject(KEY);
        if (value == null) {
            value = new JSONObject();
            preferences.put(KEY, value);
        }
        if (widthDp != before.widthDp) value.put(WIDTH, widthDp <= 0 ? JSONObject.NULL : widthDp);
        if (heightPercent != before.heightPercent) value.put(HEIGHT, heightPercent <= 0 ? JSONObject.NULL : heightPercent);
        if (transparencyPercent != before.transparencyPercent) value.put(TRANSPARENCY, transparencyPercent);
    }

    int surfaceWidth(int availableDp) {
        return widthDp > 0 && availableDp > 0 ? Math.min(availableDp, widthDp)
            : FloatingKeyboardPolicy.widthDp(availableDp);
    }

    int heightAdjustment(int current) {
        return heightPercent > 0 ? KeyboardHeightPolicy.heightPercentToAdjustment(heightPercent) : current;
    }

    float alpha() {
        return 1f - transparencyPercent / 100f;
    }
}
