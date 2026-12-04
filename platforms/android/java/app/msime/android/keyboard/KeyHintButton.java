package app.msime.android;


import android.content.Context;
import android.graphics.Color;

/**
 * 带提示的键：右上角的符号提示（下滑输入的字符、九键的数字、文本编辑面板的「选行」）和底部的双拼提示。
 *
 * <p>提示的字号、位置和与主标签的避让都由键所在的键组按模板算、由 {@link KeyFaceRenderer} 画（{@link KeyFaceGroup}）；这个类只记着两段提示和它们的颜色，提示换了就告诉键组。键要放进组才画得出提示，产品里的这类键都在组里（设备检查 KeyFaceLayoutChecks 核对）。两种提示都只绘制、不进节点 text，所以键的无障碍文本和描述保持原样。颜色由调用方从皮肤取后传入。{@link ShuangpinHintButton} 是它只用底部提示的子类。
 */
public class KeyHintButton extends KeyboardPressButton {
    private String hintText = "";
    private int hintColor = Color.GRAY;
    private String cornerHint = "";
    private int cornerHintColor = Color.GRAY;

    @SuppressWarnings("this-escape")
    public KeyHintButton(Context context) {
        super(context);
        KeyboardTypographyPolicy.normalizeKeyCap(this);
        ViewPolicy.setAllCapsFalse(this);
    }

    /** 底部的双拼提示；空串表示不画。键组的内容域早已为它留了位置，换提示只重画。 */
    public final void setHintText(String value) {
        String next = TextPolicy.emptyIfNull(value);
        if (hintText.equals(next)) return;
        hintText = next;
        if (faceGroup() != null) faceTextChanged(KeyFaceSlot.BOTTOM, next);
    }

    public final void setHintColor(int color) {
        if (hintColor == color) return;
        hintColor = color;
        invalidate();
    }

    /** 右上角的符号提示（下滑输入的那个字符）；空串或 {@code null} 表示不画。 */
    public final void setCornerHint(String value) {
        String next = TextPolicy.emptyIfNull(value);
        if (cornerHint.equals(next)) return;
        cornerHint = next;
        if (faceGroup() != null) faceTextChanged(KeyFaceSlot.TOP_RIGHT, next);
    }

    public final String cornerHint() { return cornerHint; }

    /** 底部的双拼提示；不画时为空串。 */
    public final String hintText() { return hintText; }

    @Override public String faceText(KeyFaceSlot slot) {
        return switch (slot) {
            case TOP_RIGHT -> cornerHint;
            case BOTTOM -> hintText;
            default -> super.faceText(slot);
        };
    }

    @Override protected int faceColor(KeyFaceSlot slot) {
        return switch (slot) {
            case TOP_RIGHT -> cornerHintColor;
            case BOTTOM -> hintColor;
            default -> super.faceColor(slot);
        };
    }

    public final void setCornerHintColor(int color) {
        if (cornerHintColor == color) return;
        cornerHintColor = color;
        invalidate();
    }
}
