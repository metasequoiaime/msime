package app.msime.android;

/** 拼音九键字母层的 flick 方向、判定距离和默认行为。 */
public final class NineKeyFlickPolicy {
    public static final int DEFAULT_THRESHOLD_DP = 24;
    public static final int MIN_THRESHOLD_DP = 14;
    public static final int MAX_THRESHOLD_DP = 64;
    public static final int THRESHOLD_STEP_DP = 2;
    public static final String PREFERENCE = "touch_nine_key_flick_threshold";
    public static final String UP_DIGIT_PREFERENCE = "android_nine_key_flick_up_digit";

    public static final String PINYIN_PREFERENCE = "android_nine_key_flick_pinyin";
    public static final String LAYOUT_PREFERENCE = "android_nine_key_flick_layout";

    public enum Letter {
        NONE(-1), FIRST(0), SECOND(1), THIRD(2), FOURTH(3);

        private final int index;

        Letter(int index) { this.index = index; }
    }

    public enum Layout {
        STANDARD("standard", "默认"),
        IOS("ios", "iOS 风格"),
        GBOARD("gboard", "Gboard 风格");

        private final String value;
        private final String label;

        Layout(String value, String label) {
            this.value = value;
            this.label = label;
        }

        public String value() { return value; }
        public String label() { return label; }

        public static Layout from(String value) {
            for (Layout layout : values()) {
                if (layout.value.equals(value)) return layout;
            }
            return STANDARD;
        }
    }

    private NineKeyFlickPolicy() {}

    /** 合法的阈值：14–64 dp、步进 2，与 client-core 的 `TOUCH_NINE_KEY_FLICK_THRESHOLD_RANGE` 相同。 */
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

    /** 按默认方向返回对应字母。 */
    public static Letter letter(float downX, float downY, float currentX, float currentY,
            String letters, float thresholdDp) {
        return letter(downX, downY, currentX, currentY, letters, thresholdDp, Layout.STANDARD);
    }

    /** 返回方向对应的字母序号；没有对应字母的方向不产生输入。 */
    public static Letter letter(float downX, float downY, float currentX, float currentY,
            String letters, float thresholdDp, Layout layout) {
        if (letters == null || letters.isEmpty() || !Float.isFinite(downX) || !Float.isFinite(downY)
                || !Float.isFinite(currentX) || !Float.isFinite(currentY) || !Float.isFinite(thresholdDp)
                || thresholdDp < 0) return Letter.NONE;
        float dx = currentX - downX;
        float dy = currentY - downY;
        float horizontal = Math.abs(dx);
        float vertical = Math.abs(dy);
        if (Math.max(horizontal, vertical) <= thresholdDp) return Letter.NONE;
        boolean gboardFour = layout == Layout.GBOARD && letters.length() == 4;
        Letter letter;
        if (vertical >= horizontal) {
            if (dy < 0) {
                letter = layout == Layout.STANDARD ? Letter.FIRST : Letter.SECOND;
            } else {
                letter = switch (layout) {
                    case STANDARD -> Letter.NONE;
                    case IOS -> Letter.FOURTH;
                    case GBOARD -> gboardFour ? Letter.THIRD : Letter.NONE;
                };
            }
        } else if (dx < 0) {
            letter = layout == Layout.STANDARD ? Letter.SECOND : Letter.FIRST;
        } else {
            letter = gboardFour ? Letter.FOURTH : Letter.THIRD;
        }
        return letter.index < letters.length() ? letter : Letter.NONE;
    }

    public static String character(String letters, Letter letter) {
        if (letters == null || letter == Letter.NONE || letter.index >= letters.length()) return "";
        return String.valueOf(letters.charAt(letter.index));
    }
}
