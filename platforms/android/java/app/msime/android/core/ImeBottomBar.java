package app.msime.android;

import app.msime.android.LayoutPolicy;


import android.app.Dialog;
import android.content.res.Configuration;
import android.graphics.Color;
import android.graphics.Rect;
import android.os.Build;
import android.view.Gravity;
import android.view.MotionEvent;
import android.view.View;
import android.view.ViewGroup;
import android.view.ViewConfiguration;
import android.view.Window;
import android.view.WindowInsets;
import android.view.inputmethod.InputMethodManager;
import android.widget.Button;
import android.widget.FrameLayout;
import android.widget.LinearLayout;
import android.widget.TextView;

/**
 * 键盘底栏（{@link KeyboardBottomBarPolicy}）：垫在键区下面、导航栏上面的一条，左边切换输入法或常用语，右边剪贴板，中间左右滑动移动光标。
 *
 * <p>底栏不在键盘的竖向一列里，而是叠在外框（{@link MSIMEInputService#keyboardSurface}）底部：画着的时候键盘列的底部内边距在导航栏那一截之上再加一条底栏的高度，底栏就落在这段内边距里。外框的各个覆盖面板按键盘列的底部内边距让出底边（见 `PanelSurface`），所以剪贴板、表情这些面板打开时底栏仍露在下面，点剪贴板按钮可以直接关上面板。
 */
final class ImeBottomBar {
    private final MSIMEInputService s;
    private LinearLayout bar;
    private KeyboardShortcutButton switchButton;
    private KeyboardShortcutButton phraseButton;
    private KeyboardShortcutButton clipboardButton;
    private TextView track;
    /** 中间滑动区自己的光标移动状态，与空格键的互不干扰。 */
    private final SpaceCursorMovement movement = new SpaceCursorMovement();
    /** 键盘视图收到的系统栏 inset（像素）。 */
    private final Rect insets = new Rect();
    /** 屏幕底部导航栏与系统手势区的高度（像素），见 {@link #readInsets}。 */
    private int navigationBottom;
    private int gestureBottom;
    private boolean navigationKnown;

    ImeBottomBar(MSIMEInputService s) {
        this.s = s;
    }

    /** 建好底栏并叠到外框底部；每次 onCreateInputView 新建控件后调用一次。 */
    void build(MSIMEInputService.PanelSurface surface) {
        bar = LayoutPolicy.row(s);
        ViewPolicy.setCenteredVertically(bar);
        bar.setContentDescription("键盘底栏");
        // 系统的输入法选择框，与 Android 自己画在导航栏里的切换按钮一致；只装了一个别的输入法时也能用，组字不结束，理由见 bindInputMethodPicker。
        switchButton = new KeyboardShortcutButton(s, KeyboardShortcutIconPolicy.Icon.GLOBE);
        switchButton.setBesideMaterial(true);
        ViewPolicy.setAllCapsFalse(switchButton);
        switchButton.setText("切换输入法");
        switchButton.setContentDescription("切换输入法");
        s.keyId(switchButton, "SoftGlobe");
        s.imeStyler.styleButton(switchButton, true);
        s.bindCountedAction(switchButton, this::showInputMethodPicker);
        bar.addView(switchButton, buttonParams());
        phraseButton = new KeyboardShortcutButton(s, KeyboardShortcutIconPolicy.Icon.PHRASE);
        ViewPolicy.setAllCapsFalse(phraseButton);
        phraseButton.setText("常用语");
        phraseButton.setContentDescription("底栏常用语");
        s.imeStyler.styleButton(phraseButton, true);
        s.bindCountedAction(phraseButton,
            s.imeToolbar.panelToggle(() -> s.phraseScroll, s.imePanels::showCommonPhrases));
        s.bindInputMethodPicker(phraseButton);
        bar.addView(phraseButton, buttonParams());
        track = new TextView(s);
        ViewPolicy.setCentered(track);
        KeyboardTypographyPolicy.setKeyTextSize(track, 12);
        track.setContentDescription("左右滑动移动光标");
        bindCursorTrack(track);
        bar.addView(track, LayoutPolicy.weightedMatchParentParams(1));
        clipboardButton = new KeyboardShortcutButton(s, KeyboardShortcutIconPolicy.Icon.CLIPBOARD);
        ViewPolicy.setAllCapsFalse(clipboardButton);
        clipboardButton.setText("剪贴板");
        clipboardButton.setContentDescription("剪贴板");
        s.imeStyler.styleButton(clipboardButton, true);
        s.bindCountedAction(clipboardButton,
            s.imeToolbar.panelToggle(() -> s.clipboardSurface, s.imePanels::showClipboardHistory));
        bar.addView(clipboardButton, buttonParams());
        ViewPolicy.hide(bar);
        FrameLayout.LayoutParams params = new FrameLayout.LayoutParams(
            FrameLayout.LayoutParams.MATCH_PARENT, s.pixels(KeyboardBottomBarPolicy.BAR_HEIGHT_DP),
            Gravity.BOTTOM);
        // 外框会把非 fullBleed 子视图的底边距改成键盘列的底部内边距，底栏的底边距由这里自己定。
        surface.fullBleed.add(bar);
        surface.addView(bar, params);
    }

    private LinearLayout.LayoutParams buttonParams() {
        LinearLayout.LayoutParams params = LayoutPolicy.linearParamsPx(s.pixels(56),
            LinearLayout.LayoutParams.MATCH_PARENT);
        params.setMarginStart(s.pixels(8));
        params.setMarginEnd(s.pixels(8));
        return params;
    }

    private void showInputMethodPicker() {
        InputMethodManager manager = s.getSystemService(InputMethodManager.class);
        if (manager != null) manager.showInputMethodPicker();
    }

    /** 中间滑动区：横向越过触摸阈值后先结束组字，之后每 12 dp 移一格光标，与空格键拖动同一套步长。 */
    private void bindCursorTrack(View view) {
        final float[] originX = new float[1];
        final boolean[] dragging = new boolean[1];
        final int touchSlop = ViewConfiguration.get(s).getScaledTouchSlop();
        view.setOnTouchListener((ignored, event) -> {
            switch (event.getActionMasked()) {
                case MotionEvent.ACTION_DOWN -> {
                    originX[0] = event.getX();
                    dragging[0] = false;
                    movement.cancel();
                    view.getParent().requestDisallowInterceptTouchEvent(true);
                }
                case MotionEvent.ACTION_MOVE -> {
                    if (!dragging[0]) {
                        if (Math.abs(event.getX() - originX[0]) <= touchSlop || s.connection == null) return true;
                        s.command(2);
                        movement.begin(originX[0], s.connection);
                        dragging[0] = movement.isActive();
                        if (dragging[0]) track.setText("移动光标");
                    }
                    if (dragging[0]) {
                        s.imeBottomRow.moveEditorCursor(movement.advance(event.getX(), s.connection, s.pixels(12)));
                        if (!movement.isActive()) endDrag(dragging);
                    }
                }
                case MotionEvent.ACTION_UP, MotionEvent.ACTION_CANCEL -> {
                    view.getParent().requestDisallowInterceptTouchEvent(false);
                    endDrag(dragging);
                }
                default -> { }
            }
            return true;
        });
    }

    private void endDrag(boolean[] dragging) {
        dragging[0] = false;
        movement.cancel();
        track.setText("");
    }

    /**
     * 键盘视图收到新的 insets 时调用：记下视图的系统栏 inset，再读屏幕底部导航栏与系统手势区的高度。
     *
     * <p>导航栏高度从输入法窗口的 WindowMetrics 取，与键盘视图收到的 inset 取较大的那个。Android 14 及以前输入法窗口默认停在导航栏上方，视图收到的底部 inset 是 0，只看它会把三键导航当成没有导航栏；WindowMetrics 按整块屏幕的范围算，导航栏总在里面。Android 11 及以前没有可靠的屏幕 WindowMetrics，改用 stable inset 和手势 inset 判断三键导航与手势导航。
     */
    @SuppressWarnings("deprecation")
    void readInsets(WindowInsets viewInsets) {
        insets.set(WindowLayout.systemBars(viewInsets));
        navigationKnown = false;
        if (Build.VERSION.SDK_INT < 31) {
            int navigation = viewInsets.getSystemWindowInsetBottom();
            navigation = Math.max(navigation, viewInsets.getStableInsetBottom());
            int gesture = navigation;
            if (Build.VERSION.SDK_INT >= 29) {
                gesture = Math.max(gesture, viewInsets.getSystemGestureInsets().bottom);
            }
            navigationBottom = navigation;
            gestureBottom = gesture;
            navigationKnown = true;
            return;
        }
        int navigation = viewInsets.getInsets(WindowInsets.Type.navigationBars()).bottom;
        int gesture = viewInsets.getInsets(WindowInsets.Type.mandatorySystemGestures()).bottom;
        Dialog dialog = s.getWindow();
        Window window = dialog == null ? null : dialog.getWindow();
        if (window != null) {
            WindowInsets screen = window.getWindowManager().getCurrentWindowMetrics().getWindowInsets();
            navigation = BoundsPolicy.atLeast(navigation, screen.getInsets(WindowInsets.Type.navigationBars()).bottom);
            gesture = BoundsPolicy.atLeast(gesture, screen.getInsets(WindowInsets.Type.mandatorySystemGestures()).bottom);
            // 只有视图的 inset 时同样分不出三键导航，窗口还没建好就先不画。
            navigationKnown = true;
        }
        navigationBottom = navigation;
        gestureBottom = gesture;
    }

    /** 键盘视图收到的系统栏 inset（像素）。 */
    Rect insets() {
        return insets;
    }

    /** 底栏此刻画不画（{@link KeyboardBottomBarPolicy#shown}）。 */
    boolean shown() {
        if (bar == null) return false;
        return KeyboardBottomBarPolicy.shown(s.localSettings.bool(AndroidLocalSettings.BOTTOM_BAR),
            systemDrawsImeButtons(), navigationKnown, s.floatingDrawn(), s.hardwareKeysCollapsed(), phoneLandscape(),
            DimensionPolicy.fromPixels(s, navigationBottom), s.localSettings.bool(AndroidLocalSettings.BOTTOM_BAR_PHRASE));
    }

    /** 手机（`smallestScreenWidthDp` < 600）横屏：底栏、底部抬高和「键盘调整」的宽度与位置都不生效。 */
    boolean phoneLandscape() {
        Configuration configuration = s.getResources().getConfiguration();
        return configuration.orientation == Configuration.ORIENTATION_LANDSCAPE
            && !KeyboardFormFactorPolicy.expanded(configuration.smallestScreenWidthDp);
    }

    /**
     * 系统是否自己在输入法窗口底部画了收起和切换按钮。Android 13 起原生系统在手势导航下把这一条（`android.inputmethodservice.navigationbar.NavigationBarFrame`）直接加在输入法窗口的 decor 下，三键导航或系统不画时它不存在或不可见。没有公开接口能问，只能按类名看 decor 的直接子视图；国产系统不画这条时，这里是假。
     */
    private boolean systemDrawsImeButtons() {
        Dialog dialog = s.getWindow();
        Window window = dialog == null ? null : dialog.getWindow();
        if (window == null || !(window.peekDecorView() instanceof ViewGroup decor)) return false;
        for (int index = 0; index < decor.getChildCount(); index++) {
            View child = decor.getChildAt(index);
            if (KeyboardBottomBarPolicy.systemImeButtonsDrawn(ViewPolicy.isVisible(child), child.getHeight())
                    && "NavigationBarFrame".equals(child.getClass().getSimpleName())) return true;
        }
        return false;
    }

    /**
     * 按当前状态给键盘列套底部内边距并摆放底栏：浮动（以及候选栏跟随光标）时四边都不留；停靠时留出系统栏，底栏画着时底部再加上底栏和它下面让出的手势区，再补足用户选择的留白高度。insets 变化和每次 render 都调用，状态没变时不触发重新布局。
     *
     * @param keyboard 键盘的竖向一列
     */
    void apply(LinearLayout keyboard) {
        if (keyboard == null) return;
        if (s.overlayDrawn()) {
            if (bar != null) ViewPolicy.hide(bar);
            s.imePanelLayout.applyBottomInset(keyboard, bar, false, PanelGeometry.BottomInset.NONE, 0, 0, 0);
            return;
        }
        boolean shown = shown();
        int margin = shown ? KeyboardBottomBarPolicy.barBottomPx(insets.bottom, navigationBottom, gestureBottom) : 0;
        // 底栏计入目标高度，额外空白只抬高键区，覆盖面板同样让出这段内边距；「键盘调整」期间按预览的抬高。
        PanelGeometry.BottomInset inset = PanelGeometry.bottomInset(false, insets.bottom, shown, margin,
            s.pixels(KeyboardBottomBarPolicy.BAR_HEIGHT_DP), s.pixels(s.keyboardLiftDp(shown)));
        s.imePanelLayout.applyBottomInset(keyboard, bar, shown, inset, insets.left, insets.top, insets.right);
        if (bar != null) {
            boolean phrase = s.localSettings.bool(AndroidLocalSettings.BOTTOM_BAR_PHRASE);
            ViewPolicy.setVisibleIfChanged(switchButton, !phrase);
            ViewPolicy.setVisibleIfChanged(phraseButton, phrase);
            ViewPolicy.setVisibleIfChanged(bar, shown);
        }
    }

    /** 「键盘调整」打开期间底栏和键区一样只是预览，读屏不进去；关上后交还。 */
    void setImportantForAccessibility(int mode) {
        if (bar != null && bar.getImportantForAccessibility() != mode) bar.setImportantForAccessibility(mode);
    }

    /** 每次 render 末尾按皮肤给两个按钮上色；面板开着时对应的按钮画成选中。 */
    void style(int iconColor, int activeIconColor, int activeBackgroundColor) {
        if (bar == null) return;
        for (KeyboardShortcutButton button : new KeyboardShortcutButton[] {switchButton, phraseButton, clipboardButton}) {
            button.setActiveFill(activeBackgroundColor);
            button.setIconColors(iconColor, activeIconColor);
        }
        ViewPolicy.setSelected(phraseButton, ViewPolicy.isVisible(s.phraseScroll));
        ViewPolicy.setSelected(clipboardButton,
            ViewPolicy.isVisible(s.clipboardSurface));
        ViewPolicy.setTextColor(track, Color.argb(160, Color.red(iconColor), Color.green(iconColor),
            Color.blue(iconColor)));
    }
}
