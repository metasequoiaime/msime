package app.msime.android.test;

import android.graphics.Rect;
import android.os.SystemClock;
import android.view.accessibility.AccessibilityNodeInfo;
import java.io.File;
import java.nio.charset.StandardCharsets;
import java.nio.file.Files;
import org.json.JSONObject;

/** 工具栏「单手模式」按钮：默认不显示；打开后点按进入、退出单手，点按后整个按钮露在外面，工具多到一排放不下时重新弹出键盘也滚回可见区；浮动键盘时置灰且不改存着的取值。 */
final class ToolbarOneHandedDeviceChecks {
    private final DeviceSmoke t;

    ToolbarOneHandedDeviceChecks(DeviceSmoke test) { t = test; }

    void run() throws Exception {
        File local = new File(t.getTargetContext().getFilesDir(), "bootstrap/state/android-settings.json");
        byte[] original = local.isFile() ? Files.readAllBytes(local.toPath()) : null;
        try {
            t.stage = "one-handed button hidden by default";
            open(local, new JSONObject());
            if (shown()) throw new AssertionError("单手模式按钮默认不应显示");
            t.stage = "one-handed button enters and leaves";
            open(local, new JSONObject().put("platform.android.toolbar_one_hand", true));
            int width = width(t.awaitStableBounds(t.described("单手模式")));
            t.tap(t.described("单手模式").and(node -> !node.isSelected()));
            awaitWhole(true, width);
            t.await(t.described("退出单手模式"));
            if (!"right".equals(mode(local))) throw new AssertionError("单手模式没有写入右侧");
            t.tap(t.described("单手模式"));
            awaitWhole(false, width);
            if (!"off".equals(mode(local))) throw new AssertionError("单手模式没有关闭");
            t.stage = "one-handed button scrolled back into view when the keyboard reappears";
            JSONObject crowded = new JSONObject().put("platform.android.toolbar_one_hand", true)
                .put("platform.android.one_handed", "right");
            for (String tool : new String[] {"floating", "text_edit", "select_all", "cut", "copy", "paste"})
                crowded.put("platform.android.toolbar_" + tool, true);
            open(local, crowded);
            awaitWhole(true, width);
            t.await(t.described("可滑动键盘工具").and(AccessibilityNodeInfo::isScrollable));
            scrollToStart();
            if (shown()) throw new AssertionError("滚回最左后单手按钮应在可见区之外");
            show();
            awaitWhole(true, width);
            t.stage = "one-handed button disabled while floating";
            open(local, new JSONObject().put("platform.android.toolbar_one_hand", true)
                .put("platform.android.one_handed", "left").put("platform.android.floating_keyboard", true)
                .put("platform.android.toolbar_order", "one_hand"));
            t.await(t.described("单手模式").and(node -> !node.isEnabled() && !node.isSelected()));
            if (!"left".equals(mode(local))) throw new AssertionError("浮动键盘不应改动单手取值");
        } finally {
            if (original == null) Files.deleteIfExists(local.toPath());
            else t.publish(local, original);
            t.restartIme();
        }
    }

    private void open(File local, JSONObject values) throws Exception {
        t.publish(local, new JSONObject().put("version", 1)
            .put("settings", values.put("platform.android.clipboard_suggestion", false))
            .toString().getBytes(StandardCharsets.UTF_8));
        t.restartIme();
        show();
    }

    private void show() throws Exception {
        t.shellDiscard("input keyevent KEYCODE_HOME");
        t.shellDiscard("am start -W -f 0x10008000 -n app.msime.android.test/app.msime.android.test.EditorActivity");
        t.tap(t.field("msime-test-plain"));
        t.awaitStableBounds(t.described("键盘快捷栏"));
    }

    private void scrollToStart() {
        for (int page = 0; page < 8; page++) {
            t.dropStaleNodes();
            if (!t.await(t.described("可滑动键盘工具"))
                    .performAction(AccessibilityNodeInfo.ACTION_SCROLL_BACKWARD)) break;
            SystemClock.sleep(600);
        }
        t.dropStaleNodes();
    }

    private boolean shown() {
        for (var window : t.automation.getWindows())
            if (t.find(window.getRoot(), t.described("单手模式").and(AccessibilityNodeInfo::isVisibleToUser)) != null)
                return true;
        return false;
    }

    private void awaitWhole(boolean selected, int width) {
        t.dropStaleNodes();
        t.await(t.described("单手模式").and(node -> node.refresh() && node.isSelected() == selected
            && width(node) == width));
    }

    private static int width(AccessibilityNodeInfo node) {
        Rect bounds = new Rect();
        node.getBoundsInScreen(bounds);
        return bounds.width();
    }

    private static String mode(File local) throws Exception {
        return new JSONObject(new String(Files.readAllBytes(local.toPath()), StandardCharsets.UTF_8))
            .getJSONObject("settings").optString("platform.android.one_handed", "off");
    }
}
