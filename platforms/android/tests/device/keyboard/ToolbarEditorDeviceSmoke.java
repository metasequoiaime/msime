package app.msime.android.test;

import android.graphics.Rect;
import android.os.Build;
import android.os.Bundle;
import android.view.accessibility.AccessibilityNodeInfo;

/** 真实长按和功能面板菜单在键盘里打开工具栏图标面板；设置页嵌着同一个面板。 */
public final class ToolbarEditorDeviceSmoke extends DeviceSmoke {
    private boolean historyOnly;
    private boolean editActionsOnly;

    @Override public void onCreate(Bundle arguments) {
        historyOnly = arguments != null && "true".equals(arguments.getString("history-only"));
        editActionsOnly = arguments != null && "true".equals(arguments.getString("edit-actions-only"));
        super.onCreate(arguments);
    }

    @Override protected String successDescription() {
        if (editActionsOnly) return "编辑动作显隐、排序、剪切、复制、粘贴与密码框限制";
        if (historyOnly) return "native undo/redo switches, persistence, editor history, field isolation and password guard";
        return Build.VERSION.SDK_INT < 30
            ? "physical brand and skin long presses open the in-keyboard toolbar editor; native undo/redo switches, persistence, editor history, field isolation and password guard"
            : "physical brand and skin long presses and menu entry open the in-keyboard toolbar editor, settings route embeds it; native undo/redo switches, persistence, editor history, field isolation and password guard";
    }

    @Override protected void runChecks() throws Exception {
        if (editActionsOnly) {
            new ToolbarHistoryDeviceChecks(this).runEditActions();
            return;
        }
        if (historyOnly) {
            new ToolbarHistoryDeviceChecks(this).run();
            return;
        }
        stage = "existing keyboard settings page";
        shellDiscard("am start -W -f 0x10008000 -n app.msime.android/app.msime.android.home.HomeActivity --es msime_open_page KEYBOARD_OPTIONS");
        await(node -> equalsText("英文自动大写", node.getText()));

        stage = "physical brand long press";
        openKeyboard();
        longPress("更多");
        awaitPanel();

        stage = "close toolbar panel";
        tap(described("完成"));
        await(described("键盘快捷栏"));

        stage = "physical skin long press";
        longPress("皮肤");
        awaitPanel();
        tap(described("完成"));

        // API 28 的系统无障碍树不暴露功能面板；该系统仍覆盖真实长按与原生设置。
        if (Build.VERSION.SDK_INT >= 30) {
            stage = "menu toolbar editor entry";
            openKeyboard();
            tap(key("更多"));
            showTool("编辑工具栏");
            tap(tool("编辑工具栏"));
            awaitPanel();
        }
        new ToolbarHistoryDeviceChecks(this).run();
        new ToolbarHistoryDeviceChecks(this).runEditActions();
    }

    private void openKeyboard() throws Exception {
        shellDiscard("am start -W -f 0x10008000 -n app.msime.android.test/app.msime.android.test.EditorActivity");
        tap(field("msime-test-plain"));
        await(described("键盘快捷栏"));
    }

    private void longPress(String label) throws Exception {
        Rect bounds = new Rect();
        awaitStableBounds(key(label)).getBoundsInScreen(bounds);
        shellDiscard("input swipe " + bounds.centerX() + " " + bounds.centerY()
            + " " + bounds.centerX() + " " + bounds.centerY() + " 800");
    }

    private void awaitPanel() {
        await(described("编辑工具栏面板"));
        awaitAny(node -> equalsText("恢复默认", node.getText()))
            .performAction(AccessibilityNodeInfo.AccessibilityAction.ACTION_SHOW_ON_SCREEN.getId());
        await(node -> equalsText("恢复默认", node.getText()));
        dropStaleNodes();
        for (var window : automation.getWindows()) {
            if (find(window.getRoot(), described("键盘快捷栏").and(AccessibilityNodeInfo::isVisibleToUser)
                    .and(AccessibilityNodeInfo::isImportantForAccessibility)) != null)
                throw new AssertionError("The keyboard under the toolbar panel is still exposed to accessibility");
        }
    }
}
