import app.msime.android.AppEdition;
import app.msime.android.ChineseSymbolFaces;
import app.msime.android.InputSchemeTraits;
import app.msime.android.KeyFaceLayout;
import app.msime.android.KeyFaceRole;
import app.msime.android.KeyFaceSlot;
import app.msime.android.KeyboardIconKey;
import app.msime.android.KeyboardLayout;
import app.msime.android.KeyboardMiniature;
import app.msime.android.KeyboardScheme;
import app.msime.android.NineKeyCompositionActionPolicy;
import app.msime.android.TouchKeyStyle;
import app.msime.android.home.KeyLayoutStylesPolicy;
import app.msime.android.home.KeyboardMiniatureFaces;
import app.msime.android.home.KeyboardMiniatureLayout;
import java.util.List;
import java.util.Map;

/** 键盘缩略图上每个键画什么（{@link KeyboardMiniatureFaces}）：空闲时的键面、角标和双拼提示，取键盘用的同一批函数。 */
public final class KeyboardMiniatureFacesSmoke {
    private static void check(boolean value, String message) {
        if (!value) throw new AssertionError(message);
    }

    private static final KeyboardMiniatureLayout.Metrics METRICS = new KeyboardMiniatureLayout.Metrics(2.75f, 1080, 0, 60, 70, 0, 0);

    private static List<KeyboardMiniature.Key> keys(KeyLayoutStylesPolicy.Kind kind, int touchLayout, TouchKeyStyle.Row style,
            Map<String, String> hints, boolean hintsShown, int engineScheme) {
        return keys(kind, touchLayout, style, hints, hintsShown, KeyboardScheme.QUANPIN, engineScheme, engineScheme, false);
    }

    private static List<KeyboardMiniature.Key> keys(KeyLayoutStylesPolicy.Kind kind, int touchLayout, TouchKeyStyle.Row style,
            Map<String, String> hints, boolean hintsShown, KeyboardScheme selected, int engineScheme, int shuangpinHintScheme,
            boolean alternatePinyinHints) {
        List<List<KeyLayoutStylesPolicy.Key>> rows = KeyLayoutStylesPolicy.keyboard(kind, style, false, false);
        KeyboardMiniatureLayout.Plan plan = KeyboardMiniatureLayout.plan(kind, false, false, rows, METRICS);
        KeyFaceLayout layout = new KeyFaceLayout(touchLayout, true, NineKeyCompositionActionPolicy.SEPARATE,
            alternatePinyinHints, true, ChineseSymbolFaces.Marks.DEFAULT, false, List.of(selected), List.of(), false,
            java.util.Map.of());
        KeyboardMiniatureFaces.Settings settings = new KeyboardMiniatureFaces.Settings(layout,
            KeyboardMiniatureFaces.idle(selected, engineScheme), style, true, true, ChineseSymbolFaces.Marks.DEFAULT,
            hints, hintsShown, shuangpinHintScheme, false);
        return KeyboardMiniatureFaces.keys(plan, false, settings);
    }

    private static KeyboardMiniature.Key find(List<KeyboardMiniature.Key> keys, KeyFaceRole role, String main) {
        for (KeyboardMiniature.Key key : keys)
            if (key.role() == role && (main == null || main.equals(key.face().mainText()))) return key;
        throw new AssertionError("no " + role + " " + main);
    }

    public static void main(String[] args) {
        List<KeyboardMiniature.Key> twentySix = keys(KeyLayoutStylesPolicy.Kind.TWENTY_SIX, KeyboardLayout.STANDARD_TOUCH_LAYOUT,
            TouchKeyStyle.Row.STANDARD, Map.of(), false, 0);
        // 字母角标与键盘相同（LetterHintTable，中文标点下）：Q 是 1，A 是 @。
        check(find(twentySix, KeyFaceRole.LETTERS, "Q").face().corner().equals("1"), "Q carries 1");
        check(find(twentySix, KeyFaceRole.LETTERS, "A").face().corner().equals("@"), "A carries @");
        check(find(twentySix, KeyFaceRole.LETTERS, "Q").fixedText()
            && find(twentySix, KeyFaceRole.LETTERS, "Q").slots().contains(KeyFaceSlot.BOTTOM), "Letters keep their hint slots");
        // 键面会变的键按规格的空闲状态画：⇧ 是图标，回车是 ↵ 加「换行」；它们的字不并进内容域。
        KeyboardMiniature.Key shift = null;
        for (KeyboardMiniature.Key key : twentySix)
            if (key.role() == KeyFaceRole.FUNCTIONS && key.face().icon() == KeyboardIconKey.Kind.SHIFT) shift = key;
        check(shift != null && !shift.fixedText(), "⇧ draws the shift icon from its spec");
        KeyboardMiniature.Key enter = find(twentySix, KeyFaceRole.RETURN, null);
        check(enter.face().icon() == KeyboardIconKey.Kind.RETURN && enter.face().corner().equals("换行") && !enter.fixedText(),
            "Return draws ↵ with 换行");
        KeyboardMiniature.Key delete = null;
        for (KeyboardMiniature.Key key : twentySix)
            if (key.role() == KeyFaceRole.FUNCTIONS && key.face().icon() == KeyboardIconKey.Kind.BACKSPACE) delete = key;
        check(delete != null && delete.fixedText(), "⌫ draws the backspace icon");
        check(find(twentySix, KeyFaceRole.BOTTOM_SPACE, null).space(), "Space draws its own face");
        check(!find(twentySix, KeyFaceRole.BOTTOM_LAYER, null).face().mainText().isEmpty(), "123 has its layer title");

        // 双拼提示只在双拼方案上、开关开着时画。
        List<KeyboardMiniature.Key> xiaohe = keys(KeyLayoutStylesPolicy.Kind.TWENTY_SIX, KeyboardLayout.STANDARD_TOUCH_LAYOUT,
            TouchKeyStyle.Row.STANDARD, Map.of("U", "sh / u"), true, 1);
        check(find(xiaohe, KeyFaceRole.LETTERS, "U").bottomHint().equals("sh / u"), "Shuangpin hint under U");
        check(find(twentySix, KeyFaceRole.LETTERS, "U").bottomHint().isEmpty(), "No hint on full pinyin");

        // 粤语双拼缩略图：底部仍画粤语双拼提示，但按真实引擎方案（CANTONESE）判断可选标点布局，不启用拼音可选标点布局。
        KeyboardMiniatureFaces.SchemeProfile cantonese = KeyboardMiniatureFaces.SchemeProfile.resolve(
            KeyboardScheme.CANTONESE_SHUANGPIN, AppEdition.FULL, "");
        check(cantonese.engineScheme() == InputSchemeTraits.CANTONESE, "粤语双拼保留真实引擎方案");
        check(cantonese.shuangpinHintScheme() == InputSchemeTraits.SHUANGPIN, "粤语双拼底部提示复用双拼方案");
        check(!cantonese.alternatePinyinHints(true, KeyboardLayout.STANDARD_TOUCH_LAYOUT),
            "粤语双拼缩略图不启用拼音可选标点布局");
        List<KeyboardMiniature.Key> cantoneseKeys = keys(KeyLayoutStylesPolicy.Kind.TWENTY_SIX,
            KeyboardLayout.STANDARD_TOUCH_LAYOUT, TouchKeyStyle.Row.STANDARD, Map.of("U", "gw / i"), true,
            KeyboardScheme.CANTONESE_SHUANGPIN, cantonese.engineScheme(), cantonese.shuangpinHintScheme(),
            cantonese.alternatePinyinHints(true, KeyboardLayout.STANDARD_TOUCH_LAYOUT));
        check(find(cantoneseKeys, KeyFaceRole.LETTERS, "A").face().corner().equals("@")
            && find(cantoneseKeys, KeyFaceRole.LETTERS, "S").face().corner().equals("#")
            && find(cantoneseKeys, KeyFaceRole.LETTERS, "D").face().corner().equals("¥"),
            "粤语双拼缩略图角标保持 @ # ¥，与真键盘一致");
        check(find(cantoneseKeys, KeyFaceRole.LETTERS, "U").bottomHint().equals("gw / i"),
            "粤语双拼缩略图保留底部双拼提示");

        // 普通话双拼缩略图开启可选标点布局时画 ~ ！ @。
        KeyboardMiniatureFaces.SchemeProfile xiaoheScheme = KeyboardMiniatureFaces.SchemeProfile.resolve(
            KeyboardScheme.XIAOHE, AppEdition.FULL, "");
        check(xiaoheScheme.alternatePinyinHints(true, KeyboardLayout.STANDARD_TOUCH_LAYOUT),
            "双拼缩略图启用拼音可选标点布局");
        List<KeyboardMiniature.Key> xiaoheAlt = keys(KeyLayoutStylesPolicy.Kind.TWENTY_SIX,
            KeyboardLayout.STANDARD_TOUCH_LAYOUT, TouchKeyStyle.Row.STANDARD, Map.of("U", "sh / u"), true,
            KeyboardScheme.XIAOHE, xiaoheScheme.engineScheme(), xiaoheScheme.shuangpinHintScheme(),
            xiaoheScheme.alternatePinyinHints(true, KeyboardLayout.STANDARD_TOUCH_LAYOUT));
        check(find(xiaoheAlt, KeyFaceRole.LETTERS, "A").face().corner().equals("~")
            && find(xiaoheAlt, KeyFaceRole.LETTERS, "S").face().corner().equals("！")
            && find(xiaoheAlt, KeyFaceRole.LETTERS, "D").face().corner().equals("@"),
            "双拼缩略图角标按可选标点布局绘制");

        // 九键：网格右上角 1–9，右列的 ！ 印 0。
        List<KeyboardMiniature.Key> nine = keys(KeyLayoutStylesPolicy.Kind.NINE, KeyboardLayout.QUANPIN_NINE_KEY_LAYOUT,
            TouchKeyStyle.Row.STANDARD, Map.of(), false, 0);
        int digit = 0;
        String zero = null;
        for (KeyboardMiniature.Key key : nine) {
            if (key.role() != KeyFaceRole.NINE_LETTERS) continue;
            if (key.cap() == app.msime.android.KeyboardKeyRole.KEY) check(key.face().corner().equals(String.valueOf(++digit)),
                "Nine-key grid digit " + digit);
            else zero = key.face().corner();
        }
        check(digit == 9 && "0".equals(zero), "Nine-key grid carries 1–9 and ！ carries 0");
        System.out.println("Android keyboard miniature faces passed");
    }
}
