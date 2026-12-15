import android.text.InputType;
import android.view.inputmethod.EditorInfo;
import app.msime.android.ClipboardHistoryPolicy;
import app.msime.android.ClipboardHistoryPolicy.Silence;

/**
 * 剪贴板面板为空时要说清是哪一种空：无痕输入、密码框和「不记录输入内容」的输入框都读得到剪贴板，
 * 只是故意不记，看起来和「复制了没反应」一样。这里钉住判断顺序和三种说法。
 */
public final class ClipboardSilenceSmoke {
    private static void check(boolean condition, String message) {
        if (!condition) throw new AssertionError(message);
    }

    private static final int TEXT = InputType.TYPE_CLASS_TEXT | InputType.TYPE_TEXT_FLAG_MULTI_LINE;
    private static final int PASSWORD = InputType.TYPE_CLASS_TEXT | InputType.TYPE_TEXT_VARIATION_PASSWORD;
    private static final int NO_LEARNING = EditorInfo.IME_FLAG_NO_PERSONALIZED_LEARNING;

    public static void main(String[] args) {
        check(ClipboardHistoryPolicy.silence(false, TEXT, 0) == Silence.NONE,
            "an ordinary field with no privacy switch is silent for no reason of its own");
        check(ClipboardHistoryPolicy.silence(true, TEXT, 0) == Silence.INCOGNITO,
            "incognito stops the history even in an ordinary field");
        check(ClipboardHistoryPolicy.silence(false, PASSWORD, 0) == Silence.PRIVATE_EDITOR,
            "a password field is named as one");
        check(ClipboardHistoryPolicy.silence(false, TEXT, NO_LEARNING) == Silence.NO_LEARNING,
            "a field that asked for no learning is named as one");

        // 三种情况同时成立时按用户能动手的那个说：先看键盘上的开关，再看输入框。
        check(ClipboardHistoryPolicy.silence(true, PASSWORD, NO_LEARNING) == Silence.INCOGNITO,
            "incognito wins over the field it is typing in");
        check(ClipboardHistoryPolicy.silence(false, PASSWORD, NO_LEARNING) == Silence.PRIVATE_EDITOR,
            "a password field wins over the no-learning flag");

        String incognito = ClipboardHistoryPolicy.silenceMessage(Silence.INCOGNITO);
        String password = ClipboardHistoryPolicy.silenceMessage(Silence.PRIVATE_EDITOR);
        String noLearning = ClipboardHistoryPolicy.silenceMessage(Silence.NO_LEARNING);
        check(incognito.contains("无痕") && incognito.contains("剪贴板"),
            "the incognito wording names the switch the user can turn off");
        check(password.contains("密码"), "the password wording says why nothing is kept");
        check(noLearning.contains("输入框"), "the no-learning wording points at the field, not the keyboard");
        check(!incognito.equals(password) && !password.equals(noLearning) && !incognito.equals(noLearning),
            "each reason has its own wording");
        check(!incognito.isBlank() && !password.isBlank() && !noLearning.isBlank(),
            "no reason is explained with an empty line");

        // 没有原因就不该有说法：调用方必须先判断，才不会画出空的一行。
        for (Silence silence : new Silence[] {null, Silence.NONE}) {
            try {
                ClipboardHistoryPolicy.silenceMessage(silence);
                throw new AssertionError("a missing reason has no wording: " + silence);
            } catch (IllegalArgumentException expected) {
                // 没有原因就不说话。
            }
        }
        System.out.println("ClipboardSilenceSmoke OK");
    }
}
