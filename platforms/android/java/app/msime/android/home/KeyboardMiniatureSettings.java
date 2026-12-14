package app.msime.android.home;

import android.content.Context;
import android.content.res.Configuration;
import android.graphics.Typeface;
import android.util.DisplayMetrics;
import app.msime.android.AndroidLocalSettings;
import app.msime.android.AppEdition;
import app.msime.android.CandidateAppearance;
import app.msime.android.CandidateScalePolicy;
import app.msime.android.CandidatePreeditStylePolicy;
import app.msime.android.CandidateTranslationPolicy;
import app.msime.android.ChineseSymbolFaces;
import app.msime.android.InputSchemeTraits;
import app.msime.android.KeyFaceGroups;
import app.msime.android.KeyFaceLayout;
import app.msime.android.KeyOutline;
import app.msime.android.KeyboardBottomBarPolicy;
import app.msime.android.KeyboardHeightPolicy;
import app.msime.android.KeyboardHeightSettingPolicy;
import app.msime.android.KeyboardLayout;
import app.msime.android.KeyboardMiniature;
import app.msime.android.KeyboardScheme;
import app.msime.android.KeyboardSkin;
import app.msime.android.KeyboardSpacingPolicy;
import app.msime.android.KeyboardTypographyPolicy;
import app.msime.android.MSIMEInputService;
import app.msime.android.NativeClient;
import app.msime.android.NineKeyShuangpinKeypad;
import app.msime.android.PinyinSymbolLayout;
import app.msime.android.NumberPolicy;
import app.msime.android.QuanpinSeparatorPolicy;
import app.msime.android.ReadingRowSizing;
import app.msime.android.ResourcePacks;
import app.msime.android.SchemePreferences;
import app.msime.android.ShuangpinKeyHintPolicy;
import app.msime.android.ShuangpinKeyHintTables;
import app.msime.android.SpaceKeyFace;
import app.msime.android.TouchKeyStyle;
import app.msime.android.policy.HostOptionsPolicy;
import java.util.HashSet;
import java.util.List;
import java.util.Map;
import java.util.Set;
import org.json.JSONArray;
import org.json.JSONObject;

/**
 * 设置页的键盘缩略图要用的那几项设置，按键盘服务读它们的同一批函数从共享偏好和本机设置读出来（{@link #read}，会读文件、调原生库，要在工作线程上调）；{@link #build} 再把它和皮肤、预览的那一副（{@link KeyLayoutStylesPolicy.Preview}）组成一副 {@link KeyboardMiniature}。
 *
 * <p>设置页没有引擎会话，键盘从引擎视图取的几项改从引擎读的同一项偏好取：引号和括号样式（{@code quote_style}、{@code bracket_style}）、双拼方案名。另有几处只能取默认：候选翻译走账号的那一路当作没有、读音不额外占行；键盘底栏只有键盘窗口知道系统导航的样子，缩略图不画，下面只留用户设的「键盘底部高度」。
 */
public record KeyboardMiniatureSettings(int keySpacingTenths, int rowSpacingTenths, int heightAdjustmentDp, int liftDp,
        int glossRows, int candidateScalePercent, int candidateFontSp, int preeditFontSize, String candidateFont, int toolbarPercent,
        boolean spellingOnCandidateBar, boolean chinesePunctuation, ChineseSymbolFaces.Marks marks, boolean quanpinShift,
        String nineKeyAction, boolean corners, boolean languageCycle, List<KeyboardScheme> visibleSchemes,
        KeyboardScheme selected, int engineScheme, Map<String, String> shuangpinHints, boolean shuangpinHintsShown,
        List<NineKeyShuangpinKeypad.Face> nineKeyShuangpinFaces, String spaceLabel, boolean spaceMic, boolean alternatePinyinHints) {

    /** 读设置。{@code preferences} 为 null 时按出厂设置。 */
    public static KeyboardMiniatureSettings read(Context context, JSONObject preferences) {
        AndroidLocalSettings.Snapshot local = AndroidLocalSettings.load(context);
        JSONObject prefs = preferences == null ? new JSONObject() : preferences;
        AppEdition edition = AppEdition.current();
        Configuration configuration = context.getResources().getConfiguration();
        int shared = NumberPolicy.strictInt(prefs, "touch_keyboard_height_adjustment", Integer.MIN_VALUE);
        int adjustment = KeyboardHeightSettingPolicy.adjustment(local, configuration.smallestScreenWidthDp, shared);
        int lift = KeyboardBottomBarPolicy.extraPaddingDp(local.bool(AndroidLocalSettings.BOTTOM_PADDING),
            local.integer(AndroidLocalSettings.BOTTOM_PADDING_HEIGHT), false, false, false, false);
        int scale = CandidateScalePolicy.percent(NumberPolicy.strictInt(prefs, "candidate_scale_percent", 100));
        int fontSp = CandidateScalePolicy.dimension(CandidateAppearance.fontSize(
            NumberPolicy.strictInt(prefs, "candidate_font_size", 16)), scale);
        // 「预编辑字号」缺省时取候选字号，与键盘一样两者都按「候选栏大小」缩放（`MSIMEInputService#applyCandidateAppearance`）。
        int preeditSize = CandidateScalePolicy.dimension(CandidateAppearance.fontSize(
            NumberPolicy.strictInt(prefs, "candidate_preedit_font_size", fontSp)), scale);
        String english = prefs.optString("candidate_english_font", "");
        String font = english.isEmpty() ? prefs.optString("candidate_font_family", "Noto Sans SC") : english;
        // 候选行为释义预留的行数，空闲时没有提示行（`MSIMEInputService#updateCandidateViewportHeight`）。
        String resources = HostOptionsPolicy.readOption(context.getFilesDir(), "resources");
        List<String> targets = CandidateTranslationPolicy.targets(prefs.optString("translation_target_language", "en"));
        int glossLines = CandidateTranslationPolicy.glossLines(targets, prefs.optBoolean("candidate_english_gloss", true),
            MSIMEInputService.candidateTranslationRouteFrom(prefs).userService(),
            CandidateTranslationPolicy.offlineTargets(targets, resources));
        int gloss = CandidateTranslationPolicy.reservedRows(CandidateTranslationPolicy.reservedGlossRows(glossLines, false), 0);
        int toolbar = local.has(AndroidLocalSettings.TOOLBAR_SIZE_PERCENT)
            ? local.integer(AndroidLocalSettings.TOOLBAR_SIZE_PERCENT) : 0;
        // 拼音显示位置把读音放在键盘上时，读音行空闲时也预留（`SpellingEditorPolicy#reserveHeader`）。
        boolean candidateBar = CandidatePreeditStylePolicy.keepsSpellingOnKeyboard(CandidatePreeditStylePolicy.normalize(
            prefs.optString("touch_spelling_position", "")));
        // 方案：与键盘一样先按启用的方案和装好的资源列出可见的，再定选中的（`MSIMEInputService#schemeConfiguration`）。
        List<KeyboardScheme> enabled = KeyboardScheme.enabledFromPreferenceIds(SchemePreferences.enabledIds(prefs), edition);
        Set<String> packs = new HashSet<>(KeyboardScheme.availablePacks(ResourcePacks.installedIds(context)::contains, resources));
        List<KeyboardScheme> installed = KeyboardScheme.installedOf(enabled, HostStore.languageDictionaries(context), packs,
            edition);
        JSONObject touch = prefs.optJSONObject("touch_keyboard_schemes");
        KeyboardScheme selected = KeyboardScheme.resolveEnabledSelection(SchemePreferences.storedScheme(prefs, edition),
            touch == null || touch.isNull("selected") ? null : touch.optString("selected", null), installed, edition);
        String storedProfile = prefs.optString("shuangpin_profile", "");
        List<KeyboardScheme> visible = KeyboardScheme.pickerSchemes(installed, selected, storedProfile);
        int engine = engineScheme(selected, edition);
        String profile = shuangpinProfile(selected, storedProfile);
        int hintScheme = ShuangpinKeyHintPolicy.hintScheme(engine, profile);
        Map<String, String> hints = profile.isEmpty() ? Map.of()
            : ShuangpinKeyHintTables.load(profile, ShuangpinKeyHintTables.request(profile, prefs));
        boolean chinese = ChineseSymbolFaces.shouldUseChineseFaces(false, engine, "none", prefs.optBoolean("chinese_punctuation", true));
        return new KeyboardMiniatureSettings(
            KeyboardSpacingPolicy.keySpacing(NumberPolicy.strictInt(prefs, "touch_key_spacing_tenths", -1)),
            KeyboardSpacingPolicy.rowSpacing(NumberPolicy.strictInt(prefs, "touch_row_spacing_tenths", -1)),
            adjustment, lift, gloss, scale, fontSp, preeditSize, font, toolbar, candidateBar, chinese, marks(prefs),
            prefs.optBoolean(QuanpinSeparatorPolicy.PREFERENCE_KEY, true),
            local.choice(AndroidLocalSettings.NINE_KEY_COMPOSITION_ACTION), local.bool(AndroidLocalSettings.LETTER_CORNER_HINTS),
            local.bool(AndroidLocalSettings.LANGUAGE_KEY_CYCLE), visible, selected, hintScheme, hints,
            prefs.optBoolean(ShuangpinKeyHintPolicy.PREFERENCE_KEY, false),
            selected == KeyboardScheme.NINE_KEY_SHUANGPIN ? nineKeyShuangpinFaces(prefs) : List.of(),
            SpaceKeyFace.schemeLabel(selected, KeyboardScheme.normalizedWubiProfile(prefs.optString("wubi_profile", "wubi86")),
                false, profile),
            local.bool(AndroidLocalSettings.SPACE_VOICE), prefs.optBoolean(PinyinSymbolLayout.PREFERENCE, false));
    }

    /** 引擎方案号（{@link InputSchemeTraits}）：设置页没有引擎视图，按选中的触屏方案在本版本里落到的引擎方案换算。 */
    private static int engineScheme(KeyboardScheme selected, AppEdition edition) {
        if (selected == null) return InputSchemeTraits.QUANPIN;
        return switch (selected.engineScheme(edition)) {
            case "shuangpin" -> InputSchemeTraits.SHUANGPIN;
            case "wubi" -> InputSchemeTraits.WUBI;
            case "japanese" -> InputSchemeTraits.JAPANESE;
            case "korean" -> InputSchemeTraits.KOREAN;
            case "cantonese" -> InputSchemeTraits.CANTONESE;
            case "zhuyin" -> InputSchemeTraits.ZHUYIN;
            case "vietnamese" -> InputSchemeTraits.VIETNAMESE;
            case "tibetan" -> InputSchemeTraits.TIBETAN;
            case "stroke" -> InputSchemeTraits.STROKE;
            default -> InputSchemeTraits.QUANPIN;
        };
    }

    /** 双拼提示取哪张表：双拼方案按偏好里的方案名（含自定义），粤语双拼是 {@code cantonese}，其余没有。 */
    private static String shuangpinProfile(KeyboardScheme selected, String stored) {
        if (selected == null) return "";
        if (selected.preferenceId().equals(ShuangpinKeyHintPolicy.CANTONESE_SHUANGPIN_SCHEME))
            return ShuangpinKeyHintPolicy.CANTONESE_PROFILE;
        if (selected.shuangpinProfile() == null) return "";
        return stored.isEmpty() ? selected.shuangpinProfile() : stored;
    }

    /** 引号、括号和顿号的样式，按引擎读的同几项偏好（`crates/client-core/src/punctuation.rs`）。 */
    private static ChineseSymbolFaces.Marks marks(JSONObject prefs) {
        String quotes = prefs.optString("quote_style", "curly");
        boolean corner = "corner".equals(quotes)
            || "corner_when_traditional".equals(quotes) && prefs.optBoolean("traditional_chinese_output", false);
        StringBuilder preserved = new StringBuilder();
        JSONArray keep = prefs.optJSONArray("preserve_english_punctuation");
        if (keep != null) for (int index = 0; index < keep.length(); index++) {
            String key = keep.optString(index, "");
            if (key.length() == 1) preserved.append(key);
        }
        boolean slash = prefs.optBoolean("enumeration_comma_slash", false);
        boolean backslash = preserved.indexOf("\\") < 0 && (prefs.optBoolean("enumeration_comma_backslash", true) || !slash);
        return ChineseSymbolFaces.Marks.of(corner ? "corner" : "curly", prefs.optString("bracket_style", "solid"), backslash,
            slash, preserved.toString());
    }

    /** 九键双拼数字键上的声韵提示，与键盘取同一张表（`MSIMEInputService#nineKeyShuangpinFaces`）。 */
    private static List<NineKeyShuangpinKeypad.Face> nineKeyShuangpinFaces(JSONObject prefs) {
        try {
            String profile = NineKeyShuangpinKeypad.normalizedProfile(prefs.optString("nine_key_shuangpin_profile", "migala3"));
            JSONObject request = new JSONObject().put("profile", profile);
            JSONObject table = prefs.optJSONObject("nine_key_shuangpin_custom_profile");
            if ("custom".equals(profile) && table != null) request.put("table", table);
            JSONObject response = new JSONObject(NativeClient.nineKeyShuangpinLayout(request.toString()));
            JSONObject value = response.optBoolean("ok", false) ? response.optJSONObject("value") : null;
            return value == null ? List.of() : MSIMEInputService.nineKeyShuangpinFaces(value.optJSONArray("keys"));
        } catch (Exception | LinkageError ignored) {
            return List.of();
        }
    }

    /**
     * 组出一副缩略图：键盘的宽是这台设备竖屏时的屏宽，高度调整按窗口夹过（{@link KeyboardHeightPolicy#windowHeightAdjustment}），字体缩放与键盘一样封顶。
     */
    public KeyboardMiniature build(Context context, KeyboardSkin skin, KeyLayoutStylesPolicy.Preview preview) {
        return build(context, skin, preview.kind(), preview.eighteen(), preview.kind().selected(preview.styles()),
            preview.rows());
    }

    /**
     * 同上，行由调用方给（「按键布局」页画的是还没保存的样式）。
     *
     * @param style {@code kind} 这一类此刻画的底行样式
     * @param rows {@link KeyLayoutStylesPolicy#keyboard} 那一副
     */
    public KeyboardMiniature build(Context context, KeyboardSkin skin, KeyLayoutStylesPolicy.Kind kind, boolean eighteen,
            TouchKeyStyle.Row style, List<List<KeyLayoutStylesPolicy.Key>> rows) {
        return build(context, skin, kind, eighteen, style, rows, 0);
    }

    /**
     * 同上，键盘按 {@code widthPx} 宽排（设备检查拿它和同样宽的真键盘逐键比）；0 表示这台设备竖屏时的屏宽。
     */
    public KeyboardMiniature build(Context context, KeyboardSkin skin, KeyLayoutStylesPolicy.Kind kind, boolean eighteen,
            TouchKeyStyle.Row style, List<List<KeyLayoutStylesPolicy.Key>> rows, int widthPx) {
        Frame frame = frame(context, kind, eighteen, widthPx, skin.monospaced());
        boolean tallReturn = kind == KeyLayoutStylesPolicy.Kind.NINE && style == TouchKeyStyle.Row.TALL_RETURN;
        KeyboardMiniatureLayout.Plan plan = KeyboardMiniatureLayout.plan(kind, tallReturn, eighteen, rows, frame.metrics());
        boolean nineKeyShuangpin = selected == KeyboardScheme.NINE_KEY_SHUANGPIN && kind == KeyLayoutStylesPolicy.Kind.NINE;
        KeyFaceLayout layout = new KeyFaceLayout(frame.touchLayout(), quanpinShift, nineKeyAction,
            PinyinSymbolLayout.active(alternatePinyinHints, false, frame.touchLayout(), engineScheme, "none"),
            corners, marks, languageCycle,
            visibleSchemes, KeyFaceLayout.shuangpinHints(shuangpinHintsShown ? shuangpinHints : null), nineKeyShuangpin);
        KeyboardMiniatureFaces.Settings faces = new KeyboardMiniatureFaces.Settings(layout,
            KeyboardMiniatureFaces.idle(selected, engineScheme), style, corners, chinesePunctuation, marks, shuangpinHints,
            shuangpinHintsShown, engineScheme, engineScheme == InputSchemeTraits.SHUANGPIN && kind == KeyLayoutStylesPolicy.Kind.FOURTEEN);
        // 与键盘一样按这个进程的语言列表量字、画字（键盘读的是输入法的资源配置，同一个应用）。
        KeyFaceGroups.Inputs inputs = new KeyFaceGroups.Inputs(frame.density(), frame.fontScale(), skin.monospaced(),
            KeyOutline.forSkin(skin, frame.density()), context.getResources().getConfiguration().getLocales().toLanguageTags(),
            layout);
        return new KeyboardMiniature(skin, inputs, plan.width(), plan.height(), plan.topBand(), frame.band(),
            KeyboardMiniatureFaces.keys(plan, eighteen, faces), KeyboardMiniatureFaces.rails(plan),
            () -> nineKeyShuangpinFaces, spaceLabel, spaceMic);
    }

    /**
     * 本版本提供的几类键盘里最高的那一副的高与宽之比（「按键布局」页的预览框按它定高，切类型、样式或数字行时页面不跳）：26 键和 14/18 键开着数字行、9 键的右侧大回车外框，按此刻的设置排，不画。
     */
    public float tallestRatio(Context context, KeyboardSkin skin, List<KeyLayoutStylesPolicy.Kind> kinds, boolean eighteen) {
        int tallest = 0;
        int width = 1;
        for (KeyLayoutStylesPolicy.Kind kind : kinds) {
            Frame frame = frame(context, kind, eighteen, 0, skin.monospaced());
            boolean nine = kind == KeyLayoutStylesPolicy.Kind.NINE;
            TouchKeyStyle.Row style = nine ? TouchKeyStyle.Row.TALL_RETURN : TouchKeyStyle.Row.STANDARD;
            KeyboardMiniatureLayout.Plan plan = KeyboardMiniatureLayout.plan(kind, nine, eighteen,
                KeyLayoutStylesPolicy.keyboard(kind, style, !nine, eighteen), frame.metrics());
            tallest = Math.max(tallest, plan.height());
            width = plan.width();
        }
        return (float) tallest / width;
    }

    /** 排一类键盘要的尺寸：键盘的宽、键距行距、键高、候选行和下面的留白，以及字体缩放。 */
    private record Frame(float density, float fontScale, int touchLayout, KeyboardMiniature.Band band,
            KeyboardMiniatureLayout.Metrics metrics) { }

    /**
     * 键盘的宽是这台设备竖屏时的屏宽，高度调整按窗口夹过（{@link KeyboardHeightPolicy#windowHeightAdjustment}），字体缩放与键盘一样封顶。
     *
     * @param monospaced 皮肤用等宽字体：读音行里的按钮按它量
     */
    private Frame frame(Context context, KeyLayoutStylesPolicy.Kind kind, boolean eighteen, int widthPx, boolean monospaced) {
        DisplayMetrics metrics = context.getResources().getDisplayMetrics();
        Configuration configuration = context.getResources().getConfiguration();
        float density = metrics.density;
        int width = widthPx > 0 ? widthPx : Math.min(metrics.widthPixels, metrics.heightPixels);
        int screenHeightDp = Math.max(configuration.screenWidthDp, configuration.screenHeightDp);
        float fontScale = KeyboardTypographyPolicy.keyboardFontScale(configuration.fontScale);
        int touchLayout = switch (kind) {
            case TWENTY_SIX -> KeyboardLayout.STANDARD_TOUCH_LAYOUT;
            case FOURTEEN -> eighteen ? KeyboardLayout.EIGHTEEN_KEY_LAYOUT : KeyboardLayout.FOURTEEN_KEY_LAYOUT;
            case NINE -> KeyboardLayout.QUANPIN_NINE_KEY_LAYOUT;
        };
        boolean readingRow = kind == KeyLayoutStylesPolicy.Kind.FOURTEEN || spellingOnCandidateBar
            || engineScheme != InputSchemeTraits.QUANPIN && engineScheme != InputSchemeTraits.SHUANGPIN
            && engineScheme != InputSchemeTraits.WUBI && engineScheme != InputSchemeTraits.CANTONESE;
        Typeface typeface = Typeface.create(candidateFont, Typeface.NORMAL);
        KeyboardMiniature.Band band = new KeyboardMiniature.Band(glossRows, candidateScalePercent,
            candidateFontSp * density * fontScale, typeface, 0,
            readingRow ? ReadingRowSizing.heightPx(density, density * fontScale, preeditFontSize, typeface, monospaced) : 0,
            toolbarPercent);
        return new Frame(density, fontScale, touchLayout, band, new KeyboardMiniatureLayout.Metrics(density, width,
            KeyboardHeightPolicy.windowHeightAdjustment(heightAdjustmentDp, screenHeightDp),
            KeyboardSpacingPolicy.layoutKeySpacing(keySpacingTenths, touchLayout), rowSpacingTenths,
            KeyboardMiniature.bandPx(band, density), Math.round(liftDp * density)));
    }
}
