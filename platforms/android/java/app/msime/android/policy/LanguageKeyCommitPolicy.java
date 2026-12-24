package app.msime.android.policy;

import app.msime.android.InputSchemeTraits;

/**
 * 点按屏幕上的中英键时，切换语言之前先对组字发哪条命令。
 *
 * <p>粤拼和粤语双拼有候选时按首选结束组字，上屏的是汉字，再切到英文，与 iOS 相同（#11629）；没有候选时仍原样上屏键入的内容。其余方案、本地模式和从英文切回时不变。Shift、实体键盘的中英快捷键和换方案不经这里。
 */
public final class LanguageKeyCommitPolicy {
    /** 共享宿主命令 2，`Command::CommitRaw`：原样上屏组字区。 */
    public static final int COMMIT_RAW = 2;
    /** 共享宿主命令 3，`Command::Cancel`：从英文切回时清掉英文组字。 */
    public static final int CANCEL = 3;
    /** 共享宿主命令 9，`Action::Finish`：按首选结束组字。 */
    public static final int FINISH = 9;

    private LanguageKeyCommitPolicy() {}

    /** 不分入口的切换命令：从英文切回时取消，切到英文时原样上屏。 */
    public static int toggle(boolean english) {
        return english ? CANCEL : COMMIT_RAW;
    }

    /** 屏幕中英键的命令。{@code composing} 为假时可能只有上屏后联想，它的候选不是这次组字的结果。 */
    public static int languageKey(boolean english, int scheme, String localMode, boolean composing, int candidates) {
        boolean converts = !english && scheme == InputSchemeTraits.CANTONESE
            && "none".equals(localMode) && composing && candidates > 0;
        return converts ? FINISH : toggle(english);
    }
}
