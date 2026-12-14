package app.msime.android;

import java.util.Collections;
import java.util.HashMap;
import java.util.List;
import java.util.Map;

/**
 * 字形表：每段文字在键面上怎么放，所有键面模板共用这一张，模板里不再写哪个字怎么放。
 *
 * <ul>
 * <li>全角的「，」「。」「、」：墨迹只占字身左下角一小块，按自己的墨迹居中，放大 1.3 倍，墨迹中点再往下挪 0.1 个字号（设计稿里逗号、句号落在键面中线稍下方）。</li>
 * <li>其他全角标点（：；？！、括号、引号「」『』、～、——、……、·、・）：按自己的墨迹居中，原大。</li>
 * <li>注音的声调符号：只是字身上方一道短笔画，按自己的墨迹居中，放大 1.8 倍，往下挪 0.1 个字号。</li>
 * <li>其余的字（字母、数字、汉字、假名、韩文、注音符号、半角 ASCII 标点、弯引号 “”‘’）共用一条基线：它们的高低是字形本身的意义，半角的 `_` 在 `-` 下方，引号在上方。</li>
 * </ul>
 *
 * <p>多个码位的文字（……、——、（））只在每个码位都按墨迹居中时整段按墨迹居中（原大），否则共用基线（{@code @#}、颜文字）。
 *
 * <p>按墨迹居中让标点在不同的系统语言下都落在同一处：简体和繁体字体里全角标点在字身里的位置不同，墨迹的形状却一样。哪些字是全角标点读已有的语言表（{@link ChineseSymbolFaces}、注音的两种键盘），表外的字按码位区段判断（{@link #inkClass}），不另抄一份字表。纯规则，不依赖 Android 类型。
 */
public final class KeyGlyphs {
    private KeyGlyphs() { }

    /** 全角「，」「。」「、」放大的倍数。 */
    public static final float SMALL_MARK_SCALE = 1.3f;
    /** 声调符号放大的倍数。 */
    public static final float TONE_SCALE = 1.8f;
    /** 「，」「。」「、」和声调符号的墨迹中点比主标签区中线低多少个字号。 */
    public static final float DROP_EM = 0.1f;
    /**
     * 右上角提示的那一列：字母键的角标主要是数字，按自己的墨迹居中的角标（全角标点）放在一个数字的位置上，墨迹中点对准这个字的排版宽度的中线和它的墨迹中线（再往下挪），与旁边键上的数字角标落在同一处。其余角标照旧按文字框靠右上角。
     */
    public static final String CORNER_REFERENCE = "0";

    /**
     * 一段文字怎么放：{@code ink} 为假时共用全组的基线；为真时按自己的墨迹居中，字号乘 {@code scale}，墨迹中点比主标签区中线低 {@code dropEm} 个字号（组的字号，不乘放大倍数）。
     */
    public record Placement(boolean ink, float scale, float dropEm) {
        public static final Placement BASELINE = new Placement(false, 1, 0);
        static final Placement CENTRED = new Placement(true, 1, 0);

        public Placement {
            if (!(scale > 0) || dropEm < 0) throw new IllegalArgumentException("bad placement " + scale + " " + dropEm);
        }

        /** 往下挪多少像素，按组的字号 {@code sizePx}。 */
        public float drop(float sizePx) { return dropEm * sizePx; }
    }

    private static final Map<String, Placement> ROWS = rows();

    private static Map<String, Placement> rows() {
        Map<String, Placement> rows = new HashMap<>();
        Placement small = new Placement(true, SMALL_MARK_SCALE, DROP_EM);
        for (String mark : smallMarks()) rows.put(mark, small);
        Placement tone = new Placement(true, TONE_SCALE, DROP_EM);
        for (String mark : tones()) rows.put(mark, tone);
        return Collections.unmodifiableMap(rows);
    }

    /** 放大画的小标点：中文键面的逗号、句号，日文键面的读点，都取自语言表。 */
    static List<String> smallMarks() {
        return List.of(ChineseSymbolFaces.face(",", true), ChineseSymbolFaces.face(".", true),
            ChineseSymbolFaces.japaneseFace(","));
    }

    /** 声调符号：大千和注音九键的声调键画的字。 */
    static List<String> tones() {
        List<String> tones = new java.util.ArrayList<>();
        for (List<String> row : ZhuyinKeyboardLayout.rows())
            for (String key : row) if (ZhuyinKeyboardLayout.toneKey(key)) tones.add(ZhuyinKeyboardLayout.face(key));
        for (ZhuyinNineKeyLayout.Tone tone : ZhuyinNineKeyLayout.tones())
            if (!tones.contains(tone.face())) tones.add(tone.face());
        return tones;
    }

    /** {@code text} 在键面上怎么放。空串和 {@code null} 共用基线（不画）。 */
    public static Placement place(String text) {
        if (text == null || text.isEmpty()) return Placement.BASELINE;
        Placement row = ROWS.get(text);
        if (row != null) return row;
        for (int index = 0; index < text.length(); ) {
            int codePoint = text.codePointAt(index);
            if (!inkClass(codePoint)) return Placement.BASELINE;
            index += Character.charCount(codePoint);
        }
        return Placement.CENTRED;
    }

    /**
     * 一个码位是否属于按墨迹居中的全角标点：CJK 符号和标点、竖排和全角形式里的标点（全角字母数字、半角假名除外），以及常和它们并用的 —（U+2014）、…（U+2026）、·（U+00B7）和片假名中点・（U+30FB）。这些区段里高低本身是字形意义的几个（〝〞〟、﹉–﹏ 的上下线、全角低线 ＿、全角上横线 ￣）不算。弯引号 “”‘’ 不算：它们在一行字里的高度就是它们的意义。
     */
    public static boolean inkClass(int codePoint) {
        if (Character.isLetterOrDigit(codePoint)) return false;
        if ((codePoint >= 0x301D && codePoint <= 0x301F)
                || (codePoint >= 0xFE49 && codePoint <= 0xFE4F)
                || codePoint == 0xFF3F || codePoint == 0xFFE3) return false;
        return (codePoint >= 0x3000 && codePoint <= 0x303F)
            || (codePoint >= 0xFE30 && codePoint <= 0xFE4F)
            || (codePoint >= 0xFF00 && codePoint <= 0xFFEF)
            || codePoint == 0x2014 || codePoint == 0x2026 || codePoint == 0x00B7 || codePoint == 0x30FB;
    }
}
