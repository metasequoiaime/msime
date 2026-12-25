package app.msime.android.test;

import android.graphics.Rect;
import android.os.Bundle;
import android.os.SystemClock;
import android.view.accessibility.AccessibilityNodeInfo;
import java.io.File;
import java.nio.charset.StandardCharsets;
import java.nio.file.Files;
import org.json.JSONArray;
import org.json.JSONObject;

/** 工具栏编辑套件的撤销/重做切片，复用入口以保持 instrumentation 数量不超过系统上限。 */
final class ToolbarHistoryDeviceChecks {
    private final DeviceSmoke t;

    ToolbarHistoryDeviceChecks(DeviceSmoke test) { t = test; }

    void run() throws Exception {
        File root = t.getTargetContext().getFilesDir().getCanonicalFile();
        JSONObject options = read(new File(root, "runtime-options.json"));
        File preferences = new File(options.getString("preferences_directory"), "preferences.json").getCanonicalFile();
        if (!preferences.toPath().startsWith(root.toPath())) throw new AssertionError("Preferences escaped sandbox");
        File local = new File(root, "bootstrap/state/android-settings.json");
        byte[] original = bytes(preferences), originalLocal = bytes(local);
        JSONObject values = new JSONObject((original == null ? options : read(preferences))
            .getJSONObject("preferences").toString())
            .put("scheme", "quanpin").put("touch_keyboard_layout", "twenty_six_key")
            .put("touch_toolbar", new JSONObject().put("emoji", false).put("clipboard", false).put("skin", false)
                .put("undo", false).put("redo", false))
            .put("touch_keyboard_schemes", new JSONObject().put("enabled", new JSONArray().put("quanpin"))
                .put("selected", "quanpin"));
        JSONObject settings = new JSONObject().put("version", 1).put("settings", new JSONObject()
            .put("platform.android.toolbar_hidden", false).put("platform.android.toolbar_phrase", false)
            .put("platform.android.toolbar_scheme", false).put("platform.android.toolbar_order", "undo,redo")
            .put("platform.android.clipboard_suggestion", false));
        try {
            t.stage = "history preferences";
            t.publish(preferences, new JSONObject().put("format_version", 1)
                .put("revision", original == null ? 1 : read(preferences).getLong("revision") + 1)
                .put("preferences", values).toString().getBytes(StandardCharsets.UTF_8));
            t.publish(local, settings.toString().getBytes(StandardCharsets.UTF_8));
            t.restartIme();
            t.stage = "history native toolbar switches";
            openSettings();
            t.setToolbarShortcut("撤销", true);
            awaitSetting(preferences, "undo", true);
            t.setToolbarShortcut("重做", true);
            awaitSetting(preferences, "redo", true);
            // 排序也通过产品页面保存；新按钮位于最前面，便于窄屏实际操作。
            openSettings();
            // 读屏的排序路径：先「前移」再「后移」，停在重做在撤销前面。
            t.moveToolbarShortcut("撤销", "前移");
            t.moveToolbarShortcut("撤销", "后移");
            t.awaitAny(t.describedPrefix("撤销，第 2 项"));
            if (!read(local).getJSONObject("settings").getString("platform.android.toolbar_order").startsWith("redo,undo,"))
                throw new AssertionError("Native history ordering was not saved");
            t.restartIme();
            t.shellDiscard("am start -W -f 0x10008000 -n app.msime.android.test/app.msime.android.test.HistoryEditorActivity");
            t.tap(t.field("history-first"));
            t.await(t.key("撤销"));
            Rect undo = bounds(t.await(t.key("撤销"))), redo = bounds(t.await(t.key("重做")));
            if (redo.centerX() >= undo.centerX()) throw new AssertionError("History order was not restored after restart");
            t.stage = "history native Chinese commit";
            for (String letter : new String[] {"n", "i", "h", "a", "o"}) t.tap(t.key(letter));
            t.tap(t.key("空格"));
            text("history-first", "你好");
            t.stage = "history native commit undo returns precommit spelling";
            t.tap(t.key("撤销"));
            text("history-first", "ni'hao");
            t.stage = "history native commit redo";
            t.tap(t.key("重做"));
            text("history-first", "你好");
            t.stage = "history deletion";
            t.tap(t.key("⌫"));
            text("history-first", "你");
            t.stage = "history deletion undo";
            t.tap(t.key("撤销"));
            text("history-first", "你好");
            t.stage = "history deletion redo";
            t.tap(t.key("重做"));
            text("history-first", "你");
            // 新提交会清空编辑器的重做分支，不能由输入法私下重放旧内容。
            t.tap(t.key("撤销"));
            text("history-first", "你好");
            for (String letter : new String[] {"n", "i", "h", "a", "o"}) t.tap(t.key(letter));
            t.tap(t.key("空格"));
            t.stage = "history new edit clears redo";
            text("history-first", "你好你好");
            t.tap(t.key("重做"));
            text("history-first", "你好你好");
            t.stage = "history new editor cannot restore previous editor";
            t.tap(t.field("history-second"));
            t.tap(t.key("重做"));
            t.tap(t.key("撤销"));
            text("history-second", "");
            text("history-first", "你好你好");
            t.stage = "history unsupported editor remains unchanged";
            t.tap(t.field("history-unsupported"));
            t.tap(t.key("撤销"));
            t.tap(t.key("重做"));
            text("history-unsupported", "");
            t.stage = "history password controls disabled";
            t.tap(t.field("history-password"));
            t.await(t.key("撤销").and(node -> !node.isEnabled()));
            t.await(t.key("重做").and(node -> !node.isEnabled()));
            t.stage = "history native switch off";
            openSettings();
            t.setToolbarShortcut("撤销", false);
            awaitSetting(preferences, "undo", false);
            t.restartIme();
            t.shellDiscard("am start -W -f 0x10008000 -n app.msime.android.test/app.msime.android.test.HistoryEditorActivity");
            t.tap(t.field("history-first"));
            t.await(t.key("重做").and(AccessibilityNodeInfo::isEnabled));
            for (var window : t.automation.getWindows())
                if (t.find(window.getRoot(), t.key("撤销").and(AccessibilityNodeInfo::isVisibleToUser)) != null)
                    throw new AssertionError("Disabled undo shortcut remained visible");
        } finally {
            restore(preferences, original);
            restore(local, originalLocal);
            t.restartIme();
        }
    }

    /** 通过原生设置开启四个编辑动作，重排后在真实输入框上检查菜单动作。 */
    void runEditActions() throws Exception {
        File local = new File(t.getTargetContext().getFilesDir(), "bootstrap/state/android-settings.json");
        byte[] original = bytes(local);
        JSONObject settings = new JSONObject().put("version", 1).put("settings", new JSONObject()
            .put("platform.android.toolbar_order", "select_all,copy,cut,paste")
            .put("platform.android.clipboard_suggestion", false));
        try {
            t.stage = "toolbar edit actions disabled";
            t.publish(local, settings.toString().getBytes(StandardCharsets.UTF_8));
            t.restartIme();
            openEditor();
            t.shellDiscard("screencap -p /data/local/tmp/msime-12356-before.png");
            t.stage = "toolbar edit actions native switches";
            openSettings();
            // 新加的按钮排在远离常驻的一端，按这个次序加入后是 全选、复制、剪切、粘贴。
            for (String label : new String[] {"粘贴", "剪切", "复制", "全选"}) t.setToolbarShortcut(label, true);
            t.moveToolbarShortcut("复制", "后移");
            t.awaitAny(t.describedPrefix("复制，第 3 项"));
            t.restartIme();
            t.stage = "toolbar edit actions order";
            openEditor();
            int previous = -1;
            for (String label : new String[] {"全选", "剪切", "复制", "粘贴"}) {
                int x = bounds(t.awaitStableBounds(t.described(label))).centerX();
                if (x <= previous) throw new AssertionError("编辑动作未按保存顺序显示：" + label);
                previous = x;
            }
            t.shellDiscard("screencap -p /data/local/tmp/msime-12356-after.png");
            t.stage = "toolbar select copy paste";
            // 直接准备已上屏的文本，避免系统按键事件进入实体键盘组字。
            Bundle text = new Bundle();
            text.putCharSequence(AccessibilityNodeInfo.ACTION_ARGUMENT_SET_TEXT_CHARSEQUENCE, "abc");
            if (!t.await(t.field("history-first")).performAction(AccessibilityNodeInfo.ACTION_SET_TEXT, text))
                throw new AssertionError("无法准备合成文本");
            text("history-first", "abc");
            t.tap(t.described("全选"));
            t.tap(t.described("复制"));
            t.tap(t.field("history-second"));
            t.tap(t.described("粘贴"));
            text("history-second", "abc");
            text("history-first", "abc");
            t.stage = "toolbar select cut paste";
            t.tap(t.described("全选"));
            t.tap(t.described("剪切"));
            text("history-second", "");
            t.tap(t.described("粘贴"));
            text("history-second", "abc");
            t.stage = "toolbar password";
            t.tap(t.field("history-password"));
            t.await(t.described("剪切").and(node -> !node.isEnabled()));
            t.await(t.described("复制").and(node -> !node.isEnabled()));
        } finally {
            restore(local, original);
            t.restartIme();
        }
    }

    private void openEditor() throws Exception {
        t.shellDiscard("am start -W -f 0x10008000 -n app.msime.android.test/app.msime.android.test.HistoryEditorActivity");
        t.tap(t.field("history-first"));
        t.awaitStableBounds(t.described("键盘快捷栏"));
    }

    private void restore(File file, byte[] contents) throws Exception {
        if (contents == null) Files.deleteIfExists(file.toPath());
        else t.publish(file, contents);
    }

    private void text(String field, String expected) {
        t.dropStaleNodes();
        t.await(t.field(field).and(node -> node.refresh() && (expected.isEmpty()
            ? node.isShowingHintText() || node.getText() == null || node.getText().length() == 0
            : DeviceSmoke.equalsText(expected, node.getText()))));
    }

    private void openSettings() throws Exception {
        t.shellDiscard("am start -W -f 0x10008000 -n app.msime.android/app.msime.android.home.HomeActivity --es msime_open_page TOOLBAR_EDITOR");
        t.dropStaleNodes();
        t.await(node -> DeviceSmoke.equalsText("编辑工具栏", node.getText()));
    }

    private static void awaitSetting(File file, String key, boolean expected) throws Exception {
        long deadline = SystemClock.uptimeMillis() + 15000;
        do {
            if (read(file).getJSONObject("preferences").getJSONObject("touch_toolbar").optBoolean(key, !expected) == expected) return;
            SystemClock.sleep(100);
        } while (SystemClock.uptimeMillis() < deadline);
        throw new AssertionError("Native history switch did not persist");
    }

    private static Rect bounds(AccessibilityNodeInfo node) {
        Rect rect = new Rect(); node.getBoundsInScreen(rect); return rect;
    }
    private static JSONObject read(File file) throws Exception {
        return new JSONObject(new String(Files.readAllBytes(file.toPath()), StandardCharsets.UTF_8));
    }
    private static byte[] bytes(File file) throws Exception { return file.isFile() ? Files.readAllBytes(file.toPath()) : null; }
}
