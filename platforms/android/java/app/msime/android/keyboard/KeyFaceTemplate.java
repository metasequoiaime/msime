package app.msime.android;

import java.util.Collections;
import java.util.EnumMap;
import java.util.List;
import java.util.Map;

/**
 * 一类键的键面模板：用到哪些位置（{@link KeyFaceSlot}），每个位置的字号范围和离键边的距离，主标签离两侧多远，提示与主标签之间至少隔多远，以及放不下时依次尝试的退让方式。
 *
 * <p>模板只是数据，算法在 {@link KeyFaceSolver}。同一键组的键共用一个模板（{@link KeyFaceGroup}）。
 *
 * @param slots 用到的位置；必须有 {@link KeyFaceSlot#MAIN}
 * @param sideInsetDp 主标签离键格左右两边至少多远
 * @param gapDp 主标签与提示的墨迹之间至少隔多远
 * @param pairGapEm 两个字母的键面（18 键的 {@code WE}）两字母之间的间距，按主标签字号的倍数；0 表示整串照常排
 * @param anchor 主标签按哪条线竖直居中（{@link BaselineAnchor}）：字母、数字按大写字母高，汉字一类按整个墨迹，主要画标点的键按一个汉字的墨迹。每段文字怎么放（共用基线，或按自己的墨迹居中、放大、下移）由字形表 {@link KeyGlyphs} 定，模板不写
 * @param maxShrink {@link Strategy#SHRINK_MAIN} 最多把主标签缩小多少（按放得下时的字号的比例，0.15 即最多缩小 15%）；再小就试下一种退让
 * @param strategies 居中放不下时依次尝试的退让方式；都不行时隐藏提示
 * @param icon 画图标的键（⌫、⇧）的图标尺寸；{@code null} 表示这类键不画图标
 */
public record KeyFaceTemplate(String name, Map<KeyFaceSlot, SlotSpec> slots, float sideInsetDp, float gapDp,
        float pairGapEm, BaselineAnchor anchor, float maxShrink, List<Strategy> strategies, IconSpec icon) {

    public KeyFaceTemplate {
        if (!slots.containsKey(KeyFaceSlot.MAIN)) throw new IllegalArgumentException(name + " has no MAIN slot");
        if (anchor == null) throw new IllegalArgumentException(name + " has no baseline anchor");
        slots = Collections.unmodifiableMap(new EnumMap<>(slots));
        strategies = List.copyOf(strategies);
    }

    /** 不画图标的模板。 */
    public KeyFaceTemplate(String name, Map<KeyFaceSlot, SlotSpec> slots, float sideInsetDp, float gapDp,
            float pairGapEm, BaselineAnchor anchor, float maxShrink, List<Strategy> strategies) {
        this(name, slots, sideInsetDp, gapDp, pairGapEm, anchor, maxShrink, strategies, null);
    }

    /**
     * 一个位置的字号规则：首选字号随键格高度按 {@code heightRatio} 变化，夹在 {@code minSp} 和 {@code maxSp} 之间（都按键盘的字体缩放换成像素，见 {@link KeyFaceEnvironment}）。
     *
     * @param insetEm 底部提示的墨迹离下边多远；右上角提示的文字框（字体上行线）离上边多远。按这个位置自己的字号的倍数，所以随字号一起缩放；主标签不用它
     * @param insetXEm 右上角提示的文字框（排版宽度的右端）离右边多远，同样按字号的倍数（九键数字比字母角标离右边远）；键帽轮廓在那里收进去时由 {@link KeyOutline} 再往里挪
     * @param alpha 绘制时的不透明度（0–255）
     */
    public record SlotSpec(float heightRatio, float minSp, float maxSp, float insetEm, float insetXEm, int alpha) {
        public SlotSpec {
            if (!(heightRatio > 0) || !(minSp > 0) || maxSp < minSp)
                throw new IllegalArgumentException("bad slot spec " + heightRatio + " " + minSp + " " + maxSp);
        }

        /** 离上下边和右边一样远。 */
        public SlotSpec(float heightRatio, float minSp, float maxSp, float insetEm, int alpha) {
            this(heightRatio, minSp, maxSp, insetEm, insetEm, alpha);
        }
    }

    /**
     * 图标的尺寸规则：边长随键格高度按 {@code heightRatio} 变化，夹在 {@code minDp} 和 {@code maxDp} 之间，再不超过键格的短边（去掉两侧的 {@code sideInsetDp}）。图标不跟字体缩放，与原来的 22 dp 图标一样。{@code inkTop}、{@code inkRight} 是图标墨迹的上沿和右沿在方框里的位置（按边长的比例）：图标和右上角提示隔不隔得开按墨迹算，不按整个方框（↵ 的墨迹离方框右上角还有一截，正是「换行」的位置）。
     */
    public record IconSpec(float heightRatio, float minDp, float maxDp, float inkTop, float inkRight) {
        public IconSpec {
            if (!(heightRatio > 0) || !(minDp > 0) || maxDp < minDp || inkTop < 0 || inkTop >= .5f || inkRight <= .5f || inkRight > 1)
                throw new IllegalArgumentException("bad icon spec " + heightRatio + " " + minDp + " " + maxDp);
        }

        /** 图标墨迹占满整个方框（核对右上角提示时按整个方框算）。 */
        public IconSpec(float heightRatio, float minDp, float maxDp) {
            this(heightRatio, minDp, maxDp, 0, 1);
        }
    }

    /** 主标签和右上角提示在居中时相碰后的退让方式，按模板列出的顺序尝试。 */
    public enum Strategy {
        /** 两者不相碰，主标签照常居中。 */
        CENTERED,
        /** 主标签向左移开，让出右上角。 */
        SIDE_BY_SIDE,
        /** 主标签排到提示下方的剩余高度里，字号按剩余高度重新收。 */
        STACKED,
        /** 主标签保持居中，缩小到不相碰为止，但不小于最小字号，也不超过模板的 {@code maxShrink}。 */
        SHRINK_MAIN,
        /** 不画右上角提示，主标签照常居中。 */
        HIDE_HINTS
    }

    public SlotSpec slot(KeyFaceSlot slot) { return slots.get(slot); }

    public boolean has(KeyFaceSlot slot) { return slots.containsKey(slot); }
}
