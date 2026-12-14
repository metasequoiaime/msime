package app.msime.android;

/** 字母键面与实际送入引擎的大小写分开处理。 */
public final class LetterKeyFacePolicy {
    private LetterKeyFacePolicy() { }

    public static final String UPPER = "upper";
    public static final String LOWER = "lower";
    public static final String FOLLOW_SHIFT = "shift";

    /** 缺省保留中文大写键面；中文 26 键可通过 {@code keyCase} 选择大写（{@link #UPPER}）、固定小写（{@link #LOWER}）或跟随 Shift（{@link #FOLLOW_SHIFT}），未知或空值回落到大写。英文、日语罗马字、越南语、藏文和本地输入模式不读中文外观偏好，只看实际输入的大小写（{@link #typesUppercase}）。 */
    public static boolean displaysUppercase(boolean chineseMode, boolean japanese,
            boolean localMode, boolean shifted) {
        return displaysUppercase(chineseMode, japanese, localMode, shifted, UPPER);
    }

    public static boolean displaysUppercase(boolean chineseMode, boolean japanese,
            boolean localMode, boolean shifted, String keyCase) {
        if (chineseMode && !japanese && !localMode) {
            if (LOWER.equals(keyCase)) return false;
            if (FOLLOW_SHIFT.equals(keyCase)) return shifted;
            return true;
        }
        return typesUppercase(chineseMode, localMode, shifted);
    }

    /** 下一键是否真的输入大写：按了 Shift 时 type() 送的是大写，中文模式下也一样（Shift 在辅助码、字母组词里不切英文而是锁大写）。唯一的例外是中文的本地输入模式：那里按字面输入，不当作大写。 */
    static boolean typesUppercase(boolean chineseMode, boolean localMode, boolean shifted) {
        return shifted && !(chineseMode && localMode);
    }

    public static String face(String lowercase, boolean chineseMode, boolean japanese,
            boolean localMode, boolean shifted) {
        return face(lowercase, chineseMode, japanese, localMode, shifted, UPPER);
    }

    public static String face(String lowercase, boolean chineseMode, boolean japanese,
            boolean localMode, boolean shifted, String keyCase) {
        if (lowercase == null || lowercase.isEmpty()) return "";
        return displaysUppercase(chineseMode, japanese, localMode, shifted, keyCase)
            ? TextPolicy.uppercase(lowercase) : TextPolicy.lowercase(lowercase);
    }

    /** 无障碍描述只跟输入的大小写走，不跟键面：下一键真的输入大写时读「大写 N」，其他情况（包括中文模式画成大写的键面）读「字母 N」。 */
    public static String accessibilityLabel(String lowercase, boolean chineseMode,
            boolean localMode, boolean shifted) {
        if (lowercase == null || lowercase.isEmpty()) return "字母";
        String uppercase = TextPolicy.uppercase(lowercase);
        return (typesUppercase(chineseMode, localMode, shifted) ? "大写 " : "字母 ") + uppercase;
    }
}
