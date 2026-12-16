import app.msime.android.AppEdition;
import app.msime.android.KeyboardScheme;
import java.nio.file.Files;
import java.nio.file.Path;
import java.util.Arrays;
import java.util.List;
import java.util.Set;

public final class KeyboardSchemeSmoke {
    static final AppEdition FULL = AppEdition.FULL;
    static final AppEdition PINYIN = AppEdition.of("pinyin", "quanpin,shuangpin", "quanpin", true);
    static final AppEdition WUBI = AppEdition.of("wubi", "wubi", "wubi", false);
    static final AppEdition ZHUYIN = AppEdition.of("zhuyin", "zhuyin", "zhuyin", false, false);
    static final AppEdition JAPANESE = AppEdition.of("japanese", "japanese", "japanese", false);
    static final AppEdition VIETNAMESE = AppEdition.of("vietnamese", "vietnamese", "vietnamese", false);
    static final AppEdition TIBETAN = AppEdition.of("tibetan", "tibetan", "tibetan", false);

    static void check(boolean condition) { if (!condition) throw new AssertionError(); }

    static void mapping(KeyboardScheme scheme, String currentLast, String currentProfile,
                        String expectedScheme, String expectedLast, String expectedProfile) {
        mapping(FULL, scheme, currentLast, currentProfile, expectedScheme, expectedLast, expectedProfile);
    }

    static void mapping(AppEdition edition, KeyboardScheme scheme, String currentLast, String currentProfile,
                        String expectedScheme, String expectedLast, String expectedProfile) {
        KeyboardScheme.PreferenceMapping value = scheme.mapping(currentLast, currentProfile, edition);
        check(value.scheme().equals(expectedScheme));
        check(value.lastChineseScheme().equals(expectedLast));
        check(value.shuangpinProfile().equals(expectedProfile));
        String expectedLayout = scheme == KeyboardScheme.HANDWRITING ? "handwriting"
            : scheme == KeyboardScheme.QUANPIN_NINE_KEY || scheme == KeyboardScheme.JAPANESE_NINE_KEY
                || scheme == KeyboardScheme.ZHUYIN_NINE_KEY || scheme == KeyboardScheme.CANTONESE_NINE_KEY ? "nine_key"
            : scheme == KeyboardScheme.QUANPIN_FOURTEEN_KEY ? "fourteen_key"
            : scheme == KeyboardScheme.QUANPIN_EIGHTEEN_KEY ? "eighteen_key"
            : scheme == KeyboardScheme.NINE_KEY_SHUANGPIN ? "nine_key_shuangpin" : "twenty_six_key";
        check(value.touchKeyboardLayout().equals(expectedLayout));
    }

    public static void main(String[] args) throws Exception {
        check(Arrays.stream(KeyboardScheme.values()).map(KeyboardScheme::title).toList().equals(List.of(
            "全拼 26 键", "全拼 9 键", "小鹤双拼", "自然码双拼", "微软双拼", "首道双拼", "86 五笔", "日语 9 键", "日语 26 键", "手写", "韩语 26 键",
            "粤拼 26 键", "大千注音", "越南语 26 键", "藏文 26 键", "笔画", "注音 9 键", "全拼 14 键", "九键双拼", "全拼 18 键",
            "粤语双拼", "智能 ABC 双拼", "搜狗双拼", "加加双拼", "紫光双拼", "国标双拼", "粤拼 9 键")));
        check(Arrays.stream(KeyboardScheme.values()).map(KeyboardScheme::preferenceId).toList().equals(List.of(
            "quanpin", "nine_key", "xiaohe", "ziranma", "microsoft", "shoudao", "wubi",
            "japanese_nine_key", "japanese", "handwriting", "korean",
            "cantonese", "zhuyin", "vietnamese", "tibetan", "stroke", "zhuyin_nine_key", "fourteen_key",
            "nine_key_shuangpin", "eighteen_key", "cantonese_shuangpin", "smart_abc", "sogou", "jiajia", "ziguang", "guobiao", "cantonese_nine_key")));
        check(Arrays.stream(KeyboardScheme.values()).map(value -> value.glyph() + value.badge()).toList().equals(
            List.of("拼26", "拼9", "鹤双", "自双", "微双", "S双", "五86", "あ9", "あ26", "写手", "한26",
            "粤26", "注大千", "越26", "藏26", "笔5", "注9", "拼14", "双9", "拼18", "粤双", "智双", "搜双", "加双", "紫双", "国双", "粤9")));
        // 五笔只有一个方案入口，标题与角标跟随 `wubi_profile`；缺省和未知值按 86 版，其它方案不受影响。
        check(KeyboardScheme.normalizedWubiProfile("wubi98").equals("wubi98"));
        check(KeyboardScheme.normalizedWubiProfile("wubi86").equals("wubi86"));
        check(KeyboardScheme.normalizedWubiProfile(null).equals("wubi86"));
        check(KeyboardScheme.normalizedWubiProfile("WUBI98").equals("wubi86"));
        check(KeyboardScheme.WUBI.title("wubi98").equals("98 五笔") && KeyboardScheme.WUBI.badge("wubi98").equals("98"));
        check(KeyboardScheme.WUBI.title("wubi86").equals("86 五笔") && KeyboardScheme.WUBI.badge("wubi86").equals("86"));
        check(KeyboardScheme.WUBI.title(null).equals("86 五笔") && KeyboardScheme.WUBI.badge("future").equals("86"));
        check(KeyboardScheme.WUBI.glyph().equals("五"));
        for (KeyboardScheme value : KeyboardScheme.values()) {
            if (value == KeyboardScheme.WUBI) continue;
            check(value.title("wubi98").equals(value.title()) && value.badge("wubi98").equals(value.badge()));
        }
        check(KeyboardScheme.fromPreferenceId("japanese_nine_key") == KeyboardScheme.JAPANESE_NINE_KEY);
        check(KeyboardScheme.fromPreferenceId("korean") == KeyboardScheme.KOREAN);
        check(KeyboardScheme.fromPreferenceId("future") == null);
        List<KeyboardScheme> visible = KeyboardScheme.enabledFromPreferenceIds(List.of(
            "thoughtful_reply", "future", "nine_key", "nine_key", "quanpin"), FULL);
        check(visible.equals(List.of(KeyboardScheme.QUANPIN, KeyboardScheme.QUANPIN_NINE_KEY)));
        // 高情商回复已不是输入方案，而是工具栏上的入口：旧偏好里存的 `thoughtful_reply` 与未知的未来方案一样被丢掉；只存了它的列表回落到全拼 26 键。
        check(KeyboardScheme.fromPreferenceId("thoughtful_reply") == null);
        check(Arrays.stream(KeyboardScheme.values()).noneMatch(value -> value.title().equals("高情商回复")));
        check(KeyboardScheme.enabledFromPreferenceIds(List.of("thoughtful_reply"), FULL).equals(List.of(KeyboardScheme.QUANPIN)));
        check(KeyboardScheme.enabledFromPreferenceIds(List.of(), FULL).equals(List.of(KeyboardScheme.QUANPIN)));
        check(KeyboardScheme.resolveEnabledSelection(KeyboardScheme.QUANPIN_NINE_KEY, null, visible, FULL)
            == KeyboardScheme.QUANPIN_NINE_KEY);
        // 旧偏好选中的 `thoughtful_reply` 按未知方案处理，落到第一个启用的方案，与共享偏好读旧文档时的回落一致。
        check(KeyboardScheme.resolveEnabledSelection(KeyboardScheme.QUANPIN_NINE_KEY, "thoughtful_reply", visible, FULL)
            == KeyboardScheme.QUANPIN);
        check(KeyboardScheme.resolveEnabledSelection(KeyboardScheme.QUANPIN_NINE_KEY, "handwriting", visible, FULL)
            == KeyboardScheme.QUANPIN);
        check(KeyboardScheme.mappingForRuntimeSelection(
            KeyboardScheme.JAPANESE, KeyboardScheme.QUANPIN_NINE_KEY, "japanese", "xiaohe", FULL)
            .touchKeyboardLayout().equals("nine_key"));
        check(KeyboardScheme.mappingForRuntimeSelection(
            KeyboardScheme.QUANPIN, KeyboardScheme.QUANPIN, "quanpin", "xiaohe", FULL) == null);
        // 运行期回退到其它入口时，自定义双拼表仍归用户所有，不能把方案名写成小鹤。
        check(KeyboardScheme.mappingForRuntimeSelection(
            KeyboardScheme.JAPANESE, KeyboardScheme.QUANPIN, "japanese", "custom", FULL)
            .shuangpinProfile().equals("custom"));
        for (String profile : List.of("custom", "smart_abc")) {
            check(KeyboardScheme.mappingForRuntimeSelection(
                KeyboardScheme.QUANPIN, KeyboardScheme.XIAOHE, "quanpin", profile, FULL)
                .shuangpinProfile().equals(profile));
            check(KeyboardScheme.QUANPIN.mapping("shuangpin", profile, FULL)
                .shuangpinProfile().equals(profile));
        }
        // 明确点选内置双拼入口时，才由该入口替换当前自定义方案。
        check(KeyboardScheme.ZIRANMA.mapping("shuangpin", "custom", FULL)
            .shuangpinProfile().equals("ziranma"));
        check(KeyboardScheme.fromPreferences("quanpin", "xiaohe", "handwriting", FULL) == KeyboardScheme.HANDWRITING);
        check(KeyboardScheme.fromPreferences("quanpin", "xiaohe", "nine_key", FULL) == KeyboardScheme.QUANPIN_NINE_KEY);
        // 全拼 14 键：偏好里的 `fourteen_key` 只由显式分支给出，不会静默落成 26 键；别的方案存着 `fourteen_key` 时仍是它们自己的入口。
        check(KeyboardScheme.fromPreferences("quanpin", "xiaohe", "fourteen_key", FULL) == KeyboardScheme.QUANPIN_FOURTEEN_KEY);
        check(KeyboardScheme.fromPreferences("shuangpin", "ziranma", "fourteen_key", FULL) == KeyboardScheme.ZIRANMA);
        check(KeyboardScheme.fromPreferences("wubi", "xiaohe", "fourteen_key", FULL) == KeyboardScheme.WUBI);
        check(KeyboardScheme.fromPreferences("japanese", "xiaohe", "fourteen_key", FULL) == KeyboardScheme.JAPANESE);
        check(KeyboardScheme.fromPreferences("zhuyin", "xiaohe", "fourteen_key", FULL) == KeyboardScheme.ZHUYIN);
        check(KeyboardScheme.fromPreferences("quanpin", "xiaohe", "twenty_six_key", FULL) == KeyboardScheme.QUANPIN);
        check(KeyboardScheme.fromPreferenceId("fourteen_key") == KeyboardScheme.QUANPIN_FOURTEEN_KEY);
        // 九键双拼同样只由显式分支给出：引擎方案是全拼，别的方案存着这个布局时仍是它们自己的入口；选它写的是全拼和 `nine_key_shuangpin`，26 键双拼的方案不动。
        check(KeyboardScheme.fromPreferences("quanpin", "xiaohe", "nine_key_shuangpin", FULL) == KeyboardScheme.NINE_KEY_SHUANGPIN);
        check(KeyboardScheme.fromPreferences("shuangpin", "ziranma", "nine_key_shuangpin", FULL) == KeyboardScheme.ZIRANMA);
        check(KeyboardScheme.fromPreferences("wubi", "xiaohe", "nine_key_shuangpin", FULL) == KeyboardScheme.WUBI);
        check(KeyboardScheme.fromPreferenceId("nine_key_shuangpin") == KeyboardScheme.NINE_KEY_SHUANGPIN);
        mapping(KeyboardScheme.NINE_KEY_SHUANGPIN, "wubi", "custom", "quanpin", "quanpin", "custom");
        check(KeyboardScheme.NINE_KEY_SHUANGPIN.shuangpinProfile() == null && !KeyboardScheme.NINE_KEY_SHUANGPIN.otherLanguage()
            && KeyboardScheme.NINE_KEY_SHUANGPIN.resourcePack() == null && KeyboardScheme.NINE_KEY_SHUANGPIN.optIn());
        check(KeyboardScheme.pickerSchemes(List.of(KeyboardScheme.XIAOHE, KeyboardScheme.NINE_KEY_SHUANGPIN),
            KeyboardScheme.NINE_KEY_SHUANGPIN, "xiaohe").equals(List.of(KeyboardScheme.XIAOHE, KeyboardScheme.NINE_KEY_SHUANGPIN)));
        mapping(KeyboardScheme.QUANPIN_FOURTEEN_KEY, "wubi", "microsoft", "quanpin", "quanpin", "microsoft");
        check(KeyboardScheme.QUANPIN_FOURTEEN_KEY.title().equals("全拼 14 键") && !KeyboardScheme.QUANPIN_FOURTEEN_KEY.otherLanguage()
            && KeyboardScheme.QUANPIN_FOURTEEN_KEY.resourcePack() == null && KeyboardScheme.QUANPIN_FOURTEEN_KEY.installed(null));
        check(KeyboardScheme.enabledFromPreferenceIds(List.of("fourteen_key", "nine_key", "quanpin"), FULL)
            .equals(List.of(KeyboardScheme.QUANPIN, KeyboardScheme.QUANPIN_NINE_KEY, KeyboardScheme.QUANPIN_FOURTEEN_KEY)));
        check(KeyboardScheme.fromPreferences("japanese", "xiaohe", "nine_key", FULL) == KeyboardScheme.JAPANESE_NINE_KEY);
        check(KeyboardScheme.fromPreferences("korean", "xiaohe", "twenty_six_key", FULL) == KeyboardScheme.KOREAN);
        // Korean has one layout; a stale nine-key value must not fall back to another scheme.
        check(KeyboardScheme.fromPreferences("korean", "xiaohe", "nine_key", FULL) == KeyboardScheme.KOREAN);
        check(KeyboardScheme.fromPreferences("shuangpin", "microsoft", "nine_key", FULL) == KeyboardScheme.MICROSOFT);
        check(KeyboardScheme.fromPreferences("shuangpin", "unknown", "twenty_six_key", FULL) == KeyboardScheme.XIAOHE);
        check(KeyboardScheme.fromPreferences("future", "xiaohe", "nine_key", FULL) == KeyboardScheme.QUANPIN);
        // 98 五笔仍是 `scheme = wubi`，解析回同一个方案；映射只写四个键，切到五笔时 `wubi_profile` 原样保留。
        check(KeyboardScheme.fromPreferences("wubi", "xiaohe", "twenty_six_key", FULL) == KeyboardScheme.WUBI);
        check(KeyboardScheme.fromPreferences("wubi", "xiaohe", "nine_key", FULL) == KeyboardScheme.WUBI);
        mapping(KeyboardScheme.QUANPIN, "wubi", "microsoft", "quanpin", "quanpin", "microsoft");
        mapping(KeyboardScheme.QUANPIN_NINE_KEY, "wubi", "microsoft", "quanpin", "quanpin", "microsoft");
        mapping(KeyboardScheme.XIAOHE, "quanpin", "shoudao", "shuangpin", "shuangpin", "xiaohe");
        mapping(KeyboardScheme.ZIRANMA, "quanpin", "xiaohe", "shuangpin", "shuangpin", "ziranma");
        mapping(KeyboardScheme.WUBI, "shuangpin", "ziranma", "wubi", "wubi", "ziranma");
        mapping(KeyboardScheme.JAPANESE, "wubi", "shoudao", "japanese", "wubi", "shoudao");
        mapping(KeyboardScheme.JAPANESE_NINE_KEY, "wubi", "shoudao", "japanese", "wubi", "shoudao");
        // Korean keeps the Chinese scheme to return to, as Japanese does, and is never one itself.
        mapping(KeyboardScheme.KOREAN, "wubi", "shoudao", "korean", "wubi", "shoudao");
        mapping(KeyboardScheme.KOREAN, "japanese", "xiaohe", "korean", "quanpin", "xiaohe");
        mapping(KeyboardScheme.KOREAN, "korean", "xiaohe", "korean", "quanpin", "xiaohe");
        mapping(KeyboardScheme.JAPANESE, "korean", "xiaohe", "japanese", "quanpin", "xiaohe");
        mapping(KeyboardScheme.HANDWRITING, "wubi", "microsoft", "quanpin", "quanpin", "microsoft");
        check(KeyboardScheme.enabledFromPreferenceIds(List.of("korean", "quanpin"), FULL)
            .equals(List.of(KeyboardScheme.QUANPIN, KeyboardScheme.KOREAN)));
        mapping(KeyboardScheme.JAPANESE, "invalid", "invalid", "japanese", "quanpin", "xiaohe");
        // Cantonese and Zhuyin are Chinese schemes and become the one to return to; Vietnamese keeps it, as Korean does.
        mapping(KeyboardScheme.CANTONESE, "wubi", "shoudao", "cantonese", "cantonese", "shoudao");
        mapping(KeyboardScheme.ZHUYIN, "wubi", "shoudao", "zhuyin", "zhuyin", "shoudao");
        // 注音 9 键是同一个 Engine 方案，只是触屏布局存 `nine_key`。
        mapping(KeyboardScheme.ZHUYIN_NINE_KEY, "wubi", "shoudao", "zhuyin", "zhuyin", "shoudao");
        mapping(KeyboardScheme.VIETNAMESE, "wubi", "shoudao", "vietnamese", "wubi", "shoudao");
        mapping(KeyboardScheme.VIETNAMESE, "zhuyin", "xiaohe", "vietnamese", "zhuyin", "xiaohe");
        // 藏文和越南语一样不是中文方案，保留要切回的中文方案；记着的不是中文方案时回到全拼。
        mapping(KeyboardScheme.TIBETAN, "wubi", "shoudao", "tibetan", "wubi", "shoudao");
        mapping(KeyboardScheme.TIBETAN, "cantonese", "xiaohe", "tibetan", "cantonese", "xiaohe");
        mapping(KeyboardScheme.TIBETAN, "tibetan", "xiaohe", "tibetan", "quanpin", "xiaohe");
        mapping(KeyboardScheme.KOREAN, "tibetan", "xiaohe", "korean", "quanpin", "xiaohe");
        mapping(KeyboardScheme.JAPANESE, "cantonese", "xiaohe", "japanese", "cantonese", "xiaohe");
        // Stroke is a Chinese scheme too: it becomes the one to return to, and a non-Chinese scheme keeps it.
        mapping(KeyboardScheme.STROKE, "wubi", "shoudao", "stroke", "stroke", "shoudao");
        mapping(KeyboardScheme.KOREAN, "stroke", "xiaohe", "korean", "stroke", "xiaohe");
        check(KeyboardScheme.fromPreferences("stroke", "xiaohe", "twenty_six_key", FULL) == KeyboardScheme.STROKE);
        check(KeyboardScheme.fromPreferences("stroke", "xiaohe", "nine_key", FULL) == KeyboardScheme.STROKE);
        check(KeyboardScheme.fromPreferenceId("stroke") == KeyboardScheme.STROKE);
        check(KeyboardScheme.fromPreferences("cantonese", "xiaohe", "twenty_six_key", FULL) == KeyboardScheme.CANTONESE);
        check(KeyboardScheme.fromPreferences("zhuyin", "xiaohe", "nine_key", FULL) == KeyboardScheme.ZHUYIN_NINE_KEY);
        check(KeyboardScheme.fromPreferences("zhuyin", "xiaohe", "twenty_six_key", FULL) == KeyboardScheme.ZHUYIN);
        // 注音没有手写面板，残留的手写取值仍是大千。
        check(KeyboardScheme.fromPreferences("zhuyin", "xiaohe", "handwriting", FULL) == KeyboardScheme.ZHUYIN);
        check(KeyboardScheme.fromPreferenceId("zhuyin_nine_key") == KeyboardScheme.ZHUYIN_NINE_KEY);
        check(KeyboardScheme.fromPreferences("vietnamese", "xiaohe", "twenty_six_key", FULL) == KeyboardScheme.VIETNAMESE);
        check(KeyboardScheme.fromPreferences("tibetan", "xiaohe", "twenty_six_key", FULL) == KeyboardScheme.TIBETAN);
        // 藏文只有 26 键，残留的九键或手写取值不会落到别的方案。
        check(KeyboardScheme.fromPreferences("tibetan", "xiaohe", "nine_key", FULL) == KeyboardScheme.TIBETAN);
        check(KeyboardScheme.fromPreferenceId("tibetan") == KeyboardScheme.TIBETAN);
        check(KeyboardScheme.fromPreferenceId("zhuyin") == KeyboardScheme.ZHUYIN);
        // 没有存储列表的文档出自默认值改成只有中文之前的版本，按那时的默认列表读（与共享的 TouchKeyboardScheme::LEGACY_DEFAULT_ENABLED 一致）：日语和韩语仍在，升级的用户键盘不变；新装只启用中文由 client-core 显式写进文档。存储了列表时按固定顺序打开它们。
        List<KeyboardScheme> defaults = KeyboardScheme.enabledFromPreferenceIds(null, FULL);
        check(defaults.equals(List.of(KeyboardScheme.QUANPIN, KeyboardScheme.QUANPIN_NINE_KEY, KeyboardScheme.XIAOHE,
            KeyboardScheme.ZIRANMA, KeyboardScheme.MICROSOFT, KeyboardScheme.SHOUDAO, KeyboardScheme.WUBI,
            KeyboardScheme.JAPANESE_NINE_KEY, KeyboardScheme.JAPANESE, KeyboardScheme.HANDWRITING,
            KeyboardScheme.KOREAN)));
        // 新装的文档由 client-core 写出只有中文方案的列表，读回来就是这些，不会补上日语和韩语。
        check(KeyboardScheme.enabledFromPreferenceIds(List.of("quanpin", "nine_key", "xiaohe", "ziranma", "microsoft",
            "shoudao", "wubi", "handwriting"), FULL).equals(List.of(KeyboardScheme.QUANPIN,
            KeyboardScheme.QUANPIN_NINE_KEY, KeyboardScheme.XIAOHE, KeyboardScheme.ZIRANMA, KeyboardScheme.MICROSOFT,
            KeyboardScheme.SHOUDAO, KeyboardScheme.WUBI, KeyboardScheme.HANDWRITING)));
        check(Arrays.stream(KeyboardScheme.values()).filter(KeyboardScheme::optIn).toList().equals(List.of(
            KeyboardScheme.CANTONESE, KeyboardScheme.ZHUYIN, KeyboardScheme.VIETNAMESE, KeyboardScheme.TIBETAN,
            KeyboardScheme.STROKE, KeyboardScheme.ZHUYIN_NINE_KEY, KeyboardScheme.QUANPIN_FOURTEEN_KEY,
            KeyboardScheme.NINE_KEY_SHUANGPIN, KeyboardScheme.QUANPIN_EIGHTEEN_KEY, KeyboardScheme.CANTONESE_SHUANGPIN,
            KeyboardScheme.SMART_ABC, KeyboardScheme.SOGOU, KeyboardScheme.JIAJIA, KeyboardScheme.ZIGUANG, KeyboardScheme.GUOBIAO,
            KeyboardScheme.CANTONESE_NINE_KEY)));
        check(KeyboardScheme.enabledFromPreferenceIds(List.of("zhuyin_nine_key", "zhuyin", "quanpin"), FULL)
            .equals(List.of(KeyboardScheme.QUANPIN, KeyboardScheme.ZHUYIN, KeyboardScheme.ZHUYIN_NINE_KEY)));
        check(KeyboardScheme.enabledFromPreferenceIds(List.of("stroke", "quanpin"), FULL).equals(List.of(
            KeyboardScheme.QUANPIN, KeyboardScheme.STROKE)));
        List<KeyboardScheme> languages = KeyboardScheme.enabledFromPreferenceIds(List.of(
            "tibetan", "vietnamese", "zhuyin", "cantonese", "quanpin"), FULL);
        check(languages.equals(List.of(KeyboardScheme.QUANPIN, KeyboardScheme.CANTONESE,
            KeyboardScheme.ZHUYIN, KeyboardScheme.VIETNAMESE, KeyboardScheme.TIBETAN)));
        mapping(KeyboardScheme.CANTONESE_NINE_KEY, "wubi", "shoudao", "cantonese", "cantonese", "shoudao");
        check(KeyboardScheme.fromPreferences("cantonese", "xiaohe", "nine_key", FULL) == KeyboardScheme.CANTONESE_NINE_KEY);
        check(KeyboardScheme.CANTONESE_NINE_KEY.languageDictionary().equals(KeyboardScheme.CANTONESE.languageDictionary()));
        check(KeyboardScheme.CANTONESE_NINE_KEY.resourcePack().equals(KeyboardScheme.CANTONESE.resourcePack()));
        // A scheme is offered only when its dictionary is in the recorded directory; Vietnamese needs none.
        check(KeyboardScheme.CANTONESE.languageDictionary().equals("msime-cantonese.db"));
        // 粤语双拼与粤拼共用 Engine 方案、26 键布局和词典；两者只靠 `selected` 区分，按方案和布局反查时落到粤拼。
        check(KeyboardScheme.CANTONESE_SHUANGPIN.languageDictionary().equals("msime-cantonese.db")
            && KeyboardScheme.CANTONESE_SHUANGPIN.resourcePack().equals("language-dictionaries")
            && !KeyboardScheme.CANTONESE_SHUANGPIN.installed(""));
        mapping(KeyboardScheme.CANTONESE_SHUANGPIN, "wubi", "shoudao", "cantonese", "cantonese", "shoudao");
        check(KeyboardScheme.fromPreferenceId("cantonese_shuangpin") == KeyboardScheme.CANTONESE_SHUANGPIN);
        check(KeyboardScheme.fromPreferences("cantonese", "xiaohe", "twenty_six_key", FULL) == KeyboardScheme.CANTONESE);
        check(KeyboardScheme.resolveEnabledSelection(KeyboardScheme.CANTONESE, "cantonese_shuangpin",
            List.of(KeyboardScheme.QUANPIN, KeyboardScheme.CANTONESE, KeyboardScheme.CANTONESE_SHUANGPIN), FULL)
            == KeyboardScheme.CANTONESE_SHUANGPIN);
        check(!KeyboardScheme.CANTONESE_SHUANGPIN.otherLanguage()
            && KeyboardScheme.CANTONESE_SHUANGPIN.language().equals("cantonese"));
        check(KeyboardScheme.ZHUYIN.languageDictionary().equals("msime-zhuyin.db"));
        check(KeyboardScheme.ZHUYIN_NINE_KEY.languageDictionary().equals("msime-zhuyin.db"));
        check(!KeyboardScheme.ZHUYIN_NINE_KEY.installed("") && !KeyboardScheme.ZHUYIN_NINE_KEY.installed(null));
        check(KeyboardScheme.STROKE.languageDictionary().equals("msime-stroke.db"));
        check(!KeyboardScheme.STROKE.installed("") && !KeyboardScheme.STROKE.installed(null));
        check(KeyboardScheme.installedOf(List.of(KeyboardScheme.STROKE), "", FULL).equals(List.of(KeyboardScheme.QUANPIN)));
        check(KeyboardScheme.VIETNAMESE.languageDictionary() == null && KeyboardScheme.QUANPIN.languageDictionary() == null);
        check(KeyboardScheme.VIETNAMESE.installed("") && KeyboardScheme.KOREAN.installed(null));
        // 藏文同样不需要词库，没有记录词库目录时也提供。
        check(KeyboardScheme.TIBETAN.languageDictionary() == null && KeyboardScheme.TIBETAN.installed(null));
        check(!KeyboardScheme.CANTONESE.installed("") && !KeyboardScheme.ZHUYIN.installed(null));
        check(KeyboardScheme.installedOf(languages, "", FULL).equals(List.of(
            KeyboardScheme.QUANPIN, KeyboardScheme.VIETNAMESE, KeyboardScheme.TIBETAN)));
        check(KeyboardScheme.installedOf(List.of(KeyboardScheme.ZHUYIN), "", FULL).equals(List.of(KeyboardScheme.QUANPIN)));
        Path directory = Files.createTempDirectory("msime-language-dictionaries");
        try {
            Files.write(directory.resolve("msime-zhuyin.db"), new byte[] {1});
            String recorded = directory.toAbsolutePath().toString();
            check(KeyboardScheme.ZHUYIN.installed(recorded) && KeyboardScheme.ZHUYIN_NINE_KEY.installed(recorded)
                && !KeyboardScheme.CANTONESE.installed(recorded)
                && !KeyboardScheme.STROKE.installed(recorded));
            check(!KeyboardScheme.ZHUYIN.installed("relative/" + directory.getFileName()));
            check(KeyboardScheme.installedOf(languages, recorded, FULL).equals(List.of(
                KeyboardScheme.QUANPIN, KeyboardScheme.ZHUYIN, KeyboardScheme.VIETNAMESE, KeyboardScheme.TIBETAN)));
            check(KeyboardScheme.resolveEnabledSelection(KeyboardScheme.QUANPIN, "cantonese",
                KeyboardScheme.installedOf(languages, recorded, FULL), FULL) == KeyboardScheme.QUANPIN);
            // msime-stroke.db alone makes Stroke available and nothing else.
            Files.write(directory.resolve("msime-stroke.db"), new byte[] {1});
            check(KeyboardScheme.STROKE.installed(recorded) && !KeyboardScheme.STROKE.installed("relative/stroke"));
            List<KeyboardScheme> withStroke = KeyboardScheme.enabledFromPreferenceIds(List.of(
                "stroke", "cantonese", "quanpin"), FULL);
            check(KeyboardScheme.installedOf(withStroke, recorded, FULL).equals(List.of(
                KeyboardScheme.QUANPIN, KeyboardScheme.STROKE)));
            check(KeyboardScheme.resolveEnabledSelection(KeyboardScheme.QUANPIN, "stroke",
                KeyboardScheme.installedOf(withStroke, recorded, FULL), FULL) == KeyboardScheme.STROKE);
        } finally {
            Files.deleteIfExists(directory.resolve("msime-stroke.db"));
            Files.deleteIfExists(directory.resolve("msime-zhuyin.db"));
            Files.deleteIfExists(directory);
        }
        resourcePacks();
        editions();
        System.out.println("Android keyboard schemes: eighteen labels, glyphs, wubi profile titles, opt-in defaults, installed dictionaries, host fallback and shared preference mappings and the per-edition narrowing passed");
    }

    /** 日语要日文词典资源包，五笔要五笔码表资源包，粤拼、注音和笔画要语言词库资源包；资源目录里还带着日文词典或五笔码表（日文版、五笔版、开发构建、尚未收编的旧安装）时对应的包算作已具备。 */
    static void resourcePacks() throws Exception {
        check(KeyboardScheme.JAPANESE.resourcePack().equals("japanese")
            && KeyboardScheme.JAPANESE_NINE_KEY.resourcePack().equals("japanese"));
        check(KeyboardScheme.WUBI.resourcePack().equals("wubi"));
        check(KeyboardScheme.CANTONESE.resourcePack().equals("language-dictionaries")
            && KeyboardScheme.ZHUYIN_NINE_KEY.resourcePack().equals("language-dictionaries")
            && KeyboardScheme.STROKE.resourcePack().equals("language-dictionaries"));
        check(KeyboardScheme.QUANPIN.resourcePack() == null && KeyboardScheme.KOREAN.resourcePack() == null
            && KeyboardScheme.VIETNAMESE.resourcePack() == null);
        // 没有资源包时日语不可用，韩语、越南语照旧可用。
        check(!KeyboardScheme.JAPANESE.installed(null, Set.of()) && !KeyboardScheme.JAPANESE.installed(""));
        check(KeyboardScheme.KOREAN.installed(null, Set.of()));
        check(KeyboardScheme.JAPANESE.installed(null, Set.of("japanese"))
            && !KeyboardScheme.CANTONESE.installed(null, Set.of("japanese")));
        check(KeyboardScheme.CANTONESE.installed("", Set.of("language-dictionaries"))
            && KeyboardScheme.STROKE.installed(null, Set.of("language-dictionaries")));
        check(KeyboardScheme.installedOf(List.of(KeyboardScheme.JAPANESE, KeyboardScheme.QUANPIN), "",
            Set.of(), FULL).equals(List.of(KeyboardScheme.QUANPIN)));
        check(KeyboardScheme.installedOf(List.of(KeyboardScheme.JAPANESE, KeyboardScheme.QUANPIN), "",
            Set.of("japanese"), FULL).equals(List.of(KeyboardScheme.JAPANESE, KeyboardScheme.QUANPIN)));
        // 瘦包没有五笔码表：五笔不进键盘的方案列表，装好 wubi 资源包后才进；86 和 98 是同一个入口，读同一张码表。
        check(!KeyboardScheme.WUBI.installed(null, Set.of()) && !KeyboardScheme.WUBI.installed(""));
        check(KeyboardScheme.WUBI.installed(null, Set.of("wubi"))
            && !KeyboardScheme.WUBI.installed(null, Set.of("japanese", "language-dictionaries")));
        check(KeyboardScheme.installedOf(List.of(KeyboardScheme.QUANPIN, KeyboardScheme.WUBI), "",
            Set.of(), FULL).equals(List.of(KeyboardScheme.QUANPIN)));
        check(KeyboardScheme.installedOf(List.of(KeyboardScheme.QUANPIN, KeyboardScheme.WUBI), "",
            Set.of("wubi"), FULL).equals(List.of(KeyboardScheme.QUANPIN, KeyboardScheme.WUBI)));
        check(KeyboardScheme.resolveEnabledSelection(KeyboardScheme.WUBI, "wubi",
            KeyboardScheme.installedOf(List.of(KeyboardScheme.QUANPIN, KeyboardScheme.WUBI), "", Set.of(), FULL),
            FULL) == KeyboardScheme.QUANPIN);
        // 词典装好不等于用户启用：中英键轮换只应在调用方传入的启用列表里找方案。
        check(KeyboardScheme.installedOf(List.of(KeyboardScheme.QUANPIN), "",
            Set.of("japanese"), FULL).equals(List.of(KeyboardScheme.QUANPIN)));

        check(KeyboardScheme.availablePacks(pack -> false, "").isEmpty());
        check(KeyboardScheme.availablePacks(pack -> true, null)
            .equals(Set.of("japanese", "language-dictionaries", "wubi")));
        Path resources = Files.createTempDirectory("msime-resources");
        try {
            String root = resources.toAbsolutePath().toString();
            check(KeyboardScheme.availablePacks(pack -> false, root).isEmpty());
            Files.write(resources.resolve("msime-japanese.dat"), new byte[] {1});
            check(KeyboardScheme.availablePacks(pack -> false, root).equals(Set.of("japanese")));
            check(KeyboardScheme.availablePacks(pack -> false, "relative/" + resources.getFileName()).isEmpty());
            Files.write(resources.resolve("msime-wubi.db"), new byte[] {1});
            check(KeyboardScheme.availablePacks(pack -> false, root).equals(Set.of("japanese", "wubi")));
            check(KeyboardScheme.availablePacks(pack -> false, "relative/" + resources.getFileName()).isEmpty());
        } finally {
            Files.deleteIfExists(resources.resolve("msime-wubi.db"));
            Files.deleteIfExists(resources.resolve("msime-japanese.dat"));
            Files.deleteIfExists(resources);
        }
        wubiTableWanted();
    }

    /** 只替在用五笔的人补下五笔码表：当前方案或要切回的中文方案是五笔、五笔仍在启用列表里、码表不在本机、本版本提供五笔；默认启用列表里有五笔不算，移除了五笔的也不算。 */
    static void wubiTableWanted() {
        List<String> withWubi = List.of("quanpin", "wubi");
        check(KeyboardScheme.wubiTableWanted("wubi", "wubi", withWubi, Set.of(), FULL));
        check(KeyboardScheme.wubiTableWanted("japanese", "wubi", List.of("quanpin", "wubi", "japanese"), Set.of(), FULL));
        check(KeyboardScheme.wubiTableWanted("wubi", null, withWubi, Set.of("japanese"), FULL));
        // 没存过列表时按默认启用列表算，full 的默认列表有五笔。
        check(KeyboardScheme.wubiTableWanted("wubi", "wubi", null, Set.of(), FULL));
        check(!KeyboardScheme.wubiTableWanted("quanpin", "quanpin", null, Set.of(), FULL));
        check(!KeyboardScheme.wubiTableWanted(null, null, withWubi, Set.of(), FULL));
        check(!KeyboardScheme.wubiTableWanted("wubi", "wubi", withWubi, Set.of("wubi"), FULL));
        // 在设置页移除了五笔：偏好里还留着五笔也不再补下。
        check(!KeyboardScheme.wubiTableWanted("wubi", "wubi", List.of("quanpin"), Set.of(), FULL));
        check(!KeyboardScheme.wubiTableWanted("japanese", "wubi", List.of("quanpin", "japanese"), Set.of(), FULL));
        check(!KeyboardScheme.wubiTableWanted("wubi", "wubi", withWubi, Set.of(), PINYIN));
        // 五笔版的码表随包，availablePacks 从资源目录认出它，不会请求下载。
        check(!KeyboardScheme.wubiTableWanted("wubi", "wubi", null, Set.of("wubi"), WUBI));
    }

    /** 五笔版和拼音版只列本版本的入口，回退也落在本版本里；手写在有中文方案的版本里都有，写进偏好的是本版本的默认方案。 */
    static void editions() {
        // JVM 冒烟测试里没有 Gradle 生成的 BuildConfig，读到的就是 full。
        check(AppEdition.current() == FULL && FULL.isFull() && FULL.defaultScheme().equals("quanpin"));
        check(!WUBI.isFull() && !WUBI.offersSchemeChoice() && PINYIN.offersSchemeChoice());
        check(FULL.temporaryJapanese() && PINYIN.temporaryJapanese() && !WUBI.temporaryJapanese());
        try {
            AppEdition.of("wubi", "wubi", "quanpin", false);
            throw new IllegalStateException("a default scheme outside the edition must be rejected");
        } catch (IllegalArgumentException expected) {
            // 默认方案不在本版本的方案里，声明不成立。
        }
        check(Arrays.stream(KeyboardScheme.values()).allMatch(value -> value.offeredBy(FULL)));
        check(Arrays.stream(KeyboardScheme.values()).filter(value -> value.offeredBy(WUBI)).toList().equals(
            List.of(KeyboardScheme.WUBI, KeyboardScheme.HANDWRITING)));
        check(Arrays.stream(KeyboardScheme.values()).filter(value -> value.offeredBy(PINYIN)).toList().equals(
            List.of(KeyboardScheme.QUANPIN, KeyboardScheme.QUANPIN_NINE_KEY, KeyboardScheme.XIAOHE,
                KeyboardScheme.ZIRANMA, KeyboardScheme.MICROSOFT, KeyboardScheme.SHOUDAO, KeyboardScheme.HANDWRITING,
                KeyboardScheme.QUANPIN_FOURTEEN_KEY, KeyboardScheme.NINE_KEY_SHUANGPIN,
                KeyboardScheme.QUANPIN_EIGHTEEN_KEY, KeyboardScheme.SMART_ABC, KeyboardScheme.SOGOU,
                KeyboardScheme.JIAJIA, KeyboardScheme.ZIGUANG, KeyboardScheme.GUOBIAO)));
        check(KeyboardScheme.fallback(FULL) == KeyboardScheme.QUANPIN);
        check(KeyboardScheme.fallback(PINYIN) == KeyboardScheme.QUANPIN);
        check(KeyboardScheme.fallback(WUBI) == KeyboardScheme.WUBI);
        // 五笔版没有存过列表时只有五笔和手写，全拼 9 键不在其中；存过的列表里本版本没有的入口一律丢掉。
        check(KeyboardScheme.enabledFromPreferenceIds(null, WUBI).equals(
            List.of(KeyboardScheme.WUBI, KeyboardScheme.HANDWRITING)));
        check(KeyboardScheme.enabledFromPreferenceIds(List.of("quanpin", "nine_key", "japanese"), WUBI)
            .equals(List.of(KeyboardScheme.WUBI)));
        check(KeyboardScheme.enabledFromPreferenceIds(List.of("nine_key", "handwriting"), WUBI)
            .equals(List.of(KeyboardScheme.HANDWRITING)));
        check(KeyboardScheme.enabledFromPreferenceIds(null, PINYIN).equals(List.of(KeyboardScheme.QUANPIN,
            KeyboardScheme.QUANPIN_NINE_KEY, KeyboardScheme.XIAOHE, KeyboardScheme.ZIRANMA,
            KeyboardScheme.MICROSOFT, KeyboardScheme.SHOUDAO, KeyboardScheme.HANDWRITING)));
        // 五笔版的码表随包，availablePacks 从资源目录认出五笔包。
        check(KeyboardScheme.installedOf(List.of(KeyboardScheme.values()), "", Set.of("wubi"), WUBI).equals(
            List.of(KeyboardScheme.WUBI, KeyboardScheme.HANDWRITING)));
        check(KeyboardScheme.installedOf(List.of(KeyboardScheme.QUANPIN_NINE_KEY), "", WUBI).equals(
            List.of(KeyboardScheme.WUBI)));
        check(KeyboardScheme.resolveEnabledSelection(KeyboardScheme.WUBI, "nine_key",
            List.of(KeyboardScheme.WUBI, KeyboardScheme.HANDWRITING), WUBI) == KeyboardScheme.WUBI);
        check(KeyboardScheme.resolveEnabledSelection(KeyboardScheme.WUBI, null, List.of(), WUBI)
            == KeyboardScheme.WUBI);
        // 偏好里是本版本没有的方案（例如从别处带来的全拼九键）时，与 host-api 一样回退到本版本的默认方案。
        check(KeyboardScheme.fromPreferences("quanpin", "xiaohe", "nine_key", WUBI) == KeyboardScheme.WUBI);
        // 14 键只给全拼：五笔版、日文版没有它，存着的 14 键回到本版本的方案。
        check(KeyboardScheme.fromPreferences("quanpin", "xiaohe", "fourteen_key", WUBI) == KeyboardScheme.WUBI);
        check(!KeyboardScheme.QUANPIN_FOURTEEN_KEY.offeredBy(WUBI) && !KeyboardScheme.QUANPIN_FOURTEEN_KEY.offeredBy(JAPANESE)
            && KeyboardScheme.QUANPIN_FOURTEEN_KEY.offeredBy(PINYIN));
        check(KeyboardScheme.fromPreferences("quanpin", "xiaohe", "twenty_six_key", WUBI) == KeyboardScheme.WUBI);
        check(KeyboardScheme.fromPreferences("future", "xiaohe", "twenty_six_key", WUBI) == KeyboardScheme.WUBI);
        check(KeyboardScheme.fromPreferences("wubi", "xiaohe", "twenty_six_key", PINYIN) == KeyboardScheme.QUANPIN);
        check(KeyboardScheme.fromPreferences("shuangpin", "ziranma", "twenty_six_key", PINYIN) == KeyboardScheme.ZIRANMA);
        // 手写：五笔版写进偏好的是 `wubi` 加手写布局，读回来仍是手写；全拼加手写布局在五笔版里不是本版本的方案。
        check(KeyboardScheme.HANDWRITING.engineScheme(WUBI).equals("wubi"));
        check(KeyboardScheme.HANDWRITING.engineScheme(FULL).equals("quanpin"));
        check(KeyboardScheme.HANDWRITING.engineScheme(PINYIN).equals("quanpin"));
        check(KeyboardScheme.WUBI.engineScheme(FULL).equals("wubi"));
        check(KeyboardScheme.fromPreferences("wubi", "xiaohe", "handwriting", WUBI) == KeyboardScheme.HANDWRITING);
        check(KeyboardScheme.fromPreferences("quanpin", "xiaohe", "handwriting", WUBI) == KeyboardScheme.WUBI);
        check(KeyboardScheme.fromPreferences("wubi", "xiaohe", "handwriting", FULL) == KeyboardScheme.WUBI);
        mapping(WUBI, KeyboardScheme.HANDWRITING, "wubi", "xiaohe", "wubi", "wubi", "xiaohe");
        mapping(WUBI, KeyboardScheme.HANDWRITING, "quanpin", "xiaohe", "wubi", "wubi", "xiaohe");
        mapping(WUBI, KeyboardScheme.WUBI, "quanpin", "xiaohe", "wubi", "wubi", "xiaohe");
        // 要切回的中文方案只取本版本有的：拼音版记着五笔时回到全拼。
        mapping(PINYIN, KeyboardScheme.HANDWRITING, "wubi", "microsoft", "quanpin", "quanpin", "microsoft");
        check(KeyboardScheme.mappingForRuntimeSelection(
            KeyboardScheme.WUBI, KeyboardScheme.HANDWRITING, "wubi", "xiaohe", WUBI).scheme().equals("wubi"));
        languageEditions();
        pickerSchemes();
    }

    /** 「输入方式」面板里双拼只留一种（#6450）：选中的双拼优先，其次是 `shuangpin_profile`，都不在列表里时取列表里第一种双拼；其余方案原样保留。 */
    static void pickerSchemes() {
        List<KeyboardScheme> all = List.of(KeyboardScheme.values());
        List<KeyboardScheme> withXiaohe = all.stream()
            .filter(value -> value.shuangpinProfile() == null || value == KeyboardScheme.XIAOHE).toList();
        // 没设置过（偏好缺省或值不认识）按小鹤，与 `mapping` 的规整相同；手写因此回到第一页的八格之内。
        check(KeyboardScheme.pickerSchemes(all, KeyboardScheme.QUANPIN, null).equals(withXiaohe));
        check(KeyboardScheme.pickerSchemes(all, KeyboardScheme.QUANPIN, "future").equals(withXiaohe));
        check(KeyboardScheme.pickerSchemes(all, KeyboardScheme.QUANPIN, "xiaohe").equals(withXiaohe));
        check(KeyboardScheme.pickerSchemes(all, KeyboardScheme.QUANPIN, null).indexOf(KeyboardScheme.HANDWRITING) < 7);
        // 设置的是哪一种就留哪一种，位置不变。
        check(KeyboardScheme.pickerSchemes(all, KeyboardScheme.WUBI, "microsoft").equals(all.stream()
            .filter(value -> value.shuangpinProfile() == null || value == KeyboardScheme.MICROSOFT).toList()));
        // 选中的双拼总留在面板里，哪怕偏好里记的是另一种。
        check(KeyboardScheme.pickerSchemes(all, KeyboardScheme.SHOUDAO, "ziranma").equals(all.stream()
            .filter(value -> value.shuangpinProfile() == null || value == KeyboardScheme.SHOUDAO).toList()));
        // 设置的那一种不在列表里时，留列表里第一种双拼，双拼不会从面板上消失。
        List<KeyboardScheme> partial = List.of(KeyboardScheme.QUANPIN, KeyboardScheme.ZIRANMA,
            KeyboardScheme.SHOUDAO, KeyboardScheme.HANDWRITING);
        check(KeyboardScheme.pickerSchemes(partial, KeyboardScheme.QUANPIN, "xiaohe").equals(
            List.of(KeyboardScheme.QUANPIN, KeyboardScheme.ZIRANMA, KeyboardScheme.HANDWRITING)));
        check(KeyboardScheme.pickerSchemes(partial, KeyboardScheme.XIAOHE, "xiaohe").equals(
            List.of(KeyboardScheme.QUANPIN, KeyboardScheme.ZIRANMA, KeyboardScheme.HANDWRITING)));
        // 没有双拼的列表原样返回。
        List<KeyboardScheme> none = List.of(KeyboardScheme.QUANPIN, KeyboardScheme.WUBI);
        check(KeyboardScheme.pickerSchemes(none, null, "microsoft").equals(none));
    }

    /** 日文、越南文和藏文版只有本版本方案的入口：手写识别器只认汉字，这三个版本没有手写；越南文和藏文在 full 里要用户自己打开，单独成为一个版本时没存过列表也启用。 */
    static void languageEditions() {
        for (AppEdition edition : List.of(JAPANESE, VIETNAMESE, TIBETAN)) {
            check(!edition.isFull() && !edition.offersSchemeChoice() && !edition.temporaryJapanese());
            check(!KeyboardScheme.HANDWRITING.offeredBy(edition));
        }
        check(KeyboardScheme.HANDWRITING.offeredBy(FULL) && KeyboardScheme.HANDWRITING.offeredBy(PINYIN)
            && KeyboardScheme.HANDWRITING.offeredBy(WUBI) && !KeyboardScheme.HANDWRITING.offeredBy(ZHUYIN));
        // 注音版提供大千注音和注音 9 键，不提供手写。
        check(!ZHUYIN.isFull() && !ZHUYIN.offersSchemeChoice() && !ZHUYIN.temporaryJapanese()
            && ZHUYIN.defaultScheme().equals("zhuyin"));
        check(Arrays.stream(KeyboardScheme.values()).filter(value -> value.offeredBy(ZHUYIN)).toList().equals(
            List.of(KeyboardScheme.ZHUYIN, KeyboardScheme.ZHUYIN_NINE_KEY)));
        check(KeyboardScheme.fallback(ZHUYIN) == KeyboardScheme.ZHUYIN);
        check(KeyboardScheme.enabledFromPreferenceIds(null, ZHUYIN).equals(
            List.of(KeyboardScheme.ZHUYIN, KeyboardScheme.ZHUYIN_NINE_KEY)));
        check(KeyboardScheme.resolveEnabledSelection(null, "quanpin",
            List.of(KeyboardScheme.HANDWRITING, KeyboardScheme.ZHUYIN, KeyboardScheme.ZHUYIN_NINE_KEY), ZHUYIN)
            == KeyboardScheme.ZHUYIN);
        check(KeyboardScheme.resolveEnabledSelection(null, "quanpin",
            List.of(KeyboardScheme.ZHUYIN_NINE_KEY), ZHUYIN)
            == KeyboardScheme.ZHUYIN_NINE_KEY);
        check(KeyboardScheme.fromPreferences("zhuyin", "xiaohe", "handwriting", ZHUYIN) == KeyboardScheme.ZHUYIN);
        check(KeyboardScheme.fromPreferences("zhuyin", "xiaohe", "nine_key", ZHUYIN) == KeyboardScheme.ZHUYIN_NINE_KEY);
        check(KeyboardScheme.fromPreferences("quanpin", "xiaohe", "twenty_six_key", ZHUYIN) == KeyboardScheme.ZHUYIN);
        mapping(ZHUYIN, KeyboardScheme.ZHUYIN, "quanpin", "xiaohe", "zhuyin", "zhuyin", "xiaohe");
        check(Arrays.stream(KeyboardScheme.values()).filter(value -> value.offeredBy(JAPANESE)).toList().equals(
            List.of(KeyboardScheme.JAPANESE_NINE_KEY, KeyboardScheme.JAPANESE)));
        check(Arrays.stream(KeyboardScheme.values()).filter(value -> value.offeredBy(VIETNAMESE)).toList().equals(
            List.of(KeyboardScheme.VIETNAMESE)));
        check(Arrays.stream(KeyboardScheme.values()).filter(value -> value.offeredBy(TIBETAN)).toList().equals(
            List.of(KeyboardScheme.TIBETAN)));
        check(KeyboardScheme.fallback(JAPANESE) == KeyboardScheme.JAPANESE);
        check(KeyboardScheme.fallback(VIETNAMESE) == KeyboardScheme.VIETNAMESE);
        check(KeyboardScheme.fallback(TIBETAN) == KeyboardScheme.TIBETAN);
        check(KeyboardScheme.enabledFromPreferenceIds(null, JAPANESE).equals(
            List.of(KeyboardScheme.JAPANESE_NINE_KEY, KeyboardScheme.JAPANESE)));
        check(KeyboardScheme.enabledFromPreferenceIds(null, VIETNAMESE).equals(List.of(KeyboardScheme.VIETNAMESE)));
        check(KeyboardScheme.enabledFromPreferenceIds(null, TIBETAN).equals(List.of(KeyboardScheme.TIBETAN)));
        // 存过的列表（例如 full 那边同步来的）里的手写和别的方案一律丢掉，一个都不剩时回到本版本的方案。
        check(KeyboardScheme.enabledFromPreferenceIds(List.of("handwriting", "quanpin"), VIETNAMESE)
            .equals(List.of(KeyboardScheme.VIETNAMESE)));
        check(KeyboardScheme.installedOf(List.of(KeyboardScheme.values()), "", TIBETAN).equals(
            List.of(KeyboardScheme.TIBETAN)));
        // 偏好里是手写布局或别的方案时，与 host-api 一样回到本版本的方案。
        check(KeyboardScheme.fromPreferences("japanese", "xiaohe", "handwriting", JAPANESE) == KeyboardScheme.JAPANESE);
        check(KeyboardScheme.fromPreferences("japanese", "xiaohe", "nine_key", JAPANESE) == KeyboardScheme.JAPANESE_NINE_KEY);
        check(KeyboardScheme.fromPreferences("quanpin", "xiaohe", "handwriting", VIETNAMESE) == KeyboardScheme.VIETNAMESE);
        check(KeyboardScheme.fromPreferences("quanpin", "xiaohe", "twenty_six_key", TIBETAN) == KeyboardScheme.TIBETAN);
        check(KeyboardScheme.resolveEnabledSelection(KeyboardScheme.VIETNAMESE, "handwriting",
            List.of(KeyboardScheme.VIETNAMESE), VIETNAMESE) == KeyboardScheme.VIETNAMESE);
        // 本版本没有中文方案，要切回的中文方案仍按引入版本之前的规则落到全拼，host-api 不会跑它（本版本不提供）。
        mapping(VIETNAMESE, KeyboardScheme.VIETNAMESE, "quanpin", "xiaohe", "vietnamese", "quanpin", "xiaohe");
        mapping(JAPANESE, KeyboardScheme.JAPANESE_NINE_KEY, "wubi", "xiaohe", "japanese", "quanpin", "xiaohe");
        handwritingReturn();
    }

    /** 功能面板「手写」磁贴再点一次时回到的入口（#9703）：回到进入手写前的那个，而不是启用列表里的第一个。 */
    static void handwritingReturn() {
        List<KeyboardScheme> enabled = List.of(KeyboardScheme.QUANPIN, KeyboardScheme.QUANPIN_NINE_KEY,
            KeyboardScheme.XIAOHE, KeyboardScheme.ZIRANMA, KeyboardScheme.HANDWRITING);
        // 报告者的设置：启用列表以全拼 26 键打头，从全拼 9 键、小鹤双拼进入手写，离开时回到它们自己。
        check(KeyboardScheme.handwritingReturn(KeyboardScheme.QUANPIN_NINE_KEY, enabled, FULL)
            == KeyboardScheme.QUANPIN_NINE_KEY);
        check(KeyboardScheme.handwritingReturn(KeyboardScheme.XIAOHE, enabled, FULL) == KeyboardScheme.XIAOHE);
        check(KeyboardScheme.handwritingReturn(KeyboardScheme.QUANPIN, enabled, FULL) == KeyboardScheme.QUANPIN);
        // 不知道进入前的入口（经方案选择进的手写）时，取启用列表里第一个不是手写的入口。
        check(KeyboardScheme.handwritingReturn(null, enabled, FULL) == KeyboardScheme.QUANPIN);
        check(KeyboardScheme.handwritingReturn(null,
            List.of(KeyboardScheme.HANDWRITING, KeyboardScheme.WUBI), FULL) == KeyboardScheme.WUBI);
        // 进入手写后在设置里移除了原来的入口：不回到一个已关闭的入口。
        check(KeyboardScheme.handwritingReturn(KeyboardScheme.JAPANESE, enabled, FULL) == KeyboardScheme.QUANPIN);
        // 记着的就是手写本身不算数；启用列表只剩手写时退回本版本的入口。
        check(KeyboardScheme.handwritingReturn(KeyboardScheme.HANDWRITING, enabled, FULL) == KeyboardScheme.QUANPIN);
        check(KeyboardScheme.handwritingReturn(null, List.of(KeyboardScheme.HANDWRITING), FULL)
            == KeyboardScheme.QUANPIN);
        check(KeyboardScheme.handwritingReturn(null, List.of(KeyboardScheme.HANDWRITING), WUBI)
            == KeyboardScheme.WUBI);
    }
}
