package app.msime.android.policy;

import app.msime.android.KeyboardScheme;

/** 输入页双拼键盘布局入口的显示条件与当前布局文案。 */
public final class ShuangpinLayoutEntryPolicy {
    private ShuangpinLayoutEntryPolicy() {}

    /** 普通双拼方案才使用键盘页的 26、14、18 键布局选择，九键双拼另有独立方案页。 */
    public static boolean available(KeyboardScheme scheme) {
        return scheme != null && scheme.shuangpinProfile() != null;
    }

    public static String label(String layout) {
        if ("fourteen_key".equals(layout)) return "14 键";
        if ("eighteen_key".equals(layout)) return "18 键";
        return "26 键";
    }
}
