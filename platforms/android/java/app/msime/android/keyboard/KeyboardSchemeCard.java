package app.msime.android;

import app.msime.android.LayoutPolicy;


import android.content.Context;
import android.graphics.Color;
import android.graphics.Path;
import android.graphics.drawable.GradientDrawable;
import android.view.Gravity;
import android.view.View;
import android.widget.FrameLayout;
import android.widget.LinearLayout;
import android.widget.TextView;

/**
 * 输入方案选择器里的一张卡片：字形、角标、标题，选中的右上角有个对勾。
 *
 * <p>Built from the iOS picker, `KeyboardSchemePickerView.makeCard`, down to the measurements: a
 * 27dp bordered glyph, a 16x12 badge overhanging its bottom-right corner, a 12dp check overhanging
 * the top-right, and a 12sp title that shrinks rather than wraps.
 *
 * <p>Every card takes the skin's accent, as the master does. The per-family colours this replaced
 * -- 双拼蓝, 五笔棕, 日语粉, 手写青, 回复橙 -- were fixed system colours, so under a dark or custom skin
 * they were not grouping anything, only sitting apart from the keys and the candidate strip.
 *
 * <p>新设计的网格瓷砖样式走 {@link #paintTile}：没有卡片底色，未选中的字形、角标和标题用 kbFg，选中的用 accent、标题加粗，对勾挪到字形右下角（替换角标的位置）。旧的 {@link #paint} 保留，调用方切换前行为不变。
 */
public final class KeyboardSchemeCard extends FrameLayout {
    /** 卡片原尺寸的高度（dp），也是输入方式面板网格原尺寸的行高；面板矮时网格给的高度更小，内容整体缩小（{@link #onMeasure}）。 */
    public static final float HEIGHT_DP = 56f;
    private static final float CARD_RADIUS_DP = 13f;
    private static final float GLYPH_SIZE_DP = 27f;
    private static final float GLYPH_RADIUS_DP = 4f;
    private static final float GLYPH_BORDER_DP = 1.7f;
    private static final float BADGE_WIDTH_DP = 16f;
    private static final float BADGE_HEIGHT_DP = 12f;
    private static final float CHECK_SIZE_DP = 12f;
    /** The check clears the glyph's top edge by this much, and the badge its bottom edge. */
    private static final float OVERHANG_TOP_DP = 3f;
    private static final float OVERHANG_BOTTOM_DP = 3f;

    private final TextView glyph;
    private final TextView badge;
    private final TextView title;
    private final View check;
    private final LinearLayout column;
    private final FrameLayout.LayoutParams checkCornerParams;
    private final FrameLayout.LayoutParams checkBadgeParams;
    private boolean selected;

    public KeyboardSchemeCard(Context context, String glyphText, String badgeText,
            String titleText) {
        super(context);
        ViewPolicy.setInteractive(this, true);

        glyph = centeredLabel(context, glyphText, glyphText.length() > 1 ? 15 : 20, true);
        // "EN" is two characters wide in a box sized for one, so it takes the smaller face.
        // 字形和角标都画在固定 dp 的方框里，字号也按 dp，不随系统字体变化，否则放大后会溢出方框。
        ViewPolicy.setTextSizeDp(glyph, glyphText.length() > 1 ? 15 : 20);
        ViewPolicy.setTypefaceStyle(glyph, android.graphics.Typeface.BOLD);

        badge = centeredLabel(context, badgeText, 9, true);
        ViewPolicy.setTextSizeDp(badge, 9);
        ViewPolicy.setTypefaceStyle(badge, android.graphics.Typeface.BOLD);

        check = new View(context);
        ViewPolicy.hide(check);

        title = centeredLabel(context, UiLocaleText.localize(context, titleText), 12, false);
        KeyboardTypographyPolicy.setKeyTextSize(title, 12);
        // 卡片格子只有 56 dp，字形区占去 44 dp；去掉字体留白，标题在 1.15 倍字体下仍放得下。
        ViewPolicy.clearFontPadding(title);
        ViewPolicy.setMaxLinesEllipsized(title, 1);

        // 字形、角标和对勾挤在一小块里，彼此的位置只跟字形框有关，跟卡片宽度无关；先把它们装进一个
        // 固定大小的簇，再把这个簇居中，就不必在布局时知道卡片有多宽。
        FrameLayout cluster = new FrameLayout(context);
        int glyphSize = DimensionPolicy.pixels(getContext(), GLYPH_SIZE_DP);
        int badgeWidth = DimensionPolicy.pixels(getContext(), BADGE_WIDTH_DP);
        int badgeHeight = DimensionPolicy.pixels(getContext(), BADGE_HEIGHT_DP);
        int checkSize = DimensionPolicy.pixels(getContext(), CHECK_SIZE_DP);
        int top = DimensionPolicy.pixels(getContext(), OVERHANG_TOP_DP);

        FrameLayout.LayoutParams glyphParams = LayoutPolicy.squareFrameParamsPx(glyphSize);
        glyphParams.topMargin = top;
        cluster.addView(glyph, glyphParams);

        FrameLayout.LayoutParams badgeParams = LayoutPolicy.frameParamsPx(badgeWidth, badgeHeight);
        badgeParams.leftMargin = glyphSize + DimensionPolicy.pixels(getContext(), 4) - badgeWidth;
        badgeParams.topMargin = top + glyphSize + DimensionPolicy.pixels(getContext(), OVERHANG_BOTTOM_DP) - badgeHeight;
        cluster.addView(badge, badgeParams);

        FrameLayout.LayoutParams checkParams = LayoutPolicy.squareFrameParamsPx(checkSize);
        checkParams.leftMargin = glyphSize + DimensionPolicy.pixels(getContext(), 1);
        checkCornerParams = checkParams;
        checkBadgeParams = LayoutPolicy.squareFrameParamsPx(checkSize);
        checkBadgeParams.leftMargin = glyphSize + DimensionPolicy.pixels(getContext(), 4) - checkSize;
        checkBadgeParams.topMargin = top + glyphSize + DimensionPolicy.pixels(getContext(), OVERHANG_BOTTOM_DP) - checkSize;
        cluster.addView(check, checkParams);

        column = LayoutPolicy.column(context);
        ViewPolicy.setCenteredHorizontally(column);

        LinearLayout.LayoutParams clusterParams = LayoutPolicy.linearParamsPx(
            glyphSize + DimensionPolicy.pixels(getContext(), 1) + checkSize,
            top + glyphSize + DimensionPolicy.pixels(getContext(), OVERHANG_BOTTOM_DP));
        clusterParams.gravity = Gravity.CENTER_HORIZONTAL;
        // 8dp is measured to the glyph, and the cluster already carries the check's overhang.
        clusterParams.topMargin = DimensionPolicy.pixels(getContext(), 8) - top;
        column.addView(cluster, clusterParams);

        LinearLayout.LayoutParams titleParams = LayoutPolicy.matchWidthWrapParams();
        titleParams.topMargin = DimensionPolicy.pixels(getContext(), 6) - DimensionPolicy.pixels(getContext(), OVERHANG_BOTTOM_DP);
        titleParams.leftMargin = DimensionPolicy.pixels(getContext(), 2);
        titleParams.rightMargin = DimensionPolicy.pixels(getContext(), 2);
        column.addView(title, titleParams);

        FrameLayout.LayoutParams columnParams = LayoutPolicy.frameMatchWidthWrapParams();
        // 横向也居中：缩小时内容按放大后的宽度量，比卡片宽，居中后再绕中心缩小才落回卡片里。
        columnParams.gravity = Gravity.CENTER;
        addView(column, columnParams);

        for (View child : new View[] {glyph, badge, title, check, cluster, column}) {
            ViewPolicy.hideFromAccessibility(child);
        }
    }

    /**
     * 输入方式面板按面板高度缩小卡片时（{@code PagedTileGrid.pickerGrid}），网格给的高度比 {@link #HEIGHT_DP} 小：字形、角标、对勾和标题先按原尺寸量好，再整体按同一比例缩小居中，点按区域和无障碍节点仍是整张卡片。
     */
    @Override protected void onMeasure(int widthMeasureSpec, int heightMeasureSpec) {
        float full = DimensionPolicy.floatPixels(getContext(), HEIGHT_DP);
        int height = MeasureSpec.getSize(heightMeasureSpec);
        float scale = MeasureSpec.getMode(heightMeasureSpec) == MeasureSpec.EXACTLY && full > 0
            ? Math.min(1f, height / full) : 1f;
        if (scale <= 0f) scale = 1f;
        column.setScaleX(scale);
        column.setScaleY(scale);
        if (scale >= 1f) {
            super.onMeasure(widthMeasureSpec, heightMeasureSpec);
            return;
        }
        int width = MeasureSpec.getSize(widthMeasureSpec);
        column.measure(MeasureSpec.makeMeasureSpec(Math.round(width / scale), MeasureSpec.EXACTLY),
            MeasureSpec.makeMeasureSpec(0, MeasureSpec.UNSPECIFIED));
        setMeasuredDimension(width, height);
    }

    private static TextView centeredLabel(Context context, CharSequence text, float sizeSp,
            boolean bold) {
        TextView view = ViewPolicy.centeredText(context, text, sizeSp);
        if (bold) ViewPolicy.setTypefaceStyle(view, android.graphics.Typeface.BOLD);
        return view;
    }

    /**
     * Paint the card for one skin.
     *
     * <p>Called after the keyboard-wide style pass, which walks every TextView and repaints it in
     * the key foreground; run before it, these colours would not survive.
     */
    public void paint(int accent, int keyBackground, boolean isSelected) {
        selected = isSelected;
        if (check.getLayoutParams() != checkCornerParams) check.setLayoutParams(checkCornerParams);
        ViewPolicy.show(badge);
        setTitleTypeface(false);
        // 选中与未选中的差别落在底色和这一档透明度上，不落在色相上。
        int face = isSelected ? accent : ColorPolicy.withAlpha(accent, .78f);
        setBackground(DrawablePolicy.rounded(
            isSelected ? ColorPolicy.withAlpha(accent, .12f) : Color.TRANSPARENT,
            DimensionPolicy.pixels(getContext(), CARD_RADIUS_DP)));
        setFaceTextColor(face);
        ViewPolicy.setBackground(glyph, DrawablePolicy.outlined(
            DimensionPolicy.pixels(getContext(), GLYPH_RADIUS_DP),
            DimensionPolicy.pixels(getContext(), GLYPH_BORDER_DP), face));
        // 角标和对勾都压在字形框的边线上，各自带一小块与面板同色的底，把边线断开。
        ViewPolicy.setBackgroundColor(badge, keyBackground);
        ViewPolicy.setBackground(check, checkMark(accent, keyBackground));
        ViewPolicy.setVisible(check, isSelected);
    }

    /**
     * 按新设计的网格瓷砖样式上色：无底色，未选中用 {@code foreground}（kbFg），选中用 {@code accent} 且标题加粗，对勾落在字形右下角并替换角标。
     *
     * <p>和 {@link #paint} 一样要在键盘的样式通道之后调用。{@code panelBackground} 是面板底色（kbBg），用来断开字形框边线。
     */
    public void paintTile(int accent, int foreground, int panelBackground, boolean isSelected) {
        selected = isSelected;
        int face = isSelected ? accent : foreground;
        ViewPolicy.clearBackground(this);
        setFaceTextColor(face);
        ViewPolicy.setBackground(glyph, DrawablePolicy.outlined(
            DimensionPolicy.pixels(getContext(), GLYPH_RADIUS_DP),
            DimensionPolicy.pixels(getContext(), GLYPH_BORDER_DP), face));
        ViewPolicy.setBackgroundColor(badge, panelBackground);
        if (isSelected || badge.getText().length() == 0) ViewPolicy.setInvisible(badge);
        else ViewPolicy.show(badge);
        setTitleTypeface(isSelected);
        if (check.getLayoutParams() != checkBadgeParams) check.setLayoutParams(checkBadgeParams);
        ViewPolicy.setBackground(check, checkMark(accent, panelBackground));
        ViewPolicy.setVisible(check, isSelected);
    }

    private void setTitleTypeface(boolean bold) {
        ViewPolicy.setTypefaceStyle(title, bold ? android.graphics.Typeface.BOLD
            : android.graphics.Typeface.NORMAL);
    }

    private void setFaceTextColor(int face) {
        ViewPolicy.setTextColor(glyph, face);
        ViewPolicy.setTextColor(badge, face);
        ViewPolicy.setTextColor(title, face);
    }

    public boolean isCardSelected() { return selected; }

    @Override public void setPressed(boolean pressed) {
        boolean changed = pressed != isPressed();
        super.setPressed(pressed);
        if (changed) KeyboardPressFeedback.update(this, pressed);
    }

    @Override protected void onDetachedFromWindow() {
        animate().cancel();
        KeyboardPressFeedback.reset(this);
        super.onDetachedFromWindow();
    }

    /** A filled disc carrying a tick, sized for the 12dp corner the master puts it in. */
    private android.graphics.drawable.Drawable checkMark(int accent, int keyBackground) {
        // The disc sits on the glyph's border, so it carries the panel colour as its own ring.
        GradientDrawable disc = DrawablePolicy.circleOutlined(accent,
            DimensionPolicy.atLeastOnePixel(getContext(), 1f), keyBackground);
        return new android.graphics.drawable.LayerDrawable(
            new android.graphics.drawable.Drawable[] {disc, tick(keyBackground)});
    }

    private android.graphics.drawable.Drawable tick(int color) {
        android.graphics.drawable.ShapeDrawable mark =
            new android.graphics.drawable.ShapeDrawable(new CheckShape(color));
        mark.setIntrinsicWidth(DimensionPolicy.pixels(getContext(), CHECK_SIZE_DP));
        mark.setIntrinsicHeight(DimensionPolicy.pixels(getContext(), CHECK_SIZE_DP));
        return mark;
    }

    /** The tick itself: two strokes, drawn rather than shipped as one more density-split asset. */
    private static final class CheckShape extends android.graphics.drawable.shapes.Shape {
        private final android.graphics.Paint paint = new android.graphics.Paint(
            android.graphics.Paint.ANTI_ALIAS_FLAG);
        private final Path path = new Path();

        CheckShape(int color) {
            paint.setColor(color);
            paint.setStyle(android.graphics.Paint.Style.STROKE);
            paint.setStrokeCap(android.graphics.Paint.Cap.ROUND);
            paint.setStrokeJoin(android.graphics.Paint.Join.ROUND);
        }

        @Override public void draw(android.graphics.Canvas canvas, android.graphics.Paint ignored) {
            float width = getWidth();
            float height = getHeight();
            paint.setStrokeWidth(BoundsPolicy.bounded(width * .16f, 1f, Float.MAX_VALUE));
            path.reset();
            path.moveTo(width * .28f, height * .52f);
            path.lineTo(width * .44f, height * .68f);
            path.lineTo(width * .73f, height * .34f);
            canvas.drawPath(path, paint);
        }
    }

}
