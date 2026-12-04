package app.msime.android;

import android.graphics.Canvas;
import android.graphics.Paint;
import android.graphics.Rect;
import android.text.SpannableString;
import android.text.Spanned;
import android.text.style.ReplacementSpan;

/**
 * 在 TextView 里按字形实际墨迹居中画一段文字（符号面板的格子、组外的逗号键），放法取字形表（{@link KeyGlyphs}），与键面相同。
 *
 * <p>全角的「，」「。」在系统字体里只占字身左下角的一小块：按字身垂直居中时，看到的只是贴着格子底的一个小点。这里按 {@link Paint#getTextBounds} 量出放大后的墨迹，把墨迹的中心放到行盒中线再往下挪字形表给的距离；颜色取当前画笔，随键盘皮肤变化。
 *
 * <p>只套在字形表说按墨迹居中的文字上（{@link KeyGlyphs.Placement#ink}）。其余字形（半角 ASCII、上下标、弯引号、上下括号、低位线等）的高低是字形本身的意义，套上会被拉回中线。
 */
public final class CenteredGlyphSpan extends ReplacementSpan {
    private final KeyGlyphs.Placement placement;
    private final Rect ink = new Rect();

    public CenteredGlyphSpan(KeyGlyphs.Placement placement) {
        this.placement = placement;
    }

    /**
     * 把 {@code text} 用本 span 设成键面文字，并去掉上下内边距和字体留白。矮键（底栏、九键侧栏）上字号的行高加上按钮默认的上下内边距会超出可见区域，TextView 这时不再垂直居中而是顶对齐往下溢出，居中画的字形就被底边裁掉。
     */
    public static void apply(android.widget.TextView view, String text, KeyGlyphs.Placement placement) {
        ViewPolicy.clearFontAndVerticalPadding(view);
        view.setText(of(text, placement));
    }

    /** 整段文字套上本 span；空串原样返回。 */
    public static CharSequence of(String text, KeyGlyphs.Placement placement) {
        if (text == null || text.isEmpty()) return text == null ? "" : text;
        SpannableString spanned = new SpannableString(text);
        spanned.setSpan(new CenteredGlyphSpan(placement), 0, text.length(), Spanned.SPAN_EXCLUSIVE_EXCLUSIVE);
        return spanned;
    }

    /** 这个 span 的放法（检查用）。 */
    public KeyGlyphs.Placement placement() { return placement; }

    @Override public int getSize(Paint paint, CharSequence text, int start, int end, Paint.FontMetricsInt fm) {
        float size = paint.getTextSize();
        // 行高照原字号算：ReplacementSpan 不回填 fm 时，这一行会被量成零高，字形落在行盒外被裁掉，键面上什么都看不见。
        if (fm != null) {
            Paint.FontMetricsInt metrics = paint.getFontMetricsInt();
            fm.top = metrics.top;
            fm.ascent = metrics.ascent;
            fm.descent = metrics.descent;
            fm.bottom = metrics.bottom;
            fm.leading = metrics.leading;
        }
        ViewPolicy.setTextSize(paint, size * placement.scale());
        int width = Math.round(paint.measureText(text, start, end));
        ViewPolicy.setTextSize(paint, size);
        return width;
    }

    @Override public void draw(Canvas canvas, CharSequence text, int start, int end, float x, int top, int y,
                               int bottom, Paint paint) {
        float size = paint.getTextSize();
        ViewPolicy.setTextSize(paint, size * placement.scale());
        String glyph = text.subSequence(start, end).toString();
        paint.getTextBounds(glyph, 0, glyph.length(), ink);
        float width = paint.measureText(glyph);
        // 墨迹中心对准行盒中线，再往下挪字形表给的距离（按原字号算，与键面相同）。
        float centerY = (top + bottom) / 2f + placement.drop(size);
        float baseline = centerY - (ink.top + ink.bottom) / 2f;
        float left = x + (width - ink.width()) / 2f - ink.left;
        canvas.drawText(glyph, left, baseline, paint);
        ViewPolicy.setTextSize(paint, size);
    }
}
