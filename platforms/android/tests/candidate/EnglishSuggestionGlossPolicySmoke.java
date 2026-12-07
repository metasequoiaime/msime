package app.msime.android;

import app.msime.android.candidate.EnglishSuggestionGlossPolicy;
import java.util.List;

/** 独立英文模式建议把本地中文释义放在候选第二行，并保留音标展示。 */
public final class EnglishSuggestionGlossPolicySmoke {
    private static void check(boolean condition, String message) {
        if (!condition) throw new AssertionError(message);
    }

    public static void main(String[] args) {
        var rows = EnglishSuggestionGlossPolicy.rows(List.of("have", "home"));
        check(rows.size() == 2 && rows.get(0).text().equals("have")
                && rows.get(1).text().equals("home"), "保持建议顺序");
        check(EnglishSuggestionGlossPolicy.annotation("有", "").equals("有"), "只显示释义");
        check(EnglishSuggestionGlossPolicy.annotation("家", "/hoʊm/").equals("家 · /hoʊm/"),
            "释义和音标共用第二行");
        check(EnglishSuggestionGlossPolicy.annotation("", "/hæv/").equals("/hæv/"), "只显示音标");
        check(EnglishSuggestionGlossPolicy.annotation("家", "\u00A0").equals("家"),
            "占位音标不重复显示");
        System.out.println("EnglishSuggestionGlossPolicySmoke: passed");
    }
}
