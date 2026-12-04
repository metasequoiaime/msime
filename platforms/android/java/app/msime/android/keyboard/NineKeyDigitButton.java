package app.msime.android;


import android.content.Context;
import android.graphics.Color;

/**
 * 九键键帽：全拼的数字是右上角的标记，主标签居中；双拼以数字为主标签，底部是声母提示（{@link KeyHintButton}）。
 *
 * <p>右上角的数字占键组的右上角位置（{@link KeyFaceTemplates#NINE_LETTERS}），字号和离边距离由键组按模板算、由键组画，这个类只记着数字和颜色。
 */
public final class NineKeyDigitButton extends KeyHintButton {
    private String digitText = "";
    private int digitColor = Color.GRAY;

    public NineKeyDigitButton(Context context) {
        super(context);
    }

    /** 右上角的数字标记；数字键面本身显示数字时为空。 */
    public void setDigitText(String value) {
        String next = TextPolicy.emptyIfNull(value);
        if (digitText.equals(next)) return;
        digitText = next;
        if (faceGroup() != null) faceTextChanged(KeyFaceSlot.TOP_RIGHT, next);
    }

    /** 右上角是数字标记。 */
    @Override public String faceText(KeyFaceSlot slot) {
        return slot == KeyFaceSlot.TOP_RIGHT ? digitText : super.faceText(slot);
    }

    @Override protected int faceColor(KeyFaceSlot slot) {
        return slot == KeyFaceSlot.TOP_RIGHT ? digitColor : super.faceColor(slot);
    }

    public void setDigitColor(int color) {
        setHintColor(color);
        if (digitColor == color) return;
        digitColor = color;
        invalidate();
    }
}
