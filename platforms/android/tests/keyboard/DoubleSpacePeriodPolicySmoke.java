import app.msime.android.policy.DoubleSpacePeriodPolicy;

/** 覆盖双击空格输入句号的时序、全角空格拒绝和前文边界。 */
public final class DoubleSpacePeriodPolicySmoke {
    public static void main(String[] args) {
        long now = 10_000L;
        check(!DoubleSpacePeriodPolicy.matches(false, now, now - 1), "关闭开关时不触发");
        check(!DoubleSpacePeriodPolicy.matches(true, now, 0), "第一次空格不触发");
        check(DoubleSpacePeriodPolicy.replacement(true, now, now - 100, true, false).equals("。"),
            "中文双击空格替换为中文句号");
        check(DoubleSpacePeriodPolicy.replacement(true, now, now - 100, true, true).equals(". "),
            "英文双击空格替换为英文句号加空格");
        check(DoubleSpacePeriodPolicy.replacement(true, now, now - 100, false, false) == null,
            "光标前不是可替换空格时不删除文本");
        check(DoubleSpacePeriodPolicy.replacement(true, now, now - 100, false, true) == null,
            "非普通空格不视为第一次敲击");
        check(DoubleSpacePeriodPolicy.matches(true, now, now - 500), "500 毫秒边界内触发");
        check(!DoubleSpacePeriodPolicy.matches(true, now, now - 501), "超过 500 毫秒不触发");
        check(!DoubleSpacePeriodPolicy.matches(true, now - 1, now), "时钟回退不触发");
        check(DoubleSpacePeriodPolicy.canArm(" "), "半角空格允许进入等待");
        check(!DoubleSpacePeriodPolicy.canArm("\u3000"), "全角空格不进入等待");
        check(!DoubleSpacePeriodPolicy.canArm(""), "空文本不进入等待");
        check(!DoubleSpacePeriodPolicy.canArm(null), "null 不进入等待");
        check(DoubleSpacePeriodPolicy.isReplaceableSpaceContext("好 "), "中文字符后接半角空格允许替换");
        check(DoubleSpacePeriodPolicy.isReplaceableSpaceContext("a "), "英文字符后接半角空格允许替换");
        check(DoubleSpacePeriodPolicy.isReplaceableSpaceContext("\uDE00 "), "代理对低位后接半角空格允许替换");
        check(!DoubleSpacePeriodPolicy.isReplaceableSpaceContext(null), "读不到前文时不替换");
        check(!DoubleSpacePeriodPolicy.isReplaceableSpaceContext(""), "空前文时不替换");
        check(!DoubleSpacePeriodPolicy.isReplaceableSpaceContext(" "), "行首单独空格不替换");
        check(!DoubleSpacePeriodPolicy.isReplaceableSpaceContext("  "), "连续两个空格不替换");
        check(!DoubleSpacePeriodPolicy.isReplaceableSpaceContext("\n "), "换行后单独空格不替换");
        check(!DoubleSpacePeriodPolicy.isReplaceableSpaceContext("好\u3000"), "全角空格结尾不替换");
        for (char mark : "。，、；：？！….,;:?!".toCharArray()) {
            check(!DoubleSpacePeriodPolicy.isReplaceableSpaceContext(mark + " "), "已有标点后不再补句号");
        }
        check(DoubleSpacePeriodPolicy.isReplaceableSpaceContext("） "), "右括号后仍可补句号");
        System.out.println("double space period policy smoke passed");
    }

    private static void check(boolean value, String message) {
        if (!value) throw new AssertionError(message);
    }
}
