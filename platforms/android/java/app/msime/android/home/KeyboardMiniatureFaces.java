package app.msime.android.home;

import app.msime.android.AppEdition;
import app.msime.android.ChineseSymbolFaces;
import app.msime.android.FourteenKeyLayout;
import app.msime.android.GridLetterHintTable;
import app.msime.android.InputSchemeTraits;
import app.msime.android.KeyFace;
import app.msime.android.KeyFaceLayout;
import app.msime.android.KeyFaceLive;
import app.msime.android.KeyFaceRole;
import app.msime.android.KeyFaceSlot;
import app.msime.android.KeyFaceSpec;
import app.msime.android.KeyFaceSpecs;
import app.msime.android.KeyboardActionRow;
import app.msime.android.KeyboardIconKey;
import app.msime.android.KeyboardMiniature;
import app.msime.android.KeyboardScheme;
import app.msime.android.PinyinSymbolLayout;
import app.msime.android.LetterHintTable;
import app.msime.android.ShuangpinKeyHintPolicy;
import app.msime.android.SuperscriptShortcutPolicy;
import app.msime.android.TouchKeyStyle;
import java.util.ArrayList;
import java.util.List;
import java.util.Locale;
import java.util.Map;
import java.util.Set;

/**
 * 键盘缩略图上每个键画什么：键盘空闲时（字母层、没在组字）这个键的主标签、右上角和底部提示，以及它放进键组时声明的提示位置。都取键盘用的同一批函数：字母角标 {@link LetterHintTable}、14/18 键角标 {@link GridLetterHintTable}、双拼提示 {@link ShuangpinKeyHintPolicy}，键面会变的键（⇧、14/18 键的分词键、符、123、中/英、回车）按它们的 {@link KeyFaceSpec} 在空闲状态下的键面，图标键画图标。纯计算。
 */
public final class KeyboardMiniatureFaces {
    private KeyboardMiniatureFaces() {}

    private static final Set<KeyFaceSlot> NO_HINTS = Set.of();
    private static final Set<KeyFaceSlot> CORNER = Set.of(KeyFaceSlot.TOP_RIGHT);

    /**
     * 缩略图的方案解析：把选中的触屏方案换算为真实引擎方案号（供 {@link PinyinSymbolLayout#active}、14 键双拼与空闲状态使用）、双拼提示表名，以及传给 {@link ShuangpinKeyHintPolicy#hint} 的提示方案号（粤语双拼复用双拼底部提示，但不改变真实引擎方案）。
     */
    public record SchemeProfile(int engineScheme, String shuangpinProfile, int shuangpinHintScheme) {
        public static SchemeProfile resolve(KeyboardScheme selected, AppEdition edition, String storedProfile) {
            int engine = KeyboardMiniatureFaces.engineScheme(selected, edition);
            String profile = KeyboardMiniatureFaces.shuangpinProfile(selected, storedProfile);
            return new SchemeProfile(engine, profile, ShuangpinKeyHintPolicy.hintScheme(engine, profile));
        }

        public boolean alternatePinyinHints(boolean enabled, int touchLayout) {
            return PinyinSymbolLayout.active(enabled, false, touchLayout, engineScheme, "none");
        }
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
        return stored == null || stored.isEmpty() ? selected.shuangpinProfile() : stored;
    }

    /**
     * 键面要的几项设置，与键盘此刻读的相同。
     *
     * @param layout 这副键盘的 {@link KeyFaceLayout}
     * @param live 空闲时的 {@link KeyFaceLive}（{@link #idle}）
     * @param style 底行样式（逗号键的句号角标看它）
     * @param corners 「显示字母键角标」
     * @param chinesePunctuation 中文标点生效
     * @param shuangpinHints 双拼提示表（{@code ShuangpinKeyHintTables}）
     * @param shuangpinHintsShown 「双拼键位提示」开着
     * @param engineScheme 引擎方案号（双拼提示只在双拼方案上画）
     * @param gridShuangpin 14/18 键画的是双拼（L 键画「L;」）
     */
    public record Settings(KeyFaceLayout layout, KeyFaceLive live, TouchKeyStyle.Row style, boolean corners,
            boolean chinesePunctuation, ChineseSymbolFaces.Marks marks, Map<String, String> shuangpinHints,
            boolean shuangpinHintsShown, int engineScheme, boolean gridShuangpin) { }

    /** 键盘空闲时的 {@link KeyFaceLive}：字母层、中文、没在组字、有会话；回车按普通输入框长按换行（角标「换行」）。 */
    public static KeyFaceLive idle(KeyboardScheme selected, int engineScheme) {
        return new KeyFaceLive(false, false, false, true, true, false, false, engineScheme, selected, false, false, true,
            false, false, false, true);
    }

    /** {@code plan} 里每个键带上键面，九键左列的底轨照搬。 */
    public static List<KeyboardMiniature.Key> keys(KeyboardMiniatureLayout.Plan plan, boolean eighteen, Settings s) {
        List<KeyboardMiniature.Key> keys = new ArrayList<>(plan.cells().size());
        int gridDigit = 0;
        for (KeyboardMiniatureLayout.Cell cell : plan.cells()) {
            KeyLayoutStylesPolicy.Key key = cell.key();
            KeyFaceRole role = cell.face();
            KeyFace face = KeyFace.text(key.face());
            String bottom = "";
            Set<KeyFaceSlot> slots = role == null ? NO_HINTS : role.slots();
            boolean fixed = true;
            boolean space = role == KeyFaceRole.BOTTOM_SPACE;
            KeyFaceSpec<?> spec = spec(role, key);
            if (spec != null) {
                face = spec.face(s.layout(), s.live());
                fixed = false;
                if (role == KeyFaceRole.FUNCTIONS) slots = spec.drawsCorner() ? CORNER : NO_HINTS;
                else if (role != KeyFaceRole.RETURN && role != KeyFaceRole.TALL_RETURN) slots = NO_HINTS;
            } else if (role == KeyFaceRole.LETTERS) {
                String input = key.face().toLowerCase(Locale.ROOT);
                String hint = s.layout().alternatePinyinHints()
                    ? PinyinSymbolLayout.face(input, s.chinesePunctuation(), s.marks())
                    : LetterHintTable.face(input, false, false, s.chinesePunctuation(), s.marks());
                face = KeyFace.text(key.face()).withCorner(s.corners() ? hint : "");
                bottom = ShuangpinKeyHintPolicy.hint(s.shuangpinHints(), input, false, s.engineScheme(), "none",
                    s.shuangpinHintsShown());
            } else if (role == KeyFaceRole.FOURTEEN_LETTERS || role == KeyFaceRole.EIGHTEEN_LETTERS) {
                FourteenKeyLayout.Key letters = new FourteenKeyLayout.Key(key.face().toLowerCase(Locale.ROOT));
                face = KeyFace.text(FourteenKeyLayout.face(letters, s.gridShuangpin())).withCorner(s.corners()
                    ? GridLetterHintTable.face(letters, eighteen, s.chinesePunctuation(), s.marks()) : "");
            } else if (role == KeyFaceRole.NINE_LETTERS) {
                // 九宫格右上角是长按输入的数字（1–9，行优先）；右列标准外框最下面的 ！ 印 0。
                boolean grid = cell.cap() == app.msime.android.KeyboardKeyRole.KEY;
                face = KeyFace.text(key.face()).withCorner(grid ? String.valueOf(++gridDigit) : SuperscriptShortcutPolicy.ZERO);
            } else if (role == KeyFaceRole.SIDE_CORNER) {
                face = KeyFace.text(key.face()).withCorner(SuperscriptShortcutPolicy.ZERO);
            } else if (role == KeyFaceRole.FUNCTIONS && "Backspace".equals(key.id())) {
                face = KeyFace.icon(KeyboardIconKey.Kind.BACKSPACE);
            } else if (role == KeyFaceRole.BOTTOM_EMOJI) {
                face = KeyFace.icon(KeyboardIconKey.Kind.EMOJI);
            } else if (role == KeyFaceRole.BOTTOM_COMMA) {
                face = KeyFace.text(key.face()).withCorner(commaCorner(s));
            }
            keys.add(new KeyboardMiniature.Key(key.id(), cell.left(), cell.top(), cell.right(), cell.bottom(), cell.cap(), role, face,
                bottom == null ? "" : bottom, slots, fixed, space));
        }
        return keys;
    }

    /** 底轨照搬成缩略图的底轨。 */
    public static List<KeyboardMiniature.Rail> rails(KeyboardMiniatureLayout.Plan plan) {
        List<KeyboardMiniature.Rail> rails = new ArrayList<>();
        for (KeyboardMiniatureLayout.Rail rail : plan.rails())
            rails.add(new KeyboardMiniature.Rail(rail.left(), rail.top(), rail.right(), rail.bottom()));
        return rails;
    }

    /** 键面会变的键用哪份规格：⇧、14/18 键第三排左端的分词键、底行的 符、123、中/英和回车。 */
    private static KeyFaceSpec<?> spec(KeyFaceRole role, KeyLayoutStylesPolicy.Key key) {
        if (role == null) return null;
        return switch (role) {
            case FUNCTIONS -> switch (key.id()) {
                case "ShiftLeft" -> KeyFaceSpecs.SHIFT;
                case KeyLayoutStylesPolicy.SYMBOL -> KeyFaceSpecs.FOURTEEN_SEPARATOR;
                default -> null;
            };
            case BOTTOM_SYMBOL_PANEL -> KeyFaceSpecs.SYMBOL_PANEL;
            case BOTTOM_LAYER -> KeyFaceSpecs.LAYER;
            case BOTTOM_LANGUAGE -> KeyFaceSpecs.LANGUAGE;
            case RETURN, TALL_RETURN -> KeyFaceSpecs.RETURN;
            default -> null;
        };
    }

    /** 逗号键的角标，与键盘的常用标点键相同：字母层里逗号兼长按句号、底行又不是「逗号句号」样式时印句号。 */
    private static String commaCorner(Settings s) {
        int layout = s.layout().touchLayout();
        boolean secondaryPeriod = KeyboardActionRow.usesCommaSecondaryPeriod(layout) && s.style() != TouchKeyStyle.Row.COMMA_PERIOD;
        if (!secondaryPeriod || !KeyboardActionRow.commaShowsPeriodHint(layout, s.style())) return "";
        return s.chinesePunctuation() ? ChineseSymbolFaces.face(".", true, s.marks()) : ".";
    }
}
