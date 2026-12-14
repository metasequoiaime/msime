package app.msime.android;

import java.util.Map;

public final class AppFloatingKeyboardSmoke {
    private static final String GAME = "example.game";
    private static final String CHAT = "example.chat";
    private static final String MEMORY = AndroidLocalSettings.FLOATING_KEYBOARD_PER_APP;
    private static final String APPS = AndroidLocalSettings.FLOATING_KEYBOARD_APPS;

    public static void main(String[] args) {
        AndroidLocalSettings.Snapshot settings = AndroidLocalSettings.defaults();
        check(!settings.bool(MEMORY) && settings.text(APPS).isEmpty(), "默认关闭且没有记录");
        settings = settings.withEdits(Map.of(MEMORY, true));
        check(!AppFloatingKeyboard.enabled(settings, GAME), "未选过时使用全局停靠");
        String saved = AppFloatingKeyboard.remember(settings, GAME, true);
        settings = settings.withEdits(Map.of(APPS, saved));
        check(!saved.contains(GAME), "不保存包名原文");
        check(!AppFloatingKeyboard.enabled(settings, CHAT), "游戏开启浮动不影响聊天");
        check(AppFloatingKeyboard.enabled(settings, GAME), "回到游戏恢复浮动");
        check(AppFloatingKeyboard.remember(settings, "", true) == null, "空包名不写入");
        check(!settings.synced().containsKey(MEMORY) && !settings.synced().containsKey(APPS)
            && !LocalBackupPolicy.backsUpLocalSetting(APPS), "记录留在本机");
        check(AppFloatingKeyboard.normalize("broken") == null
            && AppFloatingKeyboard.normalize(saved + "," + saved) == null, "坏记录和重复记录拒绝写入");
        settings = settings.withEdits(Map.of(APPS, AppFloatingKeyboard.remember(settings, CHAT, false),
            AndroidLocalSettings.FLOATING_KEYBOARD, true));
        check(!AppFloatingKeyboard.enabled(settings, CHAT) && AppFloatingKeyboard.enabled(settings, "example.new"),
            "明确停靠不跟随之后的全局改动");
        check(AppFloatingKeyboard.enabled(settings.withEdits(Map.of(MEMORY, false)), CHAT), "关闭记忆恢复全局值");
        settings = settings.withEdits(Map.of(APPS, AppFloatingKeyboard.remember(settings, GAME, false)));
        check(!AppFloatingKeyboard.enabled(settings, GAME), "停靠覆盖先前的浮动");
        check(!FloatingKeyboardPolicy.active(AppFloatingKeyboard.enabled(settings, "example.new"), true, false, false)
            && FloatingKeyboardPolicy.active(AppFloatingKeyboard.enabled(settings, GAME), true, true, false),
            "横屏自动浮动仍优先");
        check(!FloatingKeyboardPolicy.active(AppFloatingKeyboard.enabled(settings, GAME), true, true, true),
            "外接键盘时保持停靠");
        for (int i = 0; i < 128; i++) {
            settings = settings.withEdits(Map.of(APPS, AppFloatingKeyboard.remember(settings, "example.app" + i, false)));
        }
        check(AppFloatingKeyboard.enabled(settings, GAME) && !AppFloatingKeyboard.enabled(settings, "example.app127"),
            "达到上限时最早手动修改的应用回到全局值，最新选择保留");
        System.out.println("AppFloatingKeyboardSmoke passed");
    }

    private static void check(boolean ok, String message) {
        if (!ok) throw new AssertionError(message);
    }
}
