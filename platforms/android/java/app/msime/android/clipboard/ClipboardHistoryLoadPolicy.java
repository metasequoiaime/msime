package app.msime.android.clipboard;

/** 剪贴板历史异步读取的代次和界面状态规则。 */
public final class ClipboardHistoryLoadPolicy {
    private ClipboardHistoryLoadPolicy() { }

    public static boolean accepts(long request, long current, boolean panelOpen, boolean localTab) {
        return request == current && panelOpen && localTab;
    }

    public static String status(boolean loading) {
        return loading ? "正在加载剪贴板历史" : "历史记录或分类无法读取，请稍后重试";
    }
}
