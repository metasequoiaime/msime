package app.msime.android;

import java.util.ArrayList;
import java.util.Collections;
import java.util.EnumMap;
import java.util.List;
import java.util.Map;

/**
 * 一个键组里每个位置**可能**出现的全部文字：按当前设置可能画出来的，不只是此刻画着的（例如 14/18 键分词键的「辅」在不组字时也算在内）。键组按它预留空间，所以提示出现、消失只重画，不重排。
 *
 * <p>位置没有文字（或不在表里）就当这个键组不用它，不为它留空间。
 */
public record KeyFaceDomain(Map<KeyFaceSlot, List<String>> texts) {
    /**
     * 量字的基准字号（像素）：内容域只在这个字号下量一次，其他字号按比例换算。墨迹框（{@code Paint#getTextBounds}）取整到整像素，1000 像素下误差是 0.001 em，100 像素时是 0.01 em，足以让同一个字在两种语言下量出不同的框；量的次数不变（每建一次组量一遍），之后都是算术。
     */
    public static final float REFERENCE_PX = 1000f;

    public KeyFaceDomain {
        EnumMap<KeyFaceSlot, List<String>> copy = new EnumMap<>(KeyFaceSlot.class);
        for (Map.Entry<KeyFaceSlot, List<String>> entry : texts.entrySet()) {
            // Android 9 没有 Stream.toList（API 34 起才有，D8 不补），用普通循环。
            List<String> values = new ArrayList<>();
            for (String text : entry.getValue())
                if (text != null && !text.isEmpty() && !values.contains(text)) values.add(text);
            if (!values.isEmpty()) copy.put(entry.getKey(), Collections.unmodifiableList(values));
        }
        texts = Collections.unmodifiableMap(copy);
    }

    public boolean has(KeyFaceSlot slot) { return texts.containsKey(slot); }

    /** 这个位置的内容域里有没有 {@code text}；空串和 {@code null} 算有（不画就不用留位置）。 */
    public boolean contains(KeyFaceSlot slot, String text) {
        return text == null || text.isEmpty() || texts.getOrDefault(slot, List.of()).contains(text);
    }

    /** 加上一段文字后的内容域。 */
    public KeyFaceDomain with(KeyFaceSlot slot, String text) {
        if (contains(slot, text)) return this;
        EnumMap<KeyFaceSlot, List<String>> copy = new EnumMap<>(KeyFaceSlot.class);
        copy.putAll(texts);
        List<String> values = new ArrayList<>(texts.getOrDefault(slot, List.of()));
        values.add(text);
        copy.put(slot, values);
        return new KeyFaceDomain(copy);
    }

    /**
     * 一个位置在 {@link #REFERENCE_PX} 字号下的上界：最宽的排版宽度、最宽的墨迹，所有文字按各自的放法（{@link KeyGlyphs}）摆好后墨迹合起来的上沿和下沿（相对基线，上沿为负），字体的上行线（{@link KeyFaceMeasurer#ascent}，为负），以及竖直居中用的中线 {@code middle}（相对基线，见 {@link BaselineAnchor}）：这条线落在主标签区的中线上。提示位置的中线就是墨迹的中线。
     */
    public record SlotMetrics(float width, float inkWidth, float inkTop, float inkBottom, float ascent, float middle) {
        public float inkHeight() { return inkBottom - inkTop; }

        /** 按字号 {@code sizePx} 换算的排版宽度。 */
        public float width(float sizePx) { return width * sizePx / REFERENCE_PX; }

        public float inkWidth(float sizePx) { return inkWidth * sizePx / REFERENCE_PX; }

        public float inkTop(float sizePx) { return inkTop * sizePx / REFERENCE_PX; }

        public float inkBottom(float sizePx) { return inkBottom * sizePx / REFERENCE_PX; }

        public float inkHeight(float sizePx) { return inkHeight() * sizePx / REFERENCE_PX; }

        public float ascent(float sizePx) { return ascent * sizePx / REFERENCE_PX; }

        public float middle(float sizePx) { return middle * sizePx / REFERENCE_PX; }

        /**
         * 竖直居中时要占的高度：中线落在主标签区中线上，上下各要放下离中线最远的墨迹。中线是整个墨迹的中线时就是墨迹高；按大写字母高居中时基线以下的部分（Q、分号的尾巴）挂在下面，上下各要留出一份。
         */
        public float fitHeight(float sizePx) {
            return 2 * Math.max(middle - inkTop, inkBottom - middle) * sizePx / REFERENCE_PX;
        }
    }

    /** 量一遍内容域，主标签按整个墨迹居中（{@link BaselineAnchor#INK}）。 */
    public Map<KeyFaceSlot, SlotMetrics> measure(KeyFaceMeasurer measurer, float pairGapEm) {
        return measure(measurer, pairGapEm, BaselineAnchor.INK);
    }

    /**
     * 量一遍内容域。{@code pairGapEm} 见 {@link KeyFaceTemplate#pairGapEm}：两个字符的主标签按「左字 + 间距 + 右字」算宽度。主标签的每段文字按字形表（{@link KeyGlyphs}）放：共用基线的字落在基线上，中线由 {@code anchor} 定；按墨迹居中的字按放大后的墨迹、以中线再往下挪为中点。上下沿取全部摆好的墨迹，求解器照常用它判断放不放得下、碰不碰提示。
     */
    public Map<KeyFaceSlot, SlotMetrics> measure(KeyFaceMeasurer measurer, float pairGapEm, BaselineAnchor anchor) {
        EnumMap<KeyFaceSlot, SlotMetrics> metrics = new EnumMap<>(KeyFaceSlot.class);
        for (Map.Entry<KeyFaceSlot, List<String>> entry : texts.entrySet()) {
            KeyFaceSlot slot = entry.getKey();
            if (slot == KeyFaceSlot.MAIN) {
                metrics.put(slot, main(measurer, entry.getValue(), pairGapEm, anchor));
                continue;
            }
            float width = 0, inkWidth = 0, inkTop = 0, inkBottom = 0;
            // 右上角按墨迹居中的角标落在一个数字的位置上（KeyGlyphs#CORNER_REFERENCE）：竖直按那个数字的墨迹中线量。
            KeyFaceMeasurer.Ink column = slot == KeyFaceSlot.TOP_RIGHT
                ? measurer.ink(slot, KeyGlyphs.CORNER_REFERENCE, REFERENCE_PX) : null;
            for (String text : entry.getValue()) {
                KeyGlyphs.Placement placement = KeyGlyphs.place(text);
                width = Math.max(width, measurer.advance(slot, text, REFERENCE_PX));
                if (column != null && placement.ink()) {
                    KeyFaceMeasurer.Ink ink = measurer.ink(slot, text, REFERENCE_PX * placement.scale());
                    float centre = (column.top() + column.bottom()) / 2f + placement.drop(REFERENCE_PX);
                    inkWidth = Math.max(inkWidth, ink.width());
                    inkTop = Math.min(inkTop, centre - ink.height() / 2f);
                    inkBottom = Math.max(inkBottom, centre + ink.height() / 2f);
                    continue;
                }
                KeyFaceMeasurer.Ink ink = measurer.ink(slot, text, REFERENCE_PX);
                inkWidth = Math.max(inkWidth, ink.width());
                inkTop = Math.min(inkTop, ink.top());
                inkBottom = Math.max(inkBottom, ink.bottom());
            }
            metrics.put(slot, new SlotMetrics(width, inkWidth, inkTop, inkBottom, measurer.ascent(slot, REFERENCE_PX),
                (inkTop + inkBottom) / 2f));
        }
        return metrics;
    }

    /**
     * 主标签：先量共用基线的字（排版宽度、墨迹，上下沿从基线算起），按 {@code anchor} 定中线；再把按墨迹居中的字放上去（以中线往下挪 {@link KeyGlyphs.Placement#dropEm} 为中点，按放大后的墨迹），宽度取墨迹宽。没有共用基线的字时中线取参照汉字的（{@link BaselineAnchor#EM}）。
     */
    private static SlotMetrics main(KeyFaceMeasurer measurer, List<String> texts, float pairGapEm, BaselineAnchor anchor) {
        float width = 0, inkWidth = 0, top = Float.POSITIVE_INFINITY, bottom = Float.NEGATIVE_INFINITY;
        boolean baseline = false;
        for (String text : texts) {
            if (KeyGlyphs.place(text).ink() && !pairs(text, pairGapEm)) continue;
            KeyFaceMeasurer.Ink ink = measurer.ink(KeyFaceSlot.MAIN, text, REFERENCE_PX);
            float advance = mainWidth(measurer, text, REFERENCE_PX, pairGapEm);
            width = Math.max(width, advance);
            inkWidth = Math.max(inkWidth, pairs(text, pairGapEm) ? advance : ink.width());
            // 共用基线的字的上下沿从基线算起（基线本身也在里面）。
            top = Math.min(Math.min(top, 0), ink.top());
            bottom = Math.max(Math.max(bottom, 0), ink.bottom());
            baseline = true;
        }
        float middle;
        if (baseline && anchor == BaselineAnchor.CAP) {
            middle = (top + Math.min(bottom, 0)) / 2f;
        } else if (baseline && anchor == BaselineAnchor.INK) {
            middle = (top + bottom) / 2f;
        } else {
            KeyFaceMeasurer.Ink em = measurer.ink(KeyFaceSlot.MAIN, BaselineAnchor.EM_REFERENCE, REFERENCE_PX);
            middle = (em.top() + em.bottom()) / 2f;
        }
        for (String text : texts) {
            KeyGlyphs.Placement placement = KeyGlyphs.place(text);
            if (!placement.ink() || pairs(text, pairGapEm)) continue;
            KeyFaceMeasurer.Ink ink = measurer.ink(KeyFaceSlot.MAIN, text, REFERENCE_PX * placement.scale());
            float centre = middle + placement.drop(REFERENCE_PX);
            width = Math.max(width, ink.width());
            inkWidth = Math.max(inkWidth, ink.width());
            top = Math.min(top, centre - ink.height() / 2f);
            bottom = Math.max(bottom, centre + ink.height() / 2f);
        }
        if (top > bottom) top = bottom = middle;
        return new SlotMetrics(width, inkWidth, top, bottom, measurer.ascent(KeyFaceSlot.MAIN, REFERENCE_PX), middle);
    }

    /** 主标签的排版宽度：两个字符且模板给了间距时按「左字 + 间距 + 右字」，否则整串。绘制用同一规则。 */
    public static float mainWidth(KeyFaceMeasurer measurer, String text, float sizePx, float pairGapEm) {
        if (!pairs(text, pairGapEm)) return measurer.advance(KeyFaceSlot.MAIN, text, sizePx);
        return measurer.advance(KeyFaceSlot.MAIN, text.substring(0, 1), sizePx) + pairGapEm * sizePx
            + measurer.advance(KeyFaceSlot.MAIN, text.substring(1), sizePx);
    }

    /** 这段主标签是否按两个字符分开排；按墨迹居中的字（{@link KeyGlyphs}）不分开排。 */
    public static boolean pairs(String text, float pairGapEm) {
        return pairGapEm > 0 && text.length() == 2 && text.codePointCount(0, 2) == 2 && !KeyGlyphs.place(text).ink();
    }
}
