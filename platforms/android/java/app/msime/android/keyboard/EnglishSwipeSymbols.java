package app.msime.android;

import java.util.HashMap;
import java.util.Map;
import org.json.JSONObject;

/** 只记英文 26 键改过的角标。缺键沿用原表，空串让这个键的滑动不输出。 */
public final class EnglishSwipeSymbols {
    public static final String PREFERENCE = "touch_english_swipe_symbols";
    private EnglishSwipeSymbols() {}

    public static boolean valid(String value) {
        if (value == null || value.isEmpty()) return value != null;
        int codePoint = value.codePointAt(0);
        return Character.charCount(codePoint) == value.length()
            && !(codePoint >= 0xd800 && codePoint <= 0xdfff)
            && !TextPolicy.isSpace(codePoint) && !TextPolicy.isControl(codePoint)
            && !EnglishLetterHoldPolicy.PINYIN_KEYBOARD.equals(value);
    }

    public static Map<String, String> read(JSONObject preferences) {
        JSONObject values = preferences == null ? null : preferences.optJSONObject(PREFERENCE);
        if (values == null) return Map.of();
        Map<String, String> result = new HashMap<>();
        for (char key = 'a'; key <= 'z'; key++) {
            String letter = String.valueOf(key);
            if (values.opt(letter) instanceof String value && valid(value)) result.put(letter, value);
        }
        return MapPolicy.copyOrEmpty(result);
    }
}
