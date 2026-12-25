package app.msime.android;

import android.os.Build;
import android.view.ViewTreeObserver;
import android.widget.Button;
import android.widget.LinearLayout;

/**
 * 工具栏上的「单手模式」按钮，默认不显示。点按与功能面板「单手模式」磁贴是同一个动作（{@link MSIMEInputService#toggleOneHanded}）；分离式或浮动键盘时选中态熄灭、按钮置灰，存着的取值不变。单手让工具栏变窄，排在后面的按钮会被挤出可见区，所以单手开始生效、关掉单手和单手状态下弹出键盘时把它滚回来。
 */
final class ImeOneHandedShortcut {
    private final MSIMEInputService s;
    final Button button;
    private boolean wasOn;
    private boolean wasActive;

    ImeOneHandedShortcut(MSIMEInputService s, LinearLayout row) {
        this.s = s;
        button = s.shortcutButton(row, ToolbarOrderPolicy.Item.ONE_HAND.label,
            KeyboardShortcutIconPolicy.Icon.ONE_HAND, () -> s.toggleOneHanded(false));
        ViewPolicy.setUiDescription(button, ToolbarOrderPolicy.Item.ONE_HAND.label);
    }

    static boolean available(MSIMEInputService s) {
        return !s.splitKeyboardDrawn() && !s.floatingDrawn();
    }

    boolean enabledInSettings() {
        return s.localSettings.bool(AndroidLocalSettings.TOOLBAR_ONE_HAND);
    }

    void update() {
        ViewPolicy.setVisible(button, s.toolbarItemVisible(enabledInSettings(), ToolbarOrderPolicy.Item.ONE_HAND));
        boolean on = ImeFrame.oneHanded(s.oneHandedMode);
        boolean active = ImeFrame.oneHanded(ImeFrame.effectiveOneHanded(s));
        if (active && !wasActive || wasOn && !on) reveal();
        wasOn = on;
        wasActive = active;
        ViewPolicy.setSelected(button, active);
        ViewPolicy.setEnabled(button, available(s));
        if (Build.VERSION.SDK_INT >= 30) button.setStateDescription(active ? "已开启" : "已关闭");
    }

    void windowShown() {
        if (ImeFrame.oneHanded(ImeFrame.effectiveOneHanded(s))) reveal();
    }

    /** 只在这一次布局完成后滚一次，之后使用者怎么横划都不再干预。从头滚起，退出单手后不停在收窄时的位置上。 */
    private void reveal() {
        button.getViewTreeObserver().addOnPreDrawListener(new ViewTreeObserver.OnPreDrawListener() {
            @Override public boolean onPreDraw() {
                button.getViewTreeObserver().removeOnPreDrawListener(this);
                if (button.getParent() == s.shortcutBar && button.isShown()) {
                    s.shortcutScroll.scrollTo(Math.max(0, button.getRight() - s.shortcutScroll.getWidth()), 0);
                }
                return true;
            }
        });
    }
}
