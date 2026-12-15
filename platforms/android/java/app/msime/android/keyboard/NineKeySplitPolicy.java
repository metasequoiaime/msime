package app.msime.android;

/** 中文九键不拆网格，左边放数字，右边保留完整键区。份额由窗口宽度决定，实际可用宽度扣除系统栏后等比缩放。 */
final class NineKeySplitPolicy {
    record Columns(int digits, int gap, int keys) {}

    private NineKeySplitPolicy() {}

    static Columns columns(boolean enabled, int smallest, int width, boolean landscape, boolean portrait,
            int threshold, int layout, KeyboardLayout.Layer layer, boolean floating, boolean oneHanded) {
        if (oneHanded || floating || layout != KeyboardLayout.QUANPIN_NINE_KEY_LAYOUT
                || layer != KeyboardLayout.Layer.LETTERS || !KeyboardFormFactorPolicy.expanded(smallest)
                || !SplitKeyboardPolicy.active(enabled, smallest, landscape, portrait, threshold)
                || width < KeyboardFormFactorPolicy.EXPANDED_SMALLEST_WIDTH_DP) return null;
        int keys = KeyboardFormFactorPolicy.ONE_HANDED_KEYS_MAX_WIDTH_DP;
        // 小内屏给中缝留出一枚键的距离，大内屏把多余的空间都留在中间。
        int digits = Math.min(KeyboardFormFactorPolicy.ONE_HANDED_SIDE_PAD_MAX_WIDTH_DP, width - keys - 48);
        return new Columns(digits, width - keys - digits, keys);
    }
}
