package app.msime.android;

import app.msime.android.clipboard.ClipboardHistoryLoadPolicy;

/** 剪贴板历史异步读取只接受当前面板和本机页的结果。 */
public final class ClipboardHistoryLoadPolicySmoke {
    private ClipboardHistoryLoadPolicySmoke() { }

    public static void main(String[] args) {
        check(ClipboardHistoryLoadPolicy.accepts(4, 4, true, true), "当前本机面板应接受读取结果");
        check(!ClipboardHistoryLoadPolicy.accepts(3, 4, true, true), "旧代次结果必须丢弃");
        check(!ClipboardHistoryLoadPolicy.accepts(4, 4, false, true), "面板已关闭时必须丢弃结果");
        check(!ClipboardHistoryLoadPolicy.accepts(4, 4, true, false), "切到云端后必须丢弃本机结果");
        check(ClipboardHistoryLoadPolicy.status(true).contains("正在加载"), "读取期间应显示加载状态");
        check(ClipboardHistoryLoadPolicy.status(false).contains("无法读取"), "读取失败应显示失败状态");
    }

    private static void check(boolean condition, String message) {
        if (!condition) throw new AssertionError(message);
    }
}
