package app.msime.android.test;

import android.app.Activity;
import android.content.Intent;
import android.os.Bundle;
import android.os.SystemClock;
import android.view.accessibility.AccessibilityNodeInfo;
import java.io.File;
import java.nio.charset.StandardCharsets;
import java.nio.file.Files;
import java.util.function.Predicate;
import org.json.JSONArray;
import org.json.JSONObject;

/** 点真实原生开关，核对 JNI 保存后的共享文档与重开的页面。 */
final class QuanpinAutocorrectDeviceChecks {
    private static final String NEIGHBOR = "autocorrect_neighbor";
    private static final String TRANSPOSITION = "autocorrect_transposition";
    private static final String MISSING = "autocorrect_missing";
    private static final String EXTRA = "autocorrect_extra";

    private final DeviceSmoke test;
    private Activity activity;

    QuanpinAutocorrectDeviceChecks(DeviceSmoke test) { this.test = test; }

    void run() throws Exception {
        File file = test.sharedPreferencesFile();
        byte[] original = file.exists() ? Files.readAllBytes(file.toPath()) : null;
        try {
            test.stage = "旧全拼偏好缺少两个新字段";
            selectScheme("quanpin", "quanpin");
            test.putSharedPreference("quanpin", new JSONObject().put(NEIGHBOR, true).put(TRANSPOSITION, true));
            open();
            expect("邻键误触", true);
            expect("字母换位", true);
            expect("漏打字母", true);
            expect("多打字母", true);

            test.stage = "关闭旧项保留两个继承项";
            test.tap(control("邻键误触"));
            awaitStored(file, false, true, true, true);
            test.tap(control("字母换位"));
            awaitStored(file, false, false, true, true);
            expect("漏打字母", true);
            expect("多打字母", true);

            test.stage = "独立切换漏打和多打";
            test.tap(control("多打字母"));
            awaitStored(file, false, false, true, false);
            test.tap(control("漏打字母"));
            awaitStored(file, false, false, false, false);
            test.tap(control("多打字母"));
            awaitStored(file, false, false, false, true);

            test.stage = "重开全拼页面读回";
            close();
            open();
            expect("邻键误触", false);
            expect("字母换位", false);
            expect("漏打字母", false);
            expect("多打字母", true);

            test.stage = "双拼组合开关保留全拼新增字段";
            close();
            selectScheme("shuangpin", "xiaohe");
            open();
            expect("拼音纠错", false);
            test.tap(control("拼音纠错"));
            awaitStored(file, true, true, false, true);
        } finally {
            try {
                close();
            } finally {
                if (original == null) Files.deleteIfExists(file.toPath());
                else test.publish(file, original);
            }
        }
    }

    private void selectScheme(String scheme, String selected) throws Exception {
        test.putSharedPreference("scheme", scheme);
        test.putSharedPreference("shuangpin_profile", "xiaohe");
        test.putSharedPreference("touch_keyboard_schemes", new JSONObject()
            .put("enabled", new JSONArray().put("quanpin").put("xiaohe")).put("selected", selected));
    }

    private void open() throws Exception {
        Bundle args = new Bundle();
        args.putString("row", "拼音纠错");
        Intent intent = new Intent().setClassName(test.getTargetContext(), "app.msime.android.home.HomeActivity")
            .addFlags(Intent.FLAG_ACTIVITY_NEW_TASK | Intent.FLAG_ACTIVITY_MULTIPLE_TASK)
            .putExtra("msime_open_page", "TYPING").putExtra("msime_page_args", args);
        activity = test.startActivitySync(intent);
    }

    private void close() {
        if (activity == null) return;
        test.runOnMainSync(activity::finish);
        activity = null;
        test.waitForIdleSync();
    }

    private Predicate<AccessibilityNodeInfo> control(String title) {
        return node -> DeviceSmoke.equalsText("app.msime.android", node.getPackageName())
            && node.isCheckable() && node.isClickable()
            && test.findAny(node, label -> DeviceSmoke.equalsText(title, label.getText())) != null;
    }

    private void expect(String title, boolean checked) {
        test.awaitAny(control(title).and(node -> node.isChecked() == checked));
    }

    private static void awaitStored(File file, boolean neighbor, boolean transposition, boolean missing,
                                   boolean extra) throws Exception {
        long deadline = SystemClock.uptimeMillis() + 5000;
        do {
            JSONObject quanpin = new JSONObject(new String(Files.readAllBytes(file.toPath()), StandardCharsets.UTF_8))
                .getJSONObject("preferences").getJSONObject("quanpin");
            if (Boolean.valueOf(neighbor).equals(quanpin.opt(NEIGHBOR))
                    && Boolean.valueOf(transposition).equals(quanpin.opt(TRANSPOSITION))
                    && Boolean.valueOf(missing).equals(quanpin.opt(MISSING))
                    && Boolean.valueOf(extra).equals(quanpin.opt(EXTRA))) return;
            SystemClock.sleep(50);
        } while (SystemClock.uptimeMillis() < deadline);
        throw new AssertionError("共享文档中的四个纠错开关与操作不符");
    }
}
