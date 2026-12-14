import app.msime.android.EnglishLetterHoldPolicy;
import app.msime.android.LetterHintTable;
import app.msime.android.ChineseSymbolFaces;
import java.util.HashSet;
import java.util.Map;
import java.util.List;

public final class EnglishLetterHoldPolicySmoke {
    public static void main(String[] args) {
        String row = "qwertyuiop";
        String superDigits = "¹²³⁴⁵⁶⁷⁸⁹⁰";
        String subDigits = "₁₂₃₄₅₆₇₈₉₀";
        String financial = "壹贰叁肆伍陆柒捌玖零";
        for (int index = 0; index < row.length(); index++) {
            List<String> choices = EnglishLetterHoldPolicy.choices(row.substring(index, index + 1));
            check(choices.contains(String.valueOf(superDigits.charAt(index))), "首排数字上标");
            check(choices.contains(String.valueOf(subDigits.charAt(index))), "首排数字下标");
            check(choices.contains(String.valueOf(financial.charAt(index))), "首排财务数字");
        }
        for (char letter = 'a'; letter <= 'z'; letter++) {
            String lower = String.valueOf(letter);
            String upper = String.valueOf(Character.toUpperCase(letter));
            List<String> choices = EnglishLetterHoldPolicy.choices(lower);
            check(choices.get(0).equals(upper) && !choices.contains(lower), "大写置首且不重复短按小写");
            check(choices.equals(EnglishLetterHoldPolicy.choices(upper)), "Shift 不改变长按字符集合");
            check(new HashSet<>(choices).size() == choices.size(), "菜单不重复字符");
        }
        check(EnglishLetterHoldPolicy.choices("a").containsAll(List.of("ᵃ", "ₐ", "ā", "á", "ǎ", "à")),
            "a 的上下标与四声");
        check(EnglishLetterHoldPolicy.choices("v").containsAll(List.of("ᵛ", "ᵥ", "ü", "ǖ", "ǘ", "ǚ", "ǜ")),
            "v 提供 ü 与四声");
        check(EnglishLetterHoldPolicy.choices("e").containsAll(List.of("ê", "ē", "é", "ě", "è")), "e 的声调");
        check(EnglishLetterHoldPolicy.choices("n").containsAll(List.of("ń", "ň", "ǹ")), "n 的声调");
        for (String[] entry : new String[][] {{"w", "\u209d"}, {"y", "\u209e"}, {"z", "\u209f"}})
            check(EnglishLetterHoldPolicy.choices(entry[0]).contains(entry[1]),
                "Unicode 18 的 " + entry[0] + " 下标不能遗漏");
        check(EnglishLetterHoldPolicy.choices("b").equals(List.of("B", "!", "ᵇ")), "不伪造 b 的下标");
        check(EnglishLetterHoldPolicy.choices("q").equals(List.of("Q", "1", "¹", "₁", "壹")),
            "缺字的 q 不以普通字母或其他字形替代");
        check(EnglishLetterHoldPolicy.choices("o").contains(EnglishLetterHoldPolicy.PINYIN_KEYBOARD),
            "O 的既有拼音键盘入口保留");
        check(EnglishLetterHoldPolicy.choices("x").contains("_")
            && !EnglishLetterHoldPolicy.choices("x").contains("…"), "英文 X 长按只提供下划线角标");
        check(EnglishLetterHoldPolicy.choices("c").contains("`")
            && !EnglishLetterHoldPolicy.choices("c").contains("、"), "英文 C 长按只提供反引号角标");
        Map<String, String> custom = Map.of("a", "'", "q", "", "x", "💡", "o", "0", "b", "B");
        check("'".equals(LetterHintTable.hint("A", true, custom))
            && "@".equals(LetterHintTable.hint("A", false, custom)), "自定义只改变英文角标");
        check("💡".equals(LetterHintTable.face("X", true, false, true, ChineseSymbolFaces.Marks.DEFAULT, custom))
            && EnglishLetterHoldPolicy.choices("x", custom).contains("💡")
            && !EnglishLetterHoldPolicy.choices("x", custom).contains("_"), "角标和长按使用相同的非 BMP 字符");
        check(LetterHintTable.hint("Q", true, custom) == null
            && EnglishLetterHoldPolicy.choices("q", custom).equals(List.of("Q")), "留空不影响大写选项");
        check(EnglishLetterHoldPolicy.choices("O", custom).containsAll(
            List.of("0", "⁰", "₀", "零", EnglishLetterHoldPolicy.PINYIN_KEYBOARD)), "换数字时重算变体并保留切换动作");
        check(EnglishLetterHoldPolicy.choices("b", custom).equals(List.of("B", "ᵇ")), "角标与大写相同时去重");
        check("_".equals(LetterHintTable.hint("x", true, Map.of())), "清空自定义表恢复默认");
        check(EnglishLetterHoldPolicy.choices(null).isEmpty()
            && EnglishLetterHoldPolicy.choices("ab").isEmpty()
            && EnglishLetterHoldPolicy.choices("1").isEmpty(), "忽略无效输入");
    }

    private static void check(boolean condition, String message) {
        if (!condition) throw new AssertionError(message);
    }
}
