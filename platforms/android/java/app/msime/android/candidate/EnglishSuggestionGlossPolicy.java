package app.msime.android.candidate;

import app.msime.android.CandidateGlossLookup;
import java.util.ArrayList;
import java.util.List;

/** 独立英文模式建议的本地中文释义展示规则。 */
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

    /** 中文释义与可选音标共用候选的第二行。 */
    public static String annotation(String gloss, String pronunciation) {
        String meaning = gloss == null ? "" : gloss;
        String reading = pronunciation == null ? "" : pronunciation;
        if (meaning.isEmpty()) return reading;
        if (reading.isEmpty() || "\u00A0".equals(reading)) return meaning;
        return meaning + " · " + reading;
    }
}
