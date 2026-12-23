package app.msime.android;

import android.content.Context;
import android.view.MotionEvent;
import android.view.View;
import android.widget.LinearLayout;

/** 候选条文字上下和相邻按钮之间也可点。只平移按下就在空隙的手势，仍由原按钮处理点击、长按和滚动取消。 */
final class CandidateTouchRow extends LinearLayout {
    private final int limit;
    private float dx;
    private float dy;
    private boolean everyButton;

    CandidateTouchRow(Context context) {
        super(context);
        limit = DimensionPolicy.pixels(context, 9);
    }

    /** 候选行加高后，英文建议和邮箱后缀这类按钮的上下空白也算它们的。 */
    void reachWholeRow(boolean enabled) {
        everyButton = enabled;
    }

    @Override public boolean dispatchTouchEvent(MotionEvent event) {
        int action = event.getActionMasked();
        if (action == MotionEvent.ACTION_DOWN) findOffset(event.getX(), event.getY());
        if (event.getPointerCount() > 1) dx = dy = 0;
        if (dx == 0 && dy == 0) return super.dispatchTouchEvent(event);
        MotionEvent shifted = MotionEvent.obtain(event);
        try {
            shifted.offsetLocation(dx, dy);
            return super.dispatchTouchEvent(shifted);
        } finally {
            shifted.recycle();
            if (action == MotionEvent.ACTION_CANCEL || action == MotionEvent.ACTION_UP) dx = dy = 0;
        }
    }

    private void findOffset(float x, float y) {
        dx = dy = 0;
        if (y < 0 || y >= getHeight()) return;
        View left = null;
        View right = null;
        for (int i = 0; i < getChildCount(); i++) {
            View child = getChildAt(i);
            if (child.getVisibility() != VISIBLE || child.getWidth() <= 0 || child.getHeight() <= 0) continue;
            if (x >= child.getLeft() && x < child.getRight()) {
                if (candidate(child)) dy = CandidateHitArea.edgeOffset(y, child.getTop(), child.getBottom());
                return;
            }
            if (child.getRight() <= x && (left == null || left.getRight() < child.getRight())) left = child;
            if (child.getLeft() > x && (right == null || right.getLeft() > child.getLeft())) right = child;
        }
        if (!candidate(left) || !candidate(right)) return;
        dx = CandidateHitArea.gapOffset(x, left.getRight(), right.getLeft(), limit);
        if (dx == 0) return;
        View nearest = dx < 0 ? left : right;
        dy = CandidateHitArea.edgeOffset(y, nearest.getTop(), nearest.getBottom());
    }

    private boolean candidate(View view) {
        return (view instanceof ContactCandidateButton || everyButton && view instanceof KeyboardPressButton)
            && view.isEnabled() && view.isClickable();
    }
}
