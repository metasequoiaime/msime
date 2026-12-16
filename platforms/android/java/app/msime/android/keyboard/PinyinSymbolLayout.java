package app.msime.android;

import java.util.Map;

/** 拼音 26 键的可选标点布局。首行沿用数字，H 和 J 分别是左、右双引号。 */
public final class PinyinSymbolLayout {
    public static final String PREFERENCE = "touch_pinyin_alternate_hints";
    private static final Map<String, String> SYMBOLS = Map.ofEntries(
        Map.entry("a", "~"), Map.entry("s", "!"), Map.entry("d", "@"),
        Map.entry("f", "#"), Map.entry("g", "%"), Map.entry("h", "“"),
        Map.entry("j", "”"), Map.entry("k", "*"), Map.entry("l", "?"),
        Map.entry("z", "("), Map.entry("x", ")"), Map.entry("c", "-"),
        Map.entry("v", "_"), Map.entry("b", ":"), Map.entry("n", ";"), Map.entry("m", "/"));

    private PinyinSymbolLayout() {}

    public static boolean active(boolean enabled, boolean english, int layout, int scheme, String localMode) {
        return enabled && !english && layout == KeyboardLayout.STANDARD_TOUCH_LAYOUT
            && (scheme == InputSchemeTraits.QUANPIN || scheme == InputSchemeTraits.SHUANGPIN)
            && "none".equals(localMode);
    }

    public static String input(String letter, boolean chinese, ChineseSymbolFaces.Marks marks) {
        String original = LetterHintTable.hint(letter);
        if (original == null) return null;
        String symbol = SYMBOLS.getOrDefault(TextPolicy.lowercase(letter), original);
        boolean opening = "“".equals(symbol);
        if (!opening && !"”".equals(symbol)) return symbol;
        ChineseSymbolFaces.Marks resolvedMarks = marks == null ? ChineseSymbolFaces.Marks.DEFAULT : marks;
        if (!chinese || resolvedMarks.preservesEnglish("\"")) return "\"";
        if (resolvedMarks.cornerQuotes()) return opening ? "『" : "』";
        return symbol;
    }

    /** 左右引号各有固定方向，V 键是下划线，不走中文破折号转换。 */
    public static boolean literal(String symbol) {
        return "_".equals(symbol) || "\"".equals(symbol) || "“".equals(symbol) || "”".equals(symbol)
            || "『".equals(symbol) || "』".equals(symbol);
    }

    public static String face(String letter, boolean chinese, ChineseSymbolFaces.Marks marks) {
        ChineseSymbolFaces.Marks resolvedMarks = marks == null ? ChineseSymbolFaces.Marks.DEFAULT : marks;
        String symbol = input(letter, chinese, resolvedMarks);
        return symbol == null || !chinese || literal(symbol) || !LetterHintTable.routesThroughEngine(symbol)
            ? symbol : ChineseSymbolFaces.face(symbol, true, resolvedMarks);
    }
}
