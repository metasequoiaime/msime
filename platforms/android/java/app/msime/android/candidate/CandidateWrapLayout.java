package app.msime.android;

import android.content.Context;
import android.graphics.Canvas;
import android.graphics.Color;
import android.graphics.Paint;
import android.graphics.Rect;
import android.view.MotionEvent;
import android.view.View;
import android.view.ViewGroup;

/** 完整候选网格：按 {@link CandidateGridPolicy} 把可见宽度分成等宽的列，每个候选按自然宽度占一列或多列，同一行的格子等高。 */
public final class CandidateWrapLayout extends ViewGroup {
    private final int spacing;
    private final int minimumColumn;
    private final int dividerHeight;
    private final Paint rowDivider = new Paint();
    private final Rect drawBounds = new Rect();
    /** 上一次测量算出的各子视图左上角，onLayout 照此摆放；GONE 的子视图不占位置。 */
    private int[] lefts = new int[0];
    private int[] tops = new int[0];
    private int[] dividerTops = new int[0];
    private int dividerCount;
    private float touchOffsetX;
    private float touchOffsetY;

    public CandidateWrapLayout(Context context, int spacing, int minimumColumn) {
        super(context);
        if (spacing < 0 || minimumColumn <= 0) throw new IllegalArgumentException("Invalid candidate spacing");
        this.spacing = spacing;
        this.minimumColumn = minimumColumn;
        dividerHeight = Math.min(spacing, DimensionPolicy.atLeastOnePixel(context, 1));
        rowDivider.setColor(Color.TRANSPARENT);
    }

    void setRowDividerColor(int color) {
        if (rowDivider.getColor() == color) return;
        rowDivider.setColor(color);
        invalidate();
    }

    @Override public boolean dispatchTouchEvent(MotionEvent event) {
        int action = event.getActionMasked();
        if (action == MotionEvent.ACTION_DOWN) findTouchOffset(event.getX(), event.getY());
        if (event.getPointerCount() > 1) touchOffsetX = touchOffsetY = 0;
        if (touchOffsetX == 0 && touchOffsetY == 0) return super.dispatchTouchEvent(event);
        MotionEvent shifted = MotionEvent.obtain(event);
        try {
            shifted.offsetLocation(touchOffsetX, touchOffsetY);
            return super.dispatchTouchEvent(shifted);
        } finally {
            shifted.recycle();
            if (action == MotionEvent.ACTION_CANCEL || action == MotionEvent.ACTION_UP) {
                touchOffsetX = touchOffsetY = 0;
            }
        }
    }

    /** 每格接住离边缘半个间隙内的触点。沿用原按钮分发，让滚动父层仍能取消手势。 */
    private void findTouchOffset(float x, float y) {
        touchOffsetX = touchOffsetY = 0;
        if (x < getPaddingLeft() || x >= getWidth() - getPaddingRight()
                || y < getPaddingTop() || y >= getHeight() - getPaddingBottom()) return;
        float halfGap = spacing / 2f;
        float nearest = Float.POSITIVE_INFINITY;
        for (int index = 0; index < getChildCount(); index++) {
            View child = getChildAt(index);
            if (!(child instanceof ContactCandidateButton) || !child.isClickable() || !child.isEnabled()
                    || child.getVisibility() != VISIBLE || child.getWidth() <= 0 || child.getHeight() <= 0) continue;
            float dx = distance(x, child.getLeft(), child.getRight());
            float dy = distance(y, child.getTop(), child.getBottom());
            if (dx > halfGap || dy > halfGap) continue;
            float squared = dx * dx + dy * dy;
            if (squared > nearest) continue;
            nearest = squared;
            touchOffsetX = CandidateHitArea.edgeOffset(x, child.getLeft(), child.getRight());
            touchOffsetY = CandidateHitArea.edgeOffset(y, child.getTop(), child.getBottom());
            if (touchOffsetX == 0 && touchOffsetY == 0) return;
        }
    }

    private static float distance(float point, int start, int end) {
        return Math.max(0f, Math.max(start - point, point - end));
    }

    @Override protected void onMeasure(int widthMeasureSpec, int heightMeasureSpec) {
        int count = getChildCount();
        int horizontalPadding = getPaddingLeft() + getPaddingRight();
        int widthMode = MeasureSpec.getMode(widthMeasureSpec);
        int limit = widthMode == MeasureSpec.UNSPECIFIED ? Integer.MAX_VALUE
            : BoundsPolicy.nonNegative(MeasureSpec.getSize(widthMeasureSpec) - horizontalPadding);
        int[] visible = new int[count];
        int[] natural = new int[count];
        int visibleCount = 0;
        int widest = 0;
        int naturalSpec = MeasureSpec.makeMeasureSpec(
            widthMode == MeasureSpec.UNSPECIFIED ? 0 : limit, widthMode == MeasureSpec.UNSPECIFIED
                ? MeasureSpec.UNSPECIFIED : MeasureSpec.AT_MOST);
        for (int index = 0; index < count; index++) {
            View child = getChildAt(index);
            if (child.getVisibility() == GONE) continue;
            child.measure(naturalSpec, childHeightSpec(child, heightMeasureSpec));
            natural[visibleCount] = child.getMeasuredWidth();
            widest = BoundsPolicy.atLeast(widest, natural[visibleCount]);
            visible[visibleCount++] = index;
        }
        // 没有宽度约束时（不在网格的正常宿主里）按最宽的候选定宽，排成一列。
        int available = widthMode == MeasureSpec.UNSPECIFIED ? widest : limit;
        int columns = CandidateGridPolicy.columns(available, minimumColumn, spacing);
        int[] spans = new int[visibleCount];
        for (int position = 0; position < visibleCount; position++)
            spans[position] = CandidateGridPolicy.span(natural[position], columns, available, spacing);
        int[][] cells = CandidateGridPolicy.place(columns, spans);
        lefts = new int[count];
        tops = new int[count];
        dividerTops = new int[visibleCount];
        dividerCount = 0;
        int y = getPaddingTop();
        int rowStart = 0;
        while (rowStart < visibleCount) {
            if (rowStart > 0) dividerTops[dividerCount++] = y - (spacing + dividerHeight) / 2;
            int rowEnd = rowStart;
            while (rowEnd < visibleCount && cells[rowEnd][0] == cells[rowStart][0]) rowEnd++;
            int rowHeight = 0;
            for (int position = rowStart; position < rowEnd; position++) {
                View child = getChildAt(visible[position]);
                child.measure(exactly(cellWidth(cells[position], columns, available)),
                    childHeightSpec(child, heightMeasureSpec));
                rowHeight = BoundsPolicy.atLeast(rowHeight, child.getMeasuredHeight());
            }
            for (int position = rowStart; position < rowEnd; position++) {
                View child = getChildAt(visible[position]);
                if (child.getMeasuredHeight() != rowHeight)
                    child.measure(exactly(child.getMeasuredWidth()), exactly(rowHeight));
                lefts[visible[position]] = getPaddingLeft()
                    + CandidateGridPolicy.columnStart(cells[position][1], columns, available, spacing);
                tops[visible[position]] = y;
            }
            y += rowHeight + spacing;
            rowStart = rowEnd;
        }
        int contentHeight = visibleCount == 0 ? 0 : y - spacing - getPaddingTop();
        setMeasuredDimension(resolveSize(horizontalPadding + available, widthMeasureSpec),
            resolveSize(getPaddingTop() + contentHeight + getPaddingBottom(), heightMeasureSpec));
    }

    private int cellWidth(int[] cell, int columns, int available) {
        return CandidateGridPolicy.cellWidth(cell[1], cell[2], columns, available, spacing);
    }

    private int childHeightSpec(View child, int heightMeasureSpec) {
        return getChildMeasureSpec(heightMeasureSpec, getPaddingTop() + getPaddingBottom(),
            child.getLayoutParams().height);
    }

    private static int exactly(int size) {
        return MeasureSpec.makeMeasureSpec(size, MeasureSpec.EXACTLY);
    }

    @Override protected void onLayout(boolean changed, int left, int top, int right, int bottom) {
        for (int index = 0; index < getChildCount() && index < lefts.length; index++) {
            View child = getChildAt(index);
            if (child.getVisibility() == GONE) continue;
            child.layout(lefts[index], tops[index], lefts[index] + child.getMeasuredWidth(),
                tops[index] + child.getMeasuredHeight());
        }
    }

    @Override protected void dispatchDraw(Canvas canvas) {
        // 分隔线沿网格滚动，画在现有行间隙里，不占候选位置。
        if (dividerHeight > 0 && canvas.getClipBounds(drawBounds)) {
            for (int index = 0; index < dividerCount; index++) {
                int top = dividerTops[index];
                if (top >= drawBounds.bottom) break;
                if (top + dividerHeight <= drawBounds.top) continue;
                canvas.drawRect(getPaddingLeft(), top, getWidth() - getPaddingRight(),
                    top + dividerHeight, rowDivider);
            }
        }
        super.dispatchDraw(canvas);
    }

    @Override protected LayoutParams generateDefaultLayoutParams() {
        return new LayoutParams(LayoutParams.WRAP_CONTENT, LayoutParams.WRAP_CONTENT);
    }
}
