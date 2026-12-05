import app.msime.android.AppEdition;
import app.msime.android.AppleWebSignIn;
import app.msime.android.KeyboardScheme;
import app.msime.android.SchemePreferences;
import app.msime.android.TouchKeyStyle;
import java.nio.file.Files;
import java.nio.file.Path;
import java.util.Arrays;
import java.util.List;
import java.util.Map;

/**
 * 独立水杉注音版本（zhuyin edition）的宿主契约冒烟测试：
 * 验证版本声明、默认方案（大千注音 + 注音 9 键 + 中文手写）、随包注音词库可用性、
 * 偏好回退（不误落手写）、按键布局开关隐藏与 Apple 网页登录包名白名单。
 */
public final class ZhuyinEditionSmoke {
    private static void check(boolean condition, String message) {
        if (!condition) throw new AssertionError(message);
    }

    public static void main(String[] args) throws Exception {
        AppEdition zhuyin = AppEdition.of("zhuyin", "zhuyin", "zhuyin", false);
        check("zhuyin".equals(zhuyin.id()), "edition id must be zhuyin");
        check(!zhuyin.isFull(), "zhuyin edition is not full");
        check("zhuyin".equals(zhuyin.defaultScheme()), "default scheme must be zhuyin");
        check(!zhuyin.temporaryJapanese(), "zhuyin edition disables temporary japanese");
        check(!zhuyin.offersSchemeChoice(), "single-scheme zhuyin edition skips scheme choice step");
        check(zhuyin.offers("zhuyin"), "zhuyin edition offers zhuyin");
        check(!zhuyin.offers("quanpin") && !zhuyin.offers("shuangpin") && !zhuyin.offers("wubi")
            && !zhuyin.offers("japanese"), "zhuyin edition excludes unrelated schemes");

        // 提供的触屏入口恰好是手写、大千注音与注音 9 键；默认回退为大千注音。
        List<KeyboardScheme> offered = Arrays.stream(KeyboardScheme.values())
            .filter(scheme -> scheme.offeredBy(zhuyin)).toList();
        check(offered.equals(List.of(KeyboardScheme.HANDWRITING, KeyboardScheme.ZHUYIN,
            KeyboardScheme.ZHUYIN_NINE_KEY)), "unexpected offered schemes: " + offered);
        check(KeyboardScheme.fallback(zhuyin) == KeyboardScheme.ZHUYIN, "fallback must be Dachen Zhuyin");

        // 未存列表时启用大千注音、注音 9 键与手写；选中缺失或无效时回退到大千注音而不是排在首位的手写。
        List<KeyboardScheme> enabled = KeyboardScheme.enabledFromPreferenceIds(null, zhuyin);
        check(enabled.equals(offered), "default enabled list should match offered schemes");
        check(KeyboardScheme.resolveEnabledSelection(null, null, enabled, zhuyin) == KeyboardScheme.ZHUYIN,
            "missing selection must resolve to Dachen Zhuyin");
        check(KeyboardScheme.resolveEnabledSelection(KeyboardScheme.ZHUYIN, "quanpin", enabled, zhuyin)
            == KeyboardScheme.ZHUYIN, "foreign selection must fall back to Dachen Zhuyin");
        check(KeyboardScheme.resolveEnabledSelection(KeyboardScheme.ZHUYIN, "zhuyin_nine_key", enabled, zhuyin)
            == KeyboardScheme.ZHUYIN_NINE_KEY, "explicit zhuyin_nine_key selection must be preserved");
        check(KeyboardScheme.resolveEnabledSelection(KeyboardScheme.ZHUYIN, "handwriting", enabled, zhuyin)
            == KeyboardScheme.HANDWRITING, "explicit handwriting selection must be preserved");

        // 偏好解析与写回：手写背靠 zhuyin，不会写进本版本不含的 quanpin。
        check(KeyboardScheme.fromPreferences("zhuyin", "xiaohe", "twenty_six_key", zhuyin) == KeyboardScheme.ZHUYIN,
            "twenty_six_key maps to Dachen Zhuyin");
        check(KeyboardScheme.fromPreferences("zhuyin", "xiaohe", "nine_key", zhuyin) == KeyboardScheme.ZHUYIN_NINE_KEY,
            "nine_key maps to Zhuyin 9-key");
        check(KeyboardScheme.fromPreferences("zhuyin", "xiaohe", "handwriting", zhuyin) == KeyboardScheme.HANDWRITING,
            "zhuyin + handwriting maps to handwriting in zhuyin edition");
        check(KeyboardScheme.fromPreferences("quanpin", "xiaohe", "twenty_six_key", zhuyin) == KeyboardScheme.ZHUYIN,
            "quanpin falls back to Dachen Zhuyin");

        Map<String, String> dachenValues = SchemePreferences.schemeValues(
            KeyboardScheme.ZHUYIN, "quanpin", "xiaohe", null, zhuyin);
        check("zhuyin".equals(dachenValues.get("scheme"))
            && "zhuyin".equals(dachenValues.get("last_chinese_scheme"))
            && "twenty_six_key".equals(dachenValues.get("touch_keyboard_layout")),
            "Dachen Zhuyin preference values mismatch");
        Map<String, String> nineKeyValues = SchemePreferences.schemeValues(
            KeyboardScheme.ZHUYIN_NINE_KEY, "zhuyin", "xiaohe", null, zhuyin);
        check("zhuyin".equals(nineKeyValues.get("scheme"))
            && "zhuyin".equals(nineKeyValues.get("last_chinese_scheme"))
            && "nine_key".equals(nineKeyValues.get("touch_keyboard_layout")),
            "Zhuyin 9-key preference values mismatch");
        Map<String, String> handwritingValues = SchemePreferences.schemeValues(
            KeyboardScheme.HANDWRITING, "quanpin", "xiaohe", null, zhuyin);
        check("zhuyin".equals(handwritingValues.get("scheme"))
            && "zhuyin".equals(handwritingValues.get("last_chinese_scheme"))
            && "handwriting".equals(handwritingValues.get("touch_keyboard_layout")),
            "handwriting in zhuyin edition must target zhuyin scheme");

        // 随包附带 msime-zhuyin.db 后，大千注音、注音 9 键与手写均直接可用，无需按需资源包。
        Path dictionaries = Files.createTempDirectory("msime-zhuyin-edition");
        try {
            Files.write(dictionaries.resolve("msime-zhuyin.db"), new byte[] {1});
            String recorded = dictionaries.toAbsolutePath().toString();
            List<KeyboardScheme> installed = KeyboardScheme.installedOf(enabled, recorded, zhuyin);
            check(installed.equals(offered), "bundled msime-zhuyin.db must unlock Dachen, 9-key, and handwriting");
        } finally {
            Files.deleteIfExists(dictionaries.resolve("msime-zhuyin.db"));
            Files.deleteIfExists(dictionaries);
        }

        // 注音版不含拼音/五笔/粤拼底行样式组，设置页不显示无关的按键布局样式入口。
        TouchKeyStyle.Groups groups = TouchKeyStyle.Groups.offeredBy(zhuyin);
        check(!groups.any() && !groups.numberRow(), "zhuyin edition must hide unrelated key layout style groups");
        check(AppleWebSignIn.APPS.contains("app.msime.android.zhuyin"),
            "AppleWebSignIn allowlist must include app.msime.android.zhuyin");

        System.out.println("Android zhuyin edition smoke passed");
    }
}
