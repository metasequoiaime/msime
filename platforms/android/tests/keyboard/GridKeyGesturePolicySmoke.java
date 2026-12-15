import app.msime.android.GridKeyGesturePolicy;
import app.msime.android.GridKeyGesturePolicy.Mode;
import app.msime.android.SwipeHintPolicy;

/** 14/18 键与 26 键字母键的手势（#11063、#11822）：纵滑出符号、反向或长按开选项、18 键双拼横滑限定字母，滑回取消符号，组字中纵滑和长按都是点按；26 键英文反向不开选项，按大小写写字的方案长按直接出符号。 */
public final class GridKeyGesturePolicySmoke {
    private static final String UP = SwipeHintPolicy.UP;
    private static final String DOWN = SwipeHintPolicy.DOWN;
    private static final float DISTANCE = SwipeHintPolicy.DEFAULT_THRESHOLD_DP;

    public static void main(String[] args) {
        check(GridKeyGesturePolicy.vertical(UP, DISTANCE, 0, -14.1f), "上滑严格超过 14 dp");
        check(!GridKeyGesturePolicy.vertical(UP, DISTANCE, 0, -14), "14 dp 以内不算");
        check(!GridKeyGesturePolicy.vertical(UP, DISTANCE, 0, 20), "上滑设置下，下滑不算上滑");
        check(GridKeyGesturePolicy.vertical(DOWN, DISTANCE, 0, 15), "下滑设置");
        check(!GridKeyGesturePolicy.vertical(UP, DISTANCE, 20, -20) && GridKeyGesturePolicy.vertical(UP, DISTANCE, 19, -20),
            "纵向位移必须大于横向");
        check(!GridKeyGesturePolicy.vertical(null, DISTANCE, 0, -40), "滑动输入符号关闭");
        check(!GridKeyGesturePolicy.vertical(UP, DISTANCE, Float.NaN, -40), "无效坐标");
        check(GridKeyGesturePolicy.vertical(UP, 48, 0, -48.1f) && !GridKeyGesturePolicy.vertical(UP, 48, 0, -48),
            "「滑动距离」调到 48 时要严格超过 48 dp");
        check(DOWN.equals(GridKeyGesturePolicy.opposite(UP)) && UP.equals(GridKeyGesturePolicy.opposite(DOWN))
            && GridKeyGesturePolicy.opposite(null) == null, "反方向");

        // 空闲时上滑出符号；滑回「滑动距离」一半以内取消，再滑出去又出符号（#11822）。
        GridKeyGesturePolicy.Gesture g = gesture(null, UP, false);
        check(!g.move(1, 1, 100, 95) && g.mode() == Mode.PENDING && !g.consumed(), "轻微移动仍是点按");
        check(g.move(1, 1, 100, 80) && g.mode() == Mode.SYMBOL && g.consumed(), "上滑接管为符号");
        check(!g.move(1, 1, 100, 92) && g.mode() == Mode.SYMBOL, "防抖区内（距离和一半之间）仍是符号");
        check(!g.move(1, 1, 140, 85) && g.mode() == Mode.SYMBOL, "出符号后横移不取消");
        check(g.move(1, 1, 100, 100) && g.mode() == Mode.DISARMED && g.consumed(), "滑回起点取消");
        check(!g.forcesTap() && !g.hold(), "取消后不补点按、不开选项");
        g.move(1, 1, 100, 140);
        check(g.mode() == Mode.DISARMED, "取消后反方向滑动不开选项");
        check(g.move(1, 1, 100, 80) && g.mode() == Mode.SYMBOL, "取消后再滑过距离又出符号");
        check(!g.hold() && !g.forcesTap(), "符号不补点按、长按不改");
        g.move(1, 1, 100, 100);
        g.move(1, 2, 100, 100);
        check(g.mode() == Mode.CANCELLED, "取消状态下多指也取消");

        g = gesture(null, UP, true);
        check(!g.move(1, 1, 100, 120, true) && g.forcesTap(), "组字中的反向滑动仍是点按");
        check(g.move(1, 1, 100, 80, true) && g.mode() == Mode.SYMBOL,
            "引擎接受辅码结束符时允许键角斜杠");
        check(g.move(1, 1, 100, 100, false) && g.mode() == Mode.DISARMED, "斜杠滑回取消");
        g = gesture(null, null, true);
        check(!g.move(1, 1, 100, 65, true) && g.forcesTap(), "关闭滑动符号后组字仍按点按");

        // 反方向打开选项；下滑设置时方向对调。
        g = gesture(null, UP, false);
        check(g.move(1, 1, 100, 120) && g.mode() == Mode.OPTIONS, "反向下滑打开选项");
        g.move(1, 1, 100, 70);
        check(g.mode() == Mode.OPTIONS, "选项打开后移动交给拖选");
        g = gesture(null, DOWN, false);
        g.move(1, 1, 100, 120);
        check(g.mode() == Mode.SYMBOL, "下滑设置：下滑出符号");
        g = gesture(null, DOWN, false);
        g.move(1, 1, 100, 80);
        check(g.mode() == Mode.OPTIONS, "下滑设置：上滑打开选项");

        // 18 键可以只关掉反方向的选项，保留输入符号的方向（#12063）。
        check(GridKeyGesturePolicy.oppositeOptions(true, null)
            && GridKeyGesturePolicy.oppositeOptions(true, true), "18 键缺省与开启时反向滑动弹出选项");
        check(GridKeyGesturePolicy.oppositeOptions(false, false), "18 键设置不影响 14 键");
        for (String direction : new String[] {UP, DOWN}) {
            float dy = UP.equals(direction) ? -24 : 24;
            g = new GridKeyGesturePolicy.Gesture("we", true, GridKeyGesturePolicy.oppositeOptions(true, false));
            g.start(1, 100, 100, direction, DISTANCE, false);
            g.move(1, 1, 100, 100 - dy);
            check(g.mode() == Mode.PENDING && g.forcesTap(), "关掉反向滑动选项后反向只点按");
            g.start(1, 100, 100, direction, DISTANCE, false);
            g.move(1, 1, 100, 100 + dy);
            check(g.mode() == Mode.SYMBOL, "设定方向仍滑出符号");
            g.start(1, 100, 100, direction, DISTANCE, false);
            check(g.hold() && g.mode() == Mode.OPTIONS, "长按仍弹出选项");
            g.start(1, 100, 100, direction, DISTANCE, false);
            g.move(1, 1, 126, 100);
            check(g.mode() == Mode.LETTER && g.selected() == 'E', "横滑仍限定字母");
        }

        // 开关关闭：两种纵滑都不响应，长按照旧。
        g = gesture(null, null, false);
        g.move(1, 1, 100, 95);
        check(!g.forcesTap(), "关闭时轻微移动仍交给按钮");
        g.move(1, 1, 100, 60);
        check(g.forcesTap(), "关闭时上滑离开键帽仍补一次点按");
        g.move(1, 1, 100, 140);
        check(g.mode() == Mode.PENDING, "关闭时纵滑不触发");
        check(g.forcesTap(), "关闭时反向下滑也补一次点按");
        check(g.hold() && g.mode() == Mode.OPTIONS, "关闭时长按照旧打开选项");
        check(!g.forcesTap(), "长按打开选项后不补点按");
        g = gesture("we", null, false);
        g.move(1, 1, 100, 140);
        check(g.forcesTap(), "两字母键关闭时下滑也补一次点按");
        g.move(1, 1, 130, 100);
        check(g.mode() == Mode.LETTER && !g.forcesTap(), "随后横滑限定字母不重复点按");
        g = gesture(null, null, false);
        g.move(1, 1, 140, 100);
        check(!g.forcesTap(), "关闭时纯横移不强制点按");
        g.move(1, 1, 100, 60);
        g.cancel();
        check(!g.forcesTap(), "关闭时纵滑被系统取消不输入");
        g.start(1, 100, 100, UP, DISTANCE, false);
        check(!g.forcesTap(), "新按压不继承关闭时的纵滑");

        // 「滑动距离」调大：14 dp 出头的快打漂移仍是点按，两个纵向方向都按这个距离。
        g = gesture(null, UP, 30, false);
        g.move(1, 1, 100, 90);
        check(g.mode() == Mode.PENDING && !g.consumed() && !g.forcesTap(), "距离 30 时上移 10 dp 交给按钮");
        g.move(1, 1, 100, 80);
        check(g.mode() == Mode.PENDING && !g.consumed() && g.forcesTap(),
            "距离 30 时上移 20 dp 仍是点按，移出键帽也补一次点按");
        g.move(1, 1, 100, 69);
        check(g.mode() == Mode.SYMBOL && !g.forcesTap(), "距离 30 时上移超过 30 dp 出符号");
        g = gesture(null, UP, 30, false);
        g.move(1, 1, 100, 69);
        check(!g.move(1, 1, 100, 84) && g.mode() == Mode.SYMBOL && g.move(1, 1, 100, 85)
            && g.mode() == Mode.DISARMED, "距离 30 时退到 15 dp 以内才取消");
        g = gesture(null, UP, 30, false);
        g.move(1, 1, 100, 120);
        check(g.mode() == Mode.PENDING && g.forcesTap(), "距离 30 时反向下移 20 dp 不开选项，仍是点按");
        g.move(1, 1, 100, 131);
        check(g.mode() == Mode.OPTIONS && !g.forcesTap(), "距离 30 时反向下移超过 30 dp 打开选项");
        g = gesture(null, null, 30, false);
        g.move(1, 1, 100, 95);
        check(!g.forcesTap(), "关闭滑动时 14 dp 以内的纵移交给按钮，与距离无关");
        g.move(1, 1, 100, 80);
        check(g.forcesTap(), "关闭滑动时超过 14 dp 的纵移补一次点按，与距离无关");
        g = gesture("we", UP, 48, false);
        check(g.move(1, 1, 125.5f, 100) && g.mode() == Mode.LETTER && g.selected() == 'E',
            "距离只管纵滑，横滑限定字母仍是 24 dp");

        // 空闲长按。
        g = gesture(null, UP, false);
        check(g.hold() && g.mode() == Mode.OPTIONS && g.consumed(), "空闲长按打开选项");
        check(!g.hold(), "长按只触发一次");
        // 主线程卡住时抬起先于长按回调送达（2026-11 nightly 的 API 35 模拟器卡了 0.6 到 0.9 秒）：松手时按满时限也按长按处理。
        g = gesture(null, null, false);
        check(!g.holdAtRelease(399, 400) && g.mode() == Mode.PENDING, "不到长按时限松手仍是点按");
        check(g.holdAtRelease(600, 400) && g.mode() == Mode.OPTIONS && !g.forcesTap(), "按满时限、长按回调没跑：松手打开选项");
        check(!g.holdAtRelease(600, 400), "长按回调已打开选项时松手不再打开");
        g = gesture(null, UP, false);
        g.move(1, 1, 100, 80);
        check(!g.holdAtRelease(900, 400) && g.mode() == Mode.SYMBOL, "已滑出符号时按满时限也不改成选项");
        g = gesture("we", UP, false);
        g.hold();
        g.move(1, 1, 135, 100);
        check(g.mode() == Mode.OPTIONS && g.selected() == 0, "长按已弹选项后不抢成横滑");

        // 组字中：纵滑和长按都是点按，横滑照常。
        g = gesture(null, UP, true);
        g.move(1, 1, 100, 60);
        g.move(1, 1, 100, 140);
        check(g.mode() == Mode.PENDING && !g.hold(), "组字中纵滑、长按都不触发");
        check(!g.holdAtRelease(900, 400) && g.forcesTap(), "组字中按满时限松手仍是点按");
        check(g.forcesTap(), "组字中松手补一次点按");
        g = gesture("we", UP, true);
        g.move(1, 1, 70, 100);
        check(g.mode() == Mode.LETTER && g.selected() == 'W' && !g.forcesTap(), "组字中横滑限定字母");
        g = gesture(null, UP, false);
        g.composing();
        g.move(1, 1, 100, 60);
        check(g.mode() == Mode.PENDING && g.forcesTap(), "按压中途开始组字后按点按处理");
        g = gesture(null, UP, false);
        g.move(1, 1, 100, 60);
        g.composing();
        check(g.mode() == Mode.SYMBOL, "已触发的符号不因之后开始组字而取消");

        // 18 键双拼横滑：反向重选，回中心不输入；横滑锁定后纵滑不改。
        g = gesture("we", UP, false);
        check(g.move(1, 1, 125.5f, 100) && g.mode() == Mode.LETTER && g.selected() == 'E', "右滑取右字母");
        check(g.move(1, 1, 74, 100) && g.selected() == 'W', "反向重选");
        g.move(1, 1, 100, 100);
        check(g.mode() == Mode.LETTER && g.selected() == 0 && g.consumed(), "回中心不输入，仍接管");
        g.move(1, 1, 100, 60);
        check(g.mode() == Mode.LETTER && !g.hold(), "横滑锁定后纵滑、长按不改");
        g = gesture("we", UP, false);
        g.move(1, 1, 130, 85);
        check(g.mode() == Mode.LETTER && g.selected() == 'E', "明显横滑允许少量纵移");
        g = gesture("we", UP, false);
        g.move(1, 1, 110, 80);
        check(g.mode() == Mode.SYMBOL, "纵向为主的斜滑出符号");
        g = gesture("we", UP, false);
        g.move(1, 1, 100, 85);
        g.move(1, 1, 130, 85);
        check(g.mode() == Mode.SYMBOL, "先触发的纵滑锁定，之后的横移不改");
        g = gesture(null, UP, false);
        g.move(1, 1, 140, 100);
        check(g.mode() == Mode.PENDING, "没有横滑的键横移仍是点按");

        // 没有符号的键：只有选项。
        g = new GridKeyGesturePolicy.Gesture(null, false);
        g.start(1, 100, 100, UP, DISTANCE, false);
        g.move(1, 1, 100, 60);
        check(g.mode() == Mode.PENDING, "没有符号时上滑不触发");

        // 多指、换指、取消。
        g = gesture("we", UP, false);
        g.move(1, 2, 100, 100);
        g.move(1, 1, 130, 100);
        check(g.mode() == Mode.CANCELLED && g.selected() == 0 && !g.forcesTap(), "多指后不输入");
        g = gesture(null, UP, false);
        g.move(1, 1, 100, 60);
        g.move(2, 1, 100, 60);
        check(g.mode() == Mode.CANCELLED, "符号触发后换指也取消");
        g = gesture(null, UP, true);
        g.cancel();
        check(g.mode() == Mode.CANCELLED && !g.forcesTap() && !g.hold(), "系统取消不补点按");
        g.start(1, 100, 100, UP, DISTANCE, false);
        check(g.mode() == Mode.PENDING && g.selected() == 0 && g.hold(), "新按压不继承取消和组字状态");
        // 26 键（#11822）：判定同 14/18 键；英文和按大小写写字的方案反方向不开选项，只补点按。
        g = new GridKeyGesturePolicy.Gesture(null, true, false);
        g.start(1, 100, 100, UP, DISTANCE, false);
        g.move(1, 1, 100, 120);
        check(g.mode() == Mode.PENDING && !g.consumed() && g.forcesTap(), "26 键英文反向下滑不开选项，仍补一次点按");
        g.move(1, 1, 100, 80);
        check(g.mode() == Mode.SYMBOL, "26 键英文随后上滑仍出符号");
        g = new GridKeyGesturePolicy.Gesture(null, true, false);
        g.start(1, 100, 100, UP, DISTANCE, false);
        g.move(1, 1, 120, 80);
        check(g.mode() == Mode.PENDING && !g.forcesTap(), "26 键斜滑（横向不小于纵向）不出符号，交给按钮");
        g = new GridKeyGesturePolicy.Gesture(null, true, false);
        g.start(1, 100, 100, UP, DISTANCE, false);
        check(g.hold() && g.mode() == Mode.OPTIONS, "26 键英文长按照旧打开选项");
        g = new GridKeyGesturePolicy.Gesture(null, true, false);
        g.start(1, 100, 100, UP, DISTANCE, false);
        check(g.holdSymbol() && g.mode() == Mode.SYMBOL && g.consumed() && !g.forcesTap(),
            "按大小写写字的方案长按直接出符号");
        check(!g.holdSymbol() && !g.hold(), "长按只触发一次");
        g.move(1, 1, 100, 140);
        check(g.mode() == Mode.SYMBOL, "长按出的符号不因之后的移动改变");
        g = new GridKeyGesturePolicy.Gesture(null, true, false);
        g.start(1, 100, 100, UP, DISTANCE, true);
        check(!g.holdSymbol() && g.mode() == Mode.PENDING, "候选态长按不出符号");
        g = new GridKeyGesturePolicy.Gesture(null, false, false);
        g.start(1, 100, 100, UP, DISTANCE, false);
        check(!g.holdSymbol(), "没有角标的键长按不出符号");
        g.move(1, 1, 100, 80);
        check(g.mode() == Mode.PENDING && g.forcesTap(), "没有角标的 26 键纵移离开键帽仍补一次点按");
        System.out.println("Android 14/18/26-key letter gestures: passed");
    }

    private static GridKeyGesturePolicy.Gesture gesture(String exact, String direction, boolean composing) {
        return gesture(exact, direction, DISTANCE, composing);
    }

    private static GridKeyGesturePolicy.Gesture gesture(String exact, String direction, float distance,
            boolean composing) {
        GridKeyGesturePolicy.Gesture gesture = new GridKeyGesturePolicy.Gesture(exact, true);
        gesture.start(1, 100, 100, direction, distance, composing);
        return gesture;
    }

    private static void check(boolean condition, String message) {
        if (!condition) throw new AssertionError(message);
    }
}
