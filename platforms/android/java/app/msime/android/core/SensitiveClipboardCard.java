package app.msime.android;

/** 当前系统剪贴板中被密码管理器标记为敏感的条目：只显示掩码，点按粘贴，不写入历史。 */
final class SensitiveClipboardCard {
    static final String MASKED_TEXT = "••••••";
    static final String META = "当前剪贴板 · 不保存";
    static final String DESCRIPTION = "当前剪贴板中的敏感内容，点按粘贴，不保存";

    private SensitiveClipboardCard() { }

    static boolean available(MSIMEInputService.PrimaryClip clip) {
        return clip != null && clip.sensitive();
    }
}
