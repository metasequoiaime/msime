package app.msime.android.test;

import android.content.Intent;
import android.graphics.Bitmap;
import android.graphics.Rect;
import android.os.Bundle;
import android.os.SystemClock;
import android.view.accessibility.AccessibilityNodeInfo;
import android.view.accessibility.AccessibilityWindowInfo;
import java.io.File;
import java.io.FileOutputStream;
import java.nio.charset.StandardCharsets;
import java.nio.file.Files;
import java.util.concurrent.atomic.AtomicBoolean;
import java.util.concurrent.atomic.AtomicReference;
import org.json.JSONArray;
import org.json.JSONObject;

/** 用真实设置和合成编辑器验证开关、持久化、关闭已开的面板与空行释放。 */
final class SpellingEditorSwitchChecks {
    private static final String KEY = "touch_spelling_editor";
    private static final String ABOVE_KEY = "touch_spelling_editor_above_keyboard";

    static void runAboveKeyboard(DeviceSmoke s) throws Exception {
        File preferences = s.sharedPreferencesFile();
        byte[] original = preferences.exists() ? Files.readAllBytes(preferences.toPath()) : null;
        long revision = original == null ? 0
            : new JSONObject(new String(original, StandardCharsets.UTF_8)).getLong("revision");
        File runtime = new File(s.getTargetContext().getFilesDir(), "runtime-options.json");
        JSONObject options = new JSONObject(new String(Files.readAllBytes(runtime.toPath()), StandardCharsets.UTF_8));
        JSONObject base = new JSONObject(options.getJSONObject("preferences").toString())
            .put(KEY, true).put(ABOVE_KEY, false).put("touch_spelling_position", "candidate_bar")
            .put("show_candidate_page_number", true)
            .put("scheme", "quanpin").put("touch_keyboard_layout", "twenty_six_key")
            .put("default_ime_mode", "chinese").put("ime_mode_scope", "global")
            .put("learning", false).put("cloud_candidates", false)
            .put("touch_keyboard_schemes", new JSONObject()
                .put("enabled", new JSONArray().put("quanpin")).put("selected", "quanpin"));
        try {
            publish(s, preferences, base, ++revision);
            s.restartIme();
            editor(s);
            s.stage = "原有键盘内拼写";
            tapKeyByPosition(s, "n");
            tapKeyByPosition(s, "i");
            s.await(s.imeTextContains("ni"));
            String pageLabel = s.await(s.imeTextContains("1/")).getText().toString();
            if (visible(s, "键盘外拼写")) throw new AssertionError("默认出现在键盘外");
            Rect before = bounds(s.await(s.key("q")));
            screenshot(s, "above-before");

            s.stage = "从原生设置打开键盘外拼写";
            setting(s, false, "键盘外拼写条");
            s.tap(node -> toggle(s, node, "键盘外拼写条"));
            awaitSaved(preferences, true, ABOVE_KEY, false);
            s.await(node -> toggle(s, node, "键盘外拼写条") && node.isChecked());
            screenshot(s, "above-setting");
            editor(s);
            s.stage = "外置拼写在键区上方";
            Rect idleAfter = bounds(s.awaitStableBounds(s.key("q")));
            Rect idleWindow = keyboard(s);
            tapKeyByPosition(s, "n");
            tapKeyByPosition(s, "i");
            AccessibilityNodeInfo strip = s.await(s.described("键盘外拼写")
                .and(node -> DeviceSmoke.equalsText("ni", node.getText())));
            s.await(s.imeTextContains(pageLabel));
            Rect above = bounds(strip);
            Rect after = bounds(s.await(s.key("q")));
            if (above.bottom > after.top || above.height() == 0 || before.top > after.top)
                throw new AssertionError("拼写条覆盖键区或把键区推高");
            if (idleAfter.top != after.top || !idleWindow.equals(keyboard(s)))
                throw new AssertionError("开启键盘外拼写后空闲到组字高度跳动：idleKey=" + idleAfter
                    + ", composingKey=" + after + ", idleWindow=" + idleWindow + ", composingWindow=" + keyboard(s));
            screenshot(s, "above-after");

            s.stage = "触摸外置拼写后在词首插入";
            s.shellDiscard("input tap " + (above.left + (int) (5 * density(s))) + " " + above.centerY());
            tapKeyByPosition(s, "a");
            s.await(s.described("键盘外拼写").and(node -> node.getText() != null
                && node.getText().toString().replace("'", "").replace(" ", "").equals("ani")));
            tapKeyByPosition(s, "⌫");
            s.await(s.described("键盘外拼写").and(node -> DeviceSmoke.equalsText("ni", node.getText())));
            tapKeyByPosition(s, "空格");
            s.await(s.field("msime-test-plain").and(node -> DeviceSmoke.equalsText("你", node.getText())));
            if (visible(s, "键盘外拼写")) throw new AssertionError("上屏后拼写条残留");
            Rect committedAfter = bounds(s.awaitStableBounds(s.key("q")));
            if (committedAfter.top != idleAfter.top || !idleWindow.equals(keyboard(s)))
                throw new AssertionError("开启键盘外拼写后上屏回到空闲高度跳动：idleKey=" + idleAfter
                    + ", committedKey=" + committedAfter + ", idleWindow=" + idleWindow + ", committedWindow=" + keyboard(s));

            s.stage = "进入密码框后撤销键盘外拼写";
            tapKeyByPosition(s, "n");
            s.await(s.described("键盘外拼写"));
            s.tap(s.field("msime-test-password"));
            s.await(s.field("msime-test-password").and(AccessibilityNodeInfo::isFocused));
            if (visible(s, "键盘外拼写")) throw new AssertionError("外置拼写进入密码框");
        } finally {
            s.shellDiscard("am start -W -n app.msime.android/app.msime.android.home.HomeActivity");
            if (original == null) Files.deleteIfExists(preferences.toPath());
            else s.publish(preferences, original);
        }
    }

    private static Rect bounds(AccessibilityNodeInfo node) {
        Rect rect = new Rect();
        node.getBoundsInScreen(rect);
        return rect;
    }

    private static void tapKeyByPosition(DeviceSmoke s, String key) throws Exception {
        Rect button = bounds(s.awaitStableBounds(s.key(key)));
        s.shellDiscard("input tap " + button.centerX() + " " + button.centerY());
    }

    static void run(DeviceSmoke s) throws Exception {
        File preferences = s.sharedPreferencesFile();
        byte[] original = preferences.exists() ? Files.readAllBytes(preferences.toPath()) : null;
        long revision = original == null ? 0
            : new JSONObject(new String(original, StandardCharsets.UTF_8)).getLong("revision");
        File runtime = new File(s.getTargetContext().getFilesDir(), "runtime-options.json");
        JSONObject options = new JSONObject(new String(Files.readAllBytes(runtime.toPath()), StandardCharsets.UTF_8));
        JSONObject base = new JSONObject(options.getJSONObject("preferences").toString())
            .put(KEY, true).put("touch_spelling_position", "editor")
            .put("scheme", "quanpin").put("touch_keyboard_layout", "twenty_six_key")
            .put("default_ime_mode", "chinese").put("ime_mode_scope", "global")
            .put("learning", false).put("cloud_candidates", false)
            .put("touch_keyboard_schemes", new JSONObject()
                .put("enabled", new JSONArray().put("quanpin")).put("selected", "quanpin"));
        try {
            publish(s, preferences, base, ++revision);
            s.restartIme();
            SpellingEditorOverlapChecks.run(s);
            editor(s);
            s.stage = "spelling editor enabled entry and baseline";
            s.tap(s.key("n"));
            s.tap(s.key("i"));
            if (visible(s, "编辑拼写") || visible(s, "拼写编辑面板"))
                throw new AssertionError("行内拼写不应再显示铅笔编辑入口");
            Rect enabled = keyboard(s);
            screenshot(s, "enabled");

            s.stage = "live disable keeps the compact composition without an editor entry";
            publish(s, preferences, base.put(KEY, false), ++revision);
            long deadline = SystemClock.uptimeMillis() + 10000;
            while (visible(s, "编辑拼写") || visible(s, "拼写编辑面板")) {
                if (SystemClock.uptimeMillis() > deadline) {
                    screenshot(s, "failure");
                    throw new AssertionError("关闭开关没有撤销编辑入口或面板：entry="
                        + visible(s, "编辑拼写") + ", panel=" + visible(s, "拼写编辑面板")
                        + ", before=" + enabled + ", after=" + keyboard(s));
                }
                SystemClock.sleep(80);
            }
            s.await(s.field("msime-test-plain").and(node -> DeviceSmoke.equalsText("ni", node.getText())));
            // 没有铅笔入口时组字本来就不占独占空行，关闭开关不会再引起一次高度跳变。
            s.stage = "committing pending composition keeps the compact spelling row";
            s.tap(s.key("空格"));
            s.await(s.field("msime-test-plain").and(node -> DeviceSmoke.equalsText("你", node.getText())));
            Rect compactAfterCommit = keyboard(s);
            if (Math.abs(compactAfterCommit.height() - enabled.height()) > 8 * density(s)) {
                screenshot(s, "failure");
                throw new AssertionError("移除铅笔后组字提交改变了键盘高度：before=" + enabled
                    + ", after=" + compactAfterCommit);
            }
            screenshot(s, "committed");

            s.stage = "native setting persists on and off";
            setting(s, false);
            s.tap(node -> toggle(s, node));
            awaitSaved(preferences, true);
            setting(s, true);
            s.tap(node -> toggle(s, node));
            awaitSaved(preferences, false);
            setting(s, false);
            screenshot(s, "setting");

            s.stage = "disabled editor keeps a compact stable keyboard while typing";
            editor(s);
            Rect compact = keyboard(s);
            // 移除铅笔后开启时组字也不留空行，两者应一样高；关闭后重新打开的键盘不能比开启时更高。
            if (compact.height() > enabled.height() + 8 * density(s))
                throw new AssertionError("重新打开键盘又为禁用入口预留了空行：enabled=" + enabled
                    + ", compact=" + compact);
            AtomicBoolean monitoring = new AtomicBoolean(true);
            AtomicReference<AssertionError> failure = new AtomicReference<>();
            Thread monitor = new Thread(() -> {
                while (monitoring.get()) {
                    try {
                        Rect actual = keyboard(s);
                        if (!compact.equals(actual)) throw new AssertionError(
                            "禁用拼写编辑时键盘跳动：" + compact + " -> " + actual);
                    } catch (AssertionError changed) { failure.compareAndSet(null, changed); }
                    SystemClock.sleep(25);
                }
            }, "synthetic-spelling-window-check");
            monitor.start();
            try {
                s.tap(s.key("n"));
                s.tap(s.key("i"));
                s.await(s.describedPrefix("候选 1："));
                if (visible(s, "编辑拼写") || visible(s, "拼写编辑面板"))
                    throw new AssertionError("禁用状态仍出现拼写编辑入口或面板");
                screenshot(s, "disabled");
                s.tap(s.key("空格"));
                s.await(s.field("msime-test-plain").and(node -> DeviceSmoke.equalsText("你", node.getText())));
                SystemClock.sleep(500);
            } finally {
                monitoring.set(false);
                monitor.join();
            }
            if (failure.get() != null) throw failure.get();
            s.stage = "disabled editor selection does not open the magnifier";
            s.tap(s.key("n"));
            s.tap(s.key("i"));
            Bundle selection = new Bundle();
            selection.putInt(AccessibilityNodeInfo.ACTION_ARGUMENT_SELECTION_START_INT, 2);
            selection.putInt(AccessibilityNodeInfo.ACTION_ARGUMENT_SELECTION_END_INT, 2);
            if (!s.await(s.field("msime-test-plain")).performAction(
                    AccessibilityNodeInfo.ACTION_SET_SELECTION, selection))
                throw new AssertionError("合成编辑器拒绝组字内选择");
            SystemClock.sleep(500);
            if (visible(s, "拼写编辑面板")) throw new AssertionError("禁用状态下输入框选择仍打开编辑条");
        } finally {
            s.shellDiscard("am start -W -n app.msime.android/app.msime.android.home.HomeActivity");
            if (original == null) Files.deleteIfExists(preferences.toPath());
            else s.publish(preferences, original);
        }
    }

    private static void publish(DeviceSmoke s, File file, JSONObject preferences, long revision) throws Exception {
        s.publish(file, new JSONObject().put("format_version", 1).put("revision", revision)
            .put("preferences", preferences).toString().getBytes(StandardCharsets.UTF_8));
    }

    private static void editor(DeviceSmoke s) throws Exception {
        s.shellDiscard("am start -W -f 0x10008000 -n app.msime.android.test/.EditorActivity");
        s.tap(s.field("msime-test-plain"));
        s.selectChineseKeyboard();
        SystemClock.sleep(500);
    }

    private static void setting(DeviceSmoke s, boolean checked) throws Exception {
        setting(s, checked, "拼写编辑");
    }

    private static void setting(DeviceSmoke s, boolean checked, String row) throws Exception {
        Bundle args = new Bundle();
        args.putString("row", row);
        Intent intent = new Intent().setClassName("app.msime.android", "app.msime.android.home.HomeActivity")
            .addFlags(Intent.FLAG_ACTIVITY_NEW_TASK | Intent.FLAG_ACTIVITY_CLEAR_TOP | Intent.FLAG_ACTIVITY_SINGLE_TOP)
            .putExtra("msime_open_page", "KEYBOARD_OPTIONS").putExtra("msime_page_args", args);
        s.getTargetContext().startActivity(intent);
        s.await(node -> toggle(s, node, row) && node.isChecked() == checked);
    }

    private static boolean toggle(DeviceSmoke s, AccessibilityNodeInfo node) {
        return toggle(s, node, "拼写编辑");
    }

    private static boolean toggle(DeviceSmoke s, AccessibilityNodeInfo node, String row) {
        return node.isCheckable() && DeviceSmoke.equalsText("app.msime.android", node.getPackageName())
            && s.find(node, child -> DeviceSmoke.equalsText(row, child.getText())) != null;
    }

    private static void awaitSaved(File file, boolean enabled) throws Exception {
        awaitSaved(file, enabled, KEY, true);
    }

    private static void awaitSaved(File file, boolean enabled, String key, boolean defaultValue) throws Exception {
        long deadline = SystemClock.uptimeMillis() + 10000;
        do {
            JSONObject value = new JSONObject(new String(Files.readAllBytes(file.toPath()), StandardCharsets.UTF_8)).getJSONObject("preferences");
            if (value.optBoolean(key, defaultValue) == enabled) return;
            SystemClock.sleep(100);
        } while (SystemClock.uptimeMillis() < deadline);
        throw new AssertionError("原生开关没有持久化选择 " + enabled);
    }

    private static boolean visible(DeviceSmoke s, String label) {
        s.dropStaleNodes();
        for (var window : s.automation.getWindows())
            if (s.find(window.getRoot(), s.described(label)) != null) return true;
        return false;
    }

    private static Rect keyboard(DeviceSmoke s) {
        for (var window : s.automation.getWindows()) {
            if (window.getType() != AccessibilityWindowInfo.TYPE_INPUT_METHOD) continue;
            Rect bounds = new Rect();
            window.getBoundsInScreen(bounds);
            return bounds;
        }
        throw new AssertionError("输入法窗口消失");
    }

    private static float density(DeviceSmoke s) { return s.getTargetContext().getResources().getDisplayMetrics().density; }

    private static void screenshot(DeviceSmoke s, String name) throws Exception {
        Bitmap bitmap = s.automation.takeScreenshot();
        if (bitmap == null) throw new AssertionError("合成界面截图不可用");
        try (FileOutputStream output = new FileOutputStream(new File(
                s.getTargetContext().getExternalFilesDir(null), "spelling-editor-" + name + ".png"))) {
            if (!bitmap.compress(Bitmap.CompressFormat.PNG, 100, output)) throw new AssertionError("截图写入失败");
        } finally { bitmap.recycle(); }
    }
}
