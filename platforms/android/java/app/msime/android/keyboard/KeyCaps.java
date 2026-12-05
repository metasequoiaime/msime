package app.msime.android;

import android.graphics.Color;
import android.graphics.drawable.Drawable;
import android.graphics.drawable.GradientDrawable;

/**
 * 键帽：按键的角色取皮肤里的底色和文字色，再按皮肤画成设计皮肤的键帽（{@link KeyboardSkinKeyDrawable}：键形、材质、边框）或经典皮肤的圆角块。样式通道（{@code ImeStyler}）给键盘上的键装键帽，设置页的键盘缩略图画同样的键帽，都经这里。
 */
public final class KeyCaps {
    private KeyCaps() {}

    /**
     * 键帽的底色（皮肤里的颜色串）。
     *
     * @param face 键帽按哪个角色画：选中的键已经换成 {@link KeyboardKeyRole#ACCENT}（回车和功能面板磁贴除外，见 {@code ImeStyler#styleButton}）
     */
    public static String background(KeyboardSkin skin, KeyboardKeyRole face, boolean selected) {
        if (face == KeyboardKeyRole.RETURN) return skin.returnBackground();
        if (face == KeyboardKeyRole.TILE) return selected ? skin.accentSoft() : skin.keyBackground();
        if (selected) return skin.accent();
        return face == KeyboardKeyRole.ACCENT ? skin.functionBackground() : skin.keyBackground();
    }

    /** 键帽上文字和图标的颜色（皮肤里的颜色串），与 {@link #background} 配对。 */
    public static String foreground(KeyboardSkin skin, KeyboardKeyRole face, boolean selected) {
        if (face == KeyboardKeyRole.RETURN) return skin.returnForeground();
        if (face == KeyboardKeyRole.TILE) return selected ? skin.accentText() : skin.keyForeground();
        if (selected) return skin.onAccent();
        return face == KeyboardKeyRole.ACCENT ? skin.functionForeground() : skin.keyForeground();
    }

    /**
     * 键帽的底图。
     *
     * @param fill 底色
     * @param action 设计皮肤里不按键帽不透明度变淡的键（功能键、回车、选中的键）
     * @param radiusDp 经典皮肤的圆角（dp）；设计皮肤的键形由皮肤自己定
     */
    public static Drawable drawable(KeyboardSkin skin, int fill, boolean action, double radiusDp, float density) {
        if (skin.designed()) return new KeyboardSkinKeyDrawable(skin, fill, action, density);
        GradientDrawable drawable = DrawablePolicy.rounded(fill, pixels(radiusDp, density));
        int borderWidth = pixels(skin.borderWidth(), density);
        if (borderWidth > 0) drawable.setStroke(borderWidth, Color.parseColor(skin.borderColor()));
        return drawable;
    }

    /** 与键盘服务的 {@code pixels(double)} 相同：不大于 0 时是 0，否则四舍五入且至少 1 px。 */
    private static int pixels(double dp, float density) {
        if (dp <= 0) return 0;
        return BoundsPolicy.atLeast(DimensionPolicy.pixels((float) dp, density), 1);
    }
}
