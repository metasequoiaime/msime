import app.msime.android.NineKeyFlickPolicy;

/** 九键四向 flick 的方向、阈值和字母不足规则。 */
public final class NineKeyFlickPolicySmoke {
    public static void main(String[] args) {
        check(!NineKeyFlickPolicy.asTap(false, true, "abc"), "开启时空闲键保留方向输入");
        check(NineKeyFlickPolicy.asTap(false, false, "abc"), "关闭后空闲滑动按点按");
        check(!NineKeyFlickPolicy.asTap(false, false, ""), "空闲标点键不因开关改变");
        for (boolean enabled : new boolean[] {false, true}) {
            check(NineKeyFlickPolicy.asTap(true, enabled, "abc"), "组字中始终点按");
            check(NineKeyFlickPolicy.asTap(true, enabled, ""), "组字中分词键仍点按");
        }
        check(NineKeyFlickPolicy.letter(0, 0, 0, -25, "abc", 24) == NineKeyFlickPolicy.Letter.FIRST, "上滑输入首字母");
        check(NineKeyFlickPolicy.letter(0, 0, -25, 0, "abc", 24) == NineKeyFlickPolicy.Letter.SECOND, "左滑输入第二字母");
        check(NineKeyFlickPolicy.letter(0, 0, 25, 0, "abc", 24) == NineKeyFlickPolicy.Letter.THIRD, "右滑输入第三字母");
        check(NineKeyFlickPolicy.letter(0, 0, 0, 25, "abc", 24) == NineKeyFlickPolicy.Letter.NONE, "下滑无动作");
        check(NineKeyFlickPolicy.letter(0, 0, 0, -24, "abc", 24) == NineKeyFlickPolicy.Letter.NONE, "阈值严格大于");
        check(NineKeyFlickPolicy.letter(0, 0, 0, -25, "a", 24) == NineKeyFlickPolicy.Letter.FIRST, "单字母键仍支持上滑");
        check(NineKeyFlickPolicy.letter(0, 0, -25, 0, "a", 24) == NineKeyFlickPolicy.Letter.NONE, "缺少第二字母无动作");
        check(NineKeyFlickPolicy.valid(64) && !NineKeyFlickPolicy.valid(65), "上限 64 dp 且仍按 2 dp 递增");
        check(NineKeyFlickPolicy.letter(0, 0, 0, -64, "abc", 64) == NineKeyFlickPolicy.Letter.NONE
            && NineKeyFlickPolicy.letter(0, 0, 0, -65, "abc", 64) == NineKeyFlickPolicy.Letter.FIRST,
            "64 dp 上限仍要求位移严格大于阈值");
        check("c".equals(NineKeyFlickPolicy.character("abc", NineKeyFlickPolicy.Letter.THIRD)), "字符映射");
        check(NineKeyFlickPolicy.Layout.from("") == NineKeyFlickPolicy.Layout.STANDARD, "缺少方向设置沿用默认");
        check(NineKeyFlickPolicy.Layout.from("unknown") == NineKeyFlickPolicy.Layout.STANDARD, "未知方向设置沿用默认");
        for (NineKeyFlickPolicy.Layout layout : NineKeyFlickPolicy.Layout.values()) {
            check(NineKeyFlickPolicy.Layout.from(layout.value()) == layout, "读回所选映射");
        }
        checkLayout(NineKeyFlickPolicy.Layout.STANDARD, "pqrs", "qpr ");
        checkLayout(NineKeyFlickPolicy.Layout.IOS, "pqrs", "pqrs");
        checkLayout(NineKeyFlickPolicy.Layout.IOS, "wxyz", "wxyz");
        checkLayout(NineKeyFlickPolicy.Layout.GBOARD, "pqrs", "pqsr");
        checkLayout(NineKeyFlickPolicy.Layout.GBOARD, "wxyz", "wxzy");
        checkLayout(NineKeyFlickPolicy.Layout.GBOARD, "abc", "abc ");
        checkLayout(NineKeyFlickPolicy.Layout.IOS, "abc", "abc ");
        System.out.println("NineKeyFlickPolicySmoke ok");
    }

    private static void checkLayout(NineKeyFlickPolicy.Layout layout, String letters, String expected) {
        float[][] directions = {{-25, 0}, {0, -25}, {25, 0}, {0, 25}};
        for (int index = 0; index < directions.length; index++) {
            float[] direction = directions[index];
            NineKeyFlickPolicy.Letter letter = NineKeyFlickPolicy.letter(
                0, 0, direction[0], direction[1], letters, 24, layout);
            check(String.valueOf(expected.charAt(index)).trim().equals(NineKeyFlickPolicy.character(letters, letter)),
                layout + " 在 " + letters + " 上的方向序号 " + index);
        }
    }

    private static void check(boolean condition, String message) {
        if (!condition) throw new AssertionError(message);
    }
}
