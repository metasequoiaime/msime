package app.msime.android;

import app.msime.android.candidate.EnglishSuggestionGlossPolicy;
import java.util.List;
import java.util.Map;

/** 独立英文模式建议把本地中文释义放在候选第二行，并保留音标与读屏展示。 */
public final class EnglishSuggestionGlossPolicySmoke {
    private static void check(boolean condition, String message) {
        if (!condition) throw new AssertionError(message);
    }

    public static void main(String[] args) {
        var rows = EnglishSuggestionGlossPolicy.rows(List.of("have", "home"));
        check(rows.size() == 2 && rows.get(0).text().equals("have") && rows.get(0).source() == 4
                && rows.get(1).text().equals("home") && rows.get(1).source() == 4, "保持建议顺序与英文词典来源编号");
        check(EnglishSuggestionGlossPolicy.annotation("有", "").equals("有"), "只显示释义");
        check(EnglishSuggestionGlossPolicy.annotation("家", "/hoʊm/").equals("家 · /hoʊm/"),
            "释义和音标共用第二行");
        check(EnglishSuggestionGlossPolicy.annotation("", "/hæv/").equals("/hæv/"), "只显示音标");
        check(EnglishSuggestionGlossPolicy.annotation("家", "\u00A0").equals("家"),
            "占位音标不重复显示");
        check(EnglishSuggestionGlossPolicy.accessibilityDescription(0, "home", "家", "/hoʊm/")
                .equals("英文建议 1：home，释义：家，音标：/hoʊm/"), "读屏包含释义与音标");
        check(EnglishSuggestionGlossPolicy.accessibilityDescription(1, "have", "", "")
                .equals("英文建议 2：have"), "无释义与音标时读屏不附加后缀");

        CandidateGlossLookup lookup = new CandidateGlossLookup((generation, requested, language) -> {
            check(generation == 0L && language == null, "负代次归零且查随包英文释义");
            return Map.of("have", "有");
        });
        check(EnglishSuggestionGlossPolicy.lookUp(lookup, -1L, List.of("have"), true, "/res", true)
                .equals(Map.of("have", "有")), "开启时查到中文释义");
        check(EnglishSuggestionGlossPolicy.lookUp(lookup, 1L, List.of("have"), false, "/res", true)
                .isEmpty(), "关闭开关不查释义");
        check(EnglishSuggestionGlossPolicy.lookUp(lookup, 1L, List.of("have"), true, "", true)
                .isEmpty(), "缺少资源目录时不查释义");
        CandidateGlossLookup failing = new CandidateGlossLookup((generation, requested, language) -> {
            throw new IllegalStateException("offline dictionary unavailable");
        });
        check(EnglishSuggestionGlossPolicy.lookUp(failing, 1L, List.of("have"), true, "/res", true)
                .isEmpty(), "词库失败时回退为空表不阻塞输入");
        System.out.println("EnglishSuggestionGlossPolicySmoke: passed");
    }
}
