import app.msime.android.KeyboardScheme;
import app.msime.android.MicrosoftShuangpinKeyPolicy;

public final class MicrosoftShuangpinKeyPolicySmoke {
    private static void check(boolean value) {
        if (!value) throw new AssertionError("Microsoft double-pinyin key policy assertion failed");
    }

    public static void main(String[] args) {
        check(MicrosoftShuangpinKeyPolicy.visible(false, KeyboardScheme.XIAOHE, "none", true));
        check(!MicrosoftShuangpinKeyPolicy.visible(true, KeyboardScheme.XIAOHE, "none", true));
        check(!MicrosoftShuangpinKeyPolicy.visible(false, KeyboardScheme.XIAOHE, "unicode", true));
        check(MicrosoftShuangpinKeyPolicy.routesAsFinal(';', true, false, KeyboardScheme.XIAOHE, "none", true));
        check(!MicrosoftShuangpinKeyPolicy.routesAsFinal(';', false, false, KeyboardScheme.XIAOHE, "none", true));
        check(!MicrosoftShuangpinKeyPolicy.visible(false, KeyboardScheme.MICROSOFT, "none"));
        check(MicrosoftShuangpinKeyPolicy.usesShiftSemicolon(false, KeyboardScheme.MICROSOFT, "none", false));
        check(MicrosoftShuangpinKeyPolicy.shiftActsAsFinal(false, KeyboardScheme.MICROSOFT, "none", true, false));
        check(!MicrosoftShuangpinKeyPolicy.shiftActsAsFinal(false, KeyboardScheme.MICROSOFT, "none", false, false));
        check(!MicrosoftShuangpinKeyPolicy.usesShiftSemicolon(false, KeyboardScheme.MICROSOFT, "none", true));
        check(!MicrosoftShuangpinKeyPolicy.usesShiftSemicolon(false, KeyboardScheme.SOGOU, "none", false));
        check(!MicrosoftShuangpinKeyPolicy.visible(true, KeyboardScheme.MICROSOFT, "none"));
        check(!MicrosoftShuangpinKeyPolicy.visible(false, KeyboardScheme.QUANPIN, "none"));
        check(!MicrosoftShuangpinKeyPolicy.visible(false, KeyboardScheme.XIAOHE, "none"));
        check(!MicrosoftShuangpinKeyPolicy.visible(false, KeyboardScheme.MICROSOFT, "unicode"));
        // 组字中的 ; 是 ing 韵母，交给引擎；空闲时、别的方案里、本地模式里照常是分号。
        check(MicrosoftShuangpinKeyPolicy.routesAsFinal(';', true, false, KeyboardScheme.MICROSOFT, "none"));
        check(!MicrosoftShuangpinKeyPolicy.routesAsFinal(';', false, false, KeyboardScheme.MICROSOFT, "none"));
        check(!MicrosoftShuangpinKeyPolicy.routesAsFinal(';', true, false, KeyboardScheme.XIAOHE, "none"));
        check(!MicrosoftShuangpinKeyPolicy.routesAsFinal(';', true, false, KeyboardScheme.MICROSOFT, "unicode"));
        check(!MicrosoftShuangpinKeyPolicy.routesAsFinal(',', true, false, KeyboardScheme.MICROSOFT, "none"));
        // 粤语双拼把 ing、ik 放在 ; 上，键和路由与微软双拼相同；普通粤拼不显示这个键。
        check(MicrosoftShuangpinKeyPolicy.visible(false, KeyboardScheme.CANTONESE_SHUANGPIN, "none"));
        check(MicrosoftShuangpinKeyPolicy.visible(false, KeyboardScheme.SOGOU, "none"));
        check(MicrosoftShuangpinKeyPolicy.visible(false, KeyboardScheme.ZIGUANG, "none"));
        check(!MicrosoftShuangpinKeyPolicy.visible(true, KeyboardScheme.CANTONESE_SHUANGPIN, "none"));
        check(!MicrosoftShuangpinKeyPolicy.visible(false, KeyboardScheme.CANTONESE, "none"));
        check(MicrosoftShuangpinKeyPolicy.routesAsFinal(';', true, false, KeyboardScheme.CANTONESE_SHUANGPIN, "none"));
        check(!MicrosoftShuangpinKeyPolicy.routesAsFinal(';', false, false, KeyboardScheme.CANTONESE_SHUANGPIN, "none"));
        check(!MicrosoftShuangpinKeyPolicy.routesAsFinal(';', true, false, KeyboardScheme.CANTONESE, "none"));
        check(MicrosoftShuangpinKeyPolicy.accessibilityLabel(KeyboardScheme.MICROSOFT)
            .equals("分号，微软双拼 ing"));
        check(MicrosoftShuangpinKeyPolicy.accessibilityLabel(KeyboardScheme.CANTONESE_SHUANGPIN)
            .equals("分号，粤语双拼 ing 和 ik"));
        check(MicrosoftShuangpinKeyPolicy.accessibilityLabel(KeyboardScheme.SOGOU).equals("分号，搜狗双拼 ing"));
        check(MicrosoftShuangpinKeyPolicy.accessibilityLabel(KeyboardScheme.ZIGUANG).equals("分号，紫光双拼 ing"));
        System.out.println("Android Microsoft double-pinyin key policy passed");
    }
}
