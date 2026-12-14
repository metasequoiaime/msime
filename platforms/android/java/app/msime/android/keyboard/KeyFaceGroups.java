package app.msime.android;

import android.graphics.Typeface;
import java.util.Collection;
import java.util.List;
import java.util.Map;
import java.util.function.Function;
import java.util.function.Supplier;

/**
 * 按角色建键组的规则（{@link KeyFaceRole}）：每个角色用哪份内容域、哪种字体、什么环境，以及主标签和图标以哪一组为上限（{@link KeyFaceGroup#capMainAt}）。键盘（{@code ImeKeyFaces}）按它建组、换内容域；设置页的键盘缩略图也按它建组，同一副键盘在两处按同样的规则定字号和位置。
 *
 * <p>只是函数，不记状态：一副键盘有哪些组、什么时候作废、什么时候换内容域，由调用方管。不碰 View、不读服务。
 */
public final class KeyFaceGroups {
    private KeyFaceGroups() {}

    /** #+= 层和 ー 的组一开始的内容域：空的，放进来的每个键把自己的文字补进去（{@link KeyFaceGroup#attach}），重建时整组换掉。 */
    public static final KeyFaceDomain ATTACHED_TEXTS = new KeyFaceDomain(Map.of());

    /**
     * 决定内容域、字体和环境的几项。
     *
     * @param fontScale 键盘的字体缩放（{@link KeyboardTypographyPolicy#keyboardFontScale}）
     * @param monospaced 皮肤要等宽字体
     * @param outline 皮肤的键帽轮廓（{@link KeyOutline#forSkin}）
     * @param textLocales 量字和画字的语言列表（{@link KeyFaceEnvironment#textLocales}）：资源配置里的整份列表，键盘取输入法服务的，设置页的缩略图取页面的（同一个应用，同一份）
     */
    public record Inputs(float density, float fontScale, boolean monospaced, KeyOutline outline, String textLocales,
            KeyFaceLayout layout) { }

    /** 按 {@code role} 的模板、{@code inputs} 定的环境和字体，以 {@code domain} 为内容域新建一组。 */
    public static KeyFaceGroup create(KeyFaceRole role, Inputs inputs, KeyFaceDomain domain) {
        return new KeyFaceGroup(role.template(), environment(inputs), domain, measurer(role, inputs));
    }

    /**
     * 每个组的主标签以角色表里的领头组为上限（这副键盘上有的第一个），图标同样。
     *
     * @param roles 这副键盘上已经建了的组的角色
     * @param group 角色到组；还没建的角色给 {@code null}
     */
    public static void link(Collection<KeyFaceRole> roles, Function<KeyFaceRole, KeyFaceGroup> group) {
        for (KeyFaceRole role : roles) {
            if (role.leaders().isEmpty()) continue;
            KeyFaceGroup leader = null;
            for (KeyFaceRole candidate : role.leaders()) {
                leader = group.apply(candidate);
                if (leader != null) break;
            }
            group.apply(role).capMainAt(leader);
        }
    }

    /** 左侧符号栏这一次建出来的表的内容域（{@link KeyFaceRole#SIDE_SYMBOLS}）。 */
    public static KeyFaceDomain sideSymbols(List<String> symbols) {
        return SideColumnKeyFaceDomains.symbols(symbols, false);
    }

    /** 右上角印 0 的那一格（大回车外框接在末尾的 ！）的内容域（{@link KeyFaceRole#SIDE_CORNER}）；{@code zeroSymbol} 为 {@code null}（没有这一格）时是 {@link #ATTACHED_TEXTS}。 */
    public static KeyFaceDomain sideCorner(String zeroSymbol) {
        return zeroSymbol == null ? ATTACHED_TEXTS : SideColumnKeyFaceDomains.symbols(List.of(zeroSymbol), true);
    }

    /**
     * {@code role} 在这副键盘上的内容域。
     *
     * @param sideSymbols 符号栏这一次的表（{@link #sideSymbols}），没有符号栏时是 {@link #ATTACHED_TEXTS}
     * @param sideCorner 印 0 的那一格（{@link #sideCorner}）
     * @param nineKeyShuangpin 九键双拼数字键上的声韵提示，只在 {@link KeyFaceRole#NINE_SHUANGPIN} 时取
     */
    public static KeyFaceDomain domain(KeyFaceRole role, KeyFaceLayout layout, KeyFaceDomain sideSymbols,
            KeyFaceDomain sideCorner, Supplier<List<NineKeyShuangpinKeypad.Face>> nineKeyShuangpin) {
        return switch (role) {
            case LETTERS -> LetterKeyFaceDomains.letters(layout);
            case FOURTEEN_LETTERS -> LetterKeyFaceDomains.gridLetters(false, layout);
            case EIGHTEEN_LETTERS -> LetterKeyFaceDomains.gridLetters(true, layout);
            case NUMBER_ROW -> LetterKeyFaceDomains.numberRow();
            case FUNCTIONS, JAPANESE_FUNCTIONS -> KeyFaceSpecs.functionDomain(layout);
            case NINE_LETTERS -> NineKeyFaceDomains.letters(layout);
            case NINE_DIGITS -> NineKeyFaceDomains.digits();
            case NINE_SHUANGPIN -> NineKeyFaceDomains.shuangpin(nineKeyShuangpin.get());
            case KOREAN -> LetterKeyFaceDomains.korean();
            case DACHEN -> LetterKeyFaceDomains.dachen();
            case STROKES -> NineKeyFaceDomains.strokes();
            case STROKE_KEYS -> NineKeyFaceDomains.strokeKeys();
            case ZHUYIN_TONES -> NineKeyFaceDomains.zhuyinTones();
            case ZHUYIN_SOUNDS -> NineKeyFaceDomains.zhuyinSounds();
            case ZHUYIN_MARKS -> NineKeyFaceDomains.zhuyinMarks();
            case JAPANESE_KANA -> NineKeyFaceDomains.japaneseKana(false);
            case JAPANESE_DIGITS -> NineKeyFaceDomains.japaneseKana(true);
            case SIDE_SYMBOLS -> sideSymbols;
            case SIDE_CORNER -> sideCorner;
            case LONG_VOWEL, LAYER_TOP, LAYER_CHARACTERS, BOTTOM_REWRITE, BOTTOM_EMOJI, BOTTOM_DELETE -> ATTACHED_TEXTS;
            case BOTTOM_SYMBOL_PANEL -> KeyFaceSpecs.domain(KeyFaceSpecs.SYMBOL_PANEL, layout);
            case BOTTOM_LAYER -> KeyFaceSpecs.domain(KeyFaceSpecs.LAYER, layout);
            case BOTTOM_LANGUAGE -> KeyFaceSpecs.domain(KeyFaceSpecs.LANGUAGE, layout);
            case RETURN, TALL_RETURN -> KeyFaceSpecs.domain(KeyFaceSpecs.RETURN, layout);
            case BOTTOM_COMMA -> BottomRowKeyFaceDomains.comma();
            case BOTTOM_PERIOD -> BottomRowKeyFaceDomains.period();
            case BOTTOM_SPACE -> BottomRowKeyFaceDomains.space();
            case TEXT_EDIT_SELECT_ALL -> TextEditPanelModel.selectAllDomain();
        };
    }

    public static KeyFaceEnvironment environment(Inputs inputs) {
        return new KeyFaceEnvironment(inputs.density(), inputs.fontScale(), inputs.outline(), inputs.textLocales());
    }

    /** 九键的键用 `sans-serif-medium`（{@link KeyFaceRole#nineKeyTypeface}），等宽皮肤用等宽字体，与样式通道给键帽的字体相同（ImeStyler）；画笔设成这副键盘的语言列表。 */
    public static KeyFaceMeasurer measurer(KeyFaceRole role, Inputs inputs) {
        return new PaintKeyFaceMeasurer(typeface(role, inputs), inputs.textLocales());
    }

    private static Typeface typeface(KeyFaceRole role, Inputs inputs) {
        if (role.bold()) return Typeface.create(inputs.monospaced() ? Typeface.MONOSPACE : Typeface.DEFAULT, Typeface.BOLD);
        if (inputs.monospaced()) return Typeface.MONOSPACE;
        return role.nineKeyTypeface() ? Typeface.create("sans-serif-medium", Typeface.NORMAL) : Typeface.DEFAULT;
    }
}
