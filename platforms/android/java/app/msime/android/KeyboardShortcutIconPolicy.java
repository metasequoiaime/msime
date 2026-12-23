package app.msime.android;

/** Android 工具栏按钮的固定图标映射。 */
public final class KeyboardShortcutIconPolicy {
    /**
     * `BOOKMARK` 不在快捷栏上，是回复面板里的模板入口，所以 {@link #forLabel} 不映射它。
     *
     * <p>`PHRASE`、`CLIPBOARD`、`SCHEME` 是新设计工具栏上的常用语、剪贴板、输入方式；它们与 `EMOJI`、`SKIN`、`DISMISS` 一起由 {@link KeyboardShortcutButton} 按设计的 Material 实心图标绘制。
     */
    public enum Icon { SETTINGS, REPLY, EMOJI, VOICE, SKIN, DISMISS, GLOBE, BOOKMARK, PHRASE, CLIPBOARD, SCHEME, FLOATING, TEXT_EDIT, LOCAL_INPUT, UNDO, REDO, SYMBOL, RANDOM_DIGITS, EDIT_ACTION, ONE_HAND }

    private KeyboardShortcutIconPolicy() {}

    public static Icon forLabel(String label) {
        return switch (label) {
            case "设置" -> Icon.SETTINGS;
            case "回复" -> Icon.REPLY;
            case "☺", "表情" -> Icon.EMOJI;
            case "语音" -> Icon.VOICE;
            case "皮肤" -> Icon.SKIN;
            case "收起" -> Icon.DISMISS;
            case "切换" -> Icon.GLOBE;
            case "常用语" -> Icon.PHRASE;
            case "剪贴板" -> Icon.CLIPBOARD;
            case "输入方式" -> Icon.SCHEME;
            case "浮动键盘" -> Icon.FLOATING;
            case "文本编辑" -> Icon.TEXT_EDIT;
            case "本地输入" -> Icon.LOCAL_INPUT;
            case "单手模式" -> Icon.ONE_HAND;
            case "全选", "剪切", "复制", "粘贴" -> Icon.EDIT_ACTION;
            case "撤销" -> Icon.UNDO;
            case "重做" -> Icon.REDO;
            case "符" -> Icon.SYMBOL;
            case "随", "随机数字" -> Icon.RANDOM_DIGITS;
            default -> throw new IllegalArgumentException("No shortcut icon for: " + label);
        };
    }

    /** 地球描边画在 100 格的方框里：外圈直径 68，加上 7 格描边，占方框的 75%。 */
    public static final float GLOBE_RING_SHARE = 75f / 100f;

    /** Material 图标里圆形图案的基准线：24 格里直径 20，表情图标就是这么大。 */
    public static final float MATERIAL_CIRCLE_SHARE = 20f / 24f;

    /**
     * 地球和 {@code materialDp} 大的 Material 图标并排时，地球描边方框的边长（dp）。
     *
     * <p>外圈落在 Material 的圆形基准线上，和同尺寸的表情图标一样大。键盘底栏里地球挨着 28 dp 的剪贴板，按触控区短边的比例画只有约 19 dp，明显小一圈。
     */
    public static float globeBoxBesideMaterialDp(float materialDp) {
        return materialDp * MATERIAL_CIRCLE_SHARE / GLOBE_RING_SHARE;
    }

    /** 这个图标是否按设计的 Material 实心图标（24 dp）绘制；为假的沿用旧的描边画法。 */
    public static boolean materialGlyph(Icon icon) {
        return switch (icon) {
            case EMOJI, PHRASE, CLIPBOARD, SKIN, SCHEME, FLOATING, TEXT_EDIT, LOCAL_INPUT, DISMISS, ONE_HAND -> true;
            case SETTINGS, REPLY, VOICE, GLOBE, BOOKMARK, UNDO, REDO, SYMBOL, RANDOM_DIGITS, EDIT_ACTION -> false;
        };
    }
}
