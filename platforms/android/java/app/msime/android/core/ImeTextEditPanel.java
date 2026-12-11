package app.msime.android;

import app.msime.android.LayoutPolicy;

import android.content.ClipData;
import android.content.ClipboardManager;
import android.os.SystemClock;
import android.view.KeyCharacterMap;
import android.view.KeyEvent;
import android.view.MotionEvent;
import android.view.View;
import android.view.inputmethod.InputConnection;
import android.widget.Button;
import android.widget.FrameLayout;
import android.widget.LinearLayout;
import java.util.EnumMap;
import java.util.Map;
import java.util.concurrent.ExecutorService;
import java.util.concurrent.Executors;
import org.json.JSONObject;
import org.json.JSONException;

/**
 * 文本编辑面板（#5625）：键与动作见 {@link TextEditPanelModel}，这里负责建视图、把动作交给编辑器。和常用语、剪贴板面板一样盖在键区上、顶边对齐工具栏下沿，从功能面板的「文本编辑」打开，工具栏的收起键（此时是「返回键盘」）或再点一次功能面板回到键盘。
 *
 * <p>所有动作都直接作用于编辑器：打开面板前先由 Engine 完成组字，面板开着时不经过 Engine。方向键和删除按住连发，节奏与删除键相同（{@link BackspaceRepeatPolicy}）；删除键还带上滑快速删除。
 */
final class ImeTextEditPanel {
    private final MSIMEInputService s;
    private final Map<TextEditPanelModel.Action, Button> buttons =
        new EnumMap<>(TextEditPanelModel.Action.class);
    private boolean selecting;
    private final TextEditEdgeTapPolicy edgeTaps = new TextEditEdgeTapPolicy();
    private Runnable repeatTask;
    private TextTrackpadSettings trackpadSettings;
    private boolean liveTrackpadPreferencesLoaded;
    private TextTrackpadView trackpad;
    private Button trackpadSelect;
    private LinearLayout header;
    private Button backButton;
    private Button undoButton;
    private Button redoButton;
    private final java.util.List<Button> headerButtons = new java.util.ArrayList<>();
    private android.widget.TextView title;
    private LinearLayout recentClip;
    private View coveredRow;
    private int coveredRowHeight;
    private boolean modeSaving;
    private boolean destroyed;
    private long modeSaveGeneration;
    private final TextTrackpadSelectionVersion selectionVersion = new TextTrackpadSelectionVersion();
    private int selectionStart = -1;
    private int selectionEnd = -1;
    private boolean previewActive;
    private InputConnection previewTarget;
    private android.graphics.RectF previewAnchor;
    private TextTrackpadText.Preview previewText;
    private TextTrackpadMagnifier magnifier;
    private boolean temporaryTrackpad;
    private boolean previouslyOpen;
    private boolean previousSelecting;
    private ShortcutTouch shortcutTouch;
    private final ExecutorService trackpadWorker = Executors.newSingleThreadExecutor(
        ThreadPolicy.namedDaemonFactory("msime-text-trackpad"));
    private final TextTrackpadReadQueue<TextTrackpadText.Range> selectionReads;
    private final TextTrackpadReadQueue<TextTrackpadText.Preview> previewReads;

    ImeTextEditPanel(MSIMEInputService s) {
        this.s = s;
        selectionReads = new TextTrackpadReadQueue<>(trackpadWorker, s.main::post);
        previewReads = new TextTrackpadReadQueue<>(trackpadWorker, s.main::post);
    }

    /** 所有操作同屏可见，网格没有空格，父面板拦截其余空白处的触摸。顶上是盖住工具栏那一行的标题行，所以上边不留内边距。 */
    LinearLayout build() {
        LinearLayout panel = LayoutPolicy.column(s);
        panel.setContentDescription("文本编辑面板");
        int padding = s.pixels(4);
        ViewPolicy.setPadding(panel, padding, 0, padding, padding);
        ViewPolicy.setClickable(panel, true);
        populate(panel);
        ViewPolicy.hide(panel);
        configureTrackpad();
        return panel;
    }

    private void populate(LinearLayout panel) {
        if (shortcutTouch != null) shortcutTouch.cancel(false);
        setPreviewActive(false);
        selectionReads.cancel();
        if (trackpad != null) trackpad.cancel();
        stopRepeat();
        buttons.clear();
        panel.removeAllViews();
        panel.addView(buildHeader(), LayoutPolicy.matchWidthHeightPx(
            coveredRowHeight > 0 ? coveredRowHeight : s.pixels(KeyboardGeometry.DESIGN_TOOLBAR_ROW_HEIGHT_DP)));
        FrameLayout movement = new FrameLayout(s);
        TextEditPanelGrid grid = new TextEditPanelGrid(s);
        grid.setSkin(s.imeStyler.themed(s.skin));
        org.json.JSONObject preferences = s.preferencesSnapshot == null
            ? null : s.preferencesSnapshot.optJSONObject("preferences");
        for (TextEditPanelModel.Key spec : TextEditPanelModel.keys(TextEditButtonOrder.fromPreferences(preferences)))
            grid.addKey(spec, key(spec));
        movement.addView(grid, LayoutPolicy.frameMatchParentParams());
        trackpad = new TextTrackpadView(s, new TextTrackpadView.Listener() {
            @Override public Object target() { return s.connection; }
            @Override public boolean move(TextTrackpadGesture.Steps steps) { return moveTrackpad(steps); }
            @Override public void select(TextTrackpadGesture.Tap tap) { selectTrackpad(tap); }
            @Override public void active(boolean active) {
                if (active) {
                    selectionReads.cancel();
                    selectionVersion.invalidate();
                }
                setPreviewActive(active);
            }
        });
        TextTrackpadView currentTrackpad = trackpad;
        movement.addView(currentTrackpad, new FrameLayout.LayoutParams(1, 1));
        // 触控板模式的选择开关压在触控板右上角，只在触控板模式显示；它比触控板后加，落在它上面的触摸归开关。
        trackpadSelect = s.keyboardKey("选择", "选择模式", () -> perform(TextEditPanelModel.Action.SELECT));
        KeyboardTypographyPolicy.setFittedKeyTextSize(trackpadSelect, 10, 14);
        ViewPolicy.clearPadding(trackpadSelect);
        Button currentSelect = trackpadSelect;
        movement.addView(currentSelect, new FrameLayout.LayoutParams(1, 1));
        // 触控板盖住方向区底排以上的三行，边界和网格用同一套模型算；左右两列侧键和底排的文档首尾、触控板开关都在它外面，保持可用。
        movement.addOnLayoutChangeListener((view, left, top, right, bottom,
                oldLeft, oldTop, oldRight, oldBottom) -> {
            int width = right - left, height = bottom - top;
            TextEditPanelModel.Bounds area = TextEditPanelModel.centralBounds(width, height, grid.keyMargin());
            int areaBottom = TextEditPanelModel.seam(TextEditPanelModel.ROWS - 1, height, grid.keyMargin());
            FrameLayout.LayoutParams params = new FrameLayout.LayoutParams(
                Math.max(1, area.width()), Math.max(1, areaBottom - area.top()));
            params.leftMargin = area.left();
            params.topMargin = area.top();
            currentTrackpad.setLayoutParams(params);
            TextEditPanelModel.Bounds chip = TextEditPanelModel.trackpadSelectBounds(
                area.left(), area.top(), area.right(), areaBottom, s.pixels(64), s.pixels(32), s.pixels(4));
            FrameLayout.LayoutParams chipParams = new FrameLayout.LayoutParams(
                Math.max(1, chip.width()), Math.max(1, chip.height()));
            chipParams.leftMargin = chip.left();
            chipParams.topMargin = chip.top();
            currentSelect.setLayoutParams(chipParams);
        });
        LinearLayout.LayoutParams movementParams = LayoutPolicy.weightedWidthParams(1);
        movementParams.topMargin = s.pixels(4);
        panel.addView(movement, movementParams);
    }

    /**
     * 标题行：返回、标题、撤销、重做，盖在工具栏那一行上，高度、两端按钮宽度和图标缩放都跟工具栏一致。有最近复制时标题换成最近复制的预览、快捷键和 ×，与普通键盘上最近复制代替工具栏一致；返回、撤销、重做不动。
     */
    private LinearLayout buildHeader() {
        header = LayoutPolicy.row(s);
        ViewPolicy.setCenteredVertically(header);
        header.setContentDescription("文本编辑标题栏");
        headerButtons.clear();
        TextEditIconButton back = new TextEditIconButton(s, KeyboardIconPaths.Icon.CHEVRON, 90);
        back.setText("返回键盘");
        back.setContentDescription("返回键盘");
        back.setKeyboardRole(KeyboardKeyRole.PLAIN);
        back.setGlyphSize(24);
        s.imeStyler.styleButton(back, false);
        s.bindCountedAction(back, this::backToKeyboard);
        header.addView(back, headerCell());
        backButton = back;
        FrameLayout middle = new FrameLayout(s);
        title = ViewPolicy.textLabel(s, "文本编辑", 16);
        title.setSingleLine(true);
        ViewPolicy.clearFontPadding(title);
        KeyboardTypographyPolicy.setFittedKeyTextSize(title, 10, 16);
        ViewPolicy.setCenteredVertically(title);
        ViewPolicy.setTextColor(title, android.graphics.Color.parseColor(s.imeStyler.themed(s.skin).keyForeground()));
        middle.addView(title, LayoutPolicy.frameMatchParentParams());
        recentClip = LayoutPolicy.row(s);
        ViewPolicy.setCenteredVertically(recentClip);
        // 上下各留 4 dp，与工具栏「最近复制」一行相同，预览不顶到面板上沿。
        LayoutPolicy.setPaddingDp(recentClip, s, 0, 4, 0, 4);
        recentClip.setContentDescription("最近复制");
        ImeToolbar.RecentClipViews chip = s.imeToolbar.addRecentClipChip(recentClip);
        for (Button button : new Button[] {chip.paste(), chip.action(), chip.dismiss()})
            s.imeStyler.styleButton(button, ((KeyboardPressButton) button).keyboardRole(), s.skin);
        middle.addView(recentClip, LayoutPolicy.frameMatchParentParams());
        header.addView(middle, LayoutPolicy.weightedMatchParentParams(1));
        undoButton = historyButton(false);
        redoButton = historyButton(true);
        showRecentClip(s.imeToolbar.bindTextEditRecentClip(chip));
        resizeHeader(s.imeToolbar.edgeButtonWidth(), s.imeToolbar.edgeDrawPercent());
        return header;
    }

    private Button historyButton(boolean redo) {
        String label = redo ? "重做" : "撤销";
        Button button = s.shortcutButton(header, label,
            redo ? KeyboardShortcutIconPolicy.Icon.REDO : KeyboardShortcutIconPolicy.Icon.UNDO,
            () -> s.imeToolbar.performHistory(redo));
        button.setContentDescription(label);
        button.setLayoutParams(headerCell());
        headerButtons.add(button);
        return button;
    }

    private LinearLayout.LayoutParams headerCell() {
        return LayoutPolicy.linearParamsPx(s.imeToolbar.edgeButtonWidth(), LinearLayout.LayoutParams.MATCH_PARENT);
    }

    /** 返回只关面板回到键盘，光标和选区留在编辑器里。 */
    private void backToKeyboard() {
        s.closeToolbarPanels();
        s.render();
    }

    /** 有最近复制时标题让位给它，没有时显示标题。 */
    void showRecentClip(boolean visible) {
        if (title == null || recentClip == null) return;
        ViewPolicy.setVisible(recentClip, visible);
        ViewPolicy.setVisible(title, !visible);
    }

    /** 跟着工具栏的尺寸：两端按钮宽度、图标缩放。 */
    void resizeHeader(int buttonWidth, int drawPercent) {
        if (header == null) return;
        for (View button : new View[] {backButton, undoButton, redoButton}) {
            if (button == null || button.getLayoutParams() == null) continue;
            if (button.getLayoutParams().width != buttonWidth) {
                button.getLayoutParams().width = buttonWidth;
                button.requestLayout();
            }
            if (button instanceof KeyboardShortcutButton shortcut) shortcut.setSizePercent(drawPercent);
        }
        if (backButton instanceof TextEditIconButton back) back.setGlyphSize(24 * drawPercent / 100f);
    }

    /** 每次 render 末尾随工具栏上色：撤销、重做用工具栏的图标色，返回和标题用键面文字色；顺便按当前输入框刷新撤销、重做能不能点。 */
    void styleHeader(int iconColor, int activeIconColor, int activeBackgroundColor, int foregroundColor) {
        for (Button button : headerButtons) {
            if (button instanceof KeyboardShortcutButton shortcut) {
                shortcut.setActiveFill(activeBackgroundColor);
                shortcut.setIconColors(iconColor, activeIconColor);
            }
            ViewPolicy.setEnabled(button, s.imeToolbar.canDispatchHistory());
        }
        if (title != null) ViewPolicy.setTextColor(title, foregroundColor);
        if (backButton != null) backButton.setTextColor(foregroundColor);
    }

    /** 记下被标题行盖住的顶部一行和它的高度：标题行跟它一样高；面板开着时它从无障碍树里藏起来。 */
    void coverTopRow(View row, int height) {
        coveredRow = row;
        if (height <= 0 || height == coveredRowHeight) return;
        coveredRowHeight = height;
        if (header != null && header.getLayoutParams() != null && header.getLayoutParams().height != height) {
            header.getLayoutParams().height = height;
            header.requestLayout();
        }
    }

    private void coverTopRowForAccessibility(boolean covered) {
        if (coveredRow == null) return;
        ViewPolicy.setImportantForAccessibility(coveredRow, covered
            ? View.IMPORTANT_FOR_ACCESSIBILITY_NO_HIDE_DESCENDANTS : View.IMPORTANT_FOR_ACCESSIBILITY_AUTO);
    }

    /** 侧键沿用普通键帽；中央方向区的键由 {@link TextEditPanelGrid} 画公共底面，方向和文档首尾画矢量尖括号。 */
    private Button key(TextEditPanelModel.Key spec) {
        TextEditPanelModel.Action action = spec.action();
        Runnable run = action == TextEditPanelModel.Action.TRACKPAD ? this::toggleTrackpad : () -> perform(action);
        Button button;
        if (action == TextEditPanelModel.Action.DELETE) {
            button = s.backspaceKey(run);
            s.imeLetterRows.bindBackspaceRepeat(button, run);
        } else if (action == TextEditPanelModel.Action.RETURN) {
            // 和主键盘的回车键同一个图标；只管换行，长按没有别的动作，松手照常换一行。
            button = s.iconKey(KeyboardIconKey.Kind.RETURN, spec.label(), spec.description(), run);
        } else if (isCursorMove(action) || action == TextEditPanelModel.Action.DOCUMENT_START
                || action == TextEditPanelModel.Action.DOCUMENT_END) {
            boolean documentEdge = !isCursorMove(action);
            float rotation = switch (action) {
                case UP -> 180;
                case LEFT -> 90;
                case RIGHT -> -90;
                case DOCUMENT_END -> 180;
                default -> 0;
            };
            TextEditIconButton icon = new TextEditIconButton(s,
                documentEdge ? KeyboardIconPaths.Icon.EDIT_DOCUMENT_START : KeyboardIconPaths.Icon.CHEVRON, rotation);
            // 文首尾的竖线加尖括号比单个尖括号高一倍多，同一字号看着比方向键重，缩小一档。
            icon.setGlyphSize(documentEdge ? 22 : 28);
            icon.setText(spec.description());
            icon.setKeyboardRole(KeyboardKeyRole.PLAIN);
            s.imeStyler.styleButton(icon, false);
            s.bindCountedAction(icon, run);
            if (spec.repeats()) bindRepeat(icon, run);
            button = icon;
        } else if (action == TextEditPanelModel.Action.SELECT || action == TextEditPanelModel.Action.TRACKPAD) {
            TextEditPanelButton cell = new TextEditPanelButton(s);
            KeyboardTypographyPolicy.normalizeKeyCap(cell);
            ViewPolicy.setAllCapsFalse(cell);
            cell.setText(spec.label());
            cell.setKeyboardRole(KeyboardKeyRole.PLAIN);
            s.imeStyler.styleButton(cell, false);
            s.bindCountedAction(cell, run);
            KeyboardTypographyPolicy.setFittedKeyTextSize(cell, 11, 16);
            cell.setToggle(action == TextEditPanelModel.Action.TRACKPAD);
            button = cell;
        } else {
            // 全选右上角画「选行」，提示上滑选择当前行；放不下时 TextEditHintButton 自己不画。
            String hint = TextEditPanelModel.cornerHint(action);
            button = hint.isEmpty() ? s.keyboardKey(spec.label(), spec.description(), run)
                : s.keyboardKey(new TextEditHintButton(s, hint), spec.label(), spec.description(), run);
            if (spec.label().length() > 1) KeyboardTypographyPolicy.setKeyTextSize(button, 16);
            if (spec.repeats()) bindRepeat(button, run);
        }
        ViewPolicy.clearPadding(button);
        button.setContentDescription(spec.description());
        bindUpwardSwipe(button, action);
        buttons.put(action, button);
        return button;
    }

    /** 文首、文末、全选保留原点击动作；明显上滑时改走行级动作。 */
    @android.annotation.SuppressLint("ClickableViewAccessibility")
    private void bindUpwardSwipe(Button button, TextEditPanelModel.Action action) {
        TextEditPanelModel.Action swipeAction = TextEditPanelModel.upwardSwipeAction(action);
        if (swipeAction == null) return;
        final float threshold = s.pixels(TextEditSwipePolicy.THRESHOLD_DP);
        button.setOnTouchListener(new View.OnTouchListener() {
            private float downX;
            private float downY;
            private boolean claimed;

            @Override public boolean onTouch(View view, MotionEvent event) {
                switch (event.getActionMasked()) {
                    case MotionEvent.ACTION_DOWN -> {
                        downX = event.getX();
                        downY = event.getY();
                        claimed = false;
                        return false;
                    }
                    case MotionEvent.ACTION_MOVE -> {
                        if (event.getPointerCount() != 1) {
                            claimed = true;
                            view.setPressed(false);
                        } else if (!claimed && TextEditSwipePolicy.swipedUp(
                                threshold, downX, downY, event.getX(), event.getY())) {
                            claimed = true;
                            view.setPressed(false);
                            if (view.getParent() != null)
                                view.getParent().requestDisallowInterceptTouchEvent(true);
                        }
                        return claimed;
                    }
                    case MotionEvent.ACTION_UP -> {
                        if (!claimed && TextEditSwipePolicy.swipedUp(
                                threshold, downX, downY, event.getX(), event.getY())) claimed = true;
                        if (!claimed) return false;
                        claimed = false;
                        s.imeKeyFeedback.playFeedback(view);
                        s.countKey(view);
                        perform(swipeAction);
                        return true;
                    }
                    case MotionEvent.ACTION_CANCEL, MotionEvent.ACTION_OUTSIDE -> {
                        boolean consumed = claimed;
                        claimed = false;
                        return consumed;
                    }
                    default -> { return claimed; }
                }
            }
        });
    }

    private static boolean isCursorMove(TextEditPanelModel.Action action) {
        return action == TextEditPanelModel.Action.LEFT || action == TextEditPanelModel.Action.UP
            || action == TextEditPanelModel.Action.DOWN || action == TextEditPanelModel.Action.RIGHT;
    }

    /** 按下立即执行一次，按住按 {@link BackspaceRepeatPolicy} 的节奏连发，松手或滑出键停止。 */
    private void bindRepeat(Button button, Runnable action) {
        button.setOnTouchListener((view, event) -> {
            switch (event.getActionMasked()) {
                case MotionEvent.ACTION_DOWN -> {
                    stopRepeat();
                    button.setPressed(true);
                    s.imeKeyFeedback.playFeedback(button);
                    action.run();
                    Runnable task = new Runnable() {
                        private int repeats;

                        @Override public void run() {
                            if (repeatTask != this || !button.isPressed()) return;
                            s.imeKeyFeedback.playFeedback(button);
                            action.run();
                            repeats++;
                            s.main.postDelayed(this, BackspaceRepeatPolicy.repeatInterval(repeats));
                        }
                    };
                    repeatTask = task;
                    s.main.postDelayed(task, BackspaceRepeatPolicy.INITIAL_DELAY_MS);
                    return true;
                }
                case MotionEvent.ACTION_MOVE -> {
                    if (event.getX() < 0 || event.getY() < 0
                            || event.getX() >= button.getWidth() || event.getY() >= button.getHeight()) {
                        stopRepeat();
                        button.setPressed(false);
                    }
                    return true;
                }
                case MotionEvent.ACTION_UP, MotionEvent.ACTION_CANCEL, MotionEvent.ACTION_OUTSIDE -> {
                    stopRepeat();
                    button.setPressed(false);
                    return true;
                }
                default -> { return true; }
            }
        });
    }

    private void stopRepeat() {
        if (repeatTask != null) s.main.removeCallbacks(repeatTask);
        repeatTask = null;
    }

    /** 打开面板：先完成组字，关掉别的面板；没有编辑器时提示并不打开。 */
    void show() {
        if (s.connection == null || s.textEditPanel == null) {
            s.notice("当前没有可编辑的输入框");
            return;
        }
        if (s.session != 0 && s.hasEngineComposition()) s.command(2);
        s.closeToolbarPanels();
        s.closeCandidatePanel();
        selecting = false;
        edgeTaps.reset();
        populate(s.textEditPanel);
        renderState();
        s.imeStyler.applySkinBackground(s.textEditPanel);
        configureTrackpad();
        ViewPolicy.show(s.textEditPanel);
        coverTopRowForAccessibility(true);
    }

    void close() {
        if (shortcutTouch != null) shortcutTouch.cancel(false);
        temporaryTrackpad = false;
        stopRepeat();
        selectionReads.cancel();
        selectionVersion.reset();
        if (trackpad != null) trackpad.cancel();
        setPreviewActive(false);
        selecting = false;
        edgeTaps.reset();
        if (s.textEditPanel != null) ViewPolicy.hide(s.textEditPanel);
        coverTopRowForAccessibility(false);
    }

    private void renderState() {
        Button select = buttons.get(TextEditPanelModel.Action.SELECT);
        if (select == null) return;
        select.setText(selecting ? "取消选择" : "开始选择");
        select.setContentDescription(selecting ? "取消选择" : "选择模式");
        ViewPolicy.setSelected(select, selecting);
        select.setActivated(selecting);
        // 键帽不是 state-list：styleButton 按调用那一刻的 isSelected() 装一块实心背景，开着时是皮肤强调色。面板开着时不经过引擎 render，也不会整树换肤，只改 selected 标志键面不会变色（#10454），所以这里立即重新上色。角色传 ACCENT，和整树换肤按无障碍描述（没有「按键 」前缀）推出来的一致，不让键帽缓存来回失效。
        s.imeStyler.styleButton(select, true);
        if (trackpadSelect != null) {
            trackpadSelect.setText(selecting ? "取消选择" : "选择");
            trackpadSelect.setContentDescription(selecting ? "取消选择" : "选择模式");
            ViewPolicy.setSelected(trackpadSelect, selecting);
            trackpadSelect.setActivated(selecting);
            s.imeStyler.styleButton(trackpadSelect, true);
        }
        if (android.os.Build.VERSION.SDK_INT >= 30)
            select.setStateDescription(selecting ? "已开启，方向键延伸选区" : "已关闭");
    }

    private void perform(TextEditPanelModel.Action action) {
        InputConnection target = s.connection;
        if (target == null) return;
        s.selectionEcho.invalidate();
        boolean edge = action == TextEditPanelModel.Action.DOCUMENT_START
            || action == TextEditPanelModel.Action.DOCUMENT_END;
        if (!edge) edgeTaps.reset();
        if (edge) {
            // ⇤ ⇥（#11111）：单击立即移到行首、行尾，时间窗口内对同一个键再按一下接着移到文首、文尾。
            TextEditPanelModel.Action step = edgeTaps.tap(action, SystemClock.uptimeMillis());
            if (step == action) sendKey(target, TextEditPanelModel.keyCode(step), TextEditPanelModel.metaState(step, selecting));
            else moveToLineEdge(target, step);
        } else if (action == TextEditPanelModel.Action.SELECT) {
            selecting = !selecting;
        } else if (action == TextEditPanelModel.Action.SELECT_LINE) {
            selectLine(target);
            selecting = false;
        } else if (action == TextEditPanelModel.Action.NUMBER_PAD) {
            selecting = false;
            s.showNumberKeyboardFromTextEdit();
            return;
        } else if (action == TextEditPanelModel.Action.SPACE) {
            InputConnectionGuard.commitText(target, " ", 1);
            selecting = false;
        } else if (action == TextEditPanelModel.Action.RETURN) {
            InputConnectionGuard.commitText(target, "\n", 1);
            selecting = false;
        } else {
            int menu = TextEditPanelModel.contextMenuAction(action);
            if (menu != 0) {
                boolean done = InputConnectionGuard.performContextMenuAction(target, menu);
                // 有些编辑器（部分 WebView、跨平台框架的输入框）不实现上下文菜单动作；粘贴还能退回到直接上屏剪贴板文字。复制和剪切不退回：那要宿主自己读选中的文字，会绕过密码框禁止复制的规则。
                if (!done && action == TextEditPanelModel.Action.PASTE) pasteClipboardText(target);
            } else if (!isCursorMove(action) || cursorSteps(target, action, 1, selecting) > 0) {
                sendKey(target, TextEditPanelModel.keyCode(action),
                    TextEditPanelModel.metaState(action, selecting));
            }
            if (TextEditPanelModel.endsSelecting(action)) selecting = false;
        }
        renderState();
    }

    /**
     * ⇤ ⇥ 单击：按换行符找行首、行尾（和选择行同一套读全文的办法），不管屏幕上的自动折行；选择模式下从选区起点延伸过去。读不到全文的输入框（终端、部分 WebView）和密码框退回 Home / End 键，由编辑器自己决定移到哪里。
     */
    private void moveToLineEdge(InputConnection target, TextEditPanelModel.Action step) {
        android.view.inputmethod.ExtractedText extracted =
            EditorPolicy.password(s.editorInputType) ? null : fullText(target);
        if (extracted != null && extracted.selectionStart >= 0 && extracted.selectionEnd >= 0) {
            // ExtractedText 的 selectionEnd 是活动端，selectionStart 是起点，反向选区时前者可能更小。
            int to = step == TextEditPanelModel.Action.LINE_START
                ? TextEditLineSelection.lineStart(extracted.text, extracted.selectionEnd)
                : TextEditLineSelection.lineEnd(extracted.text, extracted.selectionEnd);
            int from = selecting ? Math.min(extracted.selectionStart, extracted.text.length()) : to;
            try {
                if (to >= 0 && target.setSelection(from, to)) return;
            } catch (RuntimeException ignored) {
                // 退回按键。
            }
        }
        sendKey(target, TextEditPanelModel.keyCode(step), TextEditPanelModel.metaState(step, selecting));
    }

    /** 编辑器给的完整文本（从开头起、不是局部更新）；拿不到返回 {@code null}。 */
    private static android.view.inputmethod.ExtractedText fullText(InputConnection target) {
        try {
            android.view.inputmethod.ExtractedText extracted =
                target.getExtractedText(new android.view.inputmethod.ExtractedTextRequest(), 0);
            if (extracted == null || extracted.text == null || extracted.startOffset != 0
                    || extracted.partialStartOffset != -1) return null;
            return extracted;
        } catch (RuntimeException ignored) {
            return null;
        }
    }

    private void selectLine(InputConnection target) {
        try {
            android.view.inputmethod.ExtractedText extracted = fullText(target);
            if (extracted == null) {
                s.notice("当前输入框不支持选择行");
                return;
            }
            TextEditLineSelection.Range range = TextEditLineSelection.range(
                extracted.text, extracted.selectionStart, extracted.selectionEnd);
            if (range == null || !target.setSelection(range.start(), range.end()))
                s.notice("当前输入框不支持选择行");
        } catch (RuntimeException ignored) {
            s.notice("当前输入框不支持选择行");
        }
    }

    boolean canSwipeCopyAll() {
        return s.connection != null && !EditorPolicy.password(s.editorInputType) && !s.hasEngineComposition()
            && (s.handwritingCanvas == null || !s.handwritingCanvas.hasInk());
    }

    /** 复制始终交给编辑器；提取结果只保留选区元数据，用于核对全选和恢复原位置。 */
    boolean copyAllFromGesture() {
        if (!canSwipeCopyAll()) return false;
        InputConnection target = s.connection;
        s.selectionEcho.invalidate();
        boolean copied = EditorCopyAll.copy(new EditorCopyAll.Editor() {
            @Override public Object target() { return s.connection; }
            @Override public EditorCopyAll.Selection read() {
                try {
                    var request = new android.view.inputmethod.ExtractedTextRequest();
                    var text = target.getExtractedText(request, 0);
                    if (text == null || text.text == null || text.startOffset != 0 || text.partialStartOffset != -1)
                        return null;
                    var selection = new EditorCopyAll.Selection(text.selectionStart, text.selectionEnd, text.text.length());
                    return selection.valid() ? selection : null;
                } catch (RuntimeException ignored) { return null; }
            }
            @Override public boolean selectAll() {
                return InputConnectionGuard.performContextMenuAction(target, android.R.id.selectAll);
            }
            @Override public boolean copy() {
                return InputConnectionGuard.performContextMenuAction(target, android.R.id.copy);
            }
            @Override public boolean select(int start, int end) {
                try { return target.setSelection(start, end); }
                catch (RuntimeException ignored) { return false; }
            }
        });
        return copied;
    }

    /**
     * 发一次按键。带 Shift 时先按下、最后松开左 Shift 键：EditText 只在文字缓冲里记着 Shift 按下时才延伸选区（ArrowKeyMovementMethod.isSelecting 看的是缓冲的修饰键状态，不看事件自己的 meta），WebView 则看事件的 meta，两者都给。
     */
    private boolean sendKey(InputConnection target, int keyCode, int metaState) {
        boolean shift = (metaState & KeyEvent.META_SHIFT_ON) != 0;
        long down = SystemClock.uptimeMillis();
        boolean done = !shift || InputConnectionGuard.sendKeyEvent(target, event(down, down, KeyEvent.ACTION_DOWN,
            KeyEvent.KEYCODE_SHIFT_LEFT, KeyEvent.META_SHIFT_ON | KeyEvent.META_SHIFT_LEFT_ON));
        if (done) done = InputConnectionGuard.sendKeyEvent(target, event(down, down, KeyEvent.ACTION_DOWN, keyCode, metaState));
        boolean released = InputConnectionGuard.sendKeyEvent(target, event(down, SystemClock.uptimeMillis(), KeyEvent.ACTION_UP, keyCode, metaState));
        if (shift) InputConnectionGuard.sendKeyEvent(target, event(down, SystemClock.uptimeMillis(), KeyEvent.ACTION_UP,
            KeyEvent.KEYCODE_SHIFT_LEFT, 0));
        return done && released;
    }

    void applyPreferences(JSONObject preferences) {
        applyPreferences(preferences, true);
    }

    void applyPreferences(JSONObject preferences, boolean live) {
        if (!live && liveTrackpadPreferencesLoaded) return;
        TextTrackpadSettings next = TextTrackpadSettings.from(preferences);
        if (live && next != null) liveTrackpadPreferencesLoaded = true;
        if (java.util.Objects.equals(next, trackpadSettings)) return;
        if (shortcutTouch != null) shortcutTouch.cancel(true);
        trackpadSettings = next;
        selectionReads.cancel();
        setPreviewActive(false);
        configureTrackpad();
    }

    private void configureTrackpad() {
        if (trackpad == null) return;
        if (trackpadSettings != null) {
            // 触控板盖在方向区上，底色、外框圆角跟网格画的方向区一致。
            KeyboardSkin themed = s.imeStyler.themed(s.skin);
            trackpad.configure(trackpadSettings.horizontalDp(), trackpadSettings.verticalDp(),
                trackpadSettings.tapSelection(), trackpadSettings.trail(),
                android.graphics.Color.parseColor(themed.keyBackground()),
                android.graphics.Color.parseColor(themed.keyForeground()), android.graphics.Color.parseColor(themed.accent()),
                TextEditPanelGrid.surfaceRadius(s, themed));
        }
        boolean enabled = trackpadSettings != null && (trackpadSettings.enabled() || temporaryTrackpad);
        ViewPolicy.setVisible(trackpad, enabled);
        for (TextEditPanelModel.Action action : new TextEditPanelModel.Action[] {
                TextEditPanelModel.Action.LEFT, TextEditPanelModel.Action.UP, TextEditPanelModel.Action.SELECT,
                TextEditPanelModel.Action.DOWN, TextEditPanelModel.Action.RIGHT})
            ViewPolicy.setVisible(buttons.get(action), !enabled);
        ViewPolicy.setVisible(trackpadSelect, enabled);
        renderTrackpadToggle(enabled, trackpadSettings != null && !modeSaving && !temporaryTrackpad
            && !preferencesDirectory().isEmpty());
    }

    /** 底排正中的「触控板」是开关：开着时用选中样式（强调色填充），读屏念开关和开/关状态；保存中、临时触控板开着或设置还没读到时不可点。 */
    private void renderTrackpadToggle(boolean on, boolean switchable) {
        Button toggle = buttons.get(TextEditPanelModel.Action.TRACKPAD);
        if (toggle == null) return;
        ViewPolicy.setSelected(toggle, on);
        toggle.setActivated(on);
        ViewPolicy.setEnabled(toggle, switchable);
        // 和「开始选择」一样：键面颜色只在上色时读一次 isSelected()，改了选中状态要立即重新上色（#10454）。
        s.imeStyler.styleButton(toggle, true);
        if (android.os.Build.VERSION.SDK_INT >= 30) toggle.setStateDescription(on ? "已开启" : "已关闭");
    }

    /** 触摸仍归原工具按钮，越过按钮边界后显式转交触控板，避免丢掉松手事件。 */
    void bindShortcut(Button button) {
        if (shortcutTouch != null) shortcutTouch.cancel(false);
        shortcutTouch = new ShortcutTouch(button);
        button.setOnTouchListener(shortcutTouch);
    }

    private final class ShortcutTouch implements View.OnTouchListener {
        private final Button button;
        private final TextTrackpadHold hold;
        private final Runnable activate;
        private boolean owned;
        private boolean forwarded;
        private long forwardedAt;

        ShortcutTouch(Button button) {
            this.button = button;
            hold = new TextTrackpadHold(android.view.ViewConfiguration.getLongPressTimeout(),
                android.view.ViewConfiguration.get(s).getScaledTouchSlop());
            activate = () -> {
                if (!owned || !hold.activate(s.connection, SystemClock.uptimeMillis())) return;
                if (s.textEditPanel == null || trackpad == null || trackpadSettings == null) {
                    cancel(false);
                    return;
                }
                if (s.session != 0 && s.hasEngineComposition()) s.command(2);
                previouslyOpen = ViewPolicy.isVisible(s.textEditPanel);
                previousSelecting = selecting;
                temporaryTrackpad = true;
                selecting = false;
                selectionReads.cancel();
                stopRepeat();
                configureTrackpad();
                renderState();
                s.imeStyler.applySkinBackground(s.textEditPanel);
                ViewPolicy.show(s.textEditPanel);
                coverTopRowForAccessibility(true);
                s.textEditPanel.bringToFront();
                s.render();
                s.imeKeyFeedback.playFeedback(button);
            };
        }

        @Override public boolean onTouch(View source, MotionEvent event) {
            int action = event.getActionMasked();
            if (action == MotionEvent.ACTION_DOWN) {
                if (trackpadSettings == null || !trackpadSettings.holdToOpen()) return false;
                cancel(true);
                owned = hold.down(s.connection, event.getX(), event.getY(), event.getEventTime());
                if (!owned) return false;
                button.setPressed(true);
                button.getParent().requestDisallowInterceptTouchEvent(true);
                button.postDelayed(activate, android.view.ViewConfiguration.getLongPressTimeout());
                return true;
            }
            if (!owned) return false;
            if (event.getPointerCount() != 1 || action == MotionEvent.ACTION_CANCEL
                    || action == MotionEvent.ACTION_OUTSIDE) {
                cancel(true);
                return true;
            }
            if (action == MotionEvent.ACTION_MOVE) {
                if (!hold.move(s.connection, event.getPointerCount(), event.getX(), event.getY())) cancel(true);
                else if (hold.active()) forward(event);
            } else if (action == MotionEvent.ACTION_UP) {
                if (hold.active()) forward(event);
                TextTrackpadHold.End end = hold.up(s.connection);
                finish(end, true);
                if (end == TextTrackpadHold.End.TAP) button.performClick();
            }
            return true;
        }

        private void forward(MotionEvent event) {
            if (trackpad == null || !ViewPolicy.isVisible(trackpad)) return;
            int[] location = new int[2];
            trackpad.getLocationOnScreen(location);
            float x = event.getRawX() - location[0];
            float y = event.getRawY() - location[1];
            if (!forwarded) {
                if (event.getActionMasked() == MotionEvent.ACTION_UP || x < 0 || y < 0
                        || x >= trackpad.getWidth() || y >= trackpad.getHeight()) return;
                forwardedAt = event.getEventTime();
                forwarded = true;
            }
            int action = event.getActionMasked();
            if (forwardedAt == event.getEventTime() && action == MotionEvent.ACTION_MOVE) action = MotionEvent.ACTION_DOWN;
            MotionEvent local = MotionEvent.obtain(forwardedAt, event.getEventTime(), action, x, y, 0);
            try { trackpad.dispatchTouchEvent(local); }
            finally { local.recycle(); }
        }

        void cancel(boolean restore) { finish(hold.cancel(), restore); }

        void retarget(Object previous, Object next) { hold.retarget(previous, next); }

        private void finish(TextTrackpadHold.End end, boolean restore) {
            owned = false;
            button.removeCallbacks(activate);
            button.setPressed(false);
            forwarded = false;
            if (end != TextTrackpadHold.End.RESTORE && !temporaryTrackpad) return;
            if (trackpad != null) trackpad.cancel();
            temporaryTrackpad = false;
            selecting = restore && previousSelecting;
            configureTrackpad();
            renderState();
            if (s.textEditPanel != null && (!restore || !previouslyOpen)) {
                ViewPolicy.hide(s.textEditPanel);
                coverTopRowForAccessibility(false);
            }
            if (restore) s.render();
        }
    }

    private void toggleTrackpad() {
        if (destroyed || modeSaving || trackpadSettings == null || preferencesDirectory().isEmpty()) return;
        boolean enabled = !trackpadSettings.enabled();
        String directory = preferencesDirectory();
        long operation = ++modeSaveGeneration;
        modeSaving = true;
        configureTrackpad();
        s.preferencesWorker.execute(() -> {
            JSONObject saved = null;
            try {
                String loaded;
                try {
                    loaded = CoreClientCalls.loadPreferences(s, directory);
                    if (!CoreClientCalls.isEnvelope(loaded)) {
                        loaded = NativeClient.loadPreferences(directory);
                    }
                } catch (Exception | LinkageError unavailable) {
                    loaded = NativeClient.loadPreferences(directory);
                }
                JSONObject pending = s.nativeValue(loaded);
                pending.getJSONObject("preferences").getJSONObject("android_text_trackpad").put("enabled", enabled);
                String response;
                try {
                    response = CoreClientCalls.savePreferences(s, directory, pending.getLong("revision"),
                        pending.toString());
                    if (!CoreClientCalls.isEnvelope(response)) {
                        response = NativeClient.savePreferences(directory, pending.getLong("revision"),
                            pending.toString());
                    }
                } catch (Exception | LinkageError unavailable) {
                    response = NativeClient.savePreferences(directory, pending.getLong("revision"),
                        pending.toString());
                }
                saved = s.nativeValue(response);
            } catch (JSONException | RuntimeException | LinkageError ignored) { }
            JSONObject result = saved;
            s.main.post(() -> {
                if (destroyed || operation != modeSaveGeneration) return;
                modeSaving = false;
                if (!directory.equals(preferencesDirectory())) {
                    configureTrackpad();
                    return;
                }
                if (result == null) s.notice("触控板设置未能保存，请重试");
                else s.acceptTextTrackpadPreferences(result);
                configureTrackpad();
            });
        });
    }

    private String preferencesDirectory() {
        return s.preferencesDirectory;
    }

    private boolean moveTrackpad(TextTrackpadGesture.Steps steps) {
        InputConnection target = s.connection;
        if (target == null) return false;
        s.selectionEcho.invalidate();
        boolean extend = selecting || steps.selecting();
        boolean haptics = trackpadSettings != null && trackpadSettings.haptics() && s.hapticsEnabled;
        int sent = 0;
        // 越过文档首尾的步数在这里扣掉（#10141），被扣掉的步不发键也不震动，手势照常继续。
        TextCursorEdgePolicy.Plan plan = cursorPlan(target, steps.horizontal(), steps.vertical(), extend);
        TextEditPanelModel.Action horizontal = plan.horizontal() < 0 ? TextEditPanelModel.Action.LEFT : TextEditPanelModel.Action.RIGHT;
        TextEditPanelModel.Action vertical = plan.vertical() < 0 ? TextEditPanelModel.Action.UP : TextEditPanelModel.Action.DOWN;
        for (TextEditPanelModel.Action action : new TextEditPanelModel.Action[] {horizontal, vertical}) {
            int count = action == horizontal ? Math.abs(plan.horizontal()) : Math.abs(plan.vertical());
            for (int index = 0; index < count; index++) {
                if (s.connection != target || !sendKey(target, TextEditPanelModel.keyCode(action),
                        TextEditPanelModel.metaState(action, extend))) {
                    if (haptics) KeyboardHaptics.playSteps(s.vibrator, trackpad, s.hapticStrength, sent);
                    return false;
                }
                sent++;
            }
        }
        if (haptics) KeyboardHaptics.playSteps(s.vibrator, trackpad, s.hapticStrength, sent);
        refreshPreview();
        return true;
    }

    /**
     * 这一批方向键里实际发几个（{@link TextCursorEdgePolicy}）：光标已在文档首尾时往外的键不发，免得编辑器把它当作焦点导航、把焦点交给相邻的控件。回读在主线程同步进行，每批只读一次、只读要走的那一侧；密码框不读。空格拖动也经这里。
     */
    TextCursorEdgePolicy.Plan cursorPlan(InputConnection target, int horizontal, int vertical, boolean extend) {
        return TextCursorEdgePolicy.plan(horizontal, vertical, extend, selectionStart, selectionEnd,
            s.editorInputType, new TextCursorEdgePolicy.Editor() {
                @Override public CharSequence before(int limit) { return InputConnectionGuard.textBeforeCursor(target, limit); }
                @Override public CharSequence after(int limit) { return InputConnectionGuard.textAfterCursor(target, limit); }
                @Override public CharSequence selected() { return InputConnectionGuard.selectedText(target); }
                @Override public boolean confirmsEmpty() { return extractedTextEmpty(target); }
            });
    }

    /** 编辑器经 getExtractedText 报的全文是不是空的。不维护文字、只收按键的编辑器（BaseInputConnection 的默认实现）不提供抽取文字，确认不了；调用失败同样算确认不了。 */
    private static boolean extractedTextEmpty(InputConnection target) {
        try {
            android.view.inputmethod.ExtractedTextRequest request =
                new android.view.inputmethod.ExtractedTextRequest();
            request.hintMaxChars = 1;
            android.view.inputmethod.ExtractedText extracted = target.getExtractedText(request, 0);
            return extracted != null && extracted.text != null && extracted.text.length() == 0
                && extracted.startOffset == 0 && extracted.partialStartOffset == -1;
        } catch (RuntimeException disconnected) {
            return false;
        }
    }

    private int cursorSteps(InputConnection target, TextEditPanelModel.Action action, int count, boolean extend) {
        int horizontal = action == TextEditPanelModel.Action.LEFT ? -count : action == TextEditPanelModel.Action.RIGHT ? count : 0;
        int vertical = action == TextEditPanelModel.Action.UP ? -count : action == TextEditPanelModel.Action.DOWN ? count : 0;
        TextCursorEdgePolicy.Plan plan = cursorPlan(target, horizontal, vertical, extend);
        return Math.abs(plan.horizontal()) + Math.abs(plan.vertical());
    }

    void editorChanged(int start, int end) {
        close();
        selectionChanged(start, end);
    }

    /**
     * 同一输入框重启连接（#10141）：面板、选择模式和进行中的手势都留着，改认新连接；只作废旧连接上在途的选词回读和自身选区记录，放大镜重新绑到新连接。WebView 一类编辑器在拖动中途也会重启连接，原来一律按换输入框处理，面板随之关掉。
     */
    void editorRestarted(InputConnection previous, int start, int end) {
        InputConnection next = s.connection;
        selectionReads.cancel();
        selectionVersion.reset();
        edgeTaps.reset();
        if (trackpad != null) trackpad.retarget(previous, next);
        if (shortcutTouch != null) shortcutTouch.retarget(previous, next);
        if (previewActive) setPreviewActive(true);
        selectionChanged(start, end);
    }

    /** 编辑器最近一次报来的选区是不是这一对，两端都已知才算（同一输入框重启的佐证，见 MSIMEInputService.onStartInput）。 */
    boolean reportedSelection(int start, int end) {
        return start >= 0 && end >= 0 && selectionStart == start && selectionEnd == end;
    }

    void selectionChanged(int start, int end) {
        selectionVersion.reported(start, end);
        selectionStart = start;
        selectionEnd = end;
        refreshPreview();
    }

    boolean needsCursorUpdates() {
        return previewActive && previewTarget != null && previewTarget == s.connection;
    }

    private void setPreviewActive(boolean active) {
        boolean wanted = active && trackpadSettings != null && trackpadSettings.magnifier()
            && s.connection != null;
        if (wanted && previewActive && previewTarget == s.connection) return;
        previewReads.cancel();
        previewText = null;
        previewAnchor = null;
        previewActive = wanted;
        previewTarget = wanted ? s.connection : null;
        if (!wanted && magnifier != null) magnifier.hide();
        s.setTextTrackpadPreviewExpanded(wanted && android.os.Build.VERSION.SDK_INT < 30);
        s.synchronizeCursorUpdates();
        if (wanted) refreshPreview();
    }

    private void refreshPreview() {
        if (!needsCursorUpdates()) return;
        InputConnection target = previewTarget;
        boolean password = EditorPolicy.password(s.editorInputType);
        int length = selectionStart < 0 || selectionEnd < 0 ? -1 : Math.abs(selectionEnd - selectionStart);
        boolean reverse = selectionEnd < selectionStart;
        previewReads.request(() -> TextTrackpadText.readPreview(
            limit -> target.getTextBeforeCursor(limit, 0), limit -> target.getTextAfterCursor(limit, 0),
            length, password), value -> {
                if (!needsCursorUpdates() || previewTarget != target || !ViewPolicy.isVisible(s.textEditPanel)) return;
                previewText = value == null ? null : value.direction(reverse);
                showPreview();
            });
    }

    void cursorAnchor(android.view.inputmethod.CursorAnchorInfo info) {
        if (!needsCursorUpdates()) return;
        previewAnchor = null;
        if (info != null && (info.getInsertionMarkerFlags()
                & android.view.inputmethod.CursorAnchorInfo.FLAG_HAS_VISIBLE_REGION) != 0) {
            android.graphics.RectF bounds = new android.graphics.RectF(info.getInsertionMarkerHorizontal(),
                info.getInsertionMarkerTop(), info.getInsertionMarkerHorizontal(), info.getInsertionMarkerBottom());
            info.getMatrix().mapRect(bounds);
            if (Float.isFinite(bounds.left) && Float.isFinite(bounds.right)
                    && Float.isFinite(bounds.top) && Float.isFinite(bounds.bottom)
                    && bounds.top <= bounds.bottom) previewAnchor = bounds;
        }
        if (previewText != null) showPreview();
    }

    private void showPreview() {
        if (magnifier == null) magnifier = new TextTrackpadMagnifier(s);
        magnifier.show(s.keyboardSurface, previewAnchor, previewText,
            android.graphics.Color.parseColor(s.skin.background()), android.graphics.Color.parseColor(s.skin.keyForeground()),
            android.graphics.Color.parseColor(s.skin.accent()));
    }

    private void selectTrackpad(TextTrackpadGesture.Tap tap) {
        InputConnection target = s.connection;
        if (target == null || EditorPolicy.password(s.editorInputType)) return;
        long version = selectionVersion.current();
        selectionReads.request(() -> readTrackpadSelection(target, tap), range -> {
            if (s.connection != target || version != selectionVersion.current() || !ViewPolicy.isVisible(s.textEditPanel)) return;
            if (range == null) {
                s.notice("当前编辑器未提供完整的词或行，仍可长按拖动选择");
                return;
            }
            s.selectionEcho.invalidate();
            try {
                if (target.setSelection(range.start(), range.end())) selectionVersion.applied(range.start(), range.end());
                else s.notice("当前输入框不支持选择");
            }
            catch (RuntimeException ignored) { s.notice("当前输入框不支持选择"); }
        });
    }

    private TextTrackpadText.Range readTrackpadSelection(InputConnection target, TextTrackpadGesture.Tap tap) {
        try {
            var request = new android.view.inputmethod.ExtractedTextRequest();
            request.hintMaxChars = TextTrackpadText.SELECTION_CHARS;
            var extracted = target.getExtractedText(request, 0);
            if (extracted == null || extracted.text == null || extracted.startOffset < 0
                    || extracted.partialStartOffset != -1 || extracted.selectionStart < 0 || extracted.selectionEnd < 0
                    || extracted.selectionStart > extracted.text.length() || extracted.selectionEnd > extracted.text.length()
                    || (long) extracted.startOffset + extracted.text.length() > Integer.MAX_VALUE) return null;
            int focus = extracted.selectionEnd;
            int from = Math.max(0, focus - TextTrackpadText.SELECTION_CHARS / 2);
            int to = Math.min(extracted.text.length(), from + TextTrackpadText.SELECTION_CHARS);
            String text = extracted.text.subSequence(from, to).toString();
            int tail = Math.max(extracted.selectionStart, extracted.selectionEnd);
            int remaining = extracted.text.length() - tail;
            boolean ends = to == extracted.text.length() && remaining <= TextTrackpadText.SELECTION_CHARS
                && TextTrackpadText.endsDocument(extracted.text, tail, target.getTextAfterCursor(remaining + 1, 0));
            boolean begins = extracted.startOffset == 0 && from == 0;
            int offset = extracted.startOffset + from;
            int caret = extracted.startOffset + focus;
            return tap == TextTrackpadGesture.Tap.WORD
                ? TextTrackpadText.word(text, offset, caret, begins, ends, java.util.Locale.getDefault())
                : TextTrackpadText.line(text, offset, caret, begins, ends);
        } catch (RuntimeException ignored) { return null; }
    }

    void shutdown() {
        destroyed = true;
        modeSaveGeneration++;
        close();
        selectionReads.close();
        previewReads.close();
        trackpadWorker.shutdownNow();
    }

    private static KeyEvent event(long downTime, long eventTime, int action, int keyCode, int metaState) {
        return new KeyEvent(downTime, eventTime, action, keyCode, 0, metaState,
            KeyCharacterMap.VIRTUAL_KEYBOARD, 0,
            KeyEvent.FLAG_SOFT_KEYBOARD | KeyEvent.FLAG_KEEP_TOUCH_MODE);
    }

    private void pasteClipboardText(InputConnection target) {
        ClipboardManager clipboard = s.getSystemService(ClipboardManager.class);
        ClipData clip = clipboard == null ? null : clipboard.getPrimaryClip();
        if (clip == null || clip.getItemCount() == 0) return;
        CharSequence text = clip.getItemAt(0).coerceToText(s);
        if (text != null && text.length() > 0) InputConnectionGuard.commitText(target, text, 1);
    }
}
