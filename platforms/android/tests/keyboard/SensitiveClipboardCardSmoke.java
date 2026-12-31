package app.msime.android;

/** 系统标为敏感的当前剪贴板才显示掩码卡片；普通内容与空内容不重复显示。 */
public final class SensitiveClipboardCardSmoke {
    private static void check(boolean value, String message) {
        if (!value) throw new AssertionError(message);
    }

    public static void main(String[] args) {
        check(!SensitiveClipboardCard.available(null), "没有剪贴板内容时不显示掩码卡片");
        check(!SensitiveClipboardCard.available(new MSIMEInputService.PrimaryClip("830294", 0, false)),
            "未标为敏感的内容仍走本机历史，不重复显示掩码卡片");
        check(SensitiveClipboardCard.available(new MSIMEInputService.PrimaryClip("830294", 0, true)),
            "标为敏感的当前剪贴板要显示掩码卡片");
        check(!SensitiveClipboardCard.MASKED_TEXT.contains("830294"), "掩码不能包含明文");
        check(!SensitiveClipboardCard.META.contains("830294"), "说明不能包含明文");
        System.out.println("Sensitive clipboard card: masking and sensitivity rules passed");
    }
}
