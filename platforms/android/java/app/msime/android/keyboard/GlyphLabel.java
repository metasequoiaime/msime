package app.msime.android;

import android.graphics.Canvas;
import android.graphics.Paint;
import android.graphics.Rect;

/**
 * 键组之外自己画字的地方（按键气泡、日语九键的滑动提示）怎么在一格里居中画一段文字：按字形表（{@link KeyGlyphs}）放，与键面相同。按墨迹居中的字（全角标点、声调）按放大后的墨迹居中、再往下挪；其余的字按排版宽度水平居中、按字体的上行线和下行线竖直居中，与原来一样。
 */
public final class GlyphLabel {
    private GlyphLabel() { }

    /** 画字的位置：起点（{@link Paint.Align#LEFT}）、基线和字号。 */
    public record Origin(float left, float baseline, float sizePx) { }

    /**
     * 在以 ({@code centerX}, {@code centerY}) 为中心的格子里画 {@code placement} 放法的文字：{@code sizePx} 是这一格的字号，{@code advance}、{@code ascent}、{@code descent} 按这个字号量（上行线为负），{@code ink} 是按 {@code sizePx * placement.scale()} 量的墨迹框（相对起点和基线）。纯算术，冒烟可以直接检查。
     */
    public static Origin origin(KeyGlyphs.Placement placement, float centerX, float centerY, float sizePx, float advance,
            float ascent, float descent, KeyFaceMeasurer.Ink ink) {
        if (!placement.ink())
            return new Origin(centerX - advance / 2f, centerY - (ascent + descent) / 2f, sizePx);
        return new Origin(centerX - (ink.left() + ink.right()) / 2f,
            centerY + placement.drop(sizePx) - (ink.top() + ink.bottom()) / 2f, sizePx * placement.scale());
    }

    /** 用 {@code paint}（{@link Paint.Align#LEFT}）按字号 {@code sizePx} 把 {@code text} 画在以 ({@code centerX}, {@code centerY}) 为中心的格子里；画完字号还原成 {@code sizePx}。 */
    public static void draw(Canvas canvas, Paint paint, String text, float centerX, float centerY, float sizePx) {
        KeyGlyphs.Placement placement = KeyGlyphs.place(text);
        ViewPolicy.setTextSize(paint, sizePx);
        Paint.FontMetrics metrics = paint.getFontMetrics();
        float advance = paint.measureText(text);
        KeyFaceMeasurer.Ink ink = null;
        if (placement.ink()) {
            ViewPolicy.setTextSize(paint, sizePx * placement.scale());
            Rect bounds = new Rect();
            paint.getTextBounds(text, 0, text.length(), bounds);
            ink = new KeyFaceMeasurer.Ink(bounds.left, bounds.top, bounds.right, bounds.bottom);
        }
        Origin origin = origin(placement, centerX, centerY, sizePx, advance, metrics.ascent, metrics.descent, ink);
        ViewPolicy.setTextSize(paint, origin.sizePx());
        canvas.drawText(text, origin.left(), origin.baseline(), paint);
        ViewPolicy.setTextSize(paint, sizePx);
    }
}
