package app.msime.android;

import java.util.List;

/** 排列容错、隐藏后保留身份和边界移动的纯规则回归。 */
public final class ToolbarOrderPolicySmoke {
    public static void main(String[] args) {
        List<ToolbarOrderPolicy.Item> defaults = ToolbarOrderPolicy.DEFAULT_ORDER;
        check(ToolbarOrderPolicy.ordered(null).equals(defaults), "missing order defaults");
        check(ToolbarOrderPolicy.ordered("").equals(defaults), "empty order defaults");
        check(ToolbarOrderPolicy.ordered("unknown,emoji,emoji").equals(defaults), "unknown and duplicates skipped");
        List<ToolbarOrderPolicy.Item> custom = ToolbarOrderPolicy.ordered("text_edit,skin,emoji,skin,unknown");
        check(custom.equals(List.of(ToolbarOrderPolicy.Item.TEXT_EDIT, ToolbarOrderPolicy.Item.SKIN,
            ToolbarOrderPolicy.Item.EMOJI, ToolbarOrderPolicy.Item.PHRASE, ToolbarOrderPolicy.Item.CLIPBOARD,
            ToolbarOrderPolicy.Item.SCHEME, ToolbarOrderPolicy.Item.FLOATING,
            ToolbarOrderPolicy.Item.UNDO, ToolbarOrderPolicy.Item.REDO, ToolbarOrderPolicy.Item.VOICE,
            ToolbarOrderPolicy.Item.RANDOM_DIGITS, ToolbarOrderPolicy.Item.DISMISS,
            ToolbarOrderPolicy.Item.SELECT_ALL, ToolbarOrderPolicy.Item.CUT,
            ToolbarOrderPolicy.Item.COPY, ToolbarOrderPolicy.Item.PASTE,
            ToolbarOrderPolicy.Item.LOCAL_INPUT, ToolbarOrderPolicy.Item.ONE_HAND)),
            "missing items append in default order");
        // 新增按钮按引入顺序补在末尾，已有工具保持原顺序和开关归属。
        check(defaults.get(10) == ToolbarOrderPolicy.Item.RANDOM_DIGITS, "随机数字原位置不变");
        check(defaults.get(11) == ToolbarOrderPolicy.Item.DISMISS, "收起键盘原位置不变");
        check(defaults.get(16) == ToolbarOrderPolicy.Item.LOCAL_INPUT, "本地输入原位置不变");
        check(defaults.get(defaults.size() - 1) == ToolbarOrderPolicy.Item.ONE_HAND, "单手模式入口补在工具栏末尾");
        check(!AndroidLocalSettings.defaults().bool(AndroidLocalSettings.TOOLBAR_ONE_HAND), "单手模式入口默认关闭");
        check(!AndroidLocalSettings.spec(AndroidLocalSettings.TOOLBAR_ONE_HAND).synced, "单手模式入口只在本机");
        check(ToolbarPinnedPolicy.item("one_hand") == ToolbarOrderPolicy.Item.ONE_HAND, "单手模式可以常驻");
        check(KeyboardShortcutIconPolicy.forLabel(ToolbarOrderPolicy.Item.ONE_HAND.label) == KeyboardShortcutIconPolicy.Icon.ONE_HAND
            && KeyboardShortcutIconPolicy.materialGlyph(KeyboardShortcutIconPolicy.Icon.ONE_HAND), "单手模式按钮与功能面板用同一图标");
        check(!AndroidLocalSettings.defaults().bool(AndroidLocalSettings.TOOLBAR_RANDOM_DIGITS), "随机数字入口默认关闭");
        check(!AndroidLocalSettings.defaults().bool(AndroidLocalSettings.TOOLBAR_LOCAL_INPUT), "本地输入入口默认关闭");
        check(ToolbarOrderPolicy.Item.VOICE.id.equals("voice") && ToolbarOrderPolicy.Item.VOICE.label.equals("语音")
            && ToolbarOrderPolicy.Item.VOICE.preferenceKey.equals("touch_voice_shortcut"), "voice identity and switch");
        String legacy = "redo,undo,text_edit,floating,scheme,skin,clipboard,phrase,emoji";
        List<ToolbarOrderPolicy.Item> upgraded = ToolbarOrderPolicy.ordered(legacy);
        String additions = ",voice,random_digits,dismiss,select_all,cut,copy,paste,local_input,one_hand";
        check(ToolbarOrderPolicy.format(upgraded).equals(legacy + additions), "a stored order from before voice keeps its order and gains newer buttons");
        check(ToolbarOrderPolicy.normalize(legacy).equals(legacy + additions), "normalizing a pre-voice order appends newer buttons");
        check(ToolbarOrderPolicy.ordered("voice,emoji,voice").get(0) == ToolbarOrderPolicy.Item.VOICE
            && ToolbarOrderPolicy.ordered("voice,emoji,voice").size() == defaults.size(), "voice can lead and is not duplicated");
        check(ToolbarOrderPolicy.ordered(ToolbarOrderPolicy.format(custom)).equals(custom), "stable IDs round trip");
        check(ToolbarOrderPolicy.ordered(" skin , clipboard ").get(0) == ToolbarOrderPolicy.Item.SKIN, "whitespace accepted");
        check(ToolbarOrderPolicy.normalize("x".repeat(513)) == null, "oversized writes rejected");
        check(ToolbarOrderPolicy.ordered("x".repeat(513)).equals(defaults), "oversized reads default");
        check(ToolbarOrderPolicy.normalize(null) == null, "null writes rejected");
        check(ToolbarOrderPolicy.move(custom, custom.get(0), -1).equals(custom), "first stays inside bounds");
        check(ToolbarOrderPolicy.move(custom, custom.get(custom.size() - 1), 1).equals(custom), "last stays inside bounds");
        List<ToolbarOrderPolicy.Item> moved = ToolbarOrderPolicy.move(defaults, ToolbarOrderPolicy.Item.SKIN, -1);
        check(moved.get(2) == ToolbarOrderPolicy.Item.SKIN && moved.get(3) == ToolbarOrderPolicy.Item.CLIPBOARD,
            "move preserves neighboring identities");
        check(defaults.get(2) == ToolbarOrderPolicy.Item.CLIPBOARD, "move leaves source intact");
        boolean immutable = false;
        try { moved.clear(); } catch (UnsupportedOperationException expected) { immutable = true; }
        check(immutable, "returned order is immutable");
        check(AndroidLocalSettings.defaults().text(AndroidLocalSettings.TOOLBAR_ORDER)
            .equals(ToolbarOrderPolicy.format(defaults)), "registered default matches visible toolbar");
        check(!AndroidLocalSettings.spec(AndroidLocalSettings.TOOLBAR_ORDER).synced, "order stays local");
        check(AndroidLocalSettings.spec(AndroidLocalSettings.TOOLBAR_ORDER).accept(42) == null, "wrong type rejected");
        String prefix = "paste,cut,copy,select_all";
        check(ToolbarOrderPolicy.normalize(prefix + ",cut").startsWith(prefix + ",emoji,"), "编辑动作可排序并去重");
        for (String id : prefix.split(",")) {
            ToolbarOrderPolicy.Item item = ToolbarPinnedPolicy.item(id);
            check(item.id.equals(id) && item.editAction != null && TextEditPanelModel.contextMenuAction(item.editAction) != 0,
                id + " 可以常驻并映射到编辑器菜单");
            check(item.preferenceKey.equals("platform.android.toolbar_" + id)
                && !AndroidLocalSettings.defaults().bool(item.preferenceKey)
                && !AndroidLocalSettings.spec(item.preferenceKey).synced, id + " 是默认关闭的独立本地开关");
            check(!item.editEnabled(false, false) && item.editEnabled(true, false)
                && item.editEnabled(true, true) == (id.equals("paste") || id.equals("select_all")), id + " 输入框限制");
            check(KeyboardShortcutIconPolicy.forLabel(item.label) == KeyboardShortcutIconPolicy.Icon.EDIT_ACTION,
                id + " 使用面板同名键面");
        }
        System.out.println("ToolbarOrderPolicySmoke ok");
    }

    private static void check(boolean condition, String message) {
        if (!condition) throw new AssertionError(message);
    }
}
