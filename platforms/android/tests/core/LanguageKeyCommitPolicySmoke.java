import app.msime.android.InputSchemeTraits;
import app.msime.android.policy.LanguageKeyCommitPolicy;

import java.nio.file.Files;
import java.nio.file.Path;

/** 屏幕中英键切到英文前怎样结束组字：粤语有候选时上屏汉字，其余情况和其他入口不变。 */
public final class LanguageKeyCommitPolicySmoke {
    private static void check(boolean condition, String message) {
        if (!condition) throw new AssertionError(message);
    }

    public static void main(String[] args) throws Exception {
        int cantonese = InputSchemeTraits.CANTONESE;
        check(LanguageKeyCommitPolicy.languageKey(false, cantonese, "none", true, 5) == 9,
            "粤语有候选时按首选结束组字");
        check(LanguageKeyCommitPolicy.languageKey(false, cantonese, "none", true, 0) == 2,
            "粤语没有候选时原样上屏");
        check(LanguageKeyCommitPolicy.languageKey(false, cantonese, "none", false, 5) == 2,
            "只有上屏后联想时不选联想词");
        check(LanguageKeyCommitPolicy.languageKey(false, cantonese, "calculator", true, 5) == 2,
            "本地模式不变");
        check(LanguageKeyCommitPolicy.languageKey(true, cantonese, "none", true, 5) == 3,
            "从英文切回时仍是取消");
        for (int scheme = 0; scheme <= 9; scheme++) {
            if (scheme == cantonese) continue;
            check(LanguageKeyCommitPolicy.languageKey(false, scheme, "none", true, 5) == 2,
                "其余方案原样上屏：" + scheme);
        }
        check(LanguageKeyCommitPolicy.toggle(false) == 2 && LanguageKeyCommitPolicy.toggle(true) == 3,
            "其他入口切换语言的命令不变");

        String service = Files.readString(service());
        check(service.contains("temporaryEnglishShift = false;\n            toggleInputLanguage(true, true, languageKeyCommand());"),
            "屏幕中英键用自己的结束命令");
        check(service.contains("toggleInputLanguage(shouldRender, rememberMode, LanguageKeyCommitPolicy.toggle(dedicatedEnglish));"),
            "其余入口用不分方案的切换命令");
        System.out.println("Android language key commit: Cantonese converts before switching to English passed");
    }

    private static Path service() {
        Path relative = Path.of("platforms/android/java/app/msime/android/core/MSIMEInputService.java");
        for (Path dir = Path.of(System.getProperty("user.dir")).toAbsolutePath(); dir != null; dir = dir.getParent()) {
            if (Files.isRegularFile(dir.resolve(relative))) return dir.resolve(relative);
        }
        throw new IllegalStateException("repository root not found");
    }
}
