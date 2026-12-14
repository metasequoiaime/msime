package app.msime.android.test;

import android.graphics.Rect;
import android.os.ParcelFileDescriptor;
import android.os.SystemClock;
import android.view.accessibility.AccessibilityNodeInfo;
import java.io.ByteArrayOutputStream;
import java.io.File;
import java.nio.charset.StandardCharsets;
import java.nio.file.Files;
import java.util.function.Predicate;
import java.util.regex.Pattern;
import org.json.JSONArray;
import org.json.JSONObject;

/** 大屏分离九键实测。只切换专用模拟器的窗口和合成设置，退出时原样恢复。 */
final class NineKeySplitDeviceChecks {
    private final DeviceSmoke t;

    NineKeySplitDeviceChecks(DeviceSmoke test) { t = test; }

    void run() throws Exception {
        File root = t.getTargetContext().getFilesDir().getCanonicalFile();
        JSONObject options = json(new File(root, "runtime-options.json"));
        File preferences = new File(options.getString("preferences_directory"), "preferences.json").getCanonicalFile();
        if (!preferences.toPath().startsWith(root.toPath())) throw new AssertionError("合成偏好越出沙箱");
        File local = new File(root, "bootstrap/state/android-settings.json");
        byte[] saved = snapshot(preferences), savedLocal = snapshot(local);
        String size = override("size", "[0-9]+x[0-9]+"), density = override("density", "[0-9]+");
        JSONObject settings = new JSONObject().put("platform.android.one_handed", "off")
            .put("platform.android.floating_keyboard", false).put("platform.android.split_keyboard", false);
        JSONObject document = new JSONObject().put("version", 1).put("settings", settings);
        try {
            t.stage = "准备中文九键";
            JSONObject values = new JSONObject(options.getJSONObject("preferences").toString())
                .put("scheme", "quanpin").put("touch_keyboard_layout", "nine_key")
                .put("touch_keyboard_schemes", new JSONObject().put("enabled", new JSONArray().put("nine_key"))
                    .put("selected", "nine_key"))
                .put("touch_keyboard_split_portrait", true).put("touch_one_handed_side_panel", "off")
                .put("ime_mode_scope", "global").put("default_ime_mode", "chinese")
                .put("cloud_candidates", false).put("learning", false);
            t.publish(preferences, bytes(new JSONObject().put("format_version", 1)
                .put("revision", saved == null ? 1 : json(preferences).getLong("revision") + 1)
                .put("preferences", values)));
            t.publish(local, bytes(document));
            t.shellDiscard("wm density 240");
            t.restartIme();
            show("1800x1200", true);
            expectWhole();
            t.shellDiscard("screencap -p /data/local/tmp/msime-11799-before.png");

            t.stage = "大屏左侧数字与右侧中文九键";
            settings.put("platform.android.split_keyboard", true);
            t.publish(local, bytes(document));
            t.restartIme();
            show("1800x1200", true);
            expectSplit();
            t.shellDiscard("screencap -p /data/local/tmp/msime-11799-after.png");
            Rect digit = bounds(t.describedPrefix("按键 数字 5"));
            t.shellDiscard("input tap " + digit.centerX() + " " + digit.centerY());
            t.await(t.field("msime-test-plain").and(node -> DeviceSmoke.equalsText("5", node.getText())));
            t.tap(t.key("MNO"));
            t.tap(t.key("GHI"));
            t.tap(t.describedPrefix("候选 1："));
            t.await(t.field("msime-test-plain").and(node -> node.getText() != null
                && node.getText().toString().codePoints().anyMatch(cp -> cp >= 0x4e00 && cp <= 0x9fff)));

            t.stage = "窄外屏恢复完整九键";
            show("660x1300", false);
            expectWhole();
            t.stage = "再次展开恢复分离";
            show("1800x1200", true);
            expectSplit();
            if (!"off".equals(json(local).getJSONObject("settings").optString("platform.android.one_handed", "off")))
                throw new AssertionError("折叠切换不应打开单手模式");
        } finally {
            restore(preferences, saved);
            restore(local, savedLocal);
            t.shellDiscard("wm size " + size);
            t.shellDiscard("wm density " + density);
            t.shellDiscard("am start -W -n app.msime.android/app.msime.android.home.HomeActivity");
            t.restartIme();
        }
    }

    private void show(String size, boolean expanded) throws Exception {
        t.shellDiscard("wm size " + size);
        long deadline = SystemClock.uptimeMillis() + 15000;
        while ((t.getTargetContext().getResources().getConfiguration().smallestScreenWidthDp >= 600) != expanded) {
            if (SystemClock.uptimeMillis() > deadline) throw new AssertionError("模拟窗口未完成切换");
            SystemClock.sleep(100);
        }
        t.shellDiscard("am start -W -f 0x10008000 -n app.msime.android.test/.EditorActivity");
        t.tap(t.field("msime-test-plain"));
        t.awaitStableBounds(t.key("ABC"));
    }

    private void expectWhole() {
        Rect keys = bounds(t.described("键盘功能行"));
        int width = t.getTargetContext().getResources().getDisplayMetrics().widthPixels;
        if (Math.abs(keys.centerX() - width / 2) > 5) throw new AssertionError("完整九键未居中：" + keys);
    }

    private void expectSplit() {
        Rect pad = bounds(t.described("侧边数字键盘"));
        Rect keys = bounds(t.described("键盘功能行"));
        if (pad.right >= keys.left || Math.abs(pad.bottom - keys.bottom) > 5)
            throw new AssertionError("左右键区重叠或底部未对齐：" + pad + " / " + keys);
    }

    private Rect bounds(Predicate<AccessibilityNodeInfo> match) {
        Rect result = new Rect();
        t.awaitStableBounds(match).getBoundsInScreen(result);
        return result;
    }

    private String override(String kind, String pattern) throws Exception {
        try (var stream = new ParcelFileDescriptor.AutoCloseInputStream(t.automation.executeShellCommand("wm " + kind))) {
            byte[] buffer = new byte[1024];
            ByteArrayOutputStream output = new ByteArrayOutputStream();
            int count;
            while ((count = stream.read(buffer)) != -1) output.write(buffer, 0, count);
            String result = new String(output.toByteArray(), StandardCharsets.UTF_8);
            var match = Pattern.compile("Override " + kind + ": (" + pattern + ")").matcher(result);
            return match.find() ? match.group(1) : "reset";
        }
    }

    private static byte[] bytes(JSONObject data) { return data.toString().getBytes(StandardCharsets.UTF_8); }
    private static JSONObject json(File file) throws Exception {
        return new JSONObject(new String(Files.readAllBytes(file.toPath()), StandardCharsets.UTF_8));
    }
    private static byte[] snapshot(File file) throws Exception {
        return file.exists() ? Files.readAllBytes(file.toPath()) : null;
    }
    private void restore(File file, byte[] saved) throws Exception {
        if (saved == null) Files.deleteIfExists(file.toPath()); else t.publish(file, saved);
    }
}
