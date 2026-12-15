import app.msime.android.KeyboardShortcutIconPolicy;
import app.msime.android.KeyboardShortcutIconPolicy.Icon;

public final class KeyboardShortcutIconPolicySmoke {
    private static void check(boolean condition, String message) {
        if (!condition) throw new AssertionError(message);
    }

    public static void main(String[] args) {
        check(KeyboardShortcutIconPolicy.forLabel("设置") == Icon.SETTINGS,
            "settings glyph mapping");
        check(KeyboardShortcutIconPolicy.forLabel("回复") == Icon.REPLY,
            "reply glyph mapping");
        check(KeyboardShortcutIconPolicy.forLabel("☺") == Icon.EMOJI,
            "emoji glyph mapping");
        check(KeyboardShortcutIconPolicy.forLabel("表情") == Icon.EMOJI,
            "emoji label mapping");
        check(KeyboardShortcutIconPolicy.forLabel("常用语") == Icon.PHRASE,
            "phrase glyph mapping");
        check(KeyboardShortcutIconPolicy.forLabel("剪贴板") == Icon.CLIPBOARD,
            "clipboard glyph mapping");
        check(KeyboardShortcutIconPolicy.forLabel("输入方式") == Icon.SCHEME,
            "scheme glyph mapping");
        check(KeyboardShortcutIconPolicy.forLabel("语音") == Icon.VOICE,
            "voice glyph mapping");
        check(KeyboardShortcutIconPolicy.forLabel("皮肤") == Icon.SKIN,
            "skin glyph mapping");
        check(KeyboardShortcutIconPolicy.forLabel("收起") == Icon.DISMISS,
            "dismiss glyph mapping");
        check(KeyboardShortcutIconPolicy.forLabel("浮动键盘") == Icon.FLOATING,
            "floating keyboard glyph mapping");
        check(KeyboardShortcutIconPolicy.forLabel("文本编辑") == Icon.TEXT_EDIT,
            "text edit glyph mapping (#6351)");
        check(KeyboardShortcutIconPolicy.forLabel("本地输入") == Icon.LOCAL_INPUT,
            "本地输入按钮图标映射 (#12275)");
        check(KeyboardShortcutIconPolicy.forLabel("符") == Icon.SYMBOL,
            "长空格布局的顶栏符号入口");
        check(KeyboardShortcutIconPolicy.forLabel("随") == Icon.RANDOM_DIGITS
            && !KeyboardShortcutIconPolicy.materialGlyph(Icon.RANDOM_DIGITS), "随机数字使用汉字图标");
        for (Icon icon : new Icon[] {Icon.EMOJI, Icon.PHRASE, Icon.CLIPBOARD, Icon.SKIN,
                Icon.SCHEME, Icon.FLOATING, Icon.TEXT_EDIT, Icon.LOCAL_INPUT, Icon.DISMISS}) {
            check(KeyboardShortcutIconPolicy.materialGlyph(icon), "material toolbar glyph " + icon);
        }
        check(!KeyboardShortcutIconPolicy.materialGlyph(Icon.BOOKMARK), "bookmark keeps stroke glyph");
        // 键盘底栏：地球挨着 28 dp 的剪贴板，外圈和 28 dp 的表情图标一样是 70/3 dp。
        float globeBox = KeyboardShortcutIconPolicy.globeBoxBesideMaterialDp(28f);
        check(Math.abs(globeBox * KeyboardShortcutIconPolicy.GLOBE_RING_SHARE - 28f * 20f / 24f) < 1e-4f,
            "底栏地球外圈与 Material 圆形图标等大");
        check(globeBox * KeyboardShortcutIconPolicy.GLOBE_RING_SHARE > 40f * 0.62f * 0.75f + 4f,
            "底栏地球比按 40 dp 短边比例画的大一圈");
        boolean rejected = false;
        try { KeyboardShortcutIconPolicy.forLabel("未知"); }
        catch (IllegalArgumentException expected) { rejected = true; }
        check(rejected, "unknown shortcut labels rejected");
        System.out.println("Android shortcut bar: glyph mappings passed");
    }
}
