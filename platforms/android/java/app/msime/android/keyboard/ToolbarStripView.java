package app.msime.android;

import android.animation.ObjectAnimator;
import android.animation.ValueAnimator;
import android.annotation.SuppressLint;
import android.content.Context;
import android.graphics.Color;
import android.graphics.drawable.InsetDrawable;
import android.os.Bundle;
import android.view.Gravity;
import android.view.MotionEvent;
import android.view.View;
import android.view.ViewConfiguration;
import android.view.ViewGroup;
import android.view.animation.DecelerateInterpolator;
import android.view.accessibility.AccessibilityNodeInfo;
import android.widget.FrameLayout;
import android.widget.TextView;
import app.msime.android.home.ReorderPolicy;
import java.util.EnumMap;
import java.util.List;

final class ToolbarStripView extends ViewGroup {
    interface Actions {
        void place(ToolbarOrderPolicy.Item item, int index);

        void remove(ToolbarOrderPolicy.Item item);
    }

    static final int HEIGHT_DP = 56;
    private static final int CELL_DP = 48;
    private static final int ICON_DP = 44;
    private static final int BADGE_DP = 16;
    private static final int BADGE_MARGIN_DP = 4;
    private static final int HOLD_MILLIS = 200;
    private static final int SCROLL_STEP_DP = 8;
    private static final int SLIDE_MILLIS = 200;
    private static final int HELD_FILL_DP = 38;
    private static final float HELD_SCALE = 1.12f;
    private static final int MOVE_EARLIER = 0x7e000001;
    private static final int MOVE_LATER = 0x7e000002;
    private static final int REMOVE = 0x7e000003;

    private final Actions actions;
    private final EnumMap<ToolbarOrderPolicy.Item, Cell> cells = new EnumMap<>(ToolbarOrderPolicy.Item.class);
    private final Runnable hold = this::lift;
    private final Runnable autoScroll = this::autoScrollStep;
    private final ToolbarStripGesture gesture = new ToolbarStripGesture();
    private KeyboardSkin skin;
    private int sizePercent = 100;
    private float scroll;
    private int target;
    private float downX;
    private float lastX;
    private float downScroll;
    private float grab;

    ToolbarStripView(Context context, Actions actions) {
        super(context);
        this.actions = actions;
    }

    private final class Cell extends FrameLayout {
        final ToolbarOrderPolicy.Item item;
        final KeyboardShortcutButton icon;
        final TextView badge;
        private ObjectAnimator slide;
        private float slidingTo = Float.NaN;
        private float x;
        private boolean placed;

        void moveTo(float destination, boolean animate) {
            x = destination;
            boolean sliding = slide != null && slide.isRunning();
            ToolbarStripPolicy.Motion motion = ToolbarStripPolicy.motion(placed, sliding ? slidingTo : Float.NaN,
                getTranslationX(), destination, animate && ValueAnimator.areAnimatorsEnabled());
            placed = getWidth() > 0;
            if (motion == ToolbarStripPolicy.Motion.KEEP) return;
            stop();
            if (motion == ToolbarStripPolicy.Motion.SNAP) {
                setTranslationX(destination);
                return;
            }
            slidingTo = destination;
            slide = ObjectAnimator.ofFloat(this, View.TRANSLATION_X, getTranslationX(), destination);
            slide.setDuration(SLIDE_MILLIS);
            slide.setInterpolator(new DecelerateInterpolator());
            slide.start();
        }

        void stop() {
            if (slide != null) slide.cancel();
            slide = null;
        }

        void settle() {
            if (slide == null) return;
            stop();
            setTranslationX(x);
        }

        Cell(ToolbarOrderPolicy.Item item) {
            super(ToolbarStripView.this.getContext());
            this.item = item;
            icon = ToolbarEditorView.icon(getContext(), item);
            addView(icon, new FrameLayout.LayoutParams(dp(ICON_DP), dp(ICON_DP), Gravity.CENTER));
            badge = ViewPolicy.textLabel(getContext(), "−", 12);
            badge.setGravity(Gravity.CENTER);
            badge.setIncludeFontPadding(false);
            badge.setImportantForAccessibility(IMPORTANT_FOR_ACCESSIBILITY_NO);
            addView(badge, new FrameLayout.LayoutParams(dp(BADGE_DP), dp(BADGE_DP), Gravity.TOP | Gravity.END));
            setFocusable(true);
            setImportantForAccessibility(IMPORTANT_FOR_ACCESSIBILITY_YES);
        }

        void describe() {
            List<ToolbarOrderPolicy.Item> strip = gesture.layout().strip();
            ViewPolicy.setUiDescription(this, item.label + "，"
                + ReorderPolicy.positionDescription(strip.indexOf(item))
                + (item == gesture.layout().pinned() ? "，常驻" : ""));
        }

        @Override public void onInitializeAccessibilityNodeInfo(AccessibilityNodeInfo info) {
            super.onInitializeAccessibilityNodeInfo(info);
            List<ToolbarOrderPolicy.Item> strip = gesture.layout().strip();
            int index = strip.indexOf(item);
            if (!isEnabled()) return;
            if (index > 0) offer(info, MOVE_EARLIER, "前移");
            if (index < strip.size() - 1) offer(info, MOVE_LATER, "后移");
            if (ToolbarEditPolicy.removable(gesture.layout(), item)) offer(info, REMOVE, "移除");
        }

        private void offer(AccessibilityNodeInfo info, int id, String label) {
            info.addAction(new AccessibilityNodeInfo.AccessibilityAction(id, UiText.translate(getContext(), label)));
        }

        @Override public boolean performAccessibilityAction(int action, Bundle arguments) {
            int index = gesture.layout().strip().indexOf(item);
            if (action == MOVE_EARLIER) actions.place(item, index - 1);
            else if (action == MOVE_LATER) actions.place(item, index + 1);
            else if (action == REMOVE) actions.remove(item);
            else return super.performAccessibilityAction(action, arguments);
            return true;
        }
    }

    void show(ToolbarEditPolicy.Layout layout) {
        if (!gesture.show(layout)) {
            for (Cell cell : cells.values()) cell.describe();
            paint();
            return;
        }
        removeCallbacks(hold);
        removeCallbacks(autoScroll);
        List<ToolbarOrderPolicy.Item> strip = layout.strip();
        cells.entrySet().removeIf(entry -> {
            if (strip.contains(entry.getKey())) return false;
            removeView(entry.getValue());
            return true;
        });
        for (ToolbarOrderPolicy.Item item : strip) {
            Cell cell = cells.get(item);
            if (cell == null) {
                cell = new Cell(item);
                cells.put(item, cell);
                addView(cell);
            }
            cell.describe();
            lower(cell);
            ViewPolicy.setVisible(cell.badge, ToolbarEditPolicy.removable(layout, item));
        }
        scroll = Math.min(scroll, range());
        paint();
        requestLayout();
        position(true);
    }

    void setSkin(KeyboardSkin skin, int sizePercent) {
        this.skin = skin;
        this.sizePercent = sizePercent;
        paint();
    }

    private void paint() {
        if (skin == null) return;
        for (Cell cell : cells.values()) paint(cell, cell.item == gesture.dragged());
    }

    private void paint(Cell cell, boolean held) {
        int icon = Color.parseColor(skin.toolbarIcon());
        boolean dismissAtEdge = cell.item == ToolbarOrderPolicy.Item.DISMISS && cell.item == gesture.layout().pinned();
        int idle = held ? Color.parseColor(skin.onAccent())
            : dismissAtEdge ? Color.parseColor(skin.keyForeground()) : icon;
        cell.icon.setIconColors(idle, held ? idle : icon);
        cell.icon.setSizePercent(sizePercent);
        cell.icon.setTextColor(held ? idle : icon);
        if (held) {
            cell.icon.setBackground(new InsetDrawable(DrawablePolicy.circle(Color.parseColor(skin.accent())),
                dp(ICON_DP - HELD_FILL_DP) / 2));
            ViewPolicy.clearPadding(cell.icon);
        }
        cell.badge.setTextColor(Color.parseColor(skin.background()));
        cell.badge.setBackground(DrawablePolicy.circle(Color.parseColor(skin.secondary())));
    }

    @Override protected void onMeasure(int widthSpec, int heightSpec) {
        int width = MeasureSpec.getSize(widthSpec);
        for (Cell cell : cells.values())
            cell.measure(MeasureSpec.makeMeasureSpec(dp(CELL_DP), MeasureSpec.EXACTLY),
                MeasureSpec.makeMeasureSpec(dp(HEIGHT_DP), MeasureSpec.EXACTLY));
        setMeasuredDimension(width, dp(HEIGHT_DP));
    }

    @Override protected void onLayout(boolean changed, int left, int top, int right, int bottom) {
        for (Cell cell : cells.values()) cell.layout(0, 0, dp(CELL_DP), dp(HEIGHT_DP));
        scroll = Math.min(scroll, range());
        position(false);
    }

    private float range() {
        return ToolbarStripPolicy.scrollRange(gesture.layout().strip().size(), getWidth(), dp(CELL_DP));
    }

    private float slotX(int slot) {
        return ToolbarStripPolicy.slotX(slot, gesture.layout().strip().size(), getWidth(), dp(CELL_DP), gesture.layout().side(), scroll);
    }

    private void position(boolean animate) {
        List<ToolbarOrderPolicy.Item> strip = gesture.layout().strip();
        ToolbarOrderPolicy.Item dragged = gesture.dragged();
        int from = strip.indexOf(dragged);
        for (int index = 0; index < strip.size(); index++) {
            Cell cell = cells.get(strip.get(index));
            if (cell == null || (dragged != null && strip.get(index) == dragged)) continue;
            cell.moveTo(slotX(dragged == null ? index : ReorderPolicy.dragSlot(index, from, target)), animate);
            cell.setVisibility(ToolbarStripPolicy.hiddenByPin(index, from, target, strip.size(), getWidth(),
                dp(CELL_DP), gesture.layout().side(), scroll) ? INVISIBLE : VISIBLE);
        }
    }

    @Override public void onInitializeAccessibilityNodeInfo(AccessibilityNodeInfo info) {
        super.onInitializeAccessibilityNodeInfo(info);
        info.setScrollable(range() > 0);
        if (scroll < range()) info.addAction(AccessibilityNodeInfo.AccessibilityAction.ACTION_SCROLL_FORWARD);
        if (scroll > 0) info.addAction(AccessibilityNodeInfo.AccessibilityAction.ACTION_SCROLL_BACKWARD);
    }

    @Override public boolean performAccessibilityAction(int action, Bundle arguments) {
        int step = action == AccessibilityNodeInfo.ACTION_SCROLL_FORWARD ? 1
            : action == AccessibilityNodeInfo.ACTION_SCROLL_BACKWARD ? -1 : 0;
        if (step == 0) return super.performAccessibilityAction(action, arguments);
        float next = Math.max(0, Math.min(range(), scroll + step * (getWidth() - dp(CELL_DP))));
        if (next == scroll) return false;
        scroll = next;
        position(false);
        return true;
    }

    @Override public boolean onInterceptTouchEvent(MotionEvent event) {
        return true;
    }

    @SuppressLint("ClickableViewAccessibility")
    @Override public boolean onTouchEvent(MotionEvent event) {
        if (!isEnabled()) return false;
        float slop = ViewConfiguration.get(getContext()).getScaledTouchSlop();
        switch (event.getActionMasked()) {
            case MotionEvent.ACTION_DOWN -> {
                cancelGesture();
                ToolbarOrderPolicy.Item item = itemAt(event.getX());
                downX = lastX = event.getX();
                downScroll = scroll;
                gesture.down(item, event.getX(), event.getY(), onBadge(item, event.getX(), event.getY()),
                    item != null && scrolls(item), range() > 0);
                if (item != null) postDelayed(hold, HOLD_MILLIS);
            }
            case MotionEvent.ACTION_MOVE -> {
                lastX = event.getX();
                ToolbarStripGesture.Phase before = gesture.phase();
                ToolbarStripGesture.Phase now = gesture.move(lastX, event.getY(), slop);
                if (now != ToolbarStripGesture.Phase.PRESSED) removeCallbacks(hold);
                if (before != now && gesture.claims()) claim();
                if (now == ToolbarStripGesture.Phase.DRAGGING) {
                    if (before != now) raise();
                    else follow();
                } else if (now == ToolbarStripGesture.Phase.SCROLLING) {
                    scroll = Math.max(0, Math.min(range(), downScroll - (lastX - downX)));
                    position(false);
                }
            }
            case MotionEvent.ACTION_UP -> {
                ToolbarOrderPolicy.Item item = gesture.pressed();
                int index = target;
                boolean onBadge = onBadge(item, event.getX(), event.getY());
                restoreDragged();
                ToolbarStripGesture.Release release = gesture.up(event.getX(), event.getY(), slop, onBadge);
                stopCallbacks();
                if (release == ToolbarStripGesture.Release.REMOVE) actions.remove(item);
                else if (release == ToolbarStripGesture.Release.DROP) actions.place(item, index);
                position(true);
            }
            case MotionEvent.ACTION_CANCEL, MotionEvent.ACTION_POINTER_DOWN -> cancelGesture();
            default -> { }
        }
        return true;
    }

    private boolean scrolls(ToolbarOrderPolicy.Item item) {
        return item != gesture.layout().pinned() && range() > 0;
    }

    private ToolbarOrderPolicy.Item itemAt(float x) {
        Cell pinned = cells.get(gesture.layout().pinned());
        if (pinned != null && within(pinned, x)) return gesture.layout().pinned();
        for (Cell cell : cells.values())
            if (cell.getVisibility() == VISIBLE && within(cell, x)) return cell.item;
        return null;
    }

    private boolean within(Cell cell, float x) {
        return x >= cell.x && x < cell.x + dp(CELL_DP);
    }

    private boolean onBadge(ToolbarOrderPolicy.Item item, float x, float y) {
        Cell cell = item == null ? null : cells.get(item);
        return cell != null && ToolbarStripPolicy.onBadge(x - cell.x, y, dp(CELL_DP),
            dp(BADGE_DP), dp(BADGE_MARGIN_DP));
    }

    private void claim() {
        getParent().requestDisallowInterceptTouchEvent(true);
    }

    private void lift() {
        if (!gesture.hold()) return;
        claim();
        raise();
    }

    private void raise() {
        ToolbarOrderPolicy.Item item = gesture.dragged();
        Cell cell = item == null ? null : cells.get(item);
        if (cell == null) return;
        target = gesture.layout().strip().indexOf(item);
        cell.stop();
        grab = downX - cell.getTranslationX();
        cell.setTranslationZ(dp(8));
        cell.badge.setVisibility(INVISIBLE);
        cell.icon.setScaleX(HELD_SCALE);
        cell.icon.setScaleY(HELD_SCALE);
        paint();
        follow();
    }

    private void follow() {
        ToolbarOrderPolicy.Item dragged = gesture.dragged();
        Cell cell = dragged == null ? null : cells.get(dragged);
        if (cell == null) return;
        float x = Math.max(0, Math.min(getWidth() - dp(CELL_DP), lastX - grab));
        cell.x = x;
        cell.setTranslationX(x);
        int previous = target;
        List<ToolbarOrderPolicy.Item> strip = gesture.layout().strip();
        float[] centres = new float[strip.size()];
        for (int index = 0; index < centres.length; index++) centres[index] = slotX(index) + dp(CELL_DP) / 2f;
        target = ReorderPolicy.stripTarget(x + dp(CELL_DP) / 2f, strip.indexOf(dragged), centres,
            ToolbarStripPolicy.pinnedSlot(centres.length, gesture.layout().side()), dp(CELL_DP) / 4f);
        position(target != previous);
        removeCallbacks(autoScroll);
        if (edgeStep() != 0) postOnAnimation(autoScroll);
    }

    private int edgeStep() {
        if (gesture.dragged() == null || target == ToolbarStripPolicy.pinnedSlot(gesture.layout().strip().size(), gesture.layout().side())) return 0;
        boolean right = gesture.layout().side() == ToolbarEditPolicy.Side.RIGHT;
        int step = ReorderPolicy.edgeScrollStep(lastX, right ? 0 : dp(CELL_DP),
            right ? getWidth() - dp(CELL_DP) : getWidth(), dp(CELL_DP), dp(SCROLL_STEP_DP));
        return ReorderPolicy.scrollTowardRoom(step, scroll, 0, range());
    }

    private void autoScrollStep() {
        int step = edgeStep();
        if (step == 0) return;
        scroll = Math.max(0, Math.min(range(), scroll + step));
        follow();
    }

    private void restoreDragged() {
        ToolbarOrderPolicy.Item item = gesture.dragged();
        Cell cell = item == null ? null : cells.get(item);
        if (cell == null) return;
        lower(cell);
        ViewPolicy.setVisible(cell.badge, ToolbarEditPolicy.removable(gesture.layout(), item));
    }

    private void lower(Cell cell) {
        cell.setTranslationZ(0);
        cell.icon.setScaleX(1);
        cell.icon.setScaleY(1);
        cell.icon.setBackground(null);
        if (skin != null) paint(cell, false);
    }

    private void stopCallbacks() {
        removeCallbacks(hold);
        removeCallbacks(autoScroll);
    }

    private void cancelGesture() {
        stopCallbacks();
        restoreDragged();
        gesture.cancel();
        position(true);
    }

    @Override public void onVisibilityAggregated(boolean visible) {
        super.onVisibilityAggregated(visible);
        if (visible || cells == null) return;
        cancelGesture();
        for (Cell cell : cells.values()) cell.settle();
    }

    @Override protected void onDetachedFromWindow() {
        cancelGesture();
        for (Cell cell : cells.values()) cell.settle();
        super.onDetachedFromWindow();
    }

    private int dp(int value) {
        return DimensionPolicy.pixels(getContext(), value);
    }
}
