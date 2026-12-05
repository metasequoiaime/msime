package app.msime.android;

/** 双拼分号键的显隐和组字路由：微软、搜狗和紫光把 ing 放在 `;` 上，粤语双拼放 ing 和 ik；自定义码表是否使用分号由共享引擎的键位表提供。 */
public final class MicrosoftShuangpinKeyPolicy {
    private MicrosoftShuangpinKeyPolicy() { }

    public static boolean visible(boolean dedicatedEnglish, KeyboardScheme scheme,
            String localMode) {
        return visible(dedicatedEnglish, scheme, localMode, false);
    }

    public static boolean visible(boolean dedicatedEnglish, KeyboardScheme scheme,
            String localMode, boolean customSemicolon) {
        return !usesShiftSemicolon(dedicatedEnglish, scheme, localMode, customSemicolon)
            && !dedicatedEnglish && (showsSemicolonFinal(scheme) || customSemicolon)
            && "none".equals(localMode);
    }

    /** 微软双拼把 `;` 并到 Shift，避免中文键盘第二行多出一个键。 */
    public static boolean usesShiftSemicolon(boolean dedicatedEnglish, KeyboardScheme scheme,
            String localMode, boolean customSemicolon) {
        return !dedicatedEnglish && !customSemicolon && scheme == KeyboardScheme.MICROSOFT
            && "none".equals(localMode);
    }

    /** 组字中的微软双拼 Shift 是否应当输入 `;`。 */
    public static boolean shiftActsAsFinal(boolean dedicatedEnglish, KeyboardScheme scheme,
            String localMode, boolean composing, boolean customSemicolon) {
        return composing && usesShiftSemicolon(dedicatedEnglish, scheme, localMode, customSemicolon);
    }

    /** 第二排 L 右边带 `;` 韵母键的方案：微软、搜狗和紫光双拼（ing）以及粤语双拼（ing、ik）。其他方案的 `;` 不是编码键，不显示。 */
    public static boolean showsSemicolonFinal(KeyboardScheme scheme) {
        return scheme == KeyboardScheme.MICROSOFT || scheme == KeyboardScheme.SOGOU
            || scheme == KeyboardScheme.ZIGUANG || scheme == KeyboardScheme.CANTONESE_SHUANGPIN;
    }

    /** `;` 键的读屏标签，按方案说明它打哪个韵母。 */
    public static String accessibilityLabel(KeyboardScheme scheme) {
        if (scheme == KeyboardScheme.CANTONESE_SHUANGPIN) return "分号，粤语双拼 ing 和 ik";
        if (scheme == KeyboardScheme.SOGOU) return "分号，搜狗双拼 ing";
        if (scheme == KeyboardScheme.ZIGUANG) return "分号，紫光双拼 ing";
        return "分号，微软双拼 ing";
    }

    /** 这一下 `;` 是不是韵母：微软双拼或粤语双拼、正在组字、不在本地模式时是，交给引擎当双拼键；否则照常是标点。 */
    public static boolean routesAsFinal(char key, boolean composing, boolean dedicatedEnglish,
            KeyboardScheme scheme, String localMode) {
        return routesAsFinal(key, composing, dedicatedEnglish, scheme, localMode, false);
    }

    public static boolean routesAsFinal(char key, boolean composing, boolean dedicatedEnglish,
            KeyboardScheme scheme, String localMode, boolean customSemicolon) {
        return key == ';' && composing && (usesShiftSemicolon(dedicatedEnglish, scheme, localMode,
            customSemicolon) || visible(dedicatedEnglish, scheme, localMode, customSemicolon));
    }
}
