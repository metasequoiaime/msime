package app.msime.android;

/** 拼音九键字母层的三向 flick：上、左、右依次输入这一键的前三个字母。 */
public final class NineKeyFlickPolicy {
    public static final int DEFAULT_THRESHOLD_DP = 24;
    public static final int MIN_THRESHOLD_DP = 14;
    public static final int MAX_THRESHOLD_DP = 48;
    public static final int THRESHOLD_STEP_DP = 2;
    public static final String PREFERENCE = "touch_nine_key_flick_threshold";
    public static final String UP_DIGIT_PREFERENCE = "android_nine_key_flick_up_digit";

    public enum Letter { NONE, FIRST, SECOND, THIRD }

    private NineKeyFlickPolicy() {}

    /** 合法的阈值：14–48 dp、步进 2，与 client-core 的 `TOUCH_NINE_KEY_FLICK_THRESHOLD_RANGE` 相同。 */
    public static boolean valid(int value) {
        return value >= MIN_THRESHOLD_DP && value <= MAX_THRESHOLD_DP
            && (value - MIN_THRESHOLD_DP) % THRESHOLD_STEP_DP == 0;
    }

    /** 共享偏好 {@link #PREFERENCE} 的原值读成阈值；缺字段、不是整数或不合规时是默认 24（client-core 保存时不写默认值，缺字段就是 24）。 */
    public static int threshold(Object stored) {
        if (stored instanceof Number number) {
            double value = number.doubleValue();
            int threshold = number.intValue();
            if (value == threshold && valid(threshold)) return threshold;
        }
        return DEFAULT_THRESHOLD_DP;
    }

    /** 组字中沿用点按，关闭字母滑动时空闲字母键也退回点按；标点键的空闲动作不变。 */
    public static boolean asTap(boolean composing, boolean enabled, String letters) {
        return composing || (!enabled && letters != null && !letters.isEmpty());
    }

    /** 返回方向对应的字母序号；下滑和字母不足的方向没有动作。 */
    public static Letter letter(float downX, float downY, float currentX, float currentY,
            String letters, float thresholdDp) {
        if (letters == null || letters.isEmpty() || !Float.isFinite(downX) || !Float.isFinite(downY)
                || !Float.isFinite(currentX) || !Float.isFinite(currentY) || !Float.isFinite(thresholdDp)
                || thresholdDp < 0) return Letter.NONE;
        float dx = currentX - downX;
        float dy = currentY - downY;
        float horizontal = Math.abs(dx);
        float vertical = Math.abs(dy);
        if (Math.max(horizontal, vertical) <= thresholdDp) return Letter.NONE;
        if (vertical >= horizontal) return dy < 0 ? pick(letters, 0) : Letter.NONE;
        return dx < 0 ? pick(letters, 1) : pick(letters, 2);
    }

    private static Letter pick(String letters, int index) {
        if (index >= letters.length()) return Letter.NONE;
        return switch (index) {
            case 0 -> Letter.FIRST;
            case 1 -> Letter.SECOND;
            default -> Letter.THIRD;
        };
    }

    public static String character(String letters, Letter letter) {
        if (letters == null || letter == Letter.NONE) return "";
        int index = switch (letter) {
            case FIRST -> 0;
            case SECOND -> 1;
            case THIRD -> 2;
            default -> -1;
        };
        return index >= 0 && index < letters.length() ? String.valueOf(letters.charAt(index)) : "";
    }
}
