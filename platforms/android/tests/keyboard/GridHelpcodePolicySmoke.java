import app.msime.android.GridHelpcodePolicy;

/** 十四／十八键网格辅助码在键盘上的规则：字母键改送什么、上滑分词键的判定、明确选字面前怎样结束组字、返回键和读屏。 */
public final class GridHelpcodePolicySmoke {
    public static void main(String[] args) {
        // 操作号与 msime_client.h 的 msime_client_grid_helpcode 一致。
        check(GridHelpcodePolicy.BEGIN == 0 && GridHelpcodePolicy.EXACT == 1
            && GridHelpcodePolicy.CLEAR == 2 && GridHelpcodePolicy.GROUP == 3, "操作号与 C 接口一致");

        check(GridHelpcodePolicy.letterOp("", 'a') == GridHelpcodePolicy.NONE, "没有分隔符时字母键照旧走网格键");
        check(GridHelpcodePolicy.letterOp(null, 'W') == GridHelpcodePolicy.NONE, "缺视图时照旧");
        check(GridHelpcodePolicy.letterOp("|", 'a') == GridHelpcodePolicy.GROUP, "放下分隔符后小写送整组");
        check(GridHelpcodePolicy.letterOp("|A", 'W') == GridHelpcodePolicy.EXACT, "横滑的大写送确定字母");

        check(!GridHelpcodePolicy.entrySwipe(0, -24), "阈值内仍是点按");
        check(GridHelpcodePolicy.entrySwipe(0, -25), "上滑过阈值进入");
        check(!GridHelpcodePolicy.entrySwipe(0, 40), "下滑不进入");
        check(!GridHelpcodePolicy.entrySwipe(30, -30), "斜向滑动不进入");
        check(GridHelpcodePolicy.entrySwipe(10, -30), "明显向上允许少量横移");
        check(!GridHelpcodePolicy.entrySwipe(Float.NaN, -40)
            && !GridHelpcodePolicy.entrySwipe(0, Float.NEGATIVE_INFINITY), "无效坐标不进入");
        check(GridHelpcodePolicy.tapBeginsHelpcode(true, true, "ni", ""), "十八键输入两码后点按进入辅助码");
        check(!GridHelpcodePolicy.tapBeginsHelpcode(false, true, "ni", ""), "十四键点按仍是分词");
        check(!GridHelpcodePolicy.tapBeginsHelpcode(true, true, "n", ""), "只有一码时点按仍是分词");
        check(!GridHelpcodePolicy.tapBeginsHelpcode(true, true, "n'", ""), "一码加分词符不算两码");
        check(!GridHelpcodePolicy.tapBeginsHelpcode(true, false, "ni", ""), "辅助码不可用时点按仍是分词");
        check(!GridHelpcodePolicy.tapBeginsHelpcode(true, true, "ni", "|A"), "已经进入辅助码时不重复进入");

        check(!GridHelpcodePolicy.holdsEnter("", 0), "没有分隔符时回车照旧");
        check(!GridHelpcodePolicy.holdsEnter("|AE", 3), "有候选时回车照旧按首选结束");
        check(GridHelpcodePolicy.holdsEnter("|AE", 0), "筛空时回车留着组字");
        check(!GridHelpcodePolicy.holdsEnter("|", 0), "只有分隔符时没有筛选，回车照旧原样上屏，与空格一致");
        check(!GridHelpcodePolicy.holdsEnter(null, 0), "缺视图时照旧");

        check(GridHelpcodePolicy.backClears("|A", true, false), "第一次返回清辅助码");
        check(!GridHelpcodePolicy.backClears("", true, false), "没有分隔符时照旧收起键盘");
        check(!GridHelpcodePolicy.backClears("|A", false, false), "键盘没显示时不接管");
        check(!GridHelpcodePolicy.backClears("|A", true, true), "面板开着时返回先给面板");

        check(GridHelpcodePolicy.cornerHint(true).equals("辅") && GridHelpcodePolicy.cornerHint(false).isEmpty(),
            "只有能用时画角标");
        check(GridHelpcodePolicy.separatorDescription("分词", true, true).equals("分词；输入两码后点按或上滑输入辅助码")
            && GridHelpcodePolicy.separatorDescription("分词", true, false).equals("分词；上滑输入辅助码")
            && GridHelpcodePolicy.separatorDescription("分词", true).equals("分词；上滑输入辅助码")
            && GridHelpcodePolicy.separatorDescription("分词", false, true).equals("分词"), "读屏区分十四键与十八键");
        check(GridHelpcodePolicy.choiceDescription("aE").equals("选择辅助码 aE"), "整串解释不读成拼音");
        check(GridHelpcodePolicy.reading("ni'hao", "|[AS]").equals("ni'hao|[AS]")
            && GridHelpcodePolicy.reading("ni'hao", "").equals("ni'hao")
            && GridHelpcodePolicy.reading(null, "|").equals("|"), "读音行接上辅助码显示");
        System.out.println("Android grid helpcode policy: passed");
    }

    private static void check(boolean condition, String message) {
        if (!condition) throw new AssertionError(message);
    }
}
