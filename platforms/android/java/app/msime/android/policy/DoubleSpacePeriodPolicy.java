package app.msime.android.policy;

/** 双击空格句号的纯时序判断；输入法宿主负责确认前一次空格确实已上屏。 */
public final class DoubleSpacePeriodPolicy {
    public static final long DOUBLE_TAP_TIMEOUT_MS = 500L;

    private DoubleSpacePeriodPolicy() {}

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
