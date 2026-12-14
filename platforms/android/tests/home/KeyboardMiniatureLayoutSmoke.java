import app.msime.android.KeyFaceRole;
import app.msime.android.KeyboardHeightRole;
import app.msime.android.KeyboardKeyRole;
import app.msime.android.PanelGeometry;
import app.msime.android.TouchKeyStyle;
import app.msime.android.home.KeyLayoutStylesPolicy;
import app.msime.android.home.KeyboardMiniatureLayout;
import java.util.List;

/** 设置页键盘缩略图的排布（{@link KeyboardMiniatureLayout}）：按键盘自己的尺寸函数排出的像素。 */
public final class KeyboardMiniatureLayoutSmoke {
    private static void check(boolean value, String message) {
        if (!value) throw new AssertionError(message);
    }

    /** 1080 px 宽、密度 2.75、默认键距 6 dp、行距 7 dp、不调高度：半个键距 8 px，半个行距 10 px，键区两侧 9 px。 */
    private static final KeyboardMiniatureLayout.Metrics DEFAULT = new KeyboardMiniatureLayout.Metrics(2.75f, 1080, 0, 60, 70, 0, 0);

    private static KeyboardMiniatureLayout.Cell cell(KeyboardMiniatureLayout.Plan plan, String id) {
        for (KeyboardMiniatureLayout.Cell cell : plan.cells()) if (cell.key().id().equals(id)) return cell;
        throw new AssertionError("no key " + id);
    }

    private static KeyboardMiniatureLayout.Plan plan(KeyLayoutStylesPolicy.Kind kind, TouchKeyStyle.Row style, boolean numberRow,
            boolean eighteen, KeyboardMiniatureLayout.Metrics metrics) {
        List<List<KeyLayoutStylesPolicy.Key>> rows = KeyLayoutStylesPolicy.keyboard(kind, style, numberRow, eighteen);
        return KeyboardMiniatureLayout.plan(kind, style == TouchKeyStyle.Row.TALL_RETURN, eighteen, rows, metrics);
    }

    public static void main(String[] args) {
        // 26 键：四行各 px(52) + 2 × 10 = 163 px，键帽 143 px 高，行与行之间 20 px，键与键之间 16 px。
        KeyboardMiniatureLayout.Plan twentySix = plan(KeyLayoutStylesPolicy.Kind.TWENTY_SIX, TouchKeyStyle.Row.STANDARD, false,
            false, DEFAULT);
        check(twentySix.height() == 4 * 163, "26 keys: four rows of 163 px, got " + twentySix.height());
        KeyboardMiniatureLayout.Cell q = cell(twentySix, "KeyQ");
        check(q.left() == 9 + 8 && q.top() == 10 && q.height() == 143, "26 keys: Q at the key area's edge plus half a gap");
        check(q.face() == KeyFaceRole.LETTERS && q.cap() == KeyboardKeyRole.KEY, "26 keys: letters in the letter group");
        // 第二行两端各缩进半格（`ImeLetterRows`）：A 的格从 1062 × 0.5 / 10 = 53 px 开始。
        KeyboardMiniatureLayout.Cell a = cell(twentySix, "KeyA");
        check(a.left() == 9 + 53 + 8 && a.top() == 163 + 10, "26 keys: the second row is indented by half a key");
        KeyboardMiniatureLayout.Cell w = cell(twentySix, "KeyW");
        check(a.width() == w.width() || Math.abs(a.width() - w.width()) <= 1, "26 keys: second-row keys as wide as the first row's");
        check(cell(twentySix, "Backspace").face() == KeyFaceRole.FUNCTIONS
            && cell(twentySix, "Backspace").cap() == KeyboardKeyRole.ACCENT, "26 keys: ⌫ is a function key");
        check(cell(twentySix, "Enter").cap() == KeyboardKeyRole.RETURN && cell(twentySix, "Enter").face() == KeyFaceRole.RETURN,
            "26 keys: return");
        check(cell(twentySix, "Space").face() == KeyFaceRole.BOTTOM_SPACE, "26 keys: space in its own group");
        for (KeyboardMiniatureLayout.Cell key : twentySix.cells())
            check(key.left() >= 0 && key.right() <= 1080 && key.width() > 0 && key.height() > 0, "26 keys: key inside the keyboard");

        // 数字行比字母行矮（`KeyboardHeightRole#numberRow`）：键高 52 × 0.8 = 42 dp，px(42) = 116，加两个半行距 136 px；字母行往下挪这么多。
        KeyboardMiniatureLayout.Plan digits = plan(KeyLayoutStylesPolicy.Kind.TWENTY_SIX, TouchKeyStyle.Row.STANDARD, true,
            false, DEFAULT);
        KeyboardMiniatureLayout.Cell one = cell(digits, "Digit1");
        check(one.face() == KeyFaceRole.NUMBER_ROW && one.top() == 10 && one.height() == 116,
            "26 keys: the number row is 0.8 of a letter row, got " + one.height() + " px");
        check(digits.height() == 136 + 4 * 163 && cell(digits, "KeyQ").top() == 136 + 10,
            "26 keys: the number row adds 136 px, got " + digits.height());
        KeyboardMiniatureLayout.Plan fourteenDigits = plan(KeyLayoutStylesPolicy.Kind.FOURTEEN, TouchKeyStyle.Row.STANDARD, true,
            false, DEFAULT);
        check(cell(fourteenDigits, "Digit1").height() == 116 && fourteenDigits.height() == 136 + 4 * 163,
            "14 keys: the same number row over the block, got " + fourteenDigits.height());
        // 调高键盘时数字行按第一行字母分到调整再缩小，与键盘的数字行同一个函数。
        for (int adjustment : new int[] {-20, 20, 60}) {
            KeyboardMiniatureLayout.Plan adjusted = plan(KeyLayoutStylesPolicy.Kind.TWENTY_SIX, TouchKeyStyle.Row.STANDARD, true,
                false, new KeyboardMiniatureLayout.Metrics(2.75f, 1080, adjustment, 60, 70, 0, 0));
            int expected = PanelGeometry.keyRowPx(KeyboardHeightRole.numberRow(3), adjustment, false, 2.75f, 10);
            check(cell(adjusted, "Digit1").height() + 20 == expected && cell(adjusted, "KeyQ").top() == expected + 10,
                "26 keys: number row at " + adjustment + " dp is " + (cell(adjusted, "Digit1").height() + 20) + " px, keyboard "
                    + expected);
        }

        // 候选行和下面的留白只加在上下。
        KeyboardMiniatureLayout.Plan banded = plan(KeyLayoutStylesPolicy.Kind.TWENTY_SIX, TouchKeyStyle.Row.STANDARD, false,
            false, new KeyboardMiniatureLayout.Metrics(2.75f, 1080, 0, 60, 70, 130, 110));
        check(banded.height() == 130 + 4 * 163 + 110 && cell(banded, "KeyQ").top() == 130 + 10, "Top band and bottom space");

        // 14 键：三行字母在一个块里，功能行从块底开始。
        KeyboardMiniatureLayout.Plan fourteen = plan(KeyLayoutStylesPolicy.Kind.FOURTEEN, TouchKeyStyle.Row.STANDARD, false,
            false, DEFAULT);
        check(fourteen.height() == 4 * 163, "14 keys: block of three rows and the function row");
        check(cell(fourteen, "Enter").top() == 3 * 163 + 10, "14 keys: function row under the block");

        // 9 键：左列底轨、九宫格、右列，功能行的格边与九宫格的列边对齐（符 占 1.5 / 10，左列 3 / 20）。
        KeyboardMiniatureLayout.Plan nine = plan(KeyLayoutStylesPolicy.Kind.NINE, TouchKeyStyle.Row.STANDARD, false, false,
            DEFAULT);
        check(nine.rails().size() == 1, "9 keys: one rail on the left");
        KeyboardMiniatureLayout.Cell layer = cell(nine, "SoftLayer");
        KeyboardMiniatureLayout.Cell firstGrid = null;
        for (KeyboardMiniatureLayout.Cell key : nine.cells())
            if (key.face() == KeyFaceRole.NINE_LETTERS && key.cap() == KeyboardKeyRole.KEY && (firstGrid == null || key.left() < firstGrid.left()))
                firstGrid = key;
        check(firstGrid != null && layer.left() == firstGrid.left(), "9 keys: 123 lines up with the grid's first column");
        check(nine.height() == 4 * 163, "9 keys: three-row block and the function row");
        int sidebar = 0;
        for (KeyboardMiniatureLayout.Cell key : nine.cells()) if (key.cap() == KeyboardKeyRole.PLAIN) sidebar++;
        check(sidebar == 3, "9 keys: three capless symbols on the rail");
        check(cell(nine, "Backspace").face() == KeyFaceRole.FUNCTIONS, "9 keys: ⌫ in the function group");

        // 右侧大回车：回车占右列下半，与 符 同在块底结束。
        KeyboardMiniatureLayout.Plan tall = plan(KeyLayoutStylesPolicy.Kind.NINE, TouchKeyStyle.Row.TALL_RETURN, false, false,
            DEFAULT);
        KeyboardMiniatureLayout.Cell enter = cell(tall, "Enter");
        KeyboardMiniatureLayout.Cell symbol = cell(tall, "SoftSymbol");
        check(enter.face() == KeyFaceRole.TALL_RETURN && enter.bottom() == symbol.bottom(), "Tall return ends with 符");
        check(enter.top() == 2 * 163 + 10 && enter.height() == 2 * 163 - 20, "Tall return spans two rows");
        int corner = 0;
        for (KeyboardMiniatureLayout.Cell key : tall.cells()) if (key.face() == KeyFaceRole.SIDE_CORNER) corner++;
        check(corner == 1, "Tall return: the appended ！ is the rail's corner symbol");

        // 调高 12 dp：九键的功能行不变高，整块拿全部调整。
        KeyboardMiniatureLayout.Plan taller = plan(KeyLayoutStylesPolicy.Kind.NINE, TouchKeyStyle.Row.STANDARD, false, false,
            new KeyboardMiniatureLayout.Metrics(2.75f, 1080, 12, 60, 70, 0, 0));
        check(cell(taller, "SoftLayer").height() == 143, "9 keys taller: the function row keeps its height");
        check(taller.height() == nine.height() + Math.round(12 * 2.75f), "9 keys taller: the block takes the adjustment");
        System.out.println("Android keyboard miniature layout passed");
    }
}
