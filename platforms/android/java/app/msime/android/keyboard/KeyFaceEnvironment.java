package app.msime.android;

/**
 * 一次建键盘时对所有键组都相同的输入：屏幕密度、键盘用的字体缩放（已按 {@link KeyboardTypographyPolicy#keyboardFontScale} 封顶）、皮肤的键帽轮廓（{@link KeyOutline}，墨迹要落在里面），以及文字的语言列表。字体由量字的 {@link KeyFaceMeasurer} 带着。
 *
 * <p>{@code textLocales} 是输入法配置里整份语言列表的语言标记（{@code LocaleList#toLanguageTags}，例如 {@code "en-US,zh-TW"}），量字和画字的画笔都设成它。同一个字在不同语言下可以是不同的字形：，。、：；？！ 在简体、英文手机上靠左下，在繁体手机上居中；手机用哪一种看列表里第一个中日韩语言，排在它前面的英文、法文不挡（2026-11-29 在模拟器上量过），所以要整份列表，不能只取第一项。空串表示不设，画笔用进程的默认值（JVM 冒烟用它）。存成字符串而不是 {@code LocaleList}：模型类不依赖 Android 类型，JVM 冒烟照样能建环境。
 */
public record KeyFaceEnvironment(float density, float fontScale, KeyOutline outline, String textLocales) {
    public KeyFaceEnvironment {
        if (!(density > 0) || !(fontScale > 0) || outline == null || textLocales == null)
            throw new IllegalArgumentException("bad environment " + density + " " + fontScale + " " + outline + " " + textLocales);
    }

    /** 不设语言列表：画笔用进程的默认值。 */
    public KeyFaceEnvironment(float density, float fontScale, KeyOutline outline) {
        this(density, fontScale, outline, "");
    }

    /** 没有键帽轮廓：只受键格限制。 */
    public KeyFaceEnvironment(float density, float fontScale) {
        this(density, fontScale, KeyOutline.NONE);
    }

    /** dp 换像素。 */
    public float px(float dp) { return dp * density; }

    /** 键盘字号（sp）换像素，跟随封顶后的字体缩放。 */
    public float sp(float sp) { return sp * density * fontScale; }
}
