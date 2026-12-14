package app.msime.android.home;

import android.content.Context;
import android.graphics.Canvas;
import android.graphics.Paint;
import android.graphics.RectF;
import android.view.View;
import androidx.annotation.Nullable;
import app.msime.android.ColorPolicy;
import app.msime.android.DimensionPolicy;
import app.msime.android.DrawablePolicy;
import app.msime.android.KeyboardMiniature;
import app.msime.android.KeyboardSkin;
import app.msime.android.ThemeColorPolicy;
import app.msime.android.TouchKeyStyle;
import java.util.List;
import java.util.Set;

/**
 * 「按键布局」页的整块键盘预览：所选样式下的这台设备上的键盘按比例缩小（{@link KeyboardMiniature}，排键、键面、键帽和图标都按键盘的规则），配色用应用自己的主题（跟随系统的那套皮肤），不用用户的皮肤：这一页看的是排法。这个样式与「标准」不同的键（{@link KeyLayoutStylesPolicy#highlights}）外面描一圈强调色，九键左列整条底轨一起描。
 *
 * <p>预览框的高按本版本几类键盘里最高的那一副定（{@link KeyboardMiniatureSettings#tallestRatio}），矮的一副上下居中：切类型、样式或开关数字行时页面不跳。设置还没读到时只画底色。
 *
 * <p>只是示意，不可点，读屏跳过它：胶囊按钮自己有名字和选中状态，说明写在胶囊下面。
 */
final class KeyLayoutPreview extends View {
    /** 设置还没读到时的高宽比：约是 26 键开着数字行的键盘。 */
    private static final float FALLBACK_RATIO = .75f;
    private static final float RING_DP = 1.5f;

    private final Paint ring = new Paint(Paint.ANTI_ALIAS_FLAG);
    private final RectF box = new RectF();
    private final KeyboardSkin skin;
    @Nullable private KeyboardMiniatureSettings settings;
    private float ratio = FALLBACK_RATIO;
    private KeyLayoutStylesPolicy.Kind kind = KeyLayoutStylesPolicy.Kind.TWENTY_SIX;
    private boolean eighteen;
    private TouchKeyStyle.Row style = TouchKeyStyle.Row.STANDARD;
    private List<List<KeyLayoutStylesPolicy.Key>> rows = List.of();
    private Set<String> highlights = Set.of();
    @Nullable private KeyboardMiniature miniature;

    KeyLayoutPreview(Context context) {
        super(context);
        skin = KeyboardSkin.system(AppMode.dark(context), HostStore.seed(context));
        ring.setStyle(Paint.Style.STROKE);
        ring.setStrokeWidth(DimensionPolicy.pixels(context, RING_DP));
        setBackground(DrawablePolicy.rounded(ColorPolicy.parse(skin.background(), ThemeColorPolicy.card(context)),
            DimensionPolicy.pixels(context, Ui.GROUP_RADIUS)));
        setClipToOutline(true);
        setImportantForAccessibility(IMPORTANT_FOR_ACCESSIBILITY_NO_HIDE_DESCENDANTS);
    }

    /** 预览用的皮肤：应用自己的主题（跟随系统的那套）。 */
    KeyboardSkin skin() {
        return skin;
    }

    /**
     * 画缩略图要的设置（工作线程上读好的），和预览框的高宽比。
     *
     * @param tallestRatio 几类键盘里最高的那一副的高宽比
     */
    void setSettings(@Nullable KeyboardMiniatureSettings value, float tallestRatio) {
        settings = value;
        if (tallestRatio > 0) ratio = tallestRatio;
        rebuild();
        requestLayout();
    }

    /** 接下来 {@link #show} 的那一副是哪一类、是不是 18 键、底行是哪种样式。 */
    void setKeyboard(KeyLayoutStylesPolicy.Kind shown, boolean isEighteen, TouchKeyStyle.Row selected) {
        kind = shown;
        eighteen = isEighteen;
        style = selected;
    }

    /** 换一副键盘和要高亮的键，立即重画；高度只随宽度变，切样式或开关数字行时页面不跳。 */
    void show(List<List<KeyLayoutStylesPolicy.Key>> keyboard, Set<String> highlighted) {
        rows = keyboard;
        highlights = highlighted;
        rebuild();
    }

    private void rebuild() {
        miniature = settings == null || rows.isEmpty() ? null : settings.build(getContext(), skin, kind, eighteen, style, rows);
        invalidate();
    }

    @Override protected void onMeasure(int widthSpec, int heightSpec) {
        int width = MeasureSpec.getSize(widthSpec);
        setMeasuredDimension(width, resolveSize(Math.round(width * ratio), heightSpec));
    }

    @Override protected void onDraw(Canvas canvas) {
        KeyboardMiniature drawn = miniature;
        if (drawn == null || getWidth() <= 0 || getHeight() <= 0) return;
        float scale = Math.min((float) getWidth() / drawn.width(), (float) getHeight() / drawn.height());
        float left = (getWidth() - drawn.width() * scale) / 2f;
        float top = (getHeight() - drawn.height() * scale) / 2f;
        int saved = canvas.save();
        canvas.translate(left, top);
        drawn.draw(canvas, scale);
        canvas.restoreToCount(saved);
        if (highlights.isEmpty()) return;
        // 描边在缩小以后画，线宽不跟着缩小；回车本身是强调色时也看得出被高亮。
        ring.setColor(ThemeColorPolicy.accent(getContext()));
        float offset = ring.getStrokeWidth();
        float radius = DimensionPolicy.pixels(getContext(), 6) * Math.max(scale, .5f);
        for (KeyboardMiniature.Key key : drawn.keys()) {
            if (!highlights.contains(key.id()) || KeyLayoutStylesPolicy.SIDEBAR.equals(key.id())) continue;
            outline(canvas, key.left(), key.top(), key.right(), key.bottom(), left, top, scale, offset, radius);
        }
        if (highlights.contains(KeyLayoutStylesPolicy.SIDEBAR))
            for (KeyboardMiniature.Rail rail : drawn.rails())
                outline(canvas, rail.left(), rail.top(), rail.right(), rail.bottom(), left, top, scale, offset, radius);
    }

    private void outline(Canvas canvas, int l, int t, int r, int b, float left, float top, float scale, float offset,
            float radius) {
        box.set(left + l * scale, top + t * scale, left + r * scale, top + b * scale);
        box.inset(-offset, -offset);
        canvas.drawRoundRect(box, radius + offset, radius + offset, ring);
    }
}
