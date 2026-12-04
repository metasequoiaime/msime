package app.msime.android;

/** 右上角全角标点的墨迹右沿定位规则。 */
public final class KeyFaceRendererSmoke {
    private KeyFaceRendererSmoke() { }

    private static final KeyFaceMeasurer MEASURER = new KeyFaceMeasurer() {
        @Override public float advance(KeyFaceSlot slot, String text, float sizePx) {
            return sizePx;
        }

        @Override public Ink ink(KeyFaceSlot slot, String text, float sizePx) {
            if ("？".equals(text)) return new Ink(0.1f * sizePx, -0.8f * sizePx, 0.5f * sizePx, 0.1f * sizePx);
            if ("2".equals(text)) return new Ink(0.1f * sizePx, -0.8f * sizePx, 0.9f * sizePx, 0.1f * sizePx);
            return new Ink(0, -0.8f * sizePx, sizePx, 0.1f * sizePx);
        }

        @Override public float ascent(KeyFaceSlot slot, float sizePx) { return -0.9f * sizePx; }
    };

    public static void main(String[] args) {
        float right = 100;
        float size = 10;
        float punctuation = FullWidthPunctuationPolicy.left(MEASURER, "？", size, right);
        check(near(punctuation, 95), "全角标点应按墨迹右沿贴近右边：" + punctuation);
        check(near(punctuation + MEASURER.ink(KeyFaceSlot.TOP_RIGHT, "？", size).right(), right),
            "全角标点墨迹右沿应落在指定右边");

        float digit = FullWidthPunctuationPolicy.left(MEASURER, "2", size, right);
        check(near(digit, 90), "数字角标仍应按排版宽度定位：" + digit);
    }

    private static boolean near(float actual, float expected) { return Math.abs(actual - expected) < 0.01f; }

    private static void check(boolean condition, String message) {
        if (!condition) throw new AssertionError(message);
    }
}
