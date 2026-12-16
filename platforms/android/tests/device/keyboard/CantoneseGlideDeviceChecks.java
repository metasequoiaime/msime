package app.msime.android.test;

import android.graphics.Rect;
import android.os.SystemClock;
import android.view.InputDevice;
import android.view.MotionEvent;
import android.view.accessibility.AccessibilityNodeInfo;
import java.io.File;
import java.nio.charset.StandardCharsets;
import java.nio.file.Files;
import java.util.function.Predicate;
import org.json.JSONArray;
import org.json.JSONObject;

/** 在带粤语词库的原生 APK 上，通过真实触摸回放粤语双拼和微软双拼滑行。 */
final class CantoneseGlideDeviceChecks {
    private static final String EDITOR = "msime-test-plain";
    private static final String CANTONESE_FINAL = "分号，粤语双拼 ing 和 ik";
    private static final String MICROSOFT_FINAL = "分号，微软双拼 ing";
    private final DeviceSmoke test;

    private CantoneseGlideDeviceChecks(DeviceSmoke test) {
        this.test = test;
    }

    static void run(DeviceSmoke test) throws Exception {
        new CantoneseGlideDeviceChecks(test).run();
    }

    private void run() throws Exception {
        File root = test.getTargetContext().getFilesDir();
        JSONObject options = new JSONObject(new String(Files.readAllBytes(
            new File(root, "runtime-options.json").toPath()), StandardCharsets.UTF_8));
        File preferences = new File(options.getString("preferences_directory"), "preferences.json");
        File local = new File(root, "bootstrap/state/android-settings.json");
        byte[] originalPreferences = preferences.exists() ? Files.readAllBytes(preferences.toPath()) : null;
        byte[] originalLocal = local.exists() ? Files.readAllBytes(local.toPath()) : null;
        long revision = originalPreferences == null ? 0
            : new JSONObject(new String(originalPreferences, StandardCharsets.UTF_8)).getLong("revision");

        JSONObject configured = new JSONObject(options.getJSONObject("preferences").toString())
            .put("scheme", "cantonese").put("touch_keyboard_layout", "twenty_six_key")
            .put("default_ime_mode", "chinese").put("ime_mode_scope", "global")
            .put("shuangpin_preedit_uses_raw", true).put("traditional_chinese_output", true)
            .put("touch_keyboard_schemes", new JSONObject()
                .put("enabled", new JSONArray().put("cantonese_shuangpin"))
                .put("selected", "cantonese_shuangpin"));
        JSONObject settings = originalLocal == null
            ? new JSONObject().put("version", 1).put("settings", new JSONObject())
            : new JSONObject(new String(originalLocal, StandardCharsets.UTF_8));
        settings.getJSONObject("settings").put("platform.android.glide_typing", true)
            .put("platform.android.split_keyboard", false).put("platform.android.one_handed", "off")
            .put("platform.android.floating_keyboard", false);

        try {
            test.stage = "打开粤语双拼与滑行输入";
            test.publish(local, settings.toString().getBytes(StandardCharsets.UTF_8));
            test.publish(preferences, new JSONObject().put("format_version", 1)
                .put("revision", revision + 1).put("preferences", configured).toString()
                .getBytes(StandardCharsets.UTF_8));
            test.restartIme();
            test.shellDiscard("am start -W -f 0x10008000 -n app.msime.android.test/app.msime.android.test.EditorActivity");
            test.tap(test.field(EDITOR));
            test.await(test.field(EDITOR).and(AccessibilityNodeInfo::isFocused));
            test.await(test.described(CANTONESE_FINAL).and(AccessibilityNodeInfo::isVisibleToUser));

            test.stage = "取消滑行后输入框保持空白";
            swipe("cp", MotionEvent.ACTION_CANCEL, CANTONESE_FINAL);
            awaitText("");
            test.stage = "滑入 cp";
            swipe("cp", MotionEvent.ACTION_UP, CANTONESE_FINAL);
            awaitText("cp");
            clear(2);
            test.stage = "滑到分号键写入粤语韵母";
            swipe("m;", MotionEvent.ACTION_UP, CANTONESE_FINAL);
            awaitText("m;");
            clear(2);
            test.stage = "一笔滑入 yvio 并选择如果";
            swipe("yvio", MotionEvent.ACTION_UP, CANTONESE_FINAL);
            awaitText("yvio");
            test.tap(test.imeTextContains("如果").and(AccessibilityNodeInfo::isClickable)
                .and(node -> DeviceSmoke.equalsText("如果", node.getText())));
            awaitText("如果");

            test.stage = "微软双拼滑到分号键生成 ming 组字";
            configured.put("scheme", "shuangpin").put("shuangpin_profile", "microsoft")
                .put("touch_keyboard_schemes", new JSONObject()
                    .put("enabled", new JSONArray().put("microsoft")).put("selected", "microsoft"));
            test.publish(preferences, new JSONObject().put("format_version", 1)
                .put("revision", revision + 2).put("preferences", configured).toString()
                .getBytes(StandardCharsets.UTF_8));
            test.restartIme();
            test.shellDiscard("am start -W -f 0x10008000 -n app.msime.android.test/app.msime.android.test.EditorActivity");
            test.tap(test.field(EDITOR));
            awaitText("");
            swipe("m;", MotionEvent.ACTION_UP, MICROSOFT_FINAL);
            awaitText("m;");
        } finally {
            if (originalLocal == null) Files.deleteIfExists(local.toPath());
            else test.publish(local, originalLocal);
            if (originalPreferences == null) Files.deleteIfExists(preferences.toPath());
            else test.publish(preferences, originalPreferences);
            test.restartIme();
        }
    }

    private void swipe(String keys, int finishAction, String semicolonLabel) throws Exception {
        Rect[] route = new Rect[keys.length()];
        for (int index = 0; index < keys.length(); index++) route[index] = bounds(keys.charAt(index), semicolonLabel);
        long down = SystemClock.uptimeMillis();
        Rect previous = route[0];
        inject(down, MotionEvent.ACTION_DOWN, previous.exactCenterX(), previous.exactCenterY());
        for (int index = 1; index < route.length; index++) {
            Rect next = route[index];
            for (int step = 1; step <= 8; step++) {
                float t = step / 8f;
                SystemClock.sleep(8);
                inject(down, MotionEvent.ACTION_MOVE,
                    previous.exactCenterX() * (1 - t) + next.exactCenterX() * t,
                    previous.exactCenterY() * (1 - t) + next.exactCenterY() * t);
            }
            previous = next;
        }
        inject(down, finishAction, previous.exactCenterX(), previous.exactCenterY());
    }

    private Rect bounds(char key, String semicolonLabel) throws Exception {
        Predicate<AccessibilityNodeInfo> description = key == ';'
            ? test.described(semicolonLabel) : test.key(String.valueOf(key));
        Rect bounds = new Rect();
        test.await(description.and(AccessibilityNodeInfo::isVisibleToUser)).getBoundsInScreen(bounds);
        return bounds;
    }

    private void inject(long down, int action, float x, float y) {
        MotionEvent event = MotionEvent.obtain(down, SystemClock.uptimeMillis(), action, x, y, 0);
        try {
            event.setSource(InputDevice.SOURCE_TOUCHSCREEN);
            if (!test.automation.injectInputEvent(event, true)) {
                throw new AssertionError("无法注入滑行触摸 " + action);
            }
        } finally {
            event.recycle();
        }
    }

    private void awaitText(String expected) throws Exception {
        test.await(test.field(EDITOR).and(node -> {
            if (node.isShowingHintText()) return expected.isEmpty();
            CharSequence text = node.getText();
            String raw = text == null ? "" : text.toString().replace(" ", "").replace("'", "");
            return expected.equals(raw);
        }));
    }

    private void clear(int count) throws Exception {
        for (int index = 0; index < count; index++) test.tap(test.key("⌫"));
        awaitText("");
    }
}
