import app.msime.android.InputSchemeTraits;
import app.msime.android.policy.ModeSwitchCommitPolicy;

import java.nio.file.Files;
import java.nio.file.Path;

/** 切中英、切到下一个输入法时，日语和九键先完成转换，不把罗马字和数字写进正文。 */
public final class ModeSwitchCommitPolicySmoke {
    private static void check(boolean condition, String message) {
        if (!condition) throw new AssertionError(message);
    }

    private static boolean converts(int scheme, String editing) {
        return ModeSwitchCommitPolicy.converts(false, scheme, "none", editing);
    }

    public static void main(String[] args) throws Exception {
        check(converts(InputSchemeTraits.JAPANESE, "nihon"), "日语不上屏罗马字");
        int[] nineKey = {InputSchemeTraits.QUANPIN, InputSchemeTraits.SHUANGPIN, InputSchemeTraits.CANTONESE};
        for (int scheme : nineKey) {
            check(converts(scheme, "64426") && converts(scheme, "64'426"), "九键不上屏数字：" + scheme);
            check(!converts(scheme, "iphone") && !converts(scheme, "ni'hao"), "26 键照旧原样上屏字母：" + scheme);
            check(!converts(scheme, "") && !converts(scheme, "'"), "没有组字时不发命令：" + scheme);
        }
        check(!converts(InputSchemeTraits.WUBI, "wq") && !converts(InputSchemeTraits.STROKE, "hsp"),
            "五笔和笔画照旧上屏键入的内容");
        check(!converts(InputSchemeTraits.JAPANESE, ""), "日语没有组字时不发命令");
        check(!ModeSwitchCommitPolicy.converts(false, InputSchemeTraits.QUANPIN, "calculator", "12"),
            "本地模式照旧原样上屏");
        check(!ModeSwitchCommitPolicy.converts(true, InputSchemeTraits.JAPANESE, "none", "nihon"),
            "从英文切回时不变");

        String service = Files.readString(service());
        check(service.contains("beginRenderBatch();\n        finishBeforeModeSwitch();\n        try {"),
            "切中英前先完成转换，并且和切换语言合成一次重画");
        check(service.contains("finishBeforeModeSwitch();\n        if (session != 0) command(2);\n        switchToNextInputMethod(false);"),
            "切到下一个输入法前先完成转换");
        System.out.println("Android mode switch commit: Japanese and nine-key compositions convert first passed");
    }

    private static Path service() {
        Path relative = Path.of("platforms/android/java/app/msime/android/core/MSIMEInputService.java");
        for (Path dir = Path.of(System.getProperty("user.dir")).toAbsolutePath(); dir != null; dir = dir.getParent()) {
            if (Files.isRegularFile(dir.resolve(relative))) return dir.resolve(relative);
        }
        throw new IllegalStateException("repository root not found");
    }
}
