package app.msime.android.home;

import android.widget.LinearLayout;
import androidx.annotation.Nullable;
import app.msime.android.JsonPolicy;
import java.util.function.BiConsumer;
import org.json.JSONException;
import org.json.JSONObject;

/** 26 键全拼的四类纠错开关。 */
final class QuanpinAutocorrectCard {
    private static final String NEIGHBOR = "autocorrect_neighbor";
    private static final String TRANSPOSITION = "autocorrect_transposition";
    private static final String MISSING = "autocorrect_missing";
    private static final String EXTRA = "autocorrect_extra";

    private QuanpinAutocorrectCard() {}

    static void add(LinearLayout section, JSONObject preferences, BiConsumer<String, Boolean> save) {
        JSONObject quanpin = preferences.optJSONObject("quanpin");
        boolean neighbor = enabled(quanpin, NEIGHBOR, true);
        boolean transposition = enabled(quanpin, TRANSPOSITION, true);
        boolean inherited = neighbor || transposition;

        GroupCard card = GroupCard.add(section, "拼音纠错");
        card.toggle("邻键误触", null, neighbor, value -> save.accept(NEIGHBOR, value))
            .help("纠正按到相邻键的情况，例如 kia → jia");
        card.toggle("字母换位", null, transposition, value -> save.accept(TRANSPOSITION, value))
            .help("纠正相邻字母顺序颠倒，例如 agn → ang");
        card.toggle("漏打字母", null, enabled(quanpin, MISSING, inherited), value -> save.accept(MISSING, value))
            .help("补上漏打的字母，包括音节末尾，例如 shng → shang 或 on → ong");
        card.toggle("多打字母", null, enabled(quanpin, EXTRA, inherited), value -> save.accept(EXTRA, value))
            .help("去掉多打的字母，例如 shangg → shang");
    }

    static void save(JSONObject preferences, String key, boolean checked) throws JSONException {
        JSONObject quanpin = KeyboardSheets.child(preferences, "quanpin");
        if (NEIGHBOR.equals(key) || TRANSPOSITION.equals(key)) {
            // 旧文档的漏打、多打可能仍跟随两个旧开关。先保留它们各自当前的有效值，只改用户点的这一项。
            boolean inherited = enabled(quanpin, NEIGHBOR, true) || enabled(quanpin, TRANSPOSITION, true);
            if (quanpin.isNull(MISSING)) quanpin.put(MISSING, inherited);
            if (quanpin.isNull(EXTRA)) quanpin.put(EXTRA, inherited);
        }
        quanpin.put(key, checked);
    }

    private static boolean enabled(@Nullable JSONObject quanpin, String key, boolean fallback) {
        return quanpin == null ? fallback : JsonPolicy.strictBoolean(quanpin.opt(key), fallback);
    }
}
