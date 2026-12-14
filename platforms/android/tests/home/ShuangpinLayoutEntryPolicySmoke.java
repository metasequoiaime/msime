package app.msime.android;

import app.msime.android.policy.ShuangpinLayoutEntryPolicy;

/** 输入页双拼键盘布局入口的显示条件和行尾文案。 */
public final class ShuangpinLayoutEntryPolicySmoke {
    public static void main(String[] arguments) {
        check(ShuangpinLayoutEntryPolicy.available(KeyboardScheme.XIAOHE), "普通双拼显示布局入口");
        check(!ShuangpinLayoutEntryPolicy.available(KeyboardScheme.NINE_KEY_SHUANGPIN), "九键双拼使用独立入口");
        check(!ShuangpinLayoutEntryPolicy.available(KeyboardScheme.QUANPIN), "当前为全拼时隐藏双拼布局入口");
        check(!ShuangpinLayoutEntryPolicy.available(KeyboardScheme.WUBI), "当前为五笔时隐藏双拼布局入口");
        check(!ShuangpinLayoutEntryPolicy.available(null), "没有当前方案时隐藏入口");
        check("26 键".equals(ShuangpinLayoutEntryPolicy.label("twenty_six_key")), "默认布局显示 26 键");
        check("14 键".equals(ShuangpinLayoutEntryPolicy.label("fourteen_key")), "十四键布局文案");
        check("18 键".equals(ShuangpinLayoutEntryPolicy.label("eighteen_key")), "十八键布局文案");
        check("26 键".equals(ShuangpinLayoutEntryPolicy.label(null)), "未知布局回退到 26 键");
        System.out.println("ShuangpinLayoutEntryPolicySmoke ok");
    }

    private static void check(boolean condition, String message) {
        if (!condition) throw new AssertionError(message);
    }
}
