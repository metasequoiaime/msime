package app.msime.android;

import android.graphics.Canvas;
import android.graphics.Paint;

/**
 * 按键组的 {@link KeyFaceParams} 画一个键的键面。每个放进键组的键有一个，记着这个键按当前参数、文字和尺寸算好的位置；参数、文字或尺寸变了才重新定位（量这个键自己的文字），绘制时只画，不量字、不分配对象。
 *
 * <p>绘制规则见 {@link KeyFaceParams}：主标签按排版宽度水平居中（两个字母的键面分开画、中间按模板的间距），竖直方向按内容域的中线对齐，所以同一组的主标签共用一条基线；字形表（{@link KeyGlyphs}）说按自己的墨迹居中的字（全角标点、声调）例外，墨迹中点落在同一条中线上；右上角提示按文字框靠右上角、在键帽轮廓收进去的地方挪进键帽，底部提示水平居中。
 */
final class KeyFaceRenderer {
    /**
     * 画一个键面要的几样：键格尺寸、各位置的颜色、能不能按，以及键组成员此刻的文字（{@link KeyFaceGroup.Member#faceText}）。按键（{@link KeyboardPressButton}，View 本来就有前三样）是一种；设置页的键盘缩略图没有 View，它的每个键格是另一种。
     */
    interface Host extends KeyFaceGroup.Member {
        int getWidth();

        int getHeight();

        /** 这个位置用的颜色。 */
        int faceColor(KeyFaceSlot slot);

        boolean isEnabled();
    }

    private final KeyFaceGroup group;
    private boolean prepared;
    private int preparedWidth;
    private int preparedHeight;
    private KeyFaceParams preparedParams;
    private String main = "";
    private String mainFirst = "";
    private String mainSecond = "";
    /** 主标签画的字号：组的字号，按自己的墨迹居中的字再乘字形表给的放大倍数。 */
    private float mainSize;
    private float mainX;
    private float mainSecondX;
    private float mainBaseline;
    private String corner = "";
    /** 右上角提示画的字号：组的提示字号，按自己的墨迹居中的角标再乘字形表给的放大倍数。 */
    private float cornerSize;
    private float cornerX;
    private float cornerBaseline;
    private String bottom = "";
    private float bottomX;
    private float bottomBaseline;

    KeyFaceRenderer(KeyFaceGroup group) {
        this.group = group;
    }

    KeyFaceGroup group() { return group; }

    /** 参数或这个键的文字变了：下次绘制前重新定位。 */
    void stale() { prepared = false; }

    void draw(Canvas canvas, Host key) {
        KeyFaceParams params = group.params();
        int width = key.getWidth();
        int height = key.getHeight();
        if (params == null || width <= 0 || height <= 0
                || !(group.measurer() instanceof PaintKeyFaceMeasurer measurer)) return;
        if (!prepared || params != preparedParams || width != preparedWidth || height != preparedHeight)
            prepare(key, measurer, params, width, height);
        KeyFaceTemplate template = group.template();
        boolean enabled = key.isEnabled();
        if (!main.isEmpty()) {
            Paint paint = paint(measurer, KeyFaceSlot.MAIN, mainSize, key.faceColor(KeyFaceSlot.MAIN),
                template, enabled);
            if (mainSecond.isEmpty()) {
                canvas.drawText(main, mainX, mainBaseline, paint);
            } else {
                canvas.drawText(mainFirst, mainX, mainBaseline, paint);
                canvas.drawText(mainSecond, mainSecondX, mainBaseline, paint);
            }
        }
        if (!corner.isEmpty()) {
            Paint paint = paint(measurer, KeyFaceSlot.TOP_RIGHT, cornerSize, key.faceColor(KeyFaceSlot.TOP_RIGHT), template,
                enabled);
            canvas.drawText(corner, cornerX, cornerBaseline, paint);
        }
        if (!bottom.isEmpty()) {
            Paint paint = paint(measurer, KeyFaceSlot.BOTTOM, params.bottom().sizePx(), key.faceColor(KeyFaceSlot.BOTTOM),
                template, enabled);
            canvas.drawText(bottom, bottomX, bottomBaseline, paint);
        }
    }

    private static Paint paint(PaintKeyFaceMeasurer measurer, KeyFaceSlot slot, float size, int color,
            KeyFaceTemplate template, boolean enabled) {
        Paint paint = measurer.paint(slot);
        paint.setTextSize(size);
        paint.setColor(color);
        KeyFaceTemplate.SlotSpec spec = template.slot(slot);
        paint.setAlpha(ColorPolicy.enabledAlpha(enabled, spec == null ? 255 : spec.alpha(), 96));
        return paint;
    }

    private void prepare(Host key, PaintKeyFaceMeasurer measurer, KeyFaceParams params, int width,
            int height) {
        prepared = true;
        preparedParams = params;
        preparedWidth = width;
        preparedHeight = height;
        main = TextPolicy.emptyIfNull(key.faceText(KeyFaceSlot.MAIN));
        // 键组换了列表（ImeKeyFaces.refresh）而键还画着列表外的字、之后又没换字时，这里才发现：照样补进组（记作漏网，见 KeyFaceGroup#include），下一帧按补过的参数画。
        group.include(KeyFaceSlot.MAIN, main);
        mainFirst = "";
        mainSecond = "";
        float size = params.main().sizePx();
        mainSize = size;
        float gap = group.template().pairGapEm() * size;
        KeyGlyphs.Placement placement = KeyGlyphs.place(main);
        mainBaseline = params.main().baseline(height);
        if (placement.ink() && !KeyFaceDomain.pairs(main, group.template().pairGapEm())) {
            // 字形表说这段文字按自己的墨迹居中（KeyFaceParams.Main#glyphX、#glyphBaseline）：字号再乘放大倍数，墨迹中点落在主标签区的中线上，再往下挪。
            mainSize = size * placement.scale();
            KeyFaceMeasurer.Ink ink = measurer.ink(KeyFaceSlot.MAIN, main, mainSize);
            mainX = params.main().glyphX(width, ink.left(), ink.right());
            mainBaseline = params.main().glyphBaseline(height, ink.top(), ink.bottom()) + placement.drop(size);
        } else if (KeyFaceDomain.pairs(main, group.template().pairGapEm())) {
            mainFirst = main.substring(0, 1);
            mainSecond = main.substring(1);
            float first = measurer.advance(KeyFaceSlot.MAIN, mainFirst, size);
            float total = first + gap + measurer.advance(KeyFaceSlot.MAIN, mainSecond, size);
            mainX = (width - total) / 2f + params.main().shiftXPx();
            mainSecondX = mainX + first + gap;
        } else if (!main.isEmpty()) {
            mainX = (width - measurer.advance(KeyFaceSlot.MAIN, main, size)) / 2f + params.main().shiftXPx();
        }
        KeyFaceParams.Hint topRight = params.topRight();
        corner = topRight == null ? "" : TextPolicy.emptyIfNull(key.faceText(KeyFaceSlot.TOP_RIGHT));
        group.include(KeyFaceSlot.TOP_RIGHT, corner);
        if (!corner.isEmpty()) {
            // 按文字框定位（排版宽度的右端、上行线），键帽轮廓在这里收进去时按这个键自己的尺寸沿对角线挪进来，挪不进来就不画。
            float hintSize = topRight.sizePx();
            KeyGlyphs.Placement cornerPlacement = KeyGlyphs.place(corner);
            cornerSize = hintSize * cornerPlacement.scale();
            KeyFaceMeasurer.Ink ink = measurer.ink(KeyFaceSlot.TOP_RIGHT, corner, cornerSize);
            if (cornerPlacement.ink()) {
                // 全角标点按自己的墨迹居中，放在一个数字角标的位置上（KeyGlyphs#CORNER_REFERENCE）：墨迹中点对准那个数字的排版宽度的中线和墨迹中线，再往下挪。
                float column = measurer.advance(KeyFaceSlot.TOP_RIGHT, KeyGlyphs.CORNER_REFERENCE, hintSize);
                KeyFaceMeasurer.Ink digit = measurer.ink(KeyFaceSlot.TOP_RIGHT, KeyGlyphs.CORNER_REFERENCE, hintSize);
                cornerX = width - topRight.insetXPx() - column / 2f - (ink.left() + ink.right()) / 2f;
                cornerBaseline = topRight.topBaseline() + (digit.top() + digit.bottom()) / 2f + cornerPlacement.drop(hintSize)
                    - (ink.top() + ink.bottom()) / 2f;
            } else {
                cornerX = width - topRight.insetXPx() - measurer.advance(KeyFaceSlot.TOP_RIGHT, corner, hintSize);
                cornerBaseline = topRight.topBaseline();
            }
            KeyOutline outline = group.environment().outline();
            if (!outline.none()) {
                float offset = outline.spans(width, height).cornerOffset(cornerX + ink.right(), cornerBaseline + ink.top(),
                    ink.width(), ink.height());
                if (Float.isNaN(offset)) {
                    corner = "";
                } else {
                    cornerX -= offset;
                    cornerBaseline += offset;
                }
            }
        }
        KeyFaceParams.Hint under = params.bottom();
        bottom = under == null ? "" : TextPolicy.emptyIfNull(key.faceText(KeyFaceSlot.BOTTOM));
        group.include(KeyFaceSlot.BOTTOM, bottom);
        if (!bottom.isEmpty()) {
            bottomX = (width - measurer.advance(KeyFaceSlot.BOTTOM, bottom, under.sizePx())) / 2f;
            bottomBaseline = height - under.insetPx() - under.inkBottomPx();
        }
    }
}
