import app.msime.android.ChineseSymbolFaces;
import app.msime.android.InputSchemeTraits;
import app.msime.android.KeyboardLayout;
import app.msime.android.LetterHintTable;
import app.msime.android.PinyinSymbolLayout;

public final class PinyinSymbolLayoutSmoke {
    public static void main(String[] args) {
        int standard = KeyboardLayout.STANDARD_TOUCH_LAYOUT;
        for (int scheme : new int[] {InputSchemeTraits.QUANPIN, InputSchemeTraits.SHUANGPIN}) {
            check(PinyinSymbolLayout.active(true, false, standard, scheme, "none"), "拼音 26 键可选");
            check(!PinyinSymbolLayout.active(false, false, standard, scheme, "none"), "原布局仍为默认");
            check(!PinyinSymbolLayout.active(true, true, standard, scheme, "none"), "英文不变");
            check(!PinyinSymbolLayout.active(true, false, standard, scheme, "unicode"), "工具模式不变");
            check(!PinyinSymbolLayout.active(true, false, KeyboardLayout.QUANPIN_NINE_KEY_LAYOUT, scheme, "none"),
                "九键不变");
        }
        check(!PinyinSymbolLayout.active(true, false, standard, InputSchemeTraits.WUBI, "none"), "五笔不变");
        check(!PinyinSymbolLayout.active(true, false, standard, InputSchemeTraits.CANTONESE, "none"), "粤拼不变");
        String letters = "qwertyuiopasdfghjklzxcvbnm";
        String chinese = "1234567890~！@#%“”*？（）-_：；/";
        String ascii = "1234567890~!@#%\"\"*?()-_:;/";
        ChineseSymbolFaces.Marks marks = ChineseSymbolFaces.Marks.DEFAULT;
        for (int i = 0; i < letters.length(); i++) {
            String letter = letters.substring(i, i + 1);
            check(chinese.substring(i, i + 1).equals(PinyinSymbolLayout.face(letter, true, marks)), "中文键面 " + letter);
            check(ascii.substring(i, i + 1).equals(PinyinSymbolLayout.input(letter, false, marks)), "半角提交 " + letter);
            check(ascii.substring(i, i + 1).equals(PinyinSymbolLayout.face(letter.toUpperCase(java.util.Locale.ROOT),
                false, marks)), "大写半角键面 " + letter);
            String input = PinyinSymbolLayout.input(letter, true, marks);
            if (!PinyinSymbolLayout.literal(input) && LetterHintTable.routesThroughEngine(input))
                check(ChineseSymbolFaces.face(input, true, marks).equals(chinese.substring(i, i + 1)), "走引擎 " + letter);
            else check(input.equals(chinese.substring(i, i + 1)), "直接提交 " + letter);
        }
        ChineseSymbolFaces.Marks corner = ChineseSymbolFaces.Marks.of("corner", "solid");
        check("『".equals(PinyinSymbolLayout.input("h", true, corner))
            && "』".equals(PinyinSymbolLayout.input("J", true, corner)), "直角引号保留左右方向");
        ChineseSymbolFaces.Marks preserved = ChineseSymbolFaces.Marks.of("corner", "solid", true, false, "\"!");
        check("\"".equals(PinyinSymbolLayout.input("J", true, preserved))
            && "!".equals(PinyinSymbolLayout.face("S", true, preserved)), "指定保留英文的符号不转换");
        check("“".equals(PinyinSymbolLayout.input("h", true, null))
            && "”".equals(PinyinSymbolLayout.input("j", true, null))
            && "“".equals(PinyinSymbolLayout.face("h", true, null))
            && "！".equals(PinyinSymbolLayout.face("s", true, null))
            && "\"".equals(PinyinSymbolLayout.input("h", false, null)), "marks 为 null 时回落到默认标点样式");
        check(PinyinSymbolLayout.face(";", true, marks) == null, "微软双拼分号没有角标");
    }

    private static void check(boolean condition, String message) {
        if (!condition) throw new AssertionError(message);
    }
}
