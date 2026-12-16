package app.msime.android;

import java.util.LinkedHashMap;
import java.util.Map;
import org.json.JSONArray;
import org.json.JSONException;
import org.json.JSONObject;

/**
 * 双拼方案每个字母键的提示表，从 host-api 取（{@link NativeClient#shuangpinKeyHints}，自定义方案是 {@link NativeClient#shuangpinCustomLayout}）。键盘按引擎给出的方案取，设置页的键盘预览按偏好里的方案取；两边经这里取表，所以预览为提示留出的位置与键盘相同。只是取表，要不要画由 {@link ShuangpinKeyHintPolicy} 定。
 */
public final class ShuangpinKeyHintTables {
    private ShuangpinKeyHintTables() {}

    /** 自定义方案（{@code custom}）的表在共享偏好 {@code shuangpin_custom_profile} 里。 */
    public static final String CUSTOM_PROFILE = "custom";

    /**
     * 取表的请求：内置方案就是方案名；自定义方案是带着偏好里那张表的 JSON，表变了请求也变，调用方按请求判断要不要重取。
     *
     * @param preferences 共享偏好（{@code preferences} 那一层），可为 null
     */
    public static String request(String profile, JSONObject preferences) {
        if (!CUSTOM_PROFILE.equals(profile) || preferences == null) return profile;
        try {
            JSONObject request = new JSONObject().put("profile", profile);
            JSONObject table = preferences.optJSONObject("shuangpin_custom_profile");
            if (table != null) request.put("table", table);
            return request.toString();
        } catch (JSONException ignored) {
            return profile;
        }
    }

    /**
     * 按 {@link #request} 取表；方案为空或取不到时是空表。会调原生库，要在加载过原生库的进程里调。
     */
    public static Map<String, String> load(String profile, String request) {
        if (profile.isEmpty()) return Map.of();
        try {
            if (!CUSTOM_PROFILE.equals(profile)) return ShuangpinKeyHintPolicy.decode(NativeClient.shuangpinKeyHints(profile));
            JSONObject response = new JSONObject(NativeClient.shuangpinCustomLayout(request));
            JSONObject value = response.optBoolean("ok", false) ? response.optJSONObject("value") : null;
            if (value == null) return Map.of();
            Map<String, String> hints = new LinkedHashMap<>();
            JSONArray keys = value.optJSONArray("keys");
            if (keys != null) for (int index = 0; index < keys.length(); index++) {
                JSONObject key = keys.optJSONObject(index);
                if (key != null) hints.put(key.optString("key", ""), key.optString("hint", ""));
            }
            return Map.copyOf(hints);
        } catch (JSONException | RuntimeException | LinkageError ignored) {
            // Native/profile failures hide hints rather than guessing another keymap.
            return Map.of();
        }
    }
}
