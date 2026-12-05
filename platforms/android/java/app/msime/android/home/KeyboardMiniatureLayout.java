package app.msime.android.home;

import app.msime.android.KeyCellEdges;
import app.msime.android.KeyFaceRole;
import app.msime.android.KeyboardActionRow;
import app.msime.android.KeyboardGeometry;
import app.msime.android.KeyboardHeightRole;
import app.msime.android.KeyboardKeyRole;
import app.msime.android.KeyboardLayout;
import app.msime.android.KeyboardSpacingPolicy;
import app.msime.android.NineKeyLayout;
import app.msime.android.NineKeySidebarPolicy;
import app.msime.android.PanelGeometry;
import java.util.ArrayList;
import java.util.List;

/**
 * 设置页键盘缩略图的排布：把「按键布局」那张表（{@link KeyLayoutStylesPolicy#keyboard}）里的键按键盘自己的尺寸排到像素上，和键盘一样大，画的时候再整体缩小。
 *
 * <p>尺寸都取键盘用的同一批函数：每一行、每一块的高度是 {@link PanelGeometry#keyRowPx}（按行的 {@link KeyboardHeightRole}、用户的高度调整和行距），一行里各格的边是 {@link KeyCellEdges#edges}，键距是 {@link KeyboardSpacingPolicy#halfGapPixels}，键区两侧留 6 dp 减半个键距；九键的三列、网格三行和右列按 `LinearLayout` 的权重分法摊像素，左列是一整条底轨（{@link NineKeySidebarPolicy#rowHeight}）。表只提供键序、份额和 id；键盘用 `ImeLetterRows`、`ImeLayoutRows` 建的结构写在这里，设备检查（KeyboardMiniatureChecks）逐键对照离屏建出的真键盘。纯计算，JVM 冒烟直接测。
 */
public final class KeyboardMiniatureLayout {
    private KeyboardMiniatureLayout() {}

    /** 键区两侧的边距（dp），减去半个键距后是键区的左右内边距（与 `ImeStyler` 相同）。 */
    static final int EDGE_DP = 6;

    /**
     * 排布要的尺寸，都是键盘此刻会用的值。
     *
     * @param widthPx 键盘的宽（竖屏全宽）
     * @param heightAdjustmentDp 键盘高度调整，已按窗口夹过（{@code KeyboardHeightPolicy#windowHeightAdjustment}）
     * @param keySpacingTenths 键距（0.1 dp）
     * @param rowSpacingTenths 行距（0.1 dp）
     * @param topBandPx 键区上面候选行那一条的高度
     * @param bottomPx 键区下面的留白
     */
    public record Metrics(float density, int widthPx, int heightAdjustmentDp, int keySpacingTenths, int rowSpacingTenths,
            int topBandPx, int bottomPx) { }

    /**
     * 一个键：键帽的像素框（已扣掉键距），表里的键，键帽按哪个角色上色（{@link KeyboardKeyRole#PLAIN} 不画键帽），键面放进哪个键组（{@code null} 不进组，自己画）。
     */
    public record Cell(KeyLayoutStylesPolicy.Key key, KeyboardKeyRole cap, KeyFaceRole face,
            int left, int top, int right, int bottom) {
        public int width() { return right - left; }

        public int height() { return bottom - top; }
    }

    /** 九键左列的底轨（键距内缩后的那一块），整条画一个圆角。 */
    public record Rail(int left, int top, int right, int bottom) { }

    /** 排好的整副键盘：宽、高（候选行、键区和下面的留白）、候选行的高和每个键。 */
    public record Plan(int width, int height, int topBand, List<Cell> cells, List<Rail> rails) { }

    /**
     * 按 {@code rows}（{@link KeyLayoutStylesPolicy#keyboard} 那一副）排出整副键盘。
     *
     * @param tallReturn 9 键画的是右侧大回车外框
     * @param eighteen 14/18 键画的是 18 键
     */
    public static Plan plan(KeyLayoutStylesPolicy.Kind kind, boolean tallReturn, boolean eighteen,
            List<List<KeyLayoutStylesPolicy.Key>> rows, Metrics m) {
        Builder b = new Builder(m);
        int y = m.topBandPx();
        switch (kind) {
            case TWENTY_SIX -> y = letterRows(b, rows, y, false, null);
            case FOURTEEN -> y = letterRows(b, rows, y, true, eighteen ? KeyFaceRole.EIGHTEEN_LETTERS : KeyFaceRole.FOURTEEN_LETTERS);
            case NINE -> y = tallReturn ? tallReturnNine(b, rows, y) : nine(b, rows, y);
        }
        return new Plan(m.widthPx(), y + m.bottomPx(), m.topBandPx(), List.copyOf(b.cells), List.copyOf(b.rails));
    }

    /** 26 键和 14/18 键：数字行（有时，比字母行矮）、三行字母和功能行，都是整行铺满键区。14/18 键的三行字母在一个三行高的块里，块高与三行之和差一两个像素时按块高往下排。 */
    private static int letterRows(Builder b, List<List<KeyLayoutStylesPolicy.Key>> rows, int y, boolean grid,
            KeyFaceRole gridLetters) {
        int last = rows.size() - 1;
        int first = 0;
        if (numberRow(rows.get(0))) {
            // 数字行按下面的字母行数分摊高度调整，再按字母行的比例缩矮（`ImeLetterRows#addNumberRow`）。
            int height = b.rowPx(KeyboardHeightRole.numberRow(last - 1), false);
            b.row(rows.get(0), b.edge, y, b.innerWidth, height, (key, index) -> KeyFaceRole.NUMBER_ROW);
            y += height;
            first = 1;
        }
        int blockTop = y;
        for (int index = first; index < last; index++) {
            int letterRow = index - first;
            int height = b.rowPx(new KeyboardHeightRole(KeyboardGeometry.KEY_ROW_HEIGHT_DP, 3, letterRow,
                1), false);
            KeyFaceRole letters = grid ? gridLetters : KeyFaceRole.LETTERS;
            b.row(rows.get(index), b.edge, y, b.innerWidth, height,
                (key, position) -> key.tone() == KeyLayoutStylesPolicy.Tone.CHARACTER ? letters : KeyFaceRole.FUNCTIONS);
            y += height;
        }
        // 14/18 键的三行在一个 156 dp、三份行距的块里（`ImeStyler#adjustThreeRowBlockHeight`），块高按块自己的角色算。
        if (grid) y = blockTop + b.rowPx(new KeyboardHeightRole(KeyboardGeometry.KEY_ROW_HEIGHT_DP * 3, 1, 0, 3), false);
        int height = b.rowPx(KeyboardHeightRole.bottomRow(), false);
        b.row(rows.get(last), b.edge, y, b.innerWidth, height, (key, position) -> bottomFace(key));
        return y + height;
    }

    /** 功能行（底行）的键各进自己的组（{@code ImeKeyFaces#attachBottomRow}）；地球键不进组。 */
    static KeyFaceRole bottomFace(KeyLayoutStylesPolicy.Key key) {
        return switch (key.id()) {
            case KeyLayoutStylesPolicy.SYMBOL -> KeyFaceRole.BOTTOM_SYMBOL_PANEL;
            case KeyLayoutStylesPolicy.LANGUAGE -> KeyFaceRole.BOTTOM_LANGUAGE;
            case KeyLayoutStylesPolicy.COMMA -> KeyFaceRole.BOTTOM_COMMA;
            case KeyLayoutStylesPolicy.PERIOD -> KeyFaceRole.BOTTOM_PERIOD;
            case KeyLayoutStylesPolicy.SPACE -> KeyFaceRole.BOTTOM_SPACE;
            case KeyLayoutStylesPolicy.EMOJI -> KeyFaceRole.BOTTOM_EMOJI;
            case KeyLayoutStylesPolicy.RETURN -> KeyFaceRole.RETURN;
            case KeyLayoutStylesPolicy.LAYER -> KeyFaceRole.BOTTOM_LAYER;
            default -> null;
        };
    }

    private static boolean numberRow(List<KeyLayoutStylesPolicy.Key> row) {
        return !row.isEmpty() && row.get(0).id().startsWith("Digit");
    }

    /**
     * 9 键标准外框（`ImeLayoutRows#rebuildNineKeyRows`）：一个三行高的块（{@link KeyboardHeightRole#nineKeyGrid}）按 3 : 14 : 3 分成左列底轨、九宫格和右列，下面是功能行。表的前三行是 左列一格、三格网格、右列一格，第四行是功能行。
     */
    private static int nine(Builder b, List<List<KeyLayoutStylesPolicy.Key>> rows, int y) {
        int block = b.rowPx(KeyboardHeightRole.nineKeyGrid(), true);
        int[] columns = KeyCellEdges.edges(new float[] {NineKeyLayout.SIDE_COLUMN_WEIGHT, NineKeyLayout.GRID_WEIGHT,
            NineKeyLayout.SIDE_COLUMN_WEIGHT}, b.innerWidth);
        b.rail(b.edge + columns[0], y, columns[1] - columns[0], block, sidebar(rows, 3), false);
        b.grid(rows, b.edge + columns[1], y, columns[2] - columns[1], block);
        List<KeyLayoutStylesPolicy.Key> right = new ArrayList<>();
        for (int index = 0; index < 3; index++) right.add(rows.get(index).get(rows.get(index).size() - 1));
        b.column(right, b.edge + columns[2], y, columns[3] - columns[2], block);
        y += block;
        int height = b.rowPx(KeyboardHeightRole.bottomRow(), true);
        b.row(rows.get(3), b.edge, y, b.innerWidth, height, (key, position) -> bottomFace(key));
        return y + height;
    }

    /**
     * 9 键右侧大回车外框：整块四行高（{@link KeyboardHeightRole#threeRowsWithBottomRow}），三列各自上下分：左列是底轨和下面一格 符，中列是九宫格和下面一行 123 | 空格 | 中/英，右列上半是 ⌫、重输，下半是跨两行的回车。功能行不画。
     */
    private static int tallReturnNine(Builder b, List<List<KeyLayoutStylesPolicy.Key>> rows, int y) {
        int block = b.rowPx(KeyboardHeightRole.threeRowsWithBottomRow(), true);
        int bottom = b.rowPx(KeyboardHeightRole.bottomRow(), true);
        float side = KeyboardActionRow.tallReturnSideWeight(KeyboardLayout.QUANPIN_NINE_KEY_LAYOUT);
        float grid = KeyboardActionRow.tallReturnGridWeight(KeyboardLayout.QUANPIN_NINE_KEY_LAYOUT);
        int[] columns = KeyCellEdges.edges(new float[] {side, grid, side}, b.innerWidth);
        // 左列：底轨按权重 1 占去底行格以外的高度，底行格是一行底行的高。
        int upper = block - bottom;
        b.rail(b.edge + columns[0], y, columns[1] - columns[0], upper, sidebar(rows, 3), true);
        List<KeyLayoutStylesPolicy.Key> last = rows.get(3);
        b.row(List.of(last.get(0)), b.edge + columns[0], y + upper, columns[1] - columns[0], bottom,
            (key, position) -> KeyFaceRole.BOTTOM_SYMBOL_PANEL);
        // 中列：九宫格在上，底行那一行与九宫格同宽。
        b.grid(rows, b.edge + columns[1], y, columns[2] - columns[1], upper);
        b.row(last.subList(1, last.size() - 1), b.edge + columns[1], y + upper, columns[2] - columns[1], bottom,
            (key, position) -> bottomFace(key));
        // 右列：上半（⌫、重输）和回车格按 2 : 2 分整块，上半里两个键再各占一份。
        int[] halves = Builder.weights(block, new float[] {2, 2}, new int[] {0, 0});
        b.column(List.of(rows.get(0).get(rows.get(0).size() - 1), rows.get(1).get(rows.get(1).size() - 1)),
            b.edge + columns[2], y, columns[3] - columns[2], halves[0]);
        b.column(List.of(rows.get(2).get(rows.get(2).size() - 1)), b.edge + columns[2], y + halves[0],
            columns[3] - columns[2], halves[1]);
        return y + block;
    }

    /** 九键右列的键进哪一组：⌫、重输进功能键组，标准外框最下面印 0 的 ！ 和网格同组，跨两行的回车自己一组（{@code ImeLayoutRows}）。 */
    static KeyFaceRole rightColumnFace(KeyLayoutStylesPolicy.Key key) {
        if (KeyLayoutStylesPolicy.RETURN.equals(key.id())) return KeyFaceRole.TALL_RETURN;
        if (key.tone() == KeyLayoutStylesPolicy.Tone.FUNCTION && !"Backspace".equals(key.id()) && !key.id().isEmpty())
            return KeyFaceRole.NINE_LETTERS;
        return KeyFaceRole.FUNCTIONS;
    }

    /** 左列底轨上的符号：表里第一行那一格带着一整条（{@code stack}）时取它，否则取前三行各自的第一格。 */
    private static List<String> sidebar(List<List<KeyLayoutStylesPolicy.Key>> rows, int count) {
        KeyLayoutStylesPolicy.Key first = rows.get(0).get(0);
        if (!first.stack().isEmpty()) return first.stack();
        List<String> symbols = new ArrayList<>();
        for (int index = 0; index < count; index++) symbols.add(rows.get(index).get(0).face());
        return symbols;
    }

    /** 一行里第 {@code position} 个键进哪一组。 */
    private interface FaceOf {
        KeyFaceRole of(KeyLayoutStylesPolicy.Key key, int position);
    }

    private static final class Builder {
        final Metrics m;
        final int halfKey;
        final int halfRow;
        final int edge;
        final int innerWidth;
        final List<Cell> cells = new ArrayList<>();
        final List<Rail> rails = new ArrayList<>();

        Builder(Metrics m) {
            this.m = m;
            halfKey = KeyboardSpacingPolicy.halfGapPixels(m.keySpacingTenths(), m.density());
            halfRow = KeyboardSpacingPolicy.halfGapPixels(m.rowSpacingTenths(), m.density());
            edge = Math.max(0, Math.round(EDGE_DP * m.density()) - halfKey);
            innerWidth = m.widthPx() - 2 * edge;
        }

        int rowPx(KeyboardHeightRole role, boolean nineKeyGrid) {
            return PanelGeometry.keyRowPx(role, m.heightAdjustmentDp(), nineKeyGrid, m.density(), halfRow);
        }

        /** 一行键（`KeyRowLayout`）：按份额切格，键帽是格减去左右半个键距、上下半个行距；占位格（{@code rows} 为 0）只占宽度。 */
        void row(List<KeyLayoutStylesPolicy.Key> keys, int left, int top, int width, int height, FaceOf face) {
            float[] spans = new float[keys.size()];
            for (int index = 0; index < spans.length; index++) spans[index] = keys.get(index).weight();
            int[] edges = KeyCellEdges.edges(spans, width);
            for (int index = 0; index < keys.size(); index++) {
                KeyLayoutStylesPolicy.Key key = keys.get(index);
                if (key.rows() == 0) continue;
                add(key, face.of(key, index), left + edges[index] + halfKey, top + halfRow,
                    left + edges[index + 1] - halfKey, top + height - halfRow);
            }
        }

        /** 九宫格：三行按权重 1 分 {@code height}（`LinearLayout`），每行三格；表里每行第 2–4 格。 */
        void grid(List<List<KeyLayoutStylesPolicy.Key>> rows, int left, int top, int width, int height) {
            int[] shares = weights(height, new float[] {1, 1, 1}, new int[] {0, 0, 0});
            int y = top;
            for (int index = 0; index < 3; index++) {
                List<KeyLayoutStylesPolicy.Key> row = rows.get(index);
                row(row.subList(1, 4), left, y, width, shares[index], (key, position) -> KeyFaceRole.NINE_LETTERS);
                y += shares[index];
            }
        }

        /** 一列键（竖排的 `LinearLayout`，每个键权重 1、上下各半个行距的外边距）：外边距先从高度里扣掉，剩下的按权重分。 */
        void column(List<KeyLayoutStylesPolicy.Key> keys, int left, int top, int width, int height) {
            float[] weights = new float[keys.size()];
            int[] margins = new int[keys.size()];
            for (int index = 0; index < keys.size(); index++) {
                weights[index] = 1;
                margins[index] = 2 * halfRow;
            }
            int[] shares = weights(height, weights, margins);
            int y = top;
            for (int index = 0; index < keys.size(); index++) {
                y += halfRow;
                add(keys.get(index), rightColumnFace(keys.get(index)), left + halfKey, y, left + width - halfKey,
                    y + shares[index]);
                y += shares[index] + halfRow;
            }
        }

        /**
         * 左列底轨：整列按半个键距、半个行距内缩是底轨，底轨里的符号一屏最多 {@link NineKeySidebarPolicy#VISIBLE_ROWS} 个、均分高度，不画键帽，各带半个键距、半个行距的外边距。
         *
         * @param corner 末尾的符号印着 0（右侧大回车把 ！ 接到左列末尾），自己一组
         */
        void rail(int left, int top, int width, int height, List<String> symbols, boolean corner) {
            Rail rail = new Rail(left + halfKey, top + halfRow, left + width - halfKey, top + height - halfRow);
            rails.add(rail);
            int railHeight = rail.bottom() - rail.top();
            int row = NineKeySidebarPolicy.rowHeight(railHeight, symbols.size(),
                Math.round(NineKeySidebarPolicy.MIN_ROW_HEIGHT_DP * m.density()));
            int visible = Math.min(symbols.size(), row <= 0 ? 0 : railHeight / row);
            for (int index = 0; index < visible; index++) {
                String symbol = symbols.get(index);
                boolean zero = corner && index == symbols.size() - 1;
                int y = rail.top() + index * row;
                KeyLayoutStylesPolicy.Key key = new KeyLayoutStylesPolicy.Key(symbol, 1, KeyLayoutStylesPolicy.SIDEBAR,
                    KeyLayoutStylesPolicy.Tone.CHARACTER, 1);
                cells.add(new Cell(key, KeyboardKeyRole.PLAIN, zero ? KeyFaceRole.SIDE_CORNER : KeyFaceRole.SIDE_SYMBOLS,
                    rail.left() + halfKey, y + halfRow, rail.right() - halfKey, y + row - halfRow));
            }
        }

        void add(KeyLayoutStylesPolicy.Key key, KeyFaceRole face, int left, int top, int right, int bottom) {
            KeyboardKeyRole cap = switch (key.tone()) {
                case RETURN -> KeyboardKeyRole.RETURN;
                case FUNCTION -> KeyboardKeyRole.ACCENT;
                case CHARACTER -> KeyboardKeyRole.KEY;
            };
            cells.add(new Cell(key, cap, face, left, top, right, bottom));
        }

        /**
         * `LinearLayout` 按权重分剩余高度的办法（{@code measureVertical}）：先扣掉各个孩子的外边距（这里孩子的底高都是 0），剩下的依次分，每份 {@code (int) (权重 × 剩余 / 剩余权重)}，零头留给后面的孩子。
         */
        static int[] weights(int total, float[] weights, int[] margins) {
            int excess = total;
            float weightSum = 0;
            for (int index = 0; index < weights.length; index++) {
                excess -= margins[index];
                weightSum += weights[index];
            }
            int[] shares = new int[weights.length];
            for (int index = 0; index < weights.length; index++) {
                int share = (int) (weights[index] * excess / weightSum);
                excess -= share;
                weightSum -= weights[index];
                shares[index] = Math.max(0, share);
            }
            return shares;
        }
    }
}
