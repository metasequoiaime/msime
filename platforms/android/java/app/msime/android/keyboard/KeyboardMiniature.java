package app.msime.android;

import android.graphics.Canvas;
import android.graphics.Color;
import android.graphics.Paint;
import android.graphics.Typeface;
import android.graphics.drawable.Drawable;
import android.text.TextPaint;
import java.util.ArrayList;
import java.util.EnumMap;
import java.util.List;
import java.util.Map;
import java.util.Set;
import java.util.function.Supplier;

/**
 * 设置页的键盘缩略图：按键盘自己的尺寸排好的一副键盘（每个键的像素框由调用方给，见 {@code home.KeyboardMiniatureLayout}），按键盘的规则画出来，再整体缩小到预览框里。
 *
 * <p>画法都是键盘那一份：键组按 {@link KeyFaceGroups} 建（同一个模板、内容域、字体、环境和上限），每个键把自己的键格报给组，组按最小的键格定字号；键面由 {@link KeyFaceRenderer} 画，图标由 {@link KeyboardIconPaths} 按组算的边长画，空格由 {@link SpaceKeyFacePainter} 画；键帽是 {@link KeyCaps}，背景是 {@link KeyboardSkinBackgroundDrawable}，九键左列是一整条圆角底轨。候选行那一条的高度按键盘的同一条规则算（{@link #bandPx}），里面画几个示意的候选。不画阴影和按下的样子。
 */
public final class KeyboardMiniature {
    /**
     * 一个键。
     *
     * @param id 键在「按键布局」那张表里的 id（高亮时按它找键），没有时为空串
     * @param cap 键帽按哪个角色上色；{@link KeyboardKeyRole#PLAIN} 不画键帽（九键左列的符号）
     * @param role 键面放进哪一组；{@code null} 不进组、不画键面
     * @param face 主标签（文字或图标）和右上角
     * @param bottomHint 底部的双拼提示，没有时为空串
     * @param slots 这个键可能用到的提示位置（放进组时声明，与键盘相同）
     * @param fixedText 文字固定的键（字母、符号……）；为假时这个键的全部状态已经在组的内容域里（{@link KeyFaceSpec}）
     * @param space 空格：键面自己画（方案短名和麦克风）
     */
    public record Key(String id, int left, int top, int right, int bottom, KeyboardKeyRole cap, KeyFaceRole role, KeyFace face,
            String bottomHint, Set<KeyFaceSlot> slots, boolean fixedText, boolean space) {
        public int width() { return right - left; }

        public int height() { return bottom - top; }
    }

    /** 九键左列的底轨。 */
    public record Rail(int left, int top, int right, int bottom) { }

    /**
     * 候选行那一条按键盘的规则算高度要的几项。
     *
     * @param glossRows 候选行为释义预留的行数
     * @param scalePercent 「候选栏大小」
     * @param textPx 候选字的字号（px，已含字体缩放）
     * @param typeface 候选字的字体（皮肤的字体，量的时候按粗体）
     * @param paddingDp 候选项上下的额外留白（候选外观）
     * @param readingRowPx 空闲时预留的读音行（14/18 键等）的高度，按键盘的量法（{@link ReadingRowSizing}）；不预留时为 0
     * @param toolbarPercent 单独设置的工具栏尺寸；没设置时为 0
     * @param heightPercent 「候选栏高度」
     * @param windowHeightDp 键盘所在窗口的可用高度，限制加高量
     */
    public record Band(int glossRows, int scalePercent, float textPx, Typeface typeface, int paddingDp, int readingRowPx,
            int toolbarPercent, int heightPercent, int windowHeightDp) { }

    /** 候选行那一条在空闲时的高度（px）：与键盘的 {@code ImePanelLayout#applyTopBand} 同一条规则（{@link PanelGeometry#topBand}，下限也按「候选栏大小」取 {@link PanelGeometry.BandFloor#of}），候选行按 {@link CandidateStripSizing#contentHeightPx} 量。 */
    public static int bandPx(Band band, float density) {
        int readingRow = band.readingRowPx();
        float content = CandidateStripSizing.contentHeightPx(new TextPaint(Paint.ANTI_ALIAS_FLAG), band.glossRows(),
            Typeface.create(band.typeface(), Typeface.BOLD), band.textPx(), pixels(4000, density)) / density;
        int line = pixels(CandidateStripHeightPolicy.heightDp(band.glossRows(), band.scalePercent(), content,
            band.paddingDp()), density);
        int design = pixels(CandidateStripHeightPolicy.designHeightDp(band.glossRows()), density);
        int toolbar = band.toolbarPercent() > 0 ? pixels(ToolbarSizePolicy.heightDp(band.toolbarPercent()), density) : 0;
        // 缩略图画的总是中文键盘，没有从别的键盘带进来的读音行。
        return PanelGeometry.topBand(new PanelGeometry.TopBandInputs(readingRow, false, line, design, toolbar, true, false),
            PanelGeometry.BandFloor.of(band.scalePercent(), density, 0),
            PanelGeometry.LineRaise.of(band.heightPercent(), band.windowHeightDp(), density)).idle();
    }

    /** 与键盘服务的 {@code pixels(double)} 相同：四舍五入且至少 1 px。 */
    private static int pixels(double dp, float density) {
        if (dp <= 0) return 0;
        return BoundsPolicy.atLeast(DimensionPolicy.pixels((float) dp, density), 1);
    }

    private final KeyboardSkin skin;
    private final float density;
    private final int width;
    private final int height;
    private final int topBand;
    private final float candidateTextPx;
    private final Typeface candidateTypeface;
    private final List<Cell> cells = new ArrayList<>();
    private final Map<KeyFaceRole, KeyFaceGroup> groups;
    private final List<Rail> rails;
    private final String spaceLabel;
    private final boolean spaceMic;
    private final Drawable background;
    private final Paint paint = new Paint(Paint.ANTI_ALIAS_FLAG);
    private final SpaceKeyFacePainter spacePainter = new SpaceKeyFacePainter();

    /**
     * @param inputs 建组的输入，与键盘此刻的一样（密度、字体缩放、等宽、键帽轮廓、{@link KeyFaceLayout}）
     * @param width 整副键盘的宽（px）
     * @param height 整副键盘的高（px，含候选行和下面的留白）
     * @param topBand 候选行那一条的高（{@link #bandPx}）
     * @param nineKeyShuangpin 九键双拼数字键的声韵提示
     * @param spaceLabel 空格上的方案短名（{@link SpaceKeyFace#schemeLabel}）
     * @param spaceMic 空格上画麦克风（开着长按空格语音）
     */
    public KeyboardMiniature(KeyboardSkin skin, KeyFaceGroups.Inputs inputs, int width, int height, int topBand,
            Band band, List<Key> keys, List<Rail> rails, Supplier<List<NineKeyShuangpinKeypad.Face>> nineKeyShuangpin,
            String spaceLabel, boolean spaceMic) {
        this.skin = skin;
        this.density = inputs.density();
        this.width = width;
        this.height = height;
        this.topBand = topBand;
        this.candidateTextPx = band.textPx();
        this.candidateTypeface = band.typeface();
        this.rails = List.copyOf(rails);
        this.spaceLabel = spaceLabel;
        this.spaceMic = spaceMic;
        background = new KeyboardSkinBackgroundDrawable(skin, density);
        background.setBounds(0, 0, width, height);
        // 左列的符号表：整栏一组、印 0 的那一格自己一组（{@code ImeKeyFaces#beginSideSymbols}）。
        List<String> side = new ArrayList<>();
        String corner = null;
        for (Key key : keys) {
            if (key.role() == KeyFaceRole.SIDE_SYMBOLS || key.role() == KeyFaceRole.SIDE_CORNER) side.add(key.face().mainText());
            if (key.role() == KeyFaceRole.SIDE_CORNER) corner = key.face().mainText();
        }
        KeyFaceDomain sideSymbols = side.isEmpty() ? KeyFaceGroups.ATTACHED_TEXTS : KeyFaceGroups.sideSymbols(side);
        KeyFaceDomain sideCorner = KeyFaceGroups.sideCorner(corner);
        groups = new EnumMap<>(KeyFaceRole.class);
        for (Key key : keys) {
            KeyFaceGroup group = null;
            if (key.role() != null) {
                group = groups.computeIfAbsent(key.role(), role -> KeyFaceGroups.create(role, inputs,
                    KeyFaceGroups.domain(role, inputs.layout(), sideSymbols, sideCorner, nineKeyShuangpin)));
            }
            cells.add(new Cell(key, group));
        }
        for (Cell cell : cells) {
            if (cell.group == null) continue;
            cell.group.attach(cell, cell.key.slots(), cell.key.fixedText());
            cell.group.cellChanged(cell, cell.key.width(), cell.key.height());
        }
        KeyFaceGroups.link(groups.keySet(), groups::get);
        for (Cell cell : cells) cell.prepareCap();
    }

    public int width() { return width; }

    public int height() { return height; }

    /** 每个键（键盘自己的像素坐标）。 */
    public List<Key> keys() {
        List<Key> keys = new ArrayList<>(cells.size());
        for (Cell cell : cells) keys.add(cell.key);
        return keys;
    }

    /** 九键左列的底轨（键盘自己的像素坐标）。 */
    public List<Rail> rails() { return rails; }

    /** 候选行那一条的高（px）：键区从这里开始。 */
    public int topBand() { return topBand; }

    /** 建出来的键组，按角色（设备检查拿它和真键盘的组比字号）。 */
    public Map<KeyFaceRole, KeyFaceGroup> groups() { return java.util.Collections.unmodifiableMap(groups); }

    /** 按 {@code scale} 缩小后画在 {@code canvas} 的原点。 */
    public void draw(Canvas canvas, float scale) {
        int saved = canvas.save();
        canvas.scale(scale, scale);
        background.draw(canvas);
        drawBand(canvas);
        paint.setStyle(Paint.Style.FILL);
        float railRadius = pixels(skin.cornerRadius(), density);
        paint.setColor(Color.parseColor(skin.sidebarBackground()));
        for (Rail rail : rails) canvas.drawRoundRect(rail.left(), rail.top(), rail.right(), rail.bottom(), railRadius,
            railRadius, paint);
        for (Cell cell : cells) cell.draw(canvas);
        canvas.restoreToCount(saved);
    }

    /** 候选行那一条：靠下画几个示意的候选，首选用强调色，字号与键盘的候选字相同。 */
    private void drawBand(Canvas canvas) {
        if (topBand <= 0) return;
        paint.setTypeface(Typeface.create(candidateTypeface, Typeface.BOLD));
        paint.setTextSize(candidateTextPx);
        paint.setTextAlign(Paint.Align.LEFT);
        Paint.FontMetrics metrics = paint.getFontMetrics();
        float baseline = topBand / 2f - (metrics.ascent + metrics.descent) / 2f;
        float x = pixels(12, density);
        String[] samples = {"你好", "拟好", "你", "泥"};
        for (int index = 0; index < samples.length; index++) {
            paint.setColor(Color.parseColor(index == 0 ? skin.accent() : skin.keyForeground()));
            canvas.drawText(samples[index], x, baseline, paint);
            x += paint.measureText(samples[index]) + pixels(20, density);
        }
        paint.setTypeface(Typeface.DEFAULT);
    }

    /** 一个键：键组的成员（报键格、给文字），画的时候是键面渲染器的宿主。 */
    private final class Cell implements KeyFaceRenderer.Host {
        final Key key;
        final KeyFaceGroup group;
        final KeyFaceRenderer renderer;
        final int mainColor;
        Drawable cap;

        Cell(Key key, KeyFaceGroup group) {
            this.key = key;
            this.group = group;
            this.renderer = group == null || key.space() ? null : new KeyFaceRenderer(group);
            mainColor = Color.parseColor(KeyCaps.foreground(skin, key.cap(), false));
        }

        void prepareCap() {
            if (key.cap() == KeyboardKeyRole.PLAIN) return;
            boolean action = key.cap() == KeyboardKeyRole.ACCENT || key.cap() == KeyboardKeyRole.RETURN;
            cap = KeyCaps.drawable(skin, Color.parseColor(KeyCaps.background(skin, key.cap(), false)), action,
                skin.cornerRadius(), density);
            cap.setBounds(key.left(), key.top(), key.right(), key.bottom());
        }

        void draw(Canvas canvas) {
            if (cap != null) cap.draw(canvas);
            if (group == null) return;
            KeyFaceParams params = group.params();
            int saved = canvas.save();
            canvas.translate(key.left(), key.top());
            if (key.space()) {
                float mic = spaceMic && params != null && params.iconPx() > 0
                    ? Math.min(params.iconPx(), key.height()) : 0f;
                float label = params != null ? params.main().sizePx() : 0f;
                spacePainter.draw(canvas, key.width(), key.height(), spaceLabel, false, mic, label, density,
                    Color.parseColor(skin.toolbarIcon()));
            } else {
                if (key.face().icon() != null && params != null && params.iconPx() > 0) {
                    float size = params.iconPx();
                    KeyboardIconPaths.draw(canvas, paint, KeyboardIconKey.iconFor(key.face().icon()),
                        (key.width() - size) / 2f, (key.height() - size) / 2f, size, mainColor);
                }
                renderer.draw(canvas, this);
            }
            canvas.restoreToCount(saved);
        }

        @Override public int getWidth() { return key.width(); }

        @Override public int getHeight() { return key.height(); }

        @Override public boolean isEnabled() { return true; }

        /** 右上角：画图标的键（回车的「换行」）用键自己的文字色，字母和九键的角标用皮肤的提示色；底部的双拼提示用强调色（{@code ImeStyler}）。 */
        @Override public int faceColor(KeyFaceSlot slot) {
            return switch (slot) {
                case TOP_RIGHT -> key.face().icon() != null ? mainColor : Color.parseColor(skin.hint());
                case BOTTOM -> Color.parseColor(skin.accent());
                default -> mainColor;
            };
        }

        @Override public void faceParamsChanged() { }

        @Override public String faceText(KeyFaceSlot slot) {
            if (key.space()) return slot == KeyFaceSlot.MAIN ? BottomRowKeyFaceDomains.SPACE_LABEL_REFERENCE : "";
            return switch (slot) {
                case MAIN -> key.face().mainText();
                case TOP_RIGHT -> key.face().corner();
                case BOTTOM -> key.bottomHint();
            };
        }

        @Override public boolean drawsIcons() { return key.face().icon() != null; }
    }
}
