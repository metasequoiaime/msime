package app.msime.android.candidate;

import app.msime.android.CandidateGlossLookup;
import java.util.ArrayList;
import java.util.List;
import java.util.Map;

/** 独立英文模式建议的本地中文释义查询与展示规则。 */
public final class EnglishSuggestionGlossPolicy {
    /** Engine 的英文词典候选来源编号。 */
    private static final int ENGLISH_DICTIONARY_SOURCE = 4;

    private EnglishSuggestionGlossPolicy() {}

    /** 把英文建议转换成候选释义查询使用的行，保持候选顺序。 */
    public static List<CandidateGlossLookup.Row> rows(List<String> suggestions) {
        ArrayList<CandidateGlossLookup.Row> rows = new ArrayList<>(suggestions.size());
        for (String suggestion : suggestions)
            rows.add(new CandidateGlossLookup.Row(suggestion, ENGLISH_DICTIONARY_SOURCE));
        return List.copyOf(rows);
    }

    /** 独立英文建议不经过 Engine 候选渲染，复用同一套 CandidateGlossLookup 查询英文→中文释义；未启用、无词库或查询失败时返回空表。 */
    public static Map<String, String> lookUp(CandidateGlossLookup lookup, long generation,
            List<String> suggestions, boolean enabled, String resources, boolean remembering) {
        if (!enabled || lookup == null || suggestions == null || suggestions.isEmpty()
                || resources == null || resources.isEmpty()) return Map.of();
        lookup.setRemembering(remembering);
        try {
            CandidateGlossLookup.Found found = lookup.lookUp(
                Math.max(0L, generation), rows(suggestions), List.of(), true);
            return found.english() == null ? Map.of() : found.english();
        } catch (Exception | LinkageError error) {
            return Map.of();
        }
    }

    /** 中文释义与可选音标共用候选的第二行。 */
    public static String annotation(String gloss, String pronunciation) {
        String meaning = gloss == null ? "" : gloss;
        String reading = pronunciation == null ? "" : pronunciation;
        if (meaning.isEmpty()) return reading;
        if (reading.isEmpty() || "\u00A0".equals(reading)) return meaning;
        return meaning + " · " + reading;
    }

    /** 英文建议按钮的读屏说明，与第二行展示的释义和音标保持一致。 */
    public static String accessibilityDescription(int slot, String text, String gloss, String reading) {
        String meaning = gloss == null ? "" : gloss;
        String phonetic = reading == null ? "" : reading;
        return "英文建议 " + (slot + 1) + "：" + text
            + (meaning.isEmpty() ? "" : "，释义：" + meaning)
            + (phonetic.isEmpty() ? "" : "，音标：" + phonetic);
    }
}
