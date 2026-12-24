package app.msime.android.policy;

import app.msime.android.InputSchemeTraits;

/**
 * 切中英、切到下一个系统输入法之前，组字是不是要先完成转换。
 *
 * <p>这两处照常原样上屏组字（共享命令 2），`iphone` 这类打到一半的字母因此留得下来。日语的原文是罗马字（`nihon`），九键和九键双拼的原文是按下的数字（`64426`），都不是用户写下的字，要先按首选结束组字，与 iOS 的 `CompositionBoundaryPolicy` 相同。14 键、18 键的原样上屏由引擎换成首选；笔画仍上屏键入的内容。
 */
public final class ModeSwitchCommitPolicy {
    /** 共享宿主命令 9，`Action::Finish`：按首选结束组字。 */
    public static final int FINISH = 9;

    private ModeSwitchCommitPolicy() {}

    public static boolean converts(boolean english, int scheme, String localMode, String editing) {
        if (english || !"none".equals(localMode) || editing.isEmpty()) return false;
        if (scheme == InputSchemeTraits.JAPANESE) return true;
        return (scheme == InputSchemeTraits.QUANPIN || scheme == InputSchemeTraits.SHUANGPIN
                || scheme == InputSchemeTraits.CANTONESE) && digits(editing);
    }

    /** 九键的原文：只有数字和分词的 `'`。九键键面开着时外接键盘打的字母不算，照旧原样上屏。 */
    private static boolean digits(String editing) {
        boolean digit = false;
        for (int index = 0; index < editing.length(); index++) {
            char value = editing.charAt(index);
            if (value >= '0' && value <= '9') digit = true;
            else if (value != '\'') return false;
        }
        return digit;
    }
}
