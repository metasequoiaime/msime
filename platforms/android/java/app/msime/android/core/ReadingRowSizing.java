package app.msime.android;

import android.graphics.Paint;
import android.graphics.Typeface;
import android.text.TextPaint;
import java.util.List;

/**
 * 读音行的高度怎么量。键盘量读音行里那几个标签此刻的字号、字体和内边距（{@code ImePanelLayout}）；设置页的键盘缩略图没有这些视图，按这里列的同一组标签量（{@link #idleLabels}）。两边都经 {@link #heightPx} 算，读音行各标签的字号也取这里的常量（{@code ImeToolbar#buildCandidateHeader}）。
 *
 * <p>默认设置下最高的是「×」：14 sp，按钮带字体留白；「预编辑字号」调大后是读音。
 */
public final class ReadingRowSizing {
    /** 读音行右侧的提示和页码（sp）。 */
    static final float STATUS_TEXT_SP = 10f;
    /** 「漢」键（sp）。 */
    static final float HANJA_TEXT_SP = 12f;
    /** 退出本地模式的「×」（sp）。 */
    static final float EXIT_TEXT_SP = 14f;

    /**
     * 读音行里的一个文字标签。
     *
     * @param textPx 字号（px）
     * @param typeface 字体；null 为默认字体
     * @param fontPadding 带字体留白：按字体的 top 到 bottom 量，否则按 ascent 到 descent
     * @param verticalPaddingPx 标签自己的上下内边距之和
     */
    public record Label(float textPx, Typeface typeface, boolean fontPadding, int verticalPaddingPx) { }

    private ReadingRowSizing() { }

    /**
     * 读音行的像素高度：各标签按 {@link ReadingRowPolicy#heightPx} 量出的最高者，不低于设计高度。
     *
     * @param designPx 设计高度（{@code ImeToolbar.READING_ROW_DP}）换算成的像素
     * @param rowPaddingPx 读音行自己的上下内边距之和（含读音行和候选行之间的间距）
     * @param paint 量字用的画笔，会被改掉字号和字体
     */
    public static int heightPx(int designPx, List<Label> labels, int rowPaddingPx, TextPaint paint) {
        int height = designPx;
        for (Label label : labels) {
            paint.setTextSize(label.textPx());
            paint.setTypeface(label.typeface());
            Paint.FontMetricsInt metrics = paint.getFontMetricsInt();
            int top = label.fontPadding() ? metrics.top : metrics.ascent;
            int bottom = label.fontPadding() ? metrics.bottom : metrics.descent;
            height = Math.max(height, ReadingRowPolicy.heightPx(designPx, top, bottom,
                label.verticalPaddingPx() + rowPaddingPx));
        }
        return height;
    }

    /**
     * 键盘读音行里的各个标签，与 {@code ImeToolbar#buildCandidateHeader} 建、{@code ImeStyler} 和 {@code ImeToolbar#styleTopRow} 定样式的同一组：读音（「预编辑字号」，候选字体，不带字体留白）、提示（按键的字体，{@code ImeStyler#applySkinToView}，不带字体留白）、页码（候选字体，{@code ImeStyler#applySkin}，不带字体留白）、「漢」和「×」（按键的字体，带字体留白），都没有上下内边距。
     *
     * @param pxPerSp 每 sp 的像素：屏幕密度乘以封顶后的系统字体缩放（{@link KeyboardTypographyPolicy#keySp}）
     * @param preeditFontSize 「预编辑字号」，按「候选栏大小」缩放后的（与键盘的 {@code candidatePreeditFontSize} 同一个值）
     * @param candidateTypeface 候选字体
     * @param monospaced 皮肤用等宽字体（按键的字体，{@code ImeStyler#applySkinTypeface}）
     */
    public static List<Label> labels(float pxPerSp, int preeditFontSize, Typeface candidateTypeface, boolean monospaced) {
        Typeface keyFont = monospaced ? Typeface.MONOSPACE : Typeface.DEFAULT;
        return List.of(new Label(ReadingRowPolicy.textSizeSp(preeditFontSize) * pxPerSp, candidateTypeface, false, 0),
            new Label(STATUS_TEXT_SP * pxPerSp, keyFont, false, 0),
            new Label(STATUS_TEXT_SP * pxPerSp, candidateTypeface, false, 0),
            new Label(HANJA_TEXT_SP * pxPerSp, keyFont, true, 0),
            new Label(EXIT_TEXT_SP * pxPerSp, keyFont, true, 0));
    }

    /** 预留的读音行高度（px）：{@link #labels} 按设计的 14 dp 和读音行底下与候选行之间的间距量。参数同 {@link #labels}。 */
    public static int heightPx(float density, float pxPerSp, int preeditFontSize, Typeface candidateTypeface,
            boolean monospaced) {
        return heightPx(DimensionPolicy.pixels(ImeToolbar.READING_ROW_DP, density),
            labels(pxPerSp, preeditFontSize, candidateTypeface, monospaced),
            DimensionPolicy.pixels(ImeToolbar.READING_GAP_DP, density), new TextPaint(Paint.ANTI_ALIAS_FLAG));
    }
}
