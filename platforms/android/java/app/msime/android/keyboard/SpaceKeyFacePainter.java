package app.msime.android;

import android.graphics.Canvas;
import android.graphics.Paint;

/**
 * 空格键常态的键面：麦克风挨着方案短名，两样一起水平居中；短名放不下时先去掉「双拼 · 」这类前缀，再按字截短。{@link SpaceKeyFace} 用它画，设置页的键盘缩略图也用它画，两处画法只有这一份。数字页的 ␣ 键面仍由 {@link SpaceKeyFace} 自己画。
 */
final class SpaceKeyFacePainter {
    private final Paint icon = new Paint(Paint.ANTI_ALIAS_FLAG);
    private final Paint label = new Paint(Paint.ANTI_ALIAS_FLAG);

    SpaceKeyFacePainter() {
        label.setTextAlign(Paint.Align.LEFT);
    }

    /**
     * 在 {@code width}×{@code height} 的键格里画键面。
     *
     * @param text 方案短名；{@code overlay} 为真时是手势中的临时文字（如「移动光标」），照原样截短、不去前缀
     * @param overlay 画的是临时文字
     * @param micPx 麦克风边长（px），0 不画
     * @param labelPx 文字字号（px）
     * @param density 屏幕密度：麦克风与文字的间距、两侧留白按 dp 算
     * @param color 麦克风与文字的颜色
     */
    void draw(Canvas canvas, int width, int height, String text, boolean overlay, float micPx, float labelPx,
            float density, int color) {
        ViewPolicy.setTextSize(label, labelPx);
        label.setColor(color);
        float gap = DimensionPolicy.floatPixels(SpaceKeyFace.GAP_DP, density);
        float available = width - micPx - gap - DimensionPolicy.floatPixels(8, density);
        // 分离后的窄空格优先显示方案名，避免截成无法辨别方案的「双拼 ·」。
        int separator = text.lastIndexOf(" · ");
        if (!overlay && separator >= 0 && label.measureText(text) > available)
            text = text.substring(separator + 3);
        // 截到放得下为止；有麦克风时连一个字都放不下就只画麦克风（注音九键右列的空格在 240 dp 宽的键盘上只有约 29 dp，原来留下的一个字画出了键格）。没有麦克风时至少留一个字，空格不会是空白的。
        while (!text.isEmpty() && label.measureText(text) > available && (text.length() > 1 || micPx > 0)) {
            text = text.substring(0, text.length() - 1);
        }
        float textWidth = text.isEmpty() ? 0f : label.measureText(text);
        float total = SpaceKeyFace.contentWidth(micPx, gap, textWidth);
        float left = (width - total) / 2f;
        float centerY = height / 2f;
        if (micPx > 0) {
            KeyboardIconPaths.draw(canvas, icon, KeyboardIconPaths.Icon.MIC, left, centerY - micPx / 2f, micPx, color);
            left += micPx + gap;
        }
        if (!text.isEmpty()) {
            Paint.FontMetrics metrics = label.getFontMetrics();
            canvas.drawText(text, left, centerY - (metrics.ascent + metrics.descent) / 2f, label);
        }
    }
}
