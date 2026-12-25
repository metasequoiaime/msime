package app.msime.android.policy;

/** 双击空格句号的纯时序与前文判断；输入法宿主负责确认前一次空格确实已上屏且未发生其他编辑。 */
public final class DoubleSpacePeriodPolicy {
    public static final long DOUBLE_TAP_TIMEOUT_MS = 500L;
    /** 这些标点后面已经不缺句号，与共享核心 `double_space_period` 用同一张表。 */
    private static final String MARKS_BEFORE_NO_PERIOD = "。，、；：？！….,;:?!";

    private DoubleSpacePeriodPolicy() {}

    /** 只有刚上屏的是单个半角空格时才允许进入双击等待，避免全角空格或其他文本误触发。 */
    public static boolean canArm(String committedText) {
        return " ".equals(committedText);
    }

    /** 只有紧邻光标前是半角空格、且它前面是正文字符时才允许替换为句号，避免行首、连续缩进空格或已有标点后误触发。 */
    public static boolean isReplaceableSpaceContext(CharSequence textBeforeCursor) {
        if (textBeforeCursor == null || textBeforeCursor.length() < 2) return false;
        int last = textBeforeCursor.length() - 1;
        char preceding = textBeforeCursor.charAt(last - 1);
        return textBeforeCursor.charAt(last) == ' ' && !Character.isWhitespace(preceding)
            && MARKS_BEFORE_NO_PERIOD.indexOf(preceding) < 0;
    }

    public static boolean matches(boolean enabled, long now, long previous) {
        return enabled && previous > 0 && now >= previous
            && now - previous <= DOUBLE_TAP_TIMEOUT_MS;
    }

    public static String replacement(boolean enabled, long now, long previous,
                                     boolean previousCharacterIsSpace, boolean english) {
        return matches(enabled, now, previous) && previousCharacterIsSpace
            ? (english ? ". " : "。") : null;
    }
}
