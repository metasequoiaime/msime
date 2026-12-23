package app.msime.android;

import app.msime.android.LayoutPolicy;

import android.graphics.Color;
import android.graphics.Rect;
import android.os.SystemClock;
import android.view.KeyCharacterMap;
import android.view.KeyEvent;
import android.view.TouchDelegate;
import android.view.inputmethod.InputConnection;
import android.util.TypedValue;
import android.view.Gravity;
import android.view.View;
import android.widget.Button;
import android.widget.FrameLayout;
import android.widget.HorizontalScrollView;
import android.widget.LinearLayout;
import android.widget.TextView;

/**
 * 键盘顶部一行（设计 50 dp）：空闲时是工具栏（品牌、中间工具和靠边的常驻按钮），组词时是候选条（读音 + 候选 chip + 分隔线 + 展开键），「键盘调整」时照常显示，盖在遮罩下面。状态仍在服务里。
 */
final class ImeToolbar {
    /** 组词时读音那一行的最小高度（设计稿按 12 sp 的读音排的 14 dp）。读音字号跟设置「预编辑字号」（`candidate_preedit_font_size`）按比例缩放（ReadingRowPolicy.textSizeSp，默认仍是 12 sp），字号变大、系统字体放大或厂商字体更高时按读音实际高度加上 {@link #READING_GAP_DP} 加高，见 ReadingRowPolicy；空闲时的工具栏取读音行加候选行的同一高度，打字时键盘不变高。 */
    static final int READING_ROW_DP = 14;
    /** 读音和下面候选行之间固定留的间距（#6107），是读音行的下内边距，计入读音行高度，所以键盘总高随之多出这几 dp。 */
    static final int READING_GAP_DP = 3;
    /** 候选 chip 那一行的高度：候选字加一行 0.62 倍的释义和选中 chip 的上下留白。设计是 34 dp，实测 34、36 dp 时选中的 chip 和释义都会伸出候选行压到下面的键，所以取 42 dp。 */
    static final int CANDIDATE_LINE_DP = 42;
    /** 多出一行释义时每行加的高度。 */
    static final int EXTRA_GLOSS_ROW_DP = 14;

    private final MSIMEInputService s;
    private Button[] shortcutButtons;
    private final java.util.EnumMap<ToolbarOrderPolicy.Item, Button> editButtons =
        new java.util.EnumMap<>(ToolbarOrderPolicy.Item.class);
    private java.util.List<ToolbarOrderPolicy.Item> appliedOrder;
    private ToolbarEditPolicy.Side side = ToolbarEditPolicy.Side.RIGHT;
    private View spacer;
    private ToolbarOrderPolicy.Item pinnedItem = ToolbarPinnedPolicy.DEFAULT;
    private LinearLayout recentClipPinnedSlot;
    /** 「最近复制」那一行自己的剪贴板入口和收起键，和工具栏上的同一套配色。 */
    private Button recentClipHistoryButton;
    private Button recentClipDismissButton;
    /** 「最近复制」预览右边的分词或分类快捷键（#10079），由设置「复制后自动显示快捷键」决定显示哪个。 */
    private Button recentClipActionButton;
    private RecentClipViews toolbarRecentClip;
    /** 文本编辑面板标题行里的那一份「最近复制」：盖住工具栏时代替上面这一行，内容和这一行同步。 */
    private RecentClipViews textEditRecentClip;
    private String recentClipText;
    private boolean recentClipImage;
    private int edgeButtonWidth;
    private int shortcutButtonHeight;
    private int middleButtonWidth;
    /** 收起键没被选为常驻、但此刻必须露出来（{@link MSIMEInputService#dismissKeyForced}），放在常驻按钮右边而不是中间滚动区。 */
    private boolean dismissOnEdge;
    private int edgeDrawPercent = 100;
    private String styleCacheKey;
    private int iconColor;
    private int activeIconColor;
    private int activeBackgroundColor;
    private int foregroundColor;
    private int hairlineColor;
    private int hintColor;

    ImeToolbar(MSIMEInputService s) {
        this.s = s;
    }

    /** 空闲工具栏：品牌、表情、常用语、剪贴板、皮肤、输入方式、浮动键盘、文本编辑、撤销、重做、语音、随机数字、收起及编辑动作；品牌键固定在行首，可配置的常驻按钮（默认收起，{@link ToolbarPinnedPolicy}）固定在靠的那一端（默认行尾，{@link ToolbarEditPolicy.Side}），其余可见工具按固定格宽、固定间距聚到它旁边（{@link ToolbarClusterPolicy}，与 iOS 相同），图标间距不随可见工具的数量变化；放不下时中间的工具横向滚动，起始位置露出用户排在最前面的工具；哪些显示由 render 按 `touch_toolbar` 与本地设置决定。数字键面上有算式结果时，品牌键右边多一个结果胶囊（{@link ImeCalculator}）。 */
    void installShortcutBar(Button dismissButton) {
        appliedOrder = null;
        s.shortcutBar.removeAllViews();
        s.dismissShortcutButton = dismissButton;
        shortcutButtons = new Button[ToolbarOrderPolicy.DEFAULT_ORDER.size()];
        int slot = 0;
        for (ToolbarOrderPolicy.Item item : ToolbarOrderPolicy.DEFAULT_ORDER)
            shortcutButtons[slot++] = buttonFor(item);
        for (Button button : shortcutButtons) bindEditor(button);
        s.imeTextEditPanel.bindShortcut(s.textEditShortcutButton);
        for (Button button : new Button[] {s.moreButton, s.symbolShortcutButton}) {
            bindEditor(button);
            if (button.getParent() instanceof LinearLayout parent) parent.removeView(button);
            LinearLayout.LayoutParams params = new LinearLayout.LayoutParams(s.pixels(44), s.pixels(44));
            params.setMarginStart(s.pixels(1));
            params.setMarginEnd(s.pixels(1));
            int position = button == s.moreButton ? 0 : 1;
            s.shortcutToolbar.addView(button, position, params);
            ViewPolicy.setMinimumWidth(button, s.pixels(40));
        }
        if (s.shortcutScroll.getParent() instanceof LinearLayout parent) parent.removeView(s.shortcutScroll);
        s.shortcutToolbar.addView(s.shortcutScroll, new LinearLayout.LayoutParams(
            0, LinearLayout.LayoutParams.MATCH_PARENT, 1));
        // 数字键面的计算结果（#5688）放在中间滚动区最前面；没有结果时隐藏，不占宽度。
        Button result = s.imeCalculator.chip();
        if (result.getParent() instanceof LinearLayout parent) parent.removeView(result);
        s.shortcutBar.addView(result, new LinearLayout.LayoutParams(
            LinearLayout.LayoutParams.WRAP_CONTENT, s.pixels(44)));
        // 结果胶囊和工具之间的可伸缩空白：滚动区铺满视口（fillViewport），工具放得下时空白吃掉余下的宽度，靠右时空白在工具前面、靠左时在后面；放不下时空白宽度为 0，内容从头排起，滚动起始位置就是用户排在最前面的工具。
        spacer = new View(s);
        spacer.setImportantForAccessibility(View.IMPORTANT_FOR_ACCESSIBILITY_NO);
        s.shortcutBar.addView(spacer, new LinearLayout.LayoutParams(0, 0, 1));
        applyShortcutOrder();
        // 旧的回复、简繁、AI 润色、⚙ 入口不在新工具栏上：AI 在功能面板第 2 页，设置在功能面板里。按钮对象保留，服务里其余代码照常更新它们的状态。语音按钮回到了中间区（#10142）：「键盘 → 工具栏 → 语音」写的 `touch_voice_shortcut` 决定它显不显示，它和其他工具一样参与排序和尺寸调整。
        for (Button retired : new Button[] {s.scriptShortcutButton, s.aiPolishShortcutButton,
                s.replyShortcutButton, s.layoutSettingsButton}) {
            if (retired == null) continue;
            if (retired.getParent() instanceof LinearLayout parent) parent.removeView(retired);
            ViewPolicy.hide(retired);
        }
    }

    /**
     * 调整空闲工具栏的图标与点击区；滚动区的宽度由子按钮自然撑开，按钮之间的间距不随尺寸变化。
     *
     * <p>单独设了工具栏尺寸时按 {@code percent} 缩放。跟随候选栏时按钮是 44 dp，「候选栏大小」调小、这一行（{@code rowHeightPx}）矮于 44 dp 和 100% 时的行高（{@code designRowPx}）时，按钮高度取行高，图标和选中底块按同一比例缩小（#10137），按钮宽度不变，点击区不会变窄。
     */
    void applyShortcutSize(int percent, boolean custom, int rowHeightPx, int designRowPx) {
        if (shortcutButtons == null) return;
        applyShortcutOrder();
        int followedButton = s.pixels(44);
        int height = custom ? s.pixels(ToolbarSizePolicy.buttonHeightDp(percent))
            : ToolbarSizePolicy.followedButtonHeight(rowHeightPx, followedButton, designRowPx);
        int drawPercent = custom ? percent
            : ToolbarSizePolicy.followedPercent(rowHeightPx, followedButton, designRowPx);
        int edgeWidth = s.pixels(ToolbarSizePolicy.buttonWidthDp(44, percent));
        int middleWidth = s.pixels(ToolbarSizePolicy.buttonWidthDp(ToolbarClusterPolicy.CELL_DP, percent));
        edgeButtonWidth = edgeWidth;
        middleButtonWidth = middleWidth;
        shortcutButtonHeight = height;
        // 26 键长空格样式的「符」与品牌键和常驻按钮一起缩放，避免矮行裁掉图标。
        for (Button button : new Button[] {s.moreButton, s.symbolShortcutButton}) {
            if (button == null) continue;
            resizeButton(button, edgeWidth, height);
            if (button instanceof KeyboardShortcutButton shortcut) shortcut.setSizePercent(drawPercent);
            if (button instanceof KeyboardBrandButton brand) brand.setSizePercent(drawPercent);
        }
        if (pinnedButton() != null) {
            resizeButton(pinnedButton(), edgeWidth, height);
            if (pinnedButton() instanceof KeyboardShortcutButton shortcut) shortcut.setSizePercent(drawPercent);
        }
        for (Button button : shortcutButtons) {
            if (button == pinnedButton()) continue;
            resizeButton(button, dismissOnEdge && button == s.dismissShortcutButton ? edgeWidth : middleWidth, height);
            if (button instanceof KeyboardShortcutButton shortcut) shortcut.setSizePercent(drawPercent);
        }
        applyEdgeGap(edgeWidth, middleWidth);
        Button result = s.imeCalculator.chip();
        if (result != null && result.getLayoutParams() != null
                && result.getLayoutParams().height != height) {
            result.getLayoutParams().height = height;
            result.requestLayout();
        }
        if (s.recentClipRow != null) {
            if (recentClipPinnedSlot != null && recentClipPinnedSlot.getLayoutParams().width != edgeWidth) {
                recentClipPinnedSlot.getLayoutParams().width = edgeWidth;
                recentClipPinnedSlot.requestLayout();
            }
            int verticalPadding = custom ? 0 : s.pixels(4);
            if (s.recentClipRow.getPaddingTop() != verticalPadding)
                s.recentClipRow.setPadding(s.pixels(2), verticalPadding, s.pixels(2), verticalPadding);
            for (Button button : new Button[] {recentClipHistoryButton, recentClipDismissButton}) {
                if (button == null || button.getLayoutParams() == null) continue;
                if (button.getLayoutParams().width != edgeWidth) {
                    button.getLayoutParams().width = edgeWidth;
                    button.requestLayout();
                }
                if (button instanceof KeyboardShortcutButton shortcut) shortcut.setSizePercent(drawPercent);
            }
            // 分词或分类快捷键（#10079）宽度随字，最小宽度跟两边按钮一起随工具栏大小缩放。
            if (recentClipActionButton != null && recentClipActionButton.getMinWidth() != edgeWidth)
                ViewPolicy.setMinimumWidth(recentClipActionButton, edgeWidth);
        }
        // 文本编辑面板的标题行盖在这一行上，返回、撤销、重做和两端按钮一样宽、图标一样缩放。
        edgeDrawPercent = drawPercent;
        if (s.imeTextEditPanel != null) s.imeTextEditPanel.resizeHeader(edgeWidth, drawPercent);
    }

    int edgeButtonWidth() { return edgeButtonWidth > 0 ? edgeButtonWidth : s.pixels(44); }

    private int middleButtonWidth() { return middleButtonWidth > 0 ? middleButtonWidth : s.pixels(ToolbarClusterPolicy.CELL_DP); }

    int edgeDrawPercent() { return edgeDrawPercent; }

    private static void resizeButton(Button button, int width, int height) {
        if (button.getLayoutParams() == null) return;
        if (button.getLayoutParams().width == width && button.getLayoutParams().height == height) return;
        button.getLayoutParams().width = width;
        button.getLayoutParams().height = height;
        button.setMinimumWidth(width);
        button.requestLayout();
    }

    /** 靠边的常驻按钮（以及被强制露出、排在它外侧的收起键）比工具的格子宽，它们前面的间距按 {@link ToolbarClusterPolicy#edgeGap} 收窄，最后一个工具到常驻按钮的图标中心距与工具之间相同。放进「最近复制」那一行时不动，那里的间距由那一行自己排。 */
    private void applyEdgeGap(int edgeWidth, int cellWidth) {
        if (shortcutButtons == null) return;
        int gap = ToolbarClusterPolicy.edgeGap(s.pixels(ToolbarClusterPolicy.GAP_DP), edgeWidth, cellWidth);
        for (Button button : new Button[] {pinnedButton(), dismissOnEdge ? s.dismissShortcutButton : null}) {
            if (button == null || button.getParent() != s.shortcutToolbar
                    || !(button.getLayoutParams() instanceof LinearLayout.LayoutParams params)) continue;
            boolean right = side == ToolbarEditPolicy.Side.RIGHT;
            int start = right ? gap : s.pixels(1);
            int end = right ? s.pixels(1) : gap - s.pixels(ToolbarClusterPolicy.GAP_DP);
            if (params.getMarginStart() == start && params.getMarginEnd() == end) continue;
            params.setMarginStart(start);
            params.setMarginEnd(end);
            button.requestLayout();
        }
    }

    /** 长按由框架消费，不再触发该按钮原来的短按动作。 */
    private void bindEditor(Button button) {
        button.setOnLongClickListener(view -> {
            s.imeKeyFeedback.playFeedback(view);
            openEditor();
            return true;
        });
    }

    void openEditor() {
        s.closeMoreTools();
        s.imeToolbarEditor.open();
    }

    /** 只移动已有视图，保留按钮原来的回调、触摸区域、无障碍身份与面板激活态。 */
    private void applyShortcutOrder() {
        if (shortcutButtons == null || s.shortcutBar == null) return;
        java.util.List<ToolbarOrderPolicy.Item> order = ToolbarOrderPolicy.ordered(
            s.localSettings.text(AndroidLocalSettings.TOOLBAR_ORDER));
        ToolbarOrderPolicy.Item selected = ToolbarPinnedPolicy.item(
            s.localSettings.choice(AndroidLocalSettings.TOOLBAR_PINNED));
        ToolbarEditPolicy.Side chosen = ToolbarEditPolicy.Side.of(
            s.localSettings.choice(AndroidLocalSettings.TOOLBAR_SIDE));
        if (!order.equals(appliedOrder) || selected != pinnedItem || chosen != side) {
            pinnedItem = selected;
            side = chosen;
            for (Button button : shortcutButtons) {
                if (button.getParent() instanceof LinearLayout parent) parent.removeView(button);
            }
            // 算式结果（靠右时还有它后面的可伸缩空白）保留在中间滚动区最前面，常驻按钮不进滚动区。
            int index = leadingChildren();
            for (ToolbarOrderPolicy.Item item : order) {
                if (item == pinnedItem) continue;
                Button button = buttonFor(item);
                LinearLayout.LayoutParams params = new LinearLayout.LayoutParams(
                    s.pixels(ToolbarClusterPolicy.CELL_DP), s.pixels(44));
                params.setMarginStart(s.pixels(ToolbarClusterPolicy.GAP_DP));
                s.shortcutBar.addView(button, Math.min(index++, s.shortcutBar.getChildCount()), params);
                ViewPolicy.setMinimumWidth(button, s.pixels(40));
            }
            placeSpacer();
            placeRecentClipSlot();
            appliedOrder = order;
        }
        Button pinned = buttonFor(pinnedItem);
        LinearLayout parent = recentClipPinnedSlot != null && ViewPolicy.isVisible(s.recentClipRow)
            ? recentClipPinnedSlot : s.shortcutToolbar;
        if (pinned.getParent() != parent) {
            if (pinned.getParent() instanceof LinearLayout oldParent) oldParent.removeView(pinned);
            LinearLayout.LayoutParams params = new LinearLayout.LayoutParams(edgeButtonWidth(),
                shortcutButtonHeight > 0 ? shortcutButtonHeight : s.pixels(44));
            params.setMarginStart(parent == s.shortcutToolbar ? s.pixels(1) : 0);
            params.setMarginEnd(parent == s.shortcutToolbar ? s.pixels(1) : 0);
            parent.addView(pinned, edgeIndex(parent), params);
            ViewPolicy.setMinimumWidth(pinned, s.pixels(40));
        }
        placeForcedDismiss(order, parent);
        applyEdgeGap(edgeButtonWidth(), middleButtonWidth());
    }

    /** 候选条模式的展开键、「显示方式：隐藏」时临时露出那一行的返回键都是收起键：常驻位换成别的工具时，这几种状态把它挪到常驻按钮外侧，状态结束再放回中间滚动区它原来的顺位。 */
    private void placeForcedDismiss(java.util.List<ToolbarOrderPolicy.Item> order, LinearLayout edge) {
        Button dismiss = s.dismissShortcutButton;
        dismissOnEdge = pinnedItem != ToolbarOrderPolicy.Item.DISMISS && s.dismissKeyForced;
        if (pinnedItem == ToolbarOrderPolicy.Item.DISMISS) return;
        LinearLayout target = dismissOnEdge ? edge : s.shortcutBar;
        if (dismiss.getParent() == target && (!dismissOnEdge || target.indexOfChild(dismiss)
                == (side == ToolbarEditPolicy.Side.RIGHT ? target.getChildCount() - 1
                    : target.indexOfChild(pinnedButton()) - 1))) return;
        if (dismiss.getParent() instanceof LinearLayout oldParent) oldParent.removeView(dismiss);
        int height = shortcutButtonHeight > 0 ? shortcutButtonHeight : s.pixels(44);
        if (dismissOnEdge) {
            LinearLayout.LayoutParams params = new LinearLayout.LayoutParams(edgeButtonWidth(), height);
            params.setMarginStart(edge == s.shortcutToolbar ? s.pixels(1) : 0);
            params.setMarginEnd(edge == s.shortcutToolbar ? s.pixels(1) : 0);
            edge.addView(dismiss, side == ToolbarEditPolicy.Side.RIGHT ? -1 : edge.indexOfChild(pinnedButton()), params);
            return;
        }
        // 中间滚动区最前面是算式结果（靠右时还有可伸缩空白），后面按排序排列，跳过放在常驻位的那一个。
        int index = leadingChildren();
        for (ToolbarOrderPolicy.Item item : order) {
            if (item == ToolbarOrderPolicy.Item.DISMISS) break;
            if (item != pinnedItem) index++;
        }
        LinearLayout.LayoutParams params = new LinearLayout.LayoutParams(middleButtonWidth(), height);
        params.setMarginStart(s.pixels(ToolbarClusterPolicy.GAP_DP));
        s.shortcutBar.addView(dismiss, Math.min(index, s.shortcutBar.getChildCount()), params);
        ViewPolicy.setMinimumWidth(dismiss, s.pixels(40));
    }

    private int leadingChildren() {
        return side == ToolbarEditPolicy.Side.RIGHT ? ToolbarClusterPolicy.LEADING_CHILDREN : 1;
    }

    private void placeSpacer() {
        if (spacer == null) return;
        s.shortcutBar.removeView(spacer);
        s.shortcutBar.addView(spacer, side == ToolbarEditPolicy.Side.RIGHT ? 1
            : Math.min(s.shortcutBar.getChildCount(), appliedToolCount() + 1));
    }

    private void placeRecentClipSlot() {
        if (recentClipPinnedSlot == null || !(recentClipPinnedSlot.getParent() instanceof LinearLayout row)) return;
        row.removeView(recentClipPinnedSlot);
        row.addView(recentClipPinnedSlot, side == ToolbarEditPolicy.Side.RIGHT ? -1 : 0);
    }

    private int appliedToolCount() {
        int count = 0;
        for (Button button : shortcutButtons) if (button.getParent() == s.shortcutBar) count++;
        return count;
    }

    private int edgeIndex(LinearLayout parent) {
        if (side == ToolbarEditPolicy.Side.RIGHT) return -1;
        return parent == s.shortcutToolbar ? parent.indexOfChild(s.shortcutScroll) : 0;
    }

    private Button buttonFor(ToolbarOrderPolicy.Item item) {
        return switch (item) {
            case EMOJI -> s.emojiShortcutButton;
            case PHRASE -> s.phraseShortcutButton;
            case CLIPBOARD -> s.clipboardShortcutButton;
            case SKIN -> s.skinButton;
            case SCHEME -> s.schemeButton;
            case FLOATING -> s.floatingShortcutButton;
            case TEXT_EDIT -> s.textEditShortcutButton;
            case UNDO -> s.undoShortcutButton;
            case REDO -> s.redoShortcutButton;
            case VOICE -> s.voiceShortcutButton;
            case RANDOM_DIGITS -> s.randomDigitsShortcutButton;
            case LOCAL_INPUT -> s.localInputShortcutButton;
            case DISMISS -> s.dismissShortcutButton;
            case SELECT_ALL, CUT, COPY, PASTE -> editButtons.get(item);
        };
    }

    private Button pinnedButton() { return buttonFor(pinnedItem); }

    ToolbarOrderPolicy.Item pinnedItem() {
        return ToolbarPinnedPolicy.item(s.localSettings.choice(AndroidLocalSettings.TOOLBAR_PINNED));
    }

    boolean isPinned(ToolbarOrderPolicy.Item item) { return pinnedItem() == item; }

    /** 读音行当前 TouchDelegate 的范围，用来判断重新布局后是否需要换新的。 */
    private Rect preeditTouchBounds;

    /** 读音的可点区域，范围由 {@link ReadingRowPolicy#touchTarget} 算。坐标是读音行自己的。 */
    private static Rect preeditTouchTarget(View header, View preeditFrame) {
        int[] target = ReadingRowPolicy.touchTarget(header.getLayoutDirection() == View.LAYOUT_DIRECTION_RTL,
            header.getWidth(), header.getHeight(), preeditFrame.getLeft(), preeditFrame.getRight());
        return new Rect(target[0], target[1], target[2], target[3]);
    }

    /** 读音行（读音、提示、页码、漢、退出本地模式）与工具栏的滚动容器；读音行只在组词或有提示时显示。 */
    void buildCandidateHeader(LinearLayout candidateRegion) {
        LinearLayout candidateHeader = LayoutPolicy.row(s);
        ViewPolicy.setCenteredVertically(candidateHeader);
        LayoutPolicy.setPaddingDp(candidateHeader, s, 10, 0, 6, READING_GAP_DP);
        s.candidateHeader = candidateHeader;
        s.preedit = toolbarText(12);
        ViewPolicy.setMaxLinesEllipsized(s.preedit, 1);
        // 胶囊紧挨着候选栏和按键，轻点很容易误触，所以只在长按时打开本地模式菜单。
        s.preedit.setOnLongClickListener(ignored -> {
            s.imeKeyFeedback.playFeedback(s.preedit);
            s.imePanels.showLocalInputMenu();
            return true;
        });
        // 点击现有标题进入临时放大编辑，不在细小的标题里直接定位。
        s.preedit.setOnClickListener(ignored -> {
            s.imeKeyFeedback.playFeedback(s.preedit);
            s.imeCompositionEditor.open();
        });
        ViewPolicy.setClickable(s.preedit, false);
        LinearLayout preeditFrame = LayoutPolicy.row(s);
        ViewPolicy.setStartCenteredVertically(preeditFrame);
        preeditFrame.addView(s.preedit, new LinearLayout.LayoutParams(
            LinearLayout.LayoutParams.WRAP_CONTENT, LinearLayout.LayoutParams.WRAP_CONTENT));
        candidateHeader.addView(preeditFrame, LayoutPolicy.weightedWrapParams(1));
        // 读音本身只有文字那么大，打 wo 这样的短拼音时只有十几 dp 宽，点偏一点就点不中（#10474）。读音所在的那一段（从行首到右边的提示、页码、漢、× 为止）连同行底和候选行之间的间距，子视图都不接的触摸经 TouchDelegate 交给读音；能不能点、能不能长按仍由读音自己的状态决定，不能编辑时照样不接。读音行就是键盘可触摸区域的最上沿，往上没法扩；行高不变。
        // 只在范围真的变了时才换一个新的 TouchDelegate：它把“这一次按下是否交给读音”记在实例上，异步候选、云候选或提示通道更新引起的重新布局如果在手指按住时换掉它，新实例收不到后续的移动和抬起，读音就会一直停在按下状态、丢掉这次点按，长按计时也不会取消，手指早已抬起后仍会弹出本地模式菜单。
        candidateHeader.addOnLayoutChangeListener((v, l, t, r, b, ol, ot, or, ob) -> {
            Rect target = preeditTouchTarget(candidateHeader, preeditFrame);
            if (target.equals(preeditTouchBounds)) return;
            preeditTouchBounds = target;
            candidateHeader.setTouchDelegate(new TouchDelegate(target, s.preedit));
        });
        // 宿主提示通道：正常为空，只有准备中、失败或提示时才有文字。
        s.status = toolbarText(ReadingRowSizing.STATUS_TEXT_SP);
        ViewPolicy.setMaxLinesEllipsized(s.status, 1);
        ViewPolicy.setEndCenteredVertically(s.status);
        LayoutPolicy.setPaddingDp(s.status, s, 6, 0, 2, 0);
        candidateHeader.addView(s.status, new LinearLayout.LayoutParams(
            LinearLayout.LayoutParams.WRAP_CONTENT, LinearLayout.LayoutParams.WRAP_CONTENT));
        s.candidatePage = toolbarText(ReadingRowSizing.STATUS_TEXT_SP);
        candidateHeader.addView(s.candidatePage, new LinearLayout.LayoutParams(
            LinearLayout.LayoutParams.WRAP_CONTENT, LinearLayout.LayoutParams.WRAP_CONTENT));
        s.shortcutBar = LayoutPolicy.row(s);
        ViewPolicy.setCenteredVertically(s.shortcutBar);
        s.shortcutToolbar = LayoutPolicy.row(s);
        ViewPolicy.setCenteredVertically(s.shortcutToolbar);
        ViewPolicy.setUiDescription(s.shortcutToolbar, "键盘快捷栏");
        LayoutPolicy.setPaddingDp(s.shortcutToolbar, s, 2, 0, 2, 0);
        s.shortcutScroll = new HorizontalScrollView(s);
        s.shortcutScroll.setHorizontalScrollBarEnabled(false);
        ViewPolicy.setUiDescription(s.shortcutScroll, "可滑动键盘工具");
        s.shortcutScroll.setFillViewport(true);
        s.shortcutScroll.addView(s.shortcutBar, new HorizontalScrollView.LayoutParams(
            LinearLayout.LayoutParams.WRAP_CONTENT, LinearLayout.LayoutParams.MATCH_PARENT));
        s.shortcutToolbar.addView(s.shortcutScroll, new LinearLayout.LayoutParams(
            0, LinearLayout.LayoutParams.MATCH_PARENT, 1));
        s.scriptShortcutButton = s.button(s.shortcutBar, "简", s::toggleChineseOutput);
        s.symbolShortcutButton = s.keyId(s.shortcutButton(s.shortcutBar, "符",
            KeyboardShortcutIconPolicy.Icon.SYMBOL, s.imePanels::showSymbolPanel), "SoftSymbol");
        ViewPolicy.setUiDescription(s.symbolShortcutButton, "打开符号面板");
        ViewPolicy.setUiDescription(s.scriptShortcutButton, "切换到繁体");
        s.emojiShortcutButton = s.shortcutButton(s.shortcutBar, "☺",
            KeyboardShortcutIconPolicy.Icon.EMOJI,
            panelToggle(() -> s.emojiPanel, s.imePanels::showEmojiPicker));
        ViewPolicy.setUiDescription(s.emojiShortcutButton, "表情");
        s.keyId(s.emojiShortcutButton, "SoftEmoji");
        s.phraseShortcutButton = s.shortcutButton(s.shortcutBar, "常用语",
            KeyboardShortcutIconPolicy.Icon.PHRASE,
            panelToggle(() -> s.phraseScroll, s.imePanels::showCommonPhrases));
        ViewPolicy.setUiDescription(s.phraseShortcutButton, "常用语");
        s.clipboardShortcutButton = s.shortcutButton(s.shortcutBar, "剪贴板",
            KeyboardShortcutIconPolicy.Icon.CLIPBOARD,
            panelToggle(() -> s.clipboardSurface, s.imePanels::showClipboardHistory));
        ViewPolicy.setUiDescription(s.clipboardShortcutButton, "剪贴板");
        // 浮动键盘按钮默认不在工具栏上，用户在设置「键盘工具栏」里打开（#5621）。
        s.floatingShortcutButton = s.shortcutButton(s.shortcutBar, "浮动键盘",
            KeyboardShortcutIconPolicy.Icon.FLOATING, s::toggleFloatingKeyboard);
        ViewPolicy.setUiDescription(s.floatingShortcutButton, "浮动键盘");
        // 文本编辑按钮同样默认不在工具栏上（#6351），点按开关文本编辑面板，与功能面板里的「文本编辑」是同一个面板。
        s.textEditShortcutButton = s.shortcutButton(s.shortcutBar, "文本编辑",
            KeyboardShortcutIconPolicy.Icon.TEXT_EDIT,
            panelToggle(() -> s.textEditPanel, s.imeTextEditPanel::show));
        ViewPolicy.setUiDescription(s.textEditShortcutButton, "文本编辑");
        editButtons.clear();
        for (ToolbarOrderPolicy.Item item : ToolbarOrderPolicy.DEFAULT_ORDER) {
            if (item.editAction == null) continue;
            Button edit = s.shortcutButton(s.shortcutBar, item.label, KeyboardShortcutIconPolicy.Icon.EDIT_ACTION,
                () -> s.imeTextEditPanel.performShortcut(item));
            ViewPolicy.setUiDescription(edit, item.label);
            editButtons.put(item, edit);
        }
        s.undoShortcutButton = s.shortcutButton(s.shortcutBar, "撤销",
            KeyboardShortcutIconPolicy.Icon.UNDO, () -> performHistory(false));
        ViewPolicy.setUiDescription(s.undoShortcutButton, "撤销");
        s.redoShortcutButton = s.shortcutButton(s.shortcutBar, "重做",
            KeyboardShortcutIconPolicy.Icon.REDO, () -> performHistory(true));
        ViewPolicy.setUiDescription(s.redoShortcutButton, "重做");
        s.voiceShortcutButton = s.shortcutButton(s.shortcutBar, "语音",
            KeyboardShortcutIconPolicy.Icon.VOICE, s::startVoiceRecognition);
        ViewPolicy.setUiDescription(s.voiceShortcutButton, "语音输入");
        s.keyId(s.voiceShortcutButton, "SoftVoice");
        s.randomDigitsShortcutButton = s.shortcutButton(s.shortcutBar, "随",
            KeyboardShortcutIconPolicy.Icon.RANDOM_DIGITS, s.imeLayoutRows::toggleRandomDigits);
        ViewPolicy.setUiDescription(s.randomDigitsShortcutButton, "随机数字");
        s.aiPolishShortcutButton = s.button(s.shortcutBar, "AI", s.imePanels::showAiPolish);
        ViewPolicy.setUiDescription(s.aiPolishShortcutButton, "打开 AI 润色");
        s.replyShortcutButton = s.shortcutButton(s.shortcutBar, "回复",
            KeyboardShortcutIconPolicy.Icon.REPLY, s::toggleReplyKeyboard);
        ViewPolicy.setUiDescription(s.replyShortcutButton, "生成高情商回复");
        // 漢 是韩语键盘 Hanja 键的触屏对应：列出组字音节的汉字，再点一次关上；注音组字时同一个键读作 選，经共享命令 16 打开转换列表。只在这两种情况下由 render 显示。
        KeyboardPressButton hanja = new KeyboardPressButton(s);
        hanja.setKeyboardRole(KeyboardKeyRole.GLYPH);
        s.hanjaButton = hanja;
        ViewPolicy.setAllCapsFalse(s.hanjaButton);
        s.hanjaButton.setText("漢");
        KeyboardTypographyPolicy.setKeyTextSize(s.hanjaButton, ReadingRowSizing.HANJA_TEXT_SP);
        ViewPolicy.setUiDescription(s.hanjaButton, "转换为汉字");
        ViewPolicy.hide(s.hanjaButton);
        bindToolbarAction(s.hanjaButton,
            () -> s.command(KoreanInputPolicy.CONVERT_HANJA_COMMAND));
        LayoutPolicy.setHorizontalPaddingDp(s.hanjaButton, s, 8);
        ViewPolicy.clearMinimumHeight(s.hanjaButton);
        candidateHeader.addView(s.hanjaButton, new LinearLayout.LayoutParams(
            LinearLayout.LayoutParams.WRAP_CONTENT, LinearLayout.LayoutParams.MATCH_PARENT));
        s.exitLocalModeButton = new KeyboardBorderlessButton(s);
        ViewPolicy.setAllCapsFalse(s.exitLocalModeButton);
        s.exitLocalModeButton.setText("×");
        KeyboardTypographyPolicy.setKeyTextSize(s.exitLocalModeButton, ReadingRowSizing.EXIT_TEXT_SP);
        ViewPolicy.setUiDescription(s.exitLocalModeButton, "退出本地模式");
        ViewPolicy.clearPadding(s.exitLocalModeButton);
        s.imeStyler.styleButton(s.exitLocalModeButton, true);
        bindToolbarAction(s.exitLocalModeButton, s::exitLocalMode);
        ViewPolicy.clearMinimumHeight(s.exitLocalModeButton);
        candidateHeader.addView(s.exitLocalModeButton, new LinearLayout.LayoutParams(
            s.pixels(32), LinearLayout.LayoutParams.MATCH_PARENT));
        candidateRegion.addView(candidateHeader, LayoutPolicy.matchWidthHeightPx(
            s.pixels(READING_ROW_DP)));
    }

    boolean hasEditShortcuts() {
        for (ToolbarOrderPolicy.Item item : editButtons.keySet())
            if (s.localSettings.bool(item.preferenceKey)) return true;
        return false;
    }

    void updateEditShortcuts() {
        for (var entry : editButtons.entrySet()) {
            ToolbarOrderPolicy.Item item = entry.getKey();
            ViewPolicy.setVisible(entry.getValue(), s.toolbarItemVisible(s.localSettings.bool(item.preferenceKey), item));
            ViewPolicy.setEnabled(entry.getValue(), item.editEnabled(s.connection != null, EditorPolicy.password(s.editorInputType)));
        }
    }

    /** 撤销、重做能不能点：没有输入框或在密码框里时不能；其余情况编辑器的历史不可读，一律当作可点。工具栏和文本编辑面板的标题行共用。 */
    boolean canDispatchHistory() {
        return s.connection != null && !EditorPolicy.password(s.editorInputType);
    }

    /** 历史由编辑器持有；仅发送一次快捷键，不采集文本，也不以投递成功冒充已撤销。 */
    void performHistory(boolean redo) {
        InputConnection target = s.connection;
        if (target == null || EditorPolicy.password(s.editorInputType)) return;
        if (s.session != 0 && s.hasEngineComposition()) s.command(2);
        if (s.connection != target) return;
        try {
            target.finishComposingText();
        } catch (RuntimeException ignored) { return; }
        s.selectionEcho.invalidate();
        int meta = KeyEvent.META_CTRL_ON | KeyEvent.META_CTRL_LEFT_ON;
        if (redo) meta |= KeyEvent.META_SHIFT_ON | KeyEvent.META_SHIFT_LEFT_ON;
        long down = SystemClock.uptimeMillis();
        // 无论按下是否被接收都尝试松开，连接可在任意一步断开；不追加另一种撤销命令。
        for (int action : new int[] {KeyEvent.ACTION_DOWN, KeyEvent.ACTION_UP})
            InputConnectionGuard.sendKeyEvent(target, new KeyEvent(down,
                SystemClock.uptimeMillis(), action, KeyEvent.KEYCODE_Z, 0, meta,
                KeyCharacterMap.VIRTUAL_KEYBOARD, 0,
                KeyEvent.FLAG_SOFT_KEYBOARD | KeyEvent.FLAG_KEEP_TOUCH_MODE));
    }

    private void bindToolbarAction(Button button, Runnable action) {
        ViewPolicy.bindClick(button, () -> {
            s.imeKeyFeedback.playFeedback(button);
            action.run();
        });
    }

    private TextView toolbarText(float sizeSp) {
        TextView text = ViewPolicy.textLabel(s, null, sizeSp);
        KeyboardTypographyPolicy.setKeyTextSize(text, sizeSp);
        ViewPolicy.clearFontPadding(text);
        return text;
    }


    /** 候选那一行：候选滚动区占满剩余宽度，右端是分隔线加展开键；上屏后联想按用户选的样式在展开键左边加关闭键（#10078，{@link PredictionButtonsPolicy}）。 */
    void addCandidateLine(LinearLayout candidateRegion, FrameLayout viewport, int height) {
        LinearLayout line = LayoutPolicy.row(s);
        ViewPolicy.setCenteredVertically(line);
        line.addView(viewport, LayoutPolicy.weightedMatchParentParams(1));
        CandidateCloseButton close = new CandidateCloseButton(s);
        s.closePrediction = close;
        ViewPolicy.setUiDescription(close, "关闭联想");
        bindToolbarAction(close, s::dismissPrediction);
        ViewPolicy.hide(close);
        line.addView(close, LayoutPolicy.linearParamsPx(
            s.pixels(CandidateCloseButton.WIDTH_DP), s.pixels(CandidateChevronButton.BUTTON_DP)));
        CandidateChevronButton expand = new CandidateChevronButton(s);
        s.expandCandidates = expand;
        ViewPolicy.setUiDescription(expand, "展开候选");
        bindToolbarAction(expand, () -> {
            if (s.candidatePanelOpen) s.closeCandidatePanel();
            else s.openCandidatePanel();
            expand.setExpanded(s.candidatePanelOpen);
            s.render();
        });
        ViewPolicy.hide(expand);
        line.addView(expand, LayoutPolicy.linearParamsPx(
            s.pixels(CandidateChevronButton.WIDTH_DP), s.pixels(CandidateChevronButton.BUTTON_DP)));
        s.candidateLine = line;
        ViewPolicy.hide(line);
        candidateRegion.addView(line, new LinearLayout.LayoutParams(
            LinearLayout.LayoutParams.MATCH_PARENT, height));
    }

    /** 工具栏按钮的点按：它的面板开着就回到键盘，否则先关掉别的面板再打开它。 */
    Runnable panelToggle(java.util.function.Supplier<View> panel, Runnable show) {
        return () -> {
            View current = panel.get();
            boolean open = ViewPolicy.isVisible(current);
            s.closeToolbarPanels();
            if (!open) show.run();
            s.render();
        };
    }

    /**
     * 「最近复制」（#5692）：刚复制的文字占工具栏那一行，中间是文字本身（点按粘贴），左边是剪贴板历史入口，右边是关闭预览和常驻按钮。和工具栏同高，替换它显示，过了显示窗口、用过、关掉或开始打字后换回工具栏。
     *
     * <p>剪贴板入口和常驻按钮是工具栏上的同款：只放文字和 × 时，复制之后的一分钟里要打开剪贴板历史或使用常驻按钮，都得先点 × 把这一条永久关掉。
     */
    void addRecentClipRow(LinearLayout candidateRegion) {
        LinearLayout row = LayoutPolicy.row(s);
        ViewPolicy.setCenteredVertically(row);
        LayoutPolicy.setPaddingDp(row, s, 2, 4, 2, 4);
        ViewPolicy.setUiDescription(row, "最近复制");
        Button history = s.shortcutButton(row, "剪贴板", KeyboardShortcutIconPolicy.Icon.CLIPBOARD,
            panelToggle(() -> s.clipboardSurface, s.imePanels::showClipboardHistory));
        ViewPolicy.setUiDescription(history, "剪贴板");
        history.setLayoutParams(LayoutPolicy.linearParamsPx(s.pixels(44), LinearLayout.LayoutParams.MATCH_PARENT));
        recentClipHistoryButton = history;
        RecentClipViews chip = addRecentClipChip(row);
        toolbarRecentClip = chip;
        recentClipActionButton = chip.action();
        recentClipDismissButton = chip.dismiss();
        KeyboardPressButton paste = chip.paste();
        // 文本编辑面板也显示最近复制；常驻按钮随这一行一起移动，剪贴板预览不会把它挤掉。
        recentClipPinnedSlot = LayoutPolicy.row(s);
        ViewPolicy.setCenteredVertically(recentClipPinnedSlot);
        row.addView(recentClipPinnedSlot, LayoutPolicy.linearParamsPx(s.pixels(44), LinearLayout.LayoutParams.MATCH_PARENT));
        ViewPolicy.hide(row);
        s.recentClipRow = row;
        s.recentClipButton = paste;
        candidateRegion.addView(row, LayoutPolicy.matchWidthHeightPx(
            s.pixels(KeyboardGeometry.DESIGN_TOOLBAR_ROW_HEIGHT_DP)));
    }

    /** 「最近复制」的预览（点按粘贴）、分词或分类快捷键和关闭键。 */
    record RecentClipViews(KeyboardPressButton paste, KeyboardPressButton action, KeyboardPressButton dismiss) { }

    /** 按顺序往 {@code row} 里加预览、快捷键和 ×：工具栏的「最近复制」一行和文本编辑面板的标题行用同一套。 */
    RecentClipViews addRecentClipChip(LinearLayout row) {
        KeyboardPressButton paste = ViewPolicy.newPressButton(s);
        paste.setKeyboardRole(KeyboardKeyRole.KEY);
        ViewPolicy.setAllCapsFalse(paste);
        ViewPolicy.setStartCenteredTextSizeSp(paste, 15);
        ViewPolicy.setMaxLinesEllipsized(paste, 1);
        LayoutPolicy.setSymmetricPaddingDp(paste, s, 12, 0);
        ViewPolicy.clearMinimumSize(paste);
        ViewPolicy.clearStateListAnimator(paste);
        bindToolbarAction(paste, s::pasteRecentClip);
        row.addView(paste, LayoutPolicy.weightedMatchParentParams(1));
        // 预览和 × 之间的分词或分类快捷键（#10079）：宽度随字，预览仍占剩下的全部宽度。
        KeyboardPressButton action = ViewPolicy.newPressButton(s);
        action.setKeyboardRole(KeyboardKeyRole.GLYPH);
        ViewPolicy.setAllCapsFalse(action);
        KeyboardTypographyPolicy.setKeyTextSize(action, 15);
        ViewPolicy.clearMinimumSize(action);
        ViewPolicy.clearStateListAnimator(action);
        LayoutPolicy.setSymmetricPaddingDp(action, s, 8, 0);
        ViewPolicy.setMinimumWidth(action, s.pixels(44));
        bindToolbarAction(action, s::runRecentClipQuickAction);
        ViewPolicy.hide(action);
        row.addView(action, LayoutPolicy.linearParamsPx(LinearLayout.LayoutParams.WRAP_CONTENT,
            LinearLayout.LayoutParams.MATCH_PARENT));
        KeyboardPressButton dismiss = ViewPolicy.newPressButton(s);
        dismiss.setKeyboardRole(KeyboardKeyRole.GLYPH);
        ViewPolicy.setAllCapsFalse(dismiss);
        dismiss.setText("×");
        KeyboardTypographyPolicy.setKeyTextSize(dismiss, 18);
        ViewPolicy.clearMinimumSize(dismiss);
        ViewPolicy.clearPadding(dismiss);
        ViewPolicy.setUiDescription(dismiss, "不再显示这条复制的内容");
        bindToolbarAction(dismiss, s::dismissRecentClip);
        row.addView(dismiss, LayoutPolicy.linearParamsPx(s.pixels(44), LinearLayout.LayoutParams.MATCH_PARENT));
        return new RecentClipViews(paste, action, dismiss);
    }

    /** 文本编辑面板重建标题行时登记它那一份「最近复制」，立即按当前这一条填好；返回现在有没有要显示的内容。 */
    boolean bindTextEditRecentClip(RecentClipViews views) {
        textEditRecentClip = views;
        boolean visible = recentClipText != null || recentClipImage;
        if (visible && views != null) applyRecentClip(views, recentClipText, recentClipImage);
        return visible;
    }

    /** 有内容时显示「最近复制」并换上它的预览，没有时藏起来。`image` 为真时这一条是能发到当前输入框的图片（#6781），按钮写「发送复制的图片」，不显示缩略图：键盘在用户点发送之前不打开图片。文本编辑面板标题行里的那一份同步更新。 */
    void updateRecentClipRow(String text, boolean image) {
        recentClipText = text;
        recentClipImage = image;
        boolean visible = text != null || image;
        if (textEditRecentClip != null) {
            if (visible) applyRecentClip(textEditRecentClip, text, image);
            s.imeTextEditPanel.showRecentClip(visible);
        }
        if (s.recentClipRow == null || s.recentClipButton == null) return;
        ViewPolicy.setVisible(s.recentClipRow, visible);
        applyShortcutOrder();
        if (!visible) return;
        applyRecentClip(toolbarRecentClip, text, image);
    }

    private void applyRecentClip(RecentClipViews views, String text, boolean image) {
        String preview = image ? ClipboardImagePolicy.LABEL : RecentClipboardSuggestion.preview(text);
        if (!preview.contentEquals(views.paste().getText())) views.paste().setText(preview);
        views.paste().setContentDescription(image ? "发送最近复制的图片" : "粘贴最近复制的内容：" + preview);
        String action = s.recentClipQuickAction(image);
        ViewPolicy.setVisible(views.action(), action != null);
        if (action == null) return;
        String label = RecentClipboardSuggestion.quickActionLabel(action);
        if (!label.contentEquals(views.action().getText())) views.action().setText(label);
        views.action().setContentDescription(RecentClipboardSuggestion.quickActionDescription(action));
    }

    /** 每次 render 末尾：工具栏图标色、激活底、品牌键配色、展开键的颜色与「键盘调整」括号的强调色。 */
    void styleTopRow() {
        applyShortcutOrder();
        KeyboardSkin skin = s.skin;
        String cacheKey = skin.key() + ":" + s.imeStyler.appThemeSeed();
        if (!cacheKey.equals(styleCacheKey)) {
            styleCacheKey = cacheKey;
            iconColor = Color.parseColor(skin.toolbarIcon());
            activeIconColor = Color.parseColor(skin.toolbarActiveIcon());
            activeBackgroundColor = Color.parseColor(skin.toolbarActiveBackground());
            foregroundColor = Color.parseColor(skin.keyForeground());
            hairlineColor = Color.parseColor(skin.hairline());
            hintColor = Color.parseColor(skin.hint());
        }
        for (Button button : shortcutButtons == null ? new Button[0] : shortcutButtons) {
            if (button instanceof KeyboardShortcutButton shortcut) {
                shortcut.setActiveFill(activeBackgroundColor);
                shortcut.setIconColors(iconColor, activeIconColor);
            }
        }
        if (shortcutButtons != null && s.toolbarHidden && s.longSpaceToolbarRowKept())
            for (Button button : shortcutButtons)
                if (button != s.dismissShortcutButton) ViewPolicy.hide(button);
        if (s.symbolShortcutButton instanceof KeyboardShortcutButton symbol) {
            symbol.setActiveFill(activeBackgroundColor);
            symbol.setIconColors(iconColor, activeIconColor);
        }
        if (s.dismissShortcutButton instanceof KeyboardShortcutButton dismiss) {
            boolean edge = pinnedItem == ToolbarOrderPolicy.Item.DISMISS || dismissOnEdge;
            dismiss.setIconColors(edge ? foregroundColor : iconColor, edge ? foregroundColor : activeIconColor);
        }
        if (recentClipHistoryButton instanceof KeyboardShortcutButton history) {
            history.setActiveFill(activeBackgroundColor);
            history.setIconColors(iconColor, activeIconColor);
        }
        if (pinnedButton() instanceof KeyboardShortcutButton pinned) {
            pinned.setIconColors(pinnedItem == ToolbarOrderPolicy.Item.DISMISS ? foregroundColor : iconColor,
                pinnedItem == ToolbarOrderPolicy.Item.DISMISS ? foregroundColor : activeIconColor);
        }
        if (s.moreButton instanceof KeyboardBrandButton brand) {
            // 品牌键按工具栏设计稿画：固定配色的标志，不垫圆盘；面板底随皮肤更新。
            brand.useToolbarDesign();
            brand.setPanelOpen(s.anyToolbarPanelOpen(), activeBackgroundColor);
        }
        if (s.expandCandidates instanceof CandidateChevronButton chevron) {
            chevron.setColors(s.candidateAppearance.externalSkin() ? s.candidateAppearance.text() : foregroundColor,
                s.candidateAppearance.externalSkin() ? s.candidateAppearance.border() : hairlineColor);
            chevron.setExpanded(s.candidatePanelOpen);
            // 关闭键在左边时分隔线由它画，展开键不再画第二条。
            chevron.setDividerShown(!ViewPolicy.isVisible(s.closePrediction));
        }
        if (s.closePrediction instanceof CandidateCloseButton close)
            close.setColors(s.candidateAppearance.externalSkin() ? s.candidateAppearance.text() : foregroundColor,
                s.candidateAppearance.externalSkin() ? s.candidateAppearance.border() : hairlineColor);
        if (s.keyboardAdjustOverlay != null) s.keyboardAdjustOverlay.setAccent(Color.parseColor(skin.accent()));
        if (s.floatingBar != null) s.floatingBar.setColors(foregroundColor);
        s.imeBottomBar.style(iconColor, activeIconColor, activeBackgroundColor);
        if (s.imeTextEditPanel != null)
            s.imeTextEditPanel.styleHeader(iconColor, activeIconColor, activeBackgroundColor, foregroundColor);
        if (s.preedit != null) {
            ViewPolicy.setTextColor(s.preedit, s.candidateAppearance.externalSkin()
                && ViewPolicy.isVisible(s.candidateViewport) ? s.candidateAppearance.preeditText() : hintColor);
            // 读音的字号只归 ImeStyler.applySkin 管（设置「预编辑字号」按比例缩放，见 ReadingRowPolicy.textSizeSp）。这里原来又写死成 12sp，排在 applySkin 之后，设置怎么改读音都是 12sp（#6107）。
            ViewPolicy.clearBackground(s.preedit);
            ViewPolicy.clearPadding(s.preedit);
            // 读音的最终字号和内边距在这里才定下来（字号按系统字体缩放，最多放大到 1.15 倍，厂商字体的度量也各不相同），读音行的高度要按这一份重新量，见 ReadingRowPolicy。
            s.updateCandidateViewportHeight();
        }
    }

    /** `amount` 份 `color` 混进 `base`（设计的 `mix(color amount, base)`）。 */
    static int mix(int color, int base, float amount) {
        return ColorPolicy.blendOpaque(base, color, amount);
    }
}
