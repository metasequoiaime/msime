package app.msime.android;

import java.util.ArrayList;
import java.util.Arrays;
import java.util.LinkedHashSet;
import java.util.List;
import java.util.Set;

/** Shared-Engine keyboard schemes currently exposed by the Android host. */
public enum KeyboardScheme {
    QUANPIN("quanpin", "quanpin", null, "twenty_six_key", "全拼 26 键", "拼", "26"),
    QUANPIN_NINE_KEY("nine_key", "quanpin", null, "nine_key", "全拼 9 键", "拼", "9"),
    XIAOHE("xiaohe", "shuangpin", "xiaohe", "twenty_six_key", "小鹤双拼", "鹤", "双"),
    ZIRANMA("ziranma", "shuangpin", "ziranma", "twenty_six_key", "自然码双拼", "自", "双"),
    MICROSOFT("microsoft", "shuangpin", "microsoft", "twenty_six_key", "微软双拼", "微", "双"),
    SHOUDAO("shoudao", "shuangpin", "shoudao", "twenty_six_key", "首道双拼", "S", "双"),
    WUBI("wubi", "wubi", null, "twenty_six_key", "86 五笔", "五", "86"),
    JAPANESE_NINE_KEY("japanese_nine_key", "japanese", null, "nine_key", "日语 9 键", "あ", "9"),
    JAPANESE("japanese", "japanese", null, "twenty_six_key", "日语 26 键", "あ", "26"),
    HANDWRITING("handwriting", "quanpin", null, "handwriting", "手写", "写", "手"),
    KOREAN("korean", "korean", null, "twenty_six_key", "韩语 26 键", "한", "26"),
    CANTONESE("cantonese", "cantonese", null, "twenty_six_key", "粤拼 26 键", "粤", "26"),
    ZHUYIN("zhuyin", "zhuyin", null, "twenty_six_key", "大千注音", "注", "大千"),
    VIETNAMESE("vietnamese", "vietnamese", null, "twenty_six_key", "越南语 26 键", "越", "26"),
    TIBETAN("tibetan", "tibetan", null, "twenty_six_key", "藏文 26 键", "藏", "26"),
    // 笔画方案自己画五笔画键盘，偏好里的 26 键/9 键都显示它；与注音一样存 `twenty_six_key`，由宿主按方案号换面。
    STROKE("stroke", "stroke", null, "twenty_six_key", "笔画", "笔", "5"),
    // 注音 9 键与大千注音是同一个 Engine 方案，只是触屏布局存 `nine_key`；追加在末尾，与共享 `TouchKeyboardScheme::ALL` 的顺序一致。
    ZHUYIN_NINE_KEY("zhuyin_nine_key", "zhuyin", null, "nine_key", "注音 9 键", "注", "9"),
    // 全拼 14 键：QWERTY 上相邻两个字母合成一个键，引擎按组码网格解码。追加在末尾，与共享 `TouchKeyboardScheme::ALL` 的顺序一致；默认不启用（{@link #optIn}）。
    QUANPIN_FOURTEEN_KEY("fourteen_key", "quanpin", null, "fourteen_key", "全拼 14 键", "拼", "14"),
    // 九键双拼（#6572）：九宫格上每个音节两位数字，声母一位、韵母一位，用哪张表由偏好 `nine_key_shuangpin_profile` 选；引擎方案是全拼，解码复用九宫格。追加在末尾，与共享 `TouchKeyboardScheme::ALL` 的顺序一致；默认不启用（{@link #optIn}）。
    NINE_KEY_SHUANGPIN("nine_key_shuangpin", "quanpin", null, "nine_key_shuangpin", "九键双拼", "双", "9"),
    // 全拼十八键使用共享引擎的多义组码；追加入口，保留已有方案顺序和默认启用列表。
    QUANPIN_EIGHTEEN_KEY("eighteen_key", "quanpin", null, "eighteen_key", "全拼 18 键", "拼", "18"),
    // 粤语双拼（#10523）：与粤拼共用 Engine 方案和词典，只靠 `touch_keyboard_schemes.selected` 让会话从第一键起按两键码解释。追加在末尾，与共享 `TouchKeyboardScheme::ALL` 的顺序一致；默认不启用（{@link #optIn}）。
    CANTONESE_SHUANGPIN("cantonese_shuangpin", "cantonese", null, "twenty_six_key", "粤语双拼", "粤", "双"),
    SMART_ABC("smart_abc", "shuangpin", "smart_abc", "twenty_six_key", "智能 ABC 双拼", "智", "双"),
    SOGOU("sogou", "shuangpin", "sogou", "twenty_six_key", "搜狗双拼", "搜", "双"),
    JIAJIA("jiajia", "shuangpin", "jiajia", "twenty_six_key", "加加双拼", "加", "双"),
    ZIGUANG("ziguang", "shuangpin", "ziguang", "twenty_six_key", "紫光双拼", "紫", "双"),
    GUOBIAO("guobiao", "shuangpin", "guobiao", "twenty_six_key", "国标双拼", "国", "双"),
    CANTONESE_NINE_KEY("cantonese_nine_key", "cantonese", null, "nine_key", "粤拼 9 键", "粤", "9");

    /** Complete preference values needed for one compare-and-swap update. */
    public record PreferenceMapping(
        String scheme, String lastChineseScheme, String shuangpinProfile,
        String touchKeyboardLayout) {}

    private final String preferenceId;
    private final String engineScheme;
    private final String shuangpinProfile;
    private final String touchKeyboardLayout;
    private final String title;
    private final String glyph;
    private final String badge;

    KeyboardScheme(String preferenceId, String engineScheme, String shuangpinProfile,
                   String touchKeyboardLayout, String title, String glyph, String badge) {
        this.preferenceId = preferenceId;
        this.engineScheme = engineScheme;
        this.shuangpinProfile = shuangpinProfile;
        this.touchKeyboardLayout = touchKeyboardLayout;
        this.title = title;
        this.glyph = glyph;
        this.badge = badge;
    }

    public String preferenceId() { return preferenceId; }

    /**
     * 选中这个入口时写进偏好 `scheme` 的 Engine 方案。
     *
     * <p>手写写的是本版本的默认方案（full 和拼音版是全拼，五笔版是五笔）：手写识别由平台识别器完成，不经过 Engine 的方案，手写面板背后的 Engine 只需要跑一个本版本提供的方案，否则 host-api 会把它当作本版本不含的方案回退，偏好里记的和 Engine 跑的就对不上了。
     */
    public String engineScheme(AppEdition edition) {
        return this == HANDWRITING ? edition.defaultScheme() : engineScheme;
    }

    /** 本版本的键盘是否提供这个入口：入口背后的方案在本版本里时提供。手写能力由版本表的 `features.handwriting` 决定，与 client-core 的 `Edition::offers_touch_scheme` 一致。 */
    public boolean offeredBy(AppEdition edition) {
        if (this != HANDWRITING) return edition.offers(engineScheme);
        if (!edition.handwriting()) return false;
        for (KeyboardScheme candidate : values()) {
            if (candidate != HANDWRITING && isChineseScheme(candidate.engineScheme)
                    && edition.offers(candidate.engineScheme)) return true;
        }
        return false;
    }

    /** 偏好里的方案本版本没有、或一个入口都没剩下时退回的入口：本版本提供全拼时是全拼 26 键（与引入版本之前相同），否则是本版本默认方案的 26 键入口（五笔版是五笔）。 */
    public static KeyboardScheme fallback(AppEdition edition) {
        if (QUANPIN.offeredBy(edition)) return QUANPIN;
        for (KeyboardScheme candidate : values()) {
            if (candidate != HANDWRITING && candidate.offeredBy(edition)
                    && candidate.engineScheme.equals(edition.defaultScheme())
                    && "twenty_six_key".equals(candidate.touchKeyboardLayout)) return candidate;
        }
        for (KeyboardScheme candidate : values()) {
            if (candidate != HANDWRITING && candidate.offeredBy(edition)) return candidate;
        }
        return HANDWRITING;
    }

    /**
     * 功能面板「手写」磁贴离开手写时回到的入口（#9703）：`before`（经磁贴进入手写前的入口）还在启用列表 `enabled` 里就回到它；不知道它（键盘是从方案选择进的手写）或它已被移除时，取 `enabled` 里第一个不是手写的入口，再没有就是 {@link #fallback}。与 iOS `InputSchemePreference.handwritingReturn`、鸿蒙 `KeyboardScheme.handwritingReturn` 一致。
     */
    public static KeyboardScheme handwritingReturn(
            KeyboardScheme before, List<KeyboardScheme> enabled, AppEdition edition) {
        if (before != null && before != HANDWRITING && enabled.contains(before)) return before;
        for (KeyboardScheme candidate : enabled) {
            if (candidate != HANDWRITING) return candidate;
        }
        return fallback(edition);
    }
    public String shuangpinProfile() { return shuangpinProfile; }
    public String touchKeyboardLayout() { return touchKeyboardLayout; }
    public String title() { return title; }
    public String glyph() { return glyph; }
    public String badge() { return badge; }

    /** 偏好 `wubi_profile` 的两个取值；方案仍是 `wubi`，版本是它旁边的独立字段，与 `shuangpin_profile` 之于 `shuangpin` 一样。 */
    public static final String WUBI_86 = "wubi86";
    public static final String WUBI_98 = "wubi98";

    /** 只认 `wubi98`，其它（缺省、未知值）一律按 86 版，与共享 `Preferences` 的缺省一致。 */
    public static String normalizedWubiProfile(String value) {
        return WUBI_98.equals(value) ? WUBI_98 : WUBI_86;
    }

    /** 方案名：五笔只有一个方案入口，标题跟随 `wubi_profile` 显示「86 五笔」或「98 五笔」；其它方案与 `title()` 相同。 */
    public String title(String wubiProfile) {
        if (this == WUBI && WUBI_98.equals(normalizedWubiProfile(wubiProfile))) return "98 五笔";
        return title;
    }

    /** 角标：五笔跟随 `wubi_profile` 显示「86」或「98」；其它方案与 `badge()` 相同。 */
    public String badge(String wubiProfile) {
        if (this == WUBI && WUBI_98.equals(normalizedWubiProfile(wubiProfile))) return "98";
        return badge;
    }

    /**
     * 偏好里没有 `touch_keyboard_schemes.enabled` 时不启用的方案：粤拼（含九键与粤语双拼）、注音（大千和 9 键）、越南语、藏文、笔画、全拼 14 键、九键双拼、全拼 18 键和新增的五种双拼。与共享的 `TouchKeyboardScheme::LEGACY_DEFAULT_ENABLED` 有意保持一致。
     *
     * <p>没有列表的文档只可能出自默认值改成只有中文之前的版本，那时日语和韩语默认启用，所以这里不含它们，升级的用户键盘不变。新装的默认值（只有中文方案，日语、韩语由用户在「添加语言」里打开）由 client-core 决定并显式写进文档（`TouchKeyboardScheme::DEFAULT_ENABLED`），这里读到的总是那份列表。
     */
    public boolean optIn() {
        return this == CANTONESE || this == ZHUYIN || this == ZHUYIN_NINE_KEY || this == VIETNAMESE
            || this == TIBETAN || this == STROKE || this == QUANPIN_FOURTEEN_KEY
            || this == NINE_KEY_SHUANGPIN || this == QUANPIN_EIGHTEEN_KEY || this == CANTONESE_SHUANGPIN
            || this == CANTONESE_NINE_KEY || this == SMART_ABC || this == SOGOU || this == JIAJIA || this == ZIGUANG || this == GUOBIAO;
    }

    /** 日文词典资源包的 id，与 client-providers `ResourcePack::Japanese` 一致。 */
    public static final String JAPANESE_PACK = "japanese";
    /** 粤拼、注音和笔画共用的语言词库资源包的 id，与 client-providers `ResourcePack::LanguageDictionaries` 一致。 */
    public static final String LANGUAGE_DICTIONARIES_PACK = "language-dictionaries";
    /** 五笔码表资源包的 id，与 client-providers `ResourcePack::Wubi` 一致。86 和 98 两版五笔都读这一张码表（`msime-wubi.db` 里的 `wubi86`、`wubi98` 两张表）。 */
    public static final String WUBI_PACK = "wubi";
    /** 方案可用性要看的资源包。 */
    private static final List<String> SCHEME_PACKS = List.of(JAPANESE_PACK, LANGUAGE_DICTIONARIES_PACK, WUBI_PACK);
    /** 随包的日文词典在资源目录里的文件名：日文版 APK 带着它，升级前的旧版也可能还留着它。 */
    private static final String JAPANESE_DICTIONARY = "msime-japanese.dat";
    /** 随包的五笔码表在资源目录里的文件名：五笔版和开发构建的 APK 带着它，升级前的旧版也可能还留着它。 */
    private static final String WUBI_DICTIONARY = "msime-wubi.db";

    /** 这个方案要的按需资源包 id：日语是日文词典，五笔是五笔码表，粤拼、注音和笔画是语言词库；只用共享资源的方案为 null。 */
    public String resourcePack() {
        if (this == JAPANESE || this == JAPANESE_NINE_KEY) return JAPANESE_PACK;
        if (this == WUBI) return WUBI_PACK;
        return languageDictionary() == null ? null : LANGUAGE_DICTIONARIES_PACK;
    }

    /**
     * 本机已经具备的方案资源包：`installed` 说已装好的资源包，加上 `resources`（HostOptions 的资源目录）里还带着日文词典或五笔码表时的日文包、五笔包。
     *
     * <p>日文版 APK 把日文词典、五笔版和开发构建的 APK 把五笔码表随包放在资源目录里，从不按需下载它们的旧版升级、尚未收编的安装也还留着它们；这些情况 host-api 都直接读资源目录里的那份，所以算作已具备。
     */
    public static Set<String> availablePacks(java.util.function.Predicate<String> installed, String resources) {
        Set<String> packs = new LinkedHashSet<>(SCHEME_PACKS.size());
        for (String pack : SCHEME_PACKS) {
            if (installed.test(pack)) packs.add(pack);
        }
        if (resources != null && !resources.isEmpty()) {
            java.io.File root = new java.io.File(resources);
            if (root.isAbsolute() && new java.io.File(root, JAPANESE_DICTIONARY).isFile()) packs.add(JAPANESE_PACK);
            if (root.isAbsolute() && new java.io.File(root, WUBI_DICTIONARY).isFile()) packs.add(WUBI_PACK);
        }
        return Set.copyOf(packs);
    }

    /**
     * 要不要替用户补下五笔码表（设置应用回到前台时请求下载，键盘里提示一句去设置应用下载）：本版本提供五笔，码表不在本机（`packs` 是 {@link #availablePacks} 的结果，里面没有五笔包），五笔还在启用的方案里（`enabledIds` 是 `touch_keyboard_schemes.enabled` 的原样内容，没存过列表时为 null，按默认启用列表算），而偏好里当前方案 `scheme` 或要切回的中文方案 `lastChineseScheme` 是五笔。
     *
     * <p>这是在用五笔的人：升级到不带码表的瘦包、旧码表又因词库换了版本收编不了（每次词库锁改了 `msime-wubi.db` 都会这样，已装的 wubi 资源包随之过期），或在首启引导里选了五笔。与 macOS 设置应用启动时为已选五笔的用户补齐码表的规则相同。光是启用列表里有五笔不算：新装 full 的默认启用列表本来就有五笔，按它判断会让每个新用户一打开应用就下载近百 MB。反过来光看偏好也不够：在设置页移除了五笔、偏好里的 `last_chinese_scheme` 却还留着五笔的人不要了。码表不在时键盘不列出五笔、host-api 把五笔回退到别的方案，但不改写偏好里的这两项，所以升级后仍能认出这些用户。
     */
    public static boolean wubiTableWanted(String scheme, String lastChineseScheme, List<String> enabledIds,
            Set<String> packs, AppEdition edition) {
        if (!edition.offers("wubi") || (packs != null && packs.contains(WUBI_PACK))) return false;
        if (!"wubi".equals(scheme) && !"wubi".equals(lastChineseScheme)) return false;
        return enabledFromPreferenceIds(enabledIds, edition).contains(WUBI);
    }

    /** The file this scheme reads from the HostOptions `language_dictionaries` directory, or null for a scheme that needs only the shared resources. */
    public String languageDictionary() {
        if (this == CANTONESE || this == CANTONESE_SHUANGPIN || this == CANTONESE_NINE_KEY) return "msime-cantonese.db";
        if (this == ZHUYIN || this == ZHUYIN_NINE_KEY) return "msime-zhuyin.db";
        if (this == STROKE) return "msime-stroke.db";
        return null;
    }

    /** Whether this scheme can run with the HostOptions `language_dictionaries` directory `directory` and no resource pack installed; see {@link #installed(String, Set)}. */
    public boolean installed(String directory) {
        return installed(directory, Set.of());
    }

    /**
     * 这个方案能不能跑：不需要资源包的方案总能跑；需要的，`packs`（{@link #availablePacks} 的结果）里有它的资源包时能跑；粤拼、注音和笔画的词典在 HostOptions 的 `language_dictionaries` 目录 `directory` 里随包带着时也能跑。
     *
     * <p>词典不在时 host-api 会从粤拼、注音、笔画和五笔回退，日语只出假名，提供这个方案就等于提供一个不起作用的键盘。
     */
    public boolean installed(String directory, Set<String> packs) {
        String pack = resourcePack();
        if (pack == null) return true;
        if (packs != null && packs.contains(pack)) return true;
        String dictionary = languageDictionary();
        if (dictionary == null) return false;
        if (directory == null || directory.isEmpty()) return false;
        java.io.File root = new java.io.File(directory);
        return root.isAbsolute() && new java.io.File(root, dictionary).isFile();
    }

    /** {@link #installedOf(List, String, Set, AppEdition)} with no resource pack installed. */
    public static List<KeyboardScheme> installedOf(
            List<KeyboardScheme> enabled, String directory, AppEdition edition) {
        return installedOf(enabled, directory, Set.of(), edition);
    }

    /** `enabled` 里本版本提供、词典也已装好的入口；一个都不剩时与没存过列表一样退回 {@link #fallback}。 */
    public static List<KeyboardScheme> installedOf(
            List<KeyboardScheme> enabled, String directory, Set<String> packs, AppEdition edition) {
        List<KeyboardScheme> installed = new ArrayList<>(enabled.size());
        for (KeyboardScheme candidate : enabled) {
            if (candidate.offeredBy(edition) && candidate.installed(directory, packs)) installed.add(candidate);
        }
        return withFallback(installed, edition);
    }

    public static KeyboardScheme fromPreferenceId(String value) {
        if (value == null) return null;
        for (KeyboardScheme candidate : values()) {
            if (candidate.preferenceId.equals(value)) return candidate;
        }
        return null;
    }

    /** 按固定顺序解析偏好里的入口 id，忽略不认识的和重复的，也忽略本版本没有的入口。没存过列表时，需要用户自己打开的那几个不启用；只有一个方案的版本例外，越南文版、藏文版的入口就是这个版本本身，与 client-core 的 `TouchKeyboardSchemePreferences::for_edition` 一致。 */
    public static List<KeyboardScheme> enabledFromPreferenceIds(List<String> ids, AppEdition edition) {
        if (ids == null) {
            List<KeyboardScheme> defaults = new ArrayList<>(values().length);
            for (KeyboardScheme candidate : values()) {
                if ((!candidate.optIn() || !edition.offersSchemeChoice()) && candidate.offeredBy(edition))
                    defaults.add(candidate);
            }
            return withFallback(defaults, edition);
        }
        Set<String> requested = new LinkedHashSet<>(ids);
        // A plain loop, not `Stream#toList`: that arrived in API 34 and this host declares
        // minSdk 28, so it compiles against the platform jar and throws on the device.
        List<KeyboardScheme> enabled = new ArrayList<>(values().length);
        for (KeyboardScheme candidate : values()) {
            if (requested.contains(candidate.preferenceId) && candidate.offeredBy(edition)) enabled.add(candidate);
        }
        return withFallback(enabled, edition);
    }

    private static List<KeyboardScheme> withFallback(List<KeyboardScheme> schemes,
            AppEdition edition) {
        return List.copyOf(availableOrFallback(schemes, edition));
    }

    private static List<KeyboardScheme> availableOrFallback(List<KeyboardScheme> schemes,
            AppEdition edition) {
        return schemes == null || schemes.isEmpty() ? List.of(fallback(edition)) : schemes;
    }

    /**
     * 键盘「输入方式」面板里列出的方案：`schemes` 里的双拼只留一种，其余方案原样、按原顺序保留。
     *
     * <p>留下的那一种依次取：`selected` 本身是双拼时就是它；否则是偏好 `shuangpin_profile`（`profile`，缺省或不认识时按小鹤，与 {@link #mapping} 的规整相同）对应的那一种；它不在 `schemes` 里时取 `schemes` 里第一种双拼。大多数人只用一种双拼，四种都列出来会把手写挤到第二页（#6450）；换双拼方案在设置的「双拼」子菜单里。与 iOS 的 `InputSchemePreference.pickerSchemes`、鸿蒙的 `KeyboardScheme.pickerSchemes` 一致。
     */
    public static List<KeyboardScheme> pickerSchemes(
            List<KeyboardScheme> schemes, KeyboardScheme selected, String profile) {
        KeyboardScheme kept = null;
        if (selected != null && selected.shuangpinProfile != null && schemes.contains(selected)) {
            kept = selected;
        } else {
            String configured = normalizedProfile(profile);
            for (KeyboardScheme candidate : schemes) {
                if (candidate.shuangpinProfile == null) continue;
                if (kept == null) kept = candidate;
                if (configured.equals(candidate.shuangpinProfile)) {
                    kept = candidate;
                    break;
                }
            }
        }
        List<KeyboardScheme> picker = new ArrayList<>(schemes.size());
        for (KeyboardScheme candidate : schemes) {
            if (candidate.shuangpinProfile == null || candidate == kept) picker.add(candidate);
        }
        return List.copyOf(picker);
    }

    /** Shared selected is authoritative; otherwise preserve the applied scheme or use first enabled. */
    public static KeyboardScheme resolveEnabledSelection(KeyboardScheme applied,
            String selectedPreferenceId, List<KeyboardScheme> enabled, AppEdition edition) {
        List<KeyboardScheme> available = availableOrFallback(enabled, edition);
        KeyboardScheme selected = fromPreferenceId(selectedPreferenceId);
        if (selected != null && available.contains(selected)) return selected;
        if (selectedPreferenceId == null && applied != null && available.contains(applied)) return applied;
        // 列表首位是手写且仍有本版本的输入方案可用时（例如偏好列表里手写排在默认输入方案之前），回退到本版本默认方案而非手写，与 client-core 的 TouchKeyboardSchemePreferences::for_edition 一致。
        if (available.get(0) == HANDWRITING) {
            KeyboardScheme fallback = fallback(edition);
            if (available.contains(fallback)) return fallback;
            for (KeyboardScheme candidate : available) {
                if (candidate != HANDWRITING) return candidate;
            }
        }
        return available.get(0);
    }

    /** Returns the Engine preference mapping needed when the shared picker changed the fallback. */
    public static PreferenceMapping mappingForRuntimeSelection(
            KeyboardScheme applied, KeyboardScheme selected,
            String currentLastChineseScheme, String currentProfile, AppEdition edition) {
        if (selected == null || selected == applied) return null;
        PreferenceMapping mapping = selected.mapping(currentLastChineseScheme, currentProfile, edition);
        if (selected == XIAOHE && ("custom".equals(currentProfile) || "smart_abc".equals(currentProfile))) {
            return new PreferenceMapping(mapping.scheme(), mapping.lastChineseScheme(),
                currentProfile, mapping.touchKeyboardLayout());
        }
        return mapping;
    }

    /** 偏好里的方案、双拼方案和触屏布局对应的入口；本版本没有那个入口时是 {@link #fallback}，与 host-api 把本版本不含的方案回退到默认方案一致。 */
    public static KeyboardScheme fromPreferences(
            String scheme, String profile, String touchLayout, AppEdition edition) {
        KeyboardScheme resolved = fromPreferences(scheme, profile, touchLayout, edition.defaultScheme());
        return resolved.offeredBy(edition) ? resolved : fallback(edition);
    }

    private static KeyboardScheme fromPreferences(
            String scheme, String profile, String touchLayout, String handwritingScheme) {
        if (handwritingScheme.equals(scheme) && "handwriting".equals(touchLayout)) return HANDWRITING;
        if ("quanpin".equals(scheme) && "nine_key".equals(touchLayout)) return QUANPIN_NINE_KEY;
        if ("quanpin".equals(scheme) && "fourteen_key".equals(touchLayout)) return QUANPIN_FOURTEEN_KEY;
        if ("quanpin".equals(scheme) && "eighteen_key".equals(touchLayout)) return QUANPIN_EIGHTEEN_KEY;
        if ("quanpin".equals(scheme) && "nine_key_shuangpin".equals(touchLayout)) return NINE_KEY_SHUANGPIN;
        if ("japanese".equals(scheme) && "nine_key".equals(touchLayout)) return JAPANESE_NINE_KEY;
        if ("cantonese".equals(scheme) && "nine_key".equals(touchLayout)) return CANTONESE_NINE_KEY;
        if ("zhuyin".equals(scheme) && "nine_key".equals(touchLayout)) return ZHUYIN_NINE_KEY;
        if ("shuangpin".equals(scheme)) {
            for (KeyboardScheme candidate : values()) {
                if (profile != null && profile.equals(candidate.shuangpinProfile)) return candidate;
            }
            return XIAOHE;
        }
        // 九键、14 键和九键双拼只由上面的显式分支按存下的布局给出；通用循环按方案找入口，不能落到它们身上。粤语双拼与粤拼的方案和布局相同，只能由 `touch_keyboard_schemes.selected` 选出，这里按声明顺序先落到粤拼。
        for (KeyboardScheme candidate : values()) {
            if (candidate.shuangpinProfile == null && candidate.engineScheme.equals(scheme)
                    && !"nine_key".equals(candidate.touchKeyboardLayout)
                    && !"fourteen_key".equals(candidate.touchKeyboardLayout)
                    && !"eighteen_key".equals(candidate.touchKeyboardLayout)
                    && !"nine_key_shuangpin".equals(candidate.touchKeyboardLayout)) return candidate;
        }
        return QUANPIN;
    }

    public PreferenceMapping mapping(
            String currentLastChineseScheme, String currentProfile, AppEdition edition) {
        String profile = normalizedProfile(currentProfile);
        if (shuangpinProfile != null) profile = shuangpinProfile;
        String scheme = engineScheme(edition);
        // 要切回的中文方案也只能是本版本有的；记着的那个本版本没有时，用本版本的默认方案（它不是中文方案时仍是全拼，与引入版本之前相同）。
        String lastChinese = isChineseScheme(currentLastChineseScheme) && edition.offers(currentLastChineseScheme)
            ? currentLastChineseScheme
            : isChineseScheme(edition.defaultScheme()) ? edition.defaultScheme() : "quanpin";
        // 日语、韩语、越南语和藏文保留要切回的中文方案，它们自己都不是中文方案；粤拼、注音和笔画是中文方案，会成为要切回的那个。
        if (isChineseScheme(scheme)) lastChinese = scheme;
        return new PreferenceMapping(scheme, lastChinese, profile, touchKeyboardLayout);
    }

    /** 中文以外的语言键盘：日语、韩语、越南语和藏文。手写跑的是中文方案，不算。中英键开了「轮换其他语言」时按启用顺序轮到它们（{@link LanguageKeyCyclePolicy}）。 */
    public boolean otherLanguage() {
        return this != HANDWRITING && !isChineseScheme(engineScheme);
    }

    /** 这个入口属于哪种语言：就是它的 Engine 方案（日语 9 键和日语 26 键都是 `japanese`）。手写没有自己的语言，返回 null。 */
    public String language() {
        return this == HANDWRITING ? null : engineScheme;
    }

    private static boolean isChineseScheme(String value) {
        return "quanpin".equals(value) || "shuangpin".equals(value) || "wubi".equals(value)
            || "cantonese".equals(value) || "zhuyin".equals(value) || "stroke".equals(value);
    }

    private static String normalizedProfile(String value) {
        if ("ziranma".equals(value) || "microsoft".equals(value) || "shoudao".equals(value)
                || "smart_abc".equals(value) || "sogou".equals(value) || "jiajia".equals(value)
                || "ziguang".equals(value) || "guobiao".equals(value) || "custom".equals(value)) {
            return value;
        }
        return "xiaohe";
    }
}
