package app.msime.android.test;

import android.graphics.Bitmap;
import android.graphics.Rect;
import android.os.Bundle;
import android.os.SystemClock;
import android.view.accessibility.AccessibilityNodeInfo;
import android.view.accessibility.AccessibilityWindowInfo;
import java.io.File;
import java.nio.charset.StandardCharsets;
import java.nio.file.Files;
import java.util.function.Predicate;
import org.json.JSONObject;

final class FloatingKeyboardAppearanceDeviceChecks {
    private static final String PREF = "android_floating_keyboard";
    private static final String FIELD = "msime-test-plain";
    private static final String GRIP = "浮动键盘：按住拖动移动位置";
    private static final String SETTINGS = "浮动键盘设置";
    private final DeviceSmoke test;
    private boolean screenshots;

    FloatingKeyboardAppearanceDeviceChecks(DeviceSmoke test) { this.test = test; }

    void run(String mode) throws Exception {
        screenshots = !"check".equals(mode);
        File root = test.getTargetContext().getFilesDir().getCanonicalFile();
        JSONObject options = read(new File(root, "runtime-options.json"));
        File directory = new File(options.getString("preferences_directory")).getCanonicalFile();
        if (!directory.toPath().startsWith(root.toPath())) throw new AssertionError("测试设置目录越界");
        File preferences = new File(directory, "preferences.json");
        File local = new File(root, "bootstrap/state/android-settings.json");
        byte[] oldPreferences = preferences.isFile() ? Files.readAllBytes(preferences.toPath()) : null;
        byte[] oldLocal = local.isFile() ? Files.readAllBytes(local.toPath()) : null;
        JSONObject values = new JSONObject(options.getJSONObject("preferences").toString());
        values.remove(PREF);
        values.put("scheme", "quanpin").put("touch_keyboard_layout", "twenty_six_key")
            .put("default_ime_mode", "english").put("ime_mode_scope", "global");
        long revision = oldPreferences == null ? 0
            : new JSONObject(new String(oldPreferences, StandardCharsets.UTF_8)).getLong("revision");
        try {
            put(preferences, new JSONObject().put("format_version", 1).put("revision", revision + 1).put("preferences", values));
            put(local, new JSONObject().put("version", 1).put("settings", new JSONObject()
                .put("platform.android.floating_keyboard", true)));
            test.restartIme();
            openEditor();
            test.stage = "拖动浮动键盘";
            Rect grip = bounds(test.described(GRIP));
            drag(grip);
            if ("before".equals(mode)) {
                SystemClock.sleep(300);
                if (visibleImeNode(test.described(SETTINGS)))
                    throw new AssertionError("旧版本已存在设置入口");
                shot("before");
                openSettings();
                findSettingsControl(test.key("横屏自动浮动键盘"));
                shot("settings-before");
                return;
            }
            Rect entry = bounds(test.described(SETTINGS));
            Rect movedGrip = bounds(test.described(GRIP));
            if (entry.bottom > movedGrip.top) throw new AssertionError("设置入口没有出现在拖动条上方");
            shot("entry");
            test.tap(test.described(SETTINGS));
            test.stage = "键宽和键高即时变化，编辑器不随键盘重排";
            Rect initialKey = bounds(test.key("q"));
            int editorBottom = editorBottom();
            int imeWindow = imeWindowId();
            setProgress("宽度", 0);
            Rect narrow = bounds(test.key("q"));
            if (narrow.width() >= initialKey.width()) throw new AssertionError("浮动键盘没有收窄");
            checkEditorFrame(imeWindow, editorBottom);
            setProgress("高度", 20);
            Rect shorter = bounds(test.key("q"));
            if (shorter.height() >= narrow.height()) throw new AssertionError("浮动键盘没有变矮");
            checkEditorFrame(imeWindow, editorBottom);
            test.stage = "透明度实时改变合成像素";
            int sampleX = shorter.left + shorter.width() / 4;
            int sampleY = shorter.centerY();
            int opaque = pixel(sampleX, sampleY);
            setProgress("透明度", 55);
            if (opaque == pixel(sampleX, sampleY)) throw new AssertionError("浮动键盘透明度未改变像素");
            checkEditorFrame(imeWindow, editorBottom);
            shot("adjust");
            test.tap(test.key("完成"));
            awaitPreference(preferences, "width_dp", 240);
            awaitPreference(preferences, "height_percent", 70);
            awaitPreference(preferences, "transparency_percent", 55);
            shot("transparent");
            test.stage = "重启后保留外观，停靠后恢复原宽高";
            test.restartIme();
            openEditor();
            Rect restored = bounds(test.key("q"));
            if (restored.width() != shorter.width() || restored.height() != shorter.height())
                throw new AssertionError("重启后浮动宽高没有恢复");
            test.tap(test.described("停靠键盘"));
            Rect docked = bounds(test.key("q"));
            if (visibleImeNode(test.described(GRIP)))
                throw new AssertionError("停靠后仍有浮动拖动条");
            if (docked.width() <= restored.width() || docked.height() <= restored.height())
                throw new AssertionError("浮动宽高影响停靠布局");
            test.stage = "布局页与浮动面板读写同一个透明度";
            openSettings();
            AccessibilityNodeInfo appSlider = findSettingsControl(test.described("浮动键盘透明度")
                .and(node -> node.getRangeInfo() != null));
            if (Math.round(appSlider.getRangeInfo().getCurrent()) != 55)
                throw new AssertionError("布局页未显示浮动面板保存的透明度");
            shot("settings-after");
            setProgress(appSlider, "浮动键盘透明度", 31);
            awaitPreference(preferences, "transparency_percent", 31);
            JSONObject localValues = read(local);
            localValues.getJSONObject("settings").put("platform.android.floating_keyboard", true);
            put(local, localValues);
            test.restartIme();
            openEditor();
            drag(bounds(test.described(GRIP)));
            test.tap(test.described(SETTINGS));
            if (Math.round(test.await(test.described("透明度")).getRangeInfo().getCurrent()) != 31)
                throw new AssertionError("浮动面板未回读布局页保存的透明度");
            test.tap(test.key("完成"));
        } finally {
            test.shellDiscard("am start -W -n app.msime.android/app.msime.android.home.HomeActivity");
            restore(preferences, oldPreferences);
            restore(local, oldLocal);
            test.restartIme();
        }
    }

    private void put(File path, JSONObject value) throws Exception {
        test.publish(path, value.toString().getBytes(StandardCharsets.UTF_8));
    }

    private static JSONObject read(File path) throws Exception {
        return new JSONObject(new String(Files.readAllBytes(path.toPath()), StandardCharsets.UTF_8));
    }

    private void restore(File path, byte[] original) throws Exception {
        if (original == null) Files.deleteIfExists(path.toPath());
        else test.publish(path, original);
    }

    private void openEditor() throws Exception {
        test.shellDiscard("am start -W -f 0x10008000 -n app.msime.android.test/.EditorActivity"
            + " --ez msime_test_editor_probe true");
        test.tap(test.field(FIELD));
    }

    private void openSettings() throws Exception {
        test.shellDiscard("am start -W -f 0x10008000 -n app.msime.android/app.msime.android.home.HomeActivity"
            + " --es msime_open_page KEYBOARD_OPTIONS");
        test.awaitAny(test.key("分离式键盘").or(test.key("按键间距")));
    }

    private AccessibilityNodeInfo findSettingsControl(Predicate<AccessibilityNodeInfo> control) {
        for (int step = 0; step < 14; step++) {
            test.dropStaleNodes();
            for (AccessibilityWindowInfo window : test.automation.getWindows()) {
                AccessibilityNodeInfo node = test.find(window.getRoot(), control.and(AccessibilityNodeInfo::isVisibleToUser));
                if (node != null) return node;
            }
            test.awaitAny(node -> DeviceSmoke.equalsText("app.msime.android", node.getPackageName()) && node.isScrollable())
                .performAction(AccessibilityNodeInfo.ACTION_SCROLL_FORWARD);
            SystemClock.sleep(250);
        }
        throw new AssertionError("布局设置未显示目标控件");
    }

    private Rect bounds(Predicate<AccessibilityNodeInfo> match) {
        Rect result = new Rect();
        test.awaitStableBounds(match).getBoundsInScreen(result);
        return result;
    }

    private int editorBottom() {
        Bundle probe = test.getContext().getContentResolver().call(EditorProbeProvider.URI, "snapshot", FIELD, null);
        if (probe == null || !probe.getBoolean("focused") || !probe.getBoolean("window_focused"))
            throw new AssertionError("预览期间合成编辑器失去输入焦点");
        return probe.getInt("visible_bottom");
    }

    private void checkEditorFrame(int window, int bottom) {
        int currentBottom = editorBottom();
        if (imeWindowId() != window || currentBottom != bottom)
            throw new AssertionError("预览期间输入法窗口被重建或编辑器发生重排：" + bottom + " → " + currentBottom);
    }

    private int imeWindowId() {
        for (AccessibilityWindowInfo window : test.automation.getWindows()) {
            if (window.getType() == AccessibilityWindowInfo.TYPE_INPUT_METHOD) return window.getId();
        }
        throw new AssertionError("输入法窗口未显示");
    }

    private boolean visibleImeNode(Predicate<AccessibilityNodeInfo> match) {
        for (AccessibilityWindowInfo window : test.automation.getWindows()) {
            if (window.getType() == AccessibilityWindowInfo.TYPE_INPUT_METHOD
                    && test.find(window.getRoot(), match) != null) return true;
        }
        return false;
    }

    private void drag(Rect grip) throws Exception {
        int dy = Math.round(44 * test.getTargetContext().getResources().getDisplayMetrics().density);
        test.shellDiscard("input swipe " + grip.centerX() + " " + grip.centerY() + " "
            + grip.centerX() + " " + (grip.centerY() - dy) + " 500");
        SystemClock.sleep(250);
    }

    private void setProgress(String label, float progress) {
        setProgress(test.await(test.described(label)), label, progress);
    }

    private void setProgress(AccessibilityNodeInfo node, String label, float progress) {
        Bundle arguments = new Bundle();
        arguments.putFloat(AccessibilityNodeInfo.ACTION_ARGUMENT_PROGRESS_VALUE, progress);
        if (!node.performAction(AccessibilityNodeInfo.AccessibilityAction.ACTION_SET_PROGRESS.getId(), arguments))
            throw new AssertionError("滑块不接受调整：" + label);
        SystemClock.sleep(250);
    }

    private void awaitPreference(File path, String key, int expected) throws Exception {
        long deadline = SystemClock.uptimeMillis() + 5000;
        do {
            var value = read(path).getJSONObject("preferences").optJSONObject(PREF);
            if (value != null && value.optInt(key, -1) == expected) return;
            SystemClock.sleep(100);
        } while (SystemClock.uptimeMillis() < deadline);
        throw new AssertionError("未保存 " + key + "=" + expected);
    }

    private int pixel(int x, int y) {
        Bitmap screen = test.automation.takeScreenshot();
        if (screen == null) throw new AssertionError("截图不可用");
        try {
            if (screen.getConfig() != Bitmap.Config.HARDWARE) return screen.getPixel(x, y);
            Bitmap copy = screen.copy(Bitmap.Config.ARGB_8888, false);
            try { return copy.getPixel(x, y); }
            finally { copy.recycle(); }
        }
        finally { screen.recycle(); }
    }

    private void shot(String name) throws Exception {
        if (screenshots) test.shellDiscard("screencap -p /data/local/tmp/msime-12503-" + name + ".png");
    }
}
