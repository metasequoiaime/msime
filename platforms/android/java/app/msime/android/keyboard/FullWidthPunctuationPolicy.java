package app.msime.android;

import java.util.Set;

/** 右上角的全角标点按墨迹右沿定位，避免字形的排版空白把它推向键内。 */
final class FullWidthPunctuationPolicy {
    private static final Set<String> FULL_WIDTH = Set.of(
        "，", "。", "、", "？", "！", "：", "；", "（", "）", "【", "】", "《", "》");

    private FullWidthPunctuationPolicy() { }

    static float left(KeyFaceMeasurer measurer, String text, float sizePx, float right) {
        if (!FULL_WIDTH.contains(text)) return right - measurer.advance(KeyFaceSlot.TOP_RIGHT, text, sizePx);
        return right - measurer.ink(KeyFaceSlot.TOP_RIGHT, text, sizePx).right();
    }
}
