package app.msime.android;

/** 语音标点（#10558）：取值和共享层一致，默认不改识别结果，共享层调用不了时不丢内容。 */
public final class VoicePunctuationSmoke {
    private static void check(boolean condition, String message) {
        if (!condition) throw new AssertionError(message);
    }

    public static void main(String[] args) {
        check(VoicePunctuation.MODES.length == VoicePunctuation.LABELS.length,
            "every punctuation mode has a settings label");
        check(VoicePunctuation.AUTO.equals(VoicePunctuation.MODES[0]),
            "the factory default is listed first, as 智能添加");
        for (String mode : VoicePunctuation.MODES) {
            check(mode.equals(VoicePunctuation.mode(mode)), "a known mode is kept: " + mode);
        }
        check(VoicePunctuation.AUTO.equals(VoicePunctuation.mode(null)),
            "a missing preference reads as auto");
        check(VoicePunctuation.AUTO.equals(VoicePunctuation.mode("from_a_newer_version")),
            "an unknown mode reads as auto, as the shared layer does");
        check(VoicePunctuation.AUTO.equals(VoicePunctuation.mode(1)),
            "a non-string mode is not coerced");
        check("省略句末标点".equals(VoicePunctuation.label("omit_trailing"))
                && "智能添加".equals(VoicePunctuation.label("from_a_newer_version")),
            "the settings row names the stored mode, and auto for anything else");

        check(VoicePunctuation.AUTO.equals(VoicePunctuation.mode(VoicePunctuation.AUTO)),
            "auto remains the default mode");
        System.out.println("Android voice punctuation mode policy passed");
    }
}
