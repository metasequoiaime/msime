package app.msime.android;

import java.util.List;

/**
 * 字形表（{@link KeyGlyphs}）：语言表里的全角标点都按自己的墨迹居中，弯引号和半角 ASCII 保留字形本身的高低；「，」「。」「、」放大 1.3 倍、声调放大 1.8 倍，都往下挪 0.1 个字号；多个码位的文字每个码位都按墨迹居中时才整段居中；按墨迹居中的字不按两个字母分开排。符号面板的条目同样按这张表放。期望值从语言表读，不另抄字表。
 */
public final class KeyGlyphsSmoke {
    private KeyGlyphsSmoke() { }

    public static void main(String[] args) {
        // 语言表里的全角标点：按墨迹居中；弯引号 ‘“ 不居中。
        List<String> curly = List.of("‘", "’", "“", "”");
        for (java.util.Collection<String> marks : List.of(ChineseSymbolFaces.chineseMarks(), ChineseSymbolFaces.japaneseMarks()))
            for (String mark : marks)
                check(KeyGlyphs.place(mark).ink() == !curly.contains(mark), "「" + mark + "」放法不对：" + KeyGlyphs.place(mark));
        for (String quote : curly) check(!KeyGlyphs.place(quote).ink(), quote + " 应保留在一行字里的高度");

        // 小标点和声调：放大、往下挪；读的是语言表和两种注音键盘。
        check(KeyGlyphs.smallMarks().equals(List.of("，", "。", "、")), "小标点应是「，」「。」「、」：" + KeyGlyphs.smallMarks());
        for (String small : KeyGlyphs.smallMarks()) {
            KeyGlyphs.Placement placement = KeyGlyphs.place(small);
            check(placement.ink() && placement.scale() == KeyGlyphs.SMALL_MARK_SCALE && placement.dropEm() == KeyGlyphs.DROP_EM,
                small + " 应放大 1.3 倍、往下挪 0.1 个字号");
        }
        check(KeyGlyphs.tones().size() == 5, "声调应有五个：" + KeyGlyphs.tones());
        for (String tone : KeyGlyphs.tones()) {
            KeyGlyphs.Placement placement = KeyGlyphs.place(tone);
            check(placement.ink() && placement.scale() == KeyGlyphs.TONE_SCALE && placement.dropEm() == KeyGlyphs.DROP_EM,
                tone + " 应放大 1.8 倍、往下挪 0.1 个字号");
        }
        for (String plain : List.of("？", "！", "：", "；", "（", "）", "《", "》", "「", "」", "【", "】", "～", "〜", "・", "·", "—", "…")) {
            KeyGlyphs.Placement placement = KeyGlyphs.place(plain);
            check(placement.ink() && placement.scale() == 1 && placement.dropEm() == 0, plain + " 应按墨迹居中、原大");
        }

        // 半角 ASCII 和文字共用基线。
        for (char c = '!'; c <= '~'; c++) {
            if (Character.isLetterOrDigit(c)) continue;
            check(!KeyGlyphs.place(String.valueOf(c)).ink(), "半角「" + c + "」应保留在一行字里的高度");
        }
        for (String text : List.of("A", "8", "中", "あ", "한", "ㄅ", "Ａ", "８", "ｱ", "😀", "￣", "＿"))
            check(!KeyGlyphs.place(text).ink(), text + " 应共用基线");

        // 多个码位：每个都按墨迹居中才整段居中，原大。
        for (String whole : List.of("……", "——", "（）", "《》"))
            check(KeyGlyphs.place(whole).ink() && KeyGlyphs.place(whole).scale() == 1, whole + " 应整段按墨迹居中");
        for (String mixed : List.of("@#", "小゛゜", "，a", ":-)", "123"))
            check(!KeyGlyphs.place(mixed).ink(), mixed + " 应共用基线");
        check(!KeyGlyphs.place("").ink() && !KeyGlyphs.place(null).ink(), "空串共用基线");

        // 按墨迹居中的字不分开排，两个字母照常分开排。
        check(!KeyFaceDomain.pairs("（）", 0.15f) && KeyFaceDomain.pairs("WE", 0.15f), "只有共用基线的两个字分开排");

        // 符号面板的条目（面板按字形表放，与键面相同）：靠高低表达含义的字形按字体基线排，全角标点按墨迹居中。
        for (String baseline : List.of("-", "_", ".", ",", "\"", "'", ";", ":", "|", "~", "`", "@", "0", "A",
                "一", "５", "Ⅰ", "①", "ｦ", "㋿", "“", "”", "‘", "’",
                "‗", "₀", "₉", "₊", "ₐ", "⁰", "²", "⁹", "ⁿ", "ⁱ", "′", "″", "‴", "‵", "‚", "„", "‛", "‟",
                "¨", "¯", "´", "¸", "º", "ª", "⁎", "‥", "⁏", "▁", "▄", "▀", "▔", "⌃", "⌄", "⌢", "⌣",
                "⏜", "⏝", "⏞", "⏟", "⏠", "⏡", "⎴", "⎵", "‿", "⁀", "﹉", "﹍", "﹎", "﹏", "＿", "￣", "〝", "〞", "〟",
                "@protonmail.com", "http://", "（笑）", "😀😀"))
            check(!KeyGlyphs.place(baseline).ink(), "字形本身有高低的字应共用基线：" + baseline);
        for (String fullWidth : List.of("，", "。", "、", "：", "；", "！", "？", "（", "）", "《", "》",
                "【", "】", "「", "」", "＠", "－", "～", "…", "—", "·", "︵", "﹁", "……", "——"))
            check(KeyGlyphs.place(fullWidth).ink(), "全角标点应按墨迹居中：" + fullWidth);
        System.out.println("KeyGlyphsSmoke passed");
    }

    private static void check(boolean condition, String message) {
        if (!condition) throw new AssertionError(message);
    }
}
