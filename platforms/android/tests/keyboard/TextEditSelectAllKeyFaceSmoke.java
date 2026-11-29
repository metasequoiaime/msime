import app.msime.android.KeyFaceEnvironment;
import app.msime.android.KeyFaceMeasurer;
import app.msime.android.KeyFaceParams;
import app.msime.android.KeyFaceRole;
import app.msime.android.KeyFaceSlot;
import app.msime.android.KeyFaceSolver;
import app.msime.android.KeyFaceTemplate;
import app.msime.android.KeyFaceTemplates;
import app.msime.android.KeyHintButton;
import app.msime.android.TextEditPanelModel;
import java.util.EnumMap;
import java.util.List;
import java.util.Map;

/**
 * 文本编辑面板「全选」键的键组（#11111）：「全选」固定 16 sp、「选行」固定 10 sp，不随键高变化；「选行」和居中的「全选」左右或上下隔得开 2 dp 就画，隔不开就不画，「全选」不左移、不缩小。
 */
public final class TextEditSelectAllKeyFaceSmoke {
    private TextEditSelectAllKeyFaceSmoke() { }

    /** 1 dp = 1 px。 */
    private static final KeyFaceEnvironment ENVIRONMENT = new KeyFaceEnvironment(1f, 1f);

    /** 假字体：每个字宽一个字号，墨迹从基线上 0.8 个字号到基线下 0.1 个字号，上行线在基线上 0.9 个字号。 */
    private static final KeyFaceMeasurer MEASURER = new KeyFaceMeasurer() {
        @Override public float advance(KeyFaceSlot slot, String text, float sizePx) { return text.length() * sizePx; }

        @Override public Ink ink(KeyFaceSlot slot, String text, float sizePx) {
            return new Ink(0, -0.8f * sizePx, text.length() * sizePx, 0.1f * sizePx);
        }

        @Override public float ascent(KeyFaceSlot slot, float sizePx) { return -0.9f * sizePx; }
    };

    public static void main(String[] args) {
        KeyFaceTemplate template = KeyFaceTemplates.TEXT_EDIT_SELECT_ALL;
        check(KeyFaceRole.TEXT_EDIT_SELECT_ALL.template() == template && KeyFaceRole.TEXT_EDIT_SELECT_ALL.leaders().isEmpty(),
            "全选自己一组，不以别的组为上限");
        check(KeyFaceRole.TEXT_EDIT_SELECT_ALL.lifetime() == KeyFaceRole.Lifetime.PANEL, "全选的组随面板，不随建键行");
        check(template.strategies().equals(List.of(KeyFaceTemplate.Strategy.CENTERED)), "放不下角标时只能不画，不左移、不缩小");
        check(TextEditPanelModel.selectAllDomain().texts().equals(Map.of(
            KeyFaceSlot.MAIN, List.of(TextEditPanelModel.key(TextEditPanelModel.Action.SELECT_ALL).label()),
            KeyFaceSlot.TOP_RIGHT, List.of(TextEditPanelModel.cornerHint(TextEditPanelModel.Action.SELECT_ALL)))),
            "内容域取面板模型里的键面文字和角标");

        // 「全选」宽 32、墨迹高 14.4，居中时墨迹上边在 (高 - 14.4) / 2；「选行」宽 20，右边离右边 5，墨迹下边在 13。
        KeyFaceParams wide = solve(165, 50);
        check(drawn(wide) && wide.main().shiftXPx() == 0, "横屏的宽键：角标在主标签右边，两者都照常画");
        check(drawn(solve(74, 50)), "竖屏的键左右叠着，但上下隔得开：照画");
        check(drawn(solve(74, 45)), "上下正好隔开 2 dp 还算放得下");
        KeyFaceParams shortKey = solve(74, 44);
        check(shortKey.strategy() == KeyFaceTemplate.Strategy.HIDE_HINTS && shortKey.topRight() == null,
            "矮键上左右、上下都隔不开：不画角标");
        check(shortKey.main().sizePx() == wide.main().sizePx() && shortKey.main().shiftXPx() == 0,
            "不画角标时主标签不缩小、不左移");

        // 字号固定：键再高也不放大，跟随键盘的字体缩放。
        KeyFaceParams tall = solve(74, 120);
        check(tall.main().sizePx() == 16 && tall.topRight().sizePx() == KeyHintButton.CORNER_HINT_SP,
            "高键上仍是 16 sp 和角标字号：" + tall.main().sizePx() + " " + tall.topRight().sizePx());
        check(wide.main().sizePx() == 16 && near(wide.topRight().insetXPx(), KeyHintButton.CORNER_HINT_RIGHT_DP)
            && near(wide.topRight().insetPx(), KeyHintButton.CORNER_HINT_TOP_DP), "角标离上边、右边与字母键角标相同");
        KeyFaceParams scaled = solve(165, 50, new KeyFaceEnvironment(1f, 1.15f));
        check(near(scaled.main().sizePx(), 16 * 1.15f), "主标签跟随键盘的字体缩放");
        System.out.println("TextEditSelectAllKeyFaceSmoke passed");
    }

    private static boolean near(float a, float b) {
        return Math.abs(a - b) < 0.01f;
    }

    private static boolean drawn(KeyFaceParams params) {
        return params.strategy() == KeyFaceTemplate.Strategy.CENTERED && params.topRight() != null;
    }

    private static KeyFaceParams solve(int width, int height) {
        return solve(width, height, ENVIRONMENT);
    }

    private static KeyFaceParams solve(int width, int height, KeyFaceEnvironment environment) {
        Map<KeyFaceSlot, KeyFaceSolver.Cell> cells = new EnumMap<>(KeyFaceSlot.class);
        cells.put(KeyFaceSlot.MAIN, new KeyFaceSolver.Cell(width, height));
        cells.put(KeyFaceSlot.TOP_RIGHT, new KeyFaceSolver.Cell(width, height));
        return KeyFaceSolver.solve(KeyFaceTemplates.TEXT_EDIT_SELECT_ALL,
            TextEditPanelModel.selectAllDomain().measure(MEASURER, 0), environment, cells);
    }

    private static void check(boolean condition, String message) {
        if (!condition) throw new AssertionError(message);
    }
}
