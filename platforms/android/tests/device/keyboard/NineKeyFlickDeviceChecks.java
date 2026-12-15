package app.msime.android.test;

import android.content.Intent;
import android.graphics.Rect;
import android.os.Bundle;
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

/** 从系统输入法入口回放真实触摸，验证字母、无动作方向、取消、长按数字、组字中退回点按和共享阈值。 */
final class NineKeyFlickDeviceChecks {
    private static final String UP_DIGIT_TITLE = "九键上滑输入数字";
    private static final String UP_DIGIT_PREFERENCE = "android_nine_key_flick_up_digit";
    private final DeviceSmoke t;
    private String expected = "";

    NineKeyFlickDeviceChecks(DeviceSmoke test) { t = test; }

    void run(String mode) throws Exception {
        boolean before = "before".equals(mode);
        File preferences = t.sharedPreferencesFile();
        File local = new File(t.getTargetContext().getFilesDir(), "bootstrap/state/android-settings.json");
        byte[] originalLocal = local.isFile() ? Files.readAllBytes(local.toPath()) : null;
        byte[] original = preferences.isFile() ? Files.readAllBytes(preferences.toPath()) : null;
        long revision = original == null ? 0 : new JSONObject(new String(original, StandardCharsets.UTF_8)).getLong("revision");
        JSONObject options = new JSONObject(new String(Files.readAllBytes(new File(t.getTargetContext().getFilesDir(), "runtime-options.json").toPath()), StandardCharsets.UTF_8));
        JSONObject base = new JSONObject(options.getJSONObject("preferences").toString())
            .put("scheme", "quanpin").put("touch_keyboard_layout", "nine_key")
            .put("touch_nine_key_flick_threshold", 24).put("touch_spelling_position", "candidate_bar")
            .put("default_ime_mode", "chinese").put("ime_mode_scope", "global")
            .put("character_width", "halfwidth").put("learning", false).put("cloud_candidates", false)
            .put("touch_keyboard_schemes", new JSONObject().put("enabled", new JSONArray().put("nine_key")).put("selected", "nine_key"));
        try {
            t.stage = "prepare nine-key flick";
            if ("up-digit-before".equals(mode) || "up-digit-after".equals(mode)) {
                base.remove(UP_DIGIT_PREFERENCE);
                base.put("touch_nine_key_swipe_digits", "up");
                JSONObject document = originalLocal == null ? new JSONObject().put("version", 1)
                    .put("settings", new JSONObject()) : new JSONObject(new String(originalLocal, StandardCharsets.UTF_8));
                document.getJSONObject("settings").put("platform.android.nine_key_flick_letters", true);
                t.publish(local, document.toString().getBytes(StandardCharsets.UTF_8));
                t.publish(preferences, new JSONObject().put("format_version", 1).put("revision", ++revision)
                    .put("preferences", base).toString().getBytes(StandardCharsets.UTF_8));
                checkUpDigit("up-digit-before".equals(mode));
                return;
            }
            t.publish(preferences, new JSONObject().put("format_version", 1).put("revision", ++revision)
                .put("preferences", base).toString().getBytes(StandardCharsets.UTF_8));
            t.restartIme();
            editor();
            screenshot(before ? "before-keyboard" : "after-keyboard");
            setting(before);
            if (before) return;
            editor();
            String[] faces = {"ABC", "DEF", "GHI", "JKL", "MNO", "PQRS", "TUV", "WXYZ"};
            for (String face : faces) {
                for (int direction = 0; direction < 3; direction++) {
                    t.stage = "flick " + face + " direction " + direction;
                    gesture(face, direction == 1 ? -36 : direction == 2 ? 36 : 0, direction == 0 ? -36 : 0, false);
                    expected += Character.toLowerCase(face.charAt(direction));
                    expect();
                }
            }
            t.stage = "down flick has no tap fallback";
            gesture("ABC", 0, 25, false);
            expect();
            t.stage = "one key has no flick action";
            gesture("@#", 0, -36, false);
            expect();
            t.stage = "cancelled flick has no output";
            gesture("ABC", -36, 0, true);
            expect();
            t.stage = "long press retains digit choice";
            hold("ABC");
            t.tap(t.key("2"));
            expected += "2";
            expect();
            // #11915：组字中上滑或下滑都与点按同键得到同一读音，不把已打的数字原样上屏。
            t.stage = "composing flick falls back to a tap";
            t.tap(t.key("MNO"));
            t.tap(t.key("GHI"));
            String typed = reading(null);
            t.tap(t.key("ABC"));
            String tapped = reading(typed);
            for (float dy : new float[] {-36, 25}) {
                t.tap(t.key("⌫"));
                t.await(spelling(typed));
                gesture("ABC", 0, dy, false);
                t.await(spelling(tapped));
            }
            for (int key = 0; key < 3; key++) t.tap(t.key("⌫"));
            GridSwipeTouch.awaitGone(t, t.described("编辑拼写"));
            expect();
            t.stage = "minimum shared threshold changes the next touch";
            t.putSharedPreference("touch_nine_key_flick_threshold", 14);
            t.await(t.key("ABC"));
            SystemClock.sleep(1300);
            gesture("ABC", 0, -20, false);
            expected += "a";
            expect();
            t.stage = "maximum threshold preserves a short tap";
            t.putSharedPreference("touch_nine_key_flick_threshold", 48);
            SystemClock.sleep(1300);
            gesture("ABC", 0, -20, false);
            t.await(t.described("编辑拼写"));
            t.tap(t.key("⌫"));
            expect();
            screenshot("after-result");
            t.stage = "关闭九键字母滑动，空闲时三个方向均按点按，仍能长按输入数字";
            JSONObject document = originalLocal == null ? new JSONObject().put("version", 1).put("settings", new JSONObject())
                : new JSONObject(new String(originalLocal, StandardCharsets.UTF_8));
            document.getJSONObject("settings").put("platform.android.nine_key_flick_letters", false);
            t.publish(local, document.toString().getBytes(StandardCharsets.UTF_8));
            t.restartIme();
            editor();
            expected = "";
            t.tap(t.key("ABC"));
            String first = reading(null);
            for (int direction = 0; direction < 3; direction++) {
                t.tap(t.key("⌫"));
                GridSwipeTouch.awaitGone(t, t.described("编辑拼写"));
                gesture("ABC", direction == 1 ? -60 : direction == 2 ? 60 : 0, direction == 0 ? -60 : 0, false);
                t.await(spelling(first));
            }
            t.tap(t.key("⌫"));
            GridSwipeTouch.awaitGone(t, t.described("编辑拼写"));
            expect();
            hold("ABC");
            t.tap(t.key("2"));
            expected += "2";
            expect();
        } finally {
            t.shellDiscard("am start -W -n app.msime.android/app.msime.android.home.HomeActivity");
            if (original == null) Files.deleteIfExists(preferences.toPath()); else t.publish(preferences, original);
            if (originalLocal == null) Files.deleteIfExists(local.toPath()); else t.publish(local, originalLocal);
        }
    }

    private void checkUpDigit(boolean before) throws Exception {
        t.restartIme();
        editor();
        t.stage = "旧方向字段不会抢占缺省的字母上滑";
        gesture("ABC", 0, -36, false);
        expected = "a";
        expect();
        setting(false, before ? "up-digit-before-setting" : "up-digit-after-setting");
        if (before) return;

        t.stage = "九键设置说明在标题旁可读";
        t.await(t.describedPrefix(UP_DIGIT_TITLE + "的说明：").and(node ->
            node.getContentDescription().toString().contains("1–9")));
        t.await(t.describedPrefix("九键 flick 阈值的说明：").and(node ->
            node.getContentDescription().toString().contains("字母或数字")));
        t.stage = "原生开关开启九键上滑数字";
        var toggle = toggle(UP_DIGIT_TITLE);
        t.awaitAny(toggle.and(node -> !node.isChecked()));
        t.tap(toggle);
        t.awaitAny(toggle.and(AccessibilityNodeInfo::isChecked));
        awaitUpDigitSaved(true);
        screenshot("up-digit-enabled-setting");
        t.restartIme();
        editor();
        expected = "";
        String[] faces = {"@#", "ABC", "DEF", "GHI", "JKL", "MNO", "PQRS", "TUV", "WXYZ"};
        for (int index = 0; index < faces.length; index++) {
            t.stage = "上滑输入数字 " + (index + 1);
            gesture(faces[index], 0, -36, false);
            expected += index + 1;
            expect();
        }
        screenshot("up-digit-result");
        t.stage = "数字模式保留横向字母、取消和长按";
        gesture("ABC", -36, 0, false);
        gesture("ABC", 36, 0, false);
        expected += "bc";
        expect();
        gesture("ABC", 0, -36, true);
        t.getUiAutomation().waitForIdle(200, 3000);
        expect();
        hold("ABC");
        t.tap(t.key("2"));
        expected += "2";
        expect();

        t.stage = "关闭字母滑动仍可上滑输入数字";
        setting(false, null);
        var letters = toggle("九键滑动输入字母");
        t.tap(letters.and(AccessibilityNodeInfo::isChecked));
        t.awaitAny(letters.and(node -> !node.isChecked()));
        t.restartIme();
        editor();
        gesture("ABC", 0, -36, false);
        expected = "2";
        expect();

        t.stage = "关闭上滑数字恢复所选字母动作";
        setting(false, null);
        t.tap(letters.and(node -> !node.isChecked()));
        t.awaitAny(letters.and(AccessibilityNodeInfo::isChecked));
        t.tap(toggle.and(AccessibilityNodeInfo::isChecked));
        t.awaitAny(toggle.and(node -> !node.isChecked()));
        awaitUpDigitSaved(false);
        t.restartIme();
        editor();
        gesture("ABC", 0, -36, false);
        expected = "a";
        expect();
    }

    private void awaitUpDigitSaved(boolean enabled) throws Exception {
        File preferences = t.sharedPreferencesFile();
        long deadline = SystemClock.uptimeMillis() + 15000;
        do {
            JSONObject saved = new JSONObject(new String(Files.readAllBytes(preferences.toPath()),
                StandardCharsets.UTF_8)).getJSONObject("preferences");
            if (saved.optBoolean(UP_DIGIT_PREFERENCE) == enabled) return;
            SystemClock.sleep(100);
        } while (SystemClock.uptimeMillis() < deadline);
        throw new AssertionError("九键上滑数字开关没有写入共享偏好");
    }

    private Predicate<AccessibilityNodeInfo> toggle(String title) {
        return node -> node.isCheckable() && t.findAny(node,
            child -> DeviceSmoke.equalsText(title, child.getText())) != null;
    }

    private void editor() throws Exception {
        t.shellDiscard("am start -W -f 0x10008000 -n app.msime.android.test/.EditorActivity");
        t.tap(t.field("msime-test-plain"));
        t.selectChineseKeyboard();
        t.await(t.key("ABC"));
    }

    private void setting(boolean before) throws Exception {
        setting(before, before ? "before-setting" : "after-setting");
    }

    private void setting(boolean before, String screen) throws Exception {
        t.stage = before ? "capture previous nine-key setting" : "capture shared flick threshold setting";
        Bundle args = new Bundle();
        args.putString("row", before ? "九键滑动输入数字" : "九键 flick 阈值");
        t.getTargetContext().startActivity(new Intent().setClassName("app.msime.android", "app.msime.android.home.HomeActivity")
            .addFlags(Intent.FLAG_ACTIVITY_NEW_TASK | Intent.FLAG_ACTIVITY_CLEAR_TOP | Intent.FLAG_ACTIVITY_SINGLE_TOP)
            .putExtra("msime_open_page", "KEYBOARD_OPTIONS").putExtra("msime_page_args", args));
        AccessibilityNodeInfo ready = t.await(node -> DeviceSmoke.equalsText("临时说明（首次运行）", node.getText())
            || DeviceSmoke.equalsText(before ? "九键滑动输入数字" : "九键 flick 阈值", node.getText()));
        if (DeviceSmoke.equalsText("临时说明（首次运行）", ready.getText())) t.tap(t.key("知道了"));
        t.await(node -> DeviceSmoke.equalsText(before ? "九键滑动输入数字" : "九键 flick 阈值", node.getText()));
        if (screen != null) screenshot(screen);
    }

    private void gesture(String face, float dx, float dy, boolean cancel) {
        Rect bounds = new Rect();
        t.await(t.key(face)).getBoundsInScreen(bounds);
        float density = t.getTargetContext().getResources().getDisplayMetrics().density;
        long down = SystemClock.uptimeMillis();
        float x = bounds.centerX() + dx * density;
        float y = bounds.centerY() + dy * density;
        // 让所有事件按顺序入队，避免等待逐帧更新期间被识别成长按。
        event(down, MotionEvent.ACTION_DOWN, bounds.centerX(), bounds.centerY(), false);
        SystemClock.sleep(12);
        event(down, MotionEvent.ACTION_MOVE, x, y, false);
        event(down, cancel ? MotionEvent.ACTION_CANCEL : MotionEvent.ACTION_UP, x, y, false);
    }

    private void hold(String face) {
        Rect bounds = new Rect();
        t.await(t.key(face)).getBoundsInScreen(bounds);
        long down = SystemClock.uptimeMillis();
        event(down, MotionEvent.ACTION_DOWN, bounds.centerX(), bounds.centerY(), true);
        t.await(t.key("2"));
        event(down, MotionEvent.ACTION_UP, bounds.centerX(), bounds.centerY(), true);
    }

    private void event(long down, int action, float x, float y, boolean sync) {
        MotionEvent event = MotionEvent.obtain(down, SystemClock.uptimeMillis(), action, x, y, 0);
        event.setSource(InputDevice.SOURCE_TOUCHSCREEN);
        try {
            if (!t.getUiAutomation().injectInputEvent(event, sync)) throw new AssertionError("合成触摸注入失败");
        } finally { event.recycle(); }
    }

    /** 等读音栏出现一个不同于 `previous` 的读音并返回它。 */
    private String reading(String previous) {
        return String.valueOf(t.await(t.described("编辑拼写").and(node -> node.getText() != null
            && (previous == null || !DeviceSmoke.equalsText(previous, node.getText())))).getText());
    }

    private Predicate<AccessibilityNodeInfo> spelling(String text) {
        return t.described("编辑拼写").and(node -> DeviceSmoke.equalsText(text, node.getText()));
    }

    private void expect() {
        t.await(t.field("msime-test-plain").and(node -> expected.isEmpty()
            ? node.isShowingHintText() || node.getText() == null || node.getText().length() == 0
            : DeviceSmoke.equalsText(expected, node.getText())));
    }

    private void screenshot(String suffix) throws Exception {
        t.shellDiscard("screencap -p /data/local/tmp/msime-flick-" + suffix + ".png");
    }
}
