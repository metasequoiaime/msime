package app.msime.android;

import android.content.res.ColorStateList;
import android.graphics.Canvas;
import android.graphics.Color;
import android.graphics.Paint;
import android.graphics.Rect;
import android.graphics.Region;
import android.graphics.drawable.GradientDrawable;
import android.view.View;
import android.view.ViewConfiguration;
import android.view.accessibility.AccessibilityNodeInfo;
import android.widget.Button;
import android.widget.FrameLayout;
import android.widget.LinearLayout;
import android.widget.ScrollView;
import android.widget.SeekBar;
import android.widget.TextView;
import java.util.function.IntConsumer;
import org.json.JSONException;
import org.json.JSONObject;

/** 浮动键盘的设置控件与预览。设置层在键盘表面之外，不随透明度淡化。 */
final class ImeFloatingAppearance {
    private final MSIMEInputService s;
    private final int[] location = new int[2];
    private FloatingKeyboardAppearance saved = FloatingKeyboardAppearance.DEFAULT;
    private FloatingKeyboardAppearance original;
    private FloatingKeyboardAppearance preview;
    private FrameLayout layer;
    private SettingsButton shortcut;
    private ScrollView card;
    private Slider width;
    private Slider height;
    private Slider transparency;
    private boolean saving;

    ImeFloatingAppearance(MSIMEInputService service) { s = service; }

    FloatingKeyboardAppearance value() { return preview == null ? saved : preview; }

    void read(JSONObject preferences) {
        if (preferences == null) return;
        FloatingKeyboardAppearance previous = value();
        saved = FloatingKeyboardAppearance.from(preferences);
        if (!previous.equals(value()) && s.floatingDrawn() && s.keyboardSurface != null) apply();
    }

    void attached() {
        layer = null;
        shortcut = null;
        card = null;
    }

    void dragged(float dx, float dy) {
        int slop = ViewConfiguration.get(s).getScaledTouchSlop();
        if (shortcut == null && Math.hypot(dx, dy) > slop && ensureLayer()) {
            shortcut = new SettingsButton();
            int size = s.pixels(42);
            layer.addView(shortcut, LayoutPolicy.frameParamsPx(size, size, android.view.Gravity.TOP | android.view.Gravity.LEFT));
            ViewPolicy.bindClick(shortcut, this::open);
            s.keyboardRoot.requestLayout();
        }
        position();
    }

    void position() {
        if (shortcut == null || card != null || s.keyboardSurface == null) return;
        Rect safe = safeBounds();
        int size = s.pixels(42);
        int top = Math.round(s.keyboardSurface.getTranslationY());
        int below = top + s.keyboardSurface.getHeight();
        int center = Math.round(s.keyboardSurface.getTranslationX()) + s.keyboardSurface.getWidth() / 2;
        int proposed = top - size;
        if (proposed < safe.top) proposed = below + size <= safe.bottom ? below : top;
        shortcut.setTranslationX(clampPosition(center + s.pixels(12), safe.left, safe.right, size));
        shortcut.setTranslationY(clampPosition(proposed, safe.top, safe.bottom, size));
    }

    void addTouchableRegion(Region region) {
        View control = card == null ? shortcut : card;
        if (control == null || control.getVisibility() != View.VISIBLE) return;
        control.getLocationInWindow(location);
        region.op(location[0], location[1], location[0] + control.getWidth(),
            location[1] + control.getHeight(), Region.Op.UNION);
    }

    void open() {
        if (!s.floatingDrawn() || card != null || saving || s.preferencesDirectory.isEmpty() || !ensureLayer()) return;
        FloatingKeyboardAppearance.Controls controls;
        try {
            controls = FloatingKeyboardAppearance.Controls.from(s.nativeValue(NativeClient.floatingKeyboardOptions()));
        } catch (JSONException | RuntimeException | LinkageError error) {
            controls = null;
        }
        if (controls == null) {
            s.noticeUi("浮动键盘设置尚未就绪");
            return;
        }
        original = saved;
        preview = saved;
        buildCard(controls);
    }

    private boolean ensureLayer() {
        if (layer == null) layer = s.imeOverlayHost.layer(OverlayLayer.FLOATING_APPEARANCE);
        return layer != null;
    }

    private void buildCard(FloatingKeyboardAppearance.Controls controls) {
        Rect safe = safeBounds();
        int availableDp = s.getResources().getConfiguration().screenWidthDp;
        int minWidth = controls.width().min();
        int maxWidth = Math.max(minWidth, Math.min(controls.width().max(), availableDp));
        LinearLayout content = LayoutPolicy.column(s);
        content.setPadding(s.pixels(12), s.pixels(8), s.pixels(12), s.pixels(4));
        width = slider(content, "宽度", " dp", minWidth, maxWidth,
            value -> preview(new FloatingKeyboardAppearance(value, preview.heightPercent(), preview.transparencyPercent())));
        height = slider(content, "高度", "%", controls.height().min(), controls.height().max(),
            value -> preview(new FloatingKeyboardAppearance(preview.widthDp(), value, preview.transparencyPercent())));
        transparency = slider(content, "透明度", "%", controls.transparency().min(), controls.transparency().max(),
            value -> preview(new FloatingKeyboardAppearance(preview.widthDp(), preview.heightPercent(), value)));
        LinearLayout actions = LayoutPolicy.row(s);
        content.addView(actions, LayoutPolicy.matchWidthWrapParams());
        action(actions, "重置", () -> { preview(FloatingKeyboardAppearance.DEFAULT); syncSliders(); });
        action(actions, "完成", this::close);
        syncSliders();

        card = new ScrollView(s);
        card.setBackground(background());
        card.setClickable(true);
        card.addView(content, LayoutPolicy.scrollMatchParentParams());
        int cardWidth = Math.min(s.pixels(270), safe.width());
        content.measure(View.MeasureSpec.makeMeasureSpec(cardWidth, View.MeasureSpec.EXACTLY),
            View.MeasureSpec.makeMeasureSpec(0, View.MeasureSpec.UNSPECIFIED));
        int cardHeight = Math.min(content.getMeasuredHeight(), safe.height());
        int top = Math.round(s.keyboardSurface.getTranslationY());
        int below = top + s.keyboardSurface.getHeight();
        int x = Math.round(s.keyboardSurface.getTranslationX()) + (s.keyboardSurface.getWidth() - cardWidth) / 2;
        int above = top - cardHeight;
        int y = above >= safe.top ? above : below + cardHeight <= safe.bottom ? below : safe.top;
        layer.addView(card, LayoutPolicy.frameParamsPx(cardWidth, cardHeight, android.view.Gravity.TOP | android.view.Gravity.LEFT));
        card.setTranslationX(clampPosition(x, safe.left, safe.right, cardWidth));
        card.setTranslationY(clampPosition(y, safe.top, safe.bottom, cardHeight));
        if (shortcut != null) shortcut.setVisibility(View.GONE);
        s.keyboardRoot.requestLayout();
    }

    private Slider slider(LinearLayout content, String name, String suffix, int min, int max, IntConsumer change) {
        int foreground = color(s.imeStyler.themed(s.skin).keyForeground());
        TextView label = new TextView(s);
        label.setTextColor(foreground);
        label.setTextSize(13);
        content.addView(label);
        SeekBar bar = new SeekBar(s);
        bar.setContentDescription(name);
        bar.setMax(max - min);
        bar.setEnabled(max > min);
        ColorStateList accent = ColorStateList.valueOf(color(s.imeStyler.themed(s.skin).accent()));
        bar.setThumbTintList(accent);
        bar.setProgressTintList(accent);
        content.addView(bar, LayoutPolicy.matchWidthHeightPx(s.pixels(36)));
        Slider slider = new Slider(bar, label, name, suffix, min);
        bar.setOnSeekBarChangeListener(new SeekBar.OnSeekBarChangeListener() {
            @Override public void onProgressChanged(SeekBar view, int progress, boolean fromUser) {
                slider.label(min + progress);
                if (fromUser && preview != null) change.accept(min + progress);
            }
            @Override public void onStartTrackingTouch(SeekBar view) { }
            @Override public void onStopTrackingTouch(SeekBar view) { }
        });
        return slider;
    }

    private void action(LinearLayout row, String label, Runnable action) {
        Button button = new Button(s);
        button.setText(label);
        row.addView(button, LayoutPolicy.weightedHeightPxParams(s.pixels(44), 1f));
        ViewPolicy.bindClick(button, action);
    }

    private record Slider(SeekBar bar, TextView text, String name, String suffix, int min) {
        void label(int value) { text.setText(name + " " + value + suffix); }
        void show(int value) {
            bar.setProgress(value - min);
            label(min + bar.getProgress());
        }
    }

    private void syncSliders() {
        int availableDp = s.getResources().getConfiguration().screenWidthDp;
        width.show(preview.surfaceWidth(availableDp));
        height.show(KeyboardHeightPolicy.heightAdjustmentToPercent(preview.heightAdjustment(s.touchKeyboardHeightAdjustment)));
        transparency.show(preview.transparencyPercent());
    }

    private void preview(FloatingKeyboardAppearance next) {
        if (next.equals(preview)) return;
        preview = next;
        apply();
    }

    private void apply() {
        s.imeStyler.applyKeyboardSurfaceGeometry();
        s.imeStyler.applyKeyboardGeometry();
    }

    boolean close() {
        if (card == null) {
            if (shortcut != null) {
                layer.removeView(shortcut);
                shortcut = null;
                s.keyboardRoot.requestLayout();
            }
            return false;
        }
        layer.removeView(card);
        card = null;
        width = null;
        height = null;
        transparency = null;
        if (shortcut != null) {
            layer.removeView(shortcut);
            shortcut = null;
        }
        s.keyboardRoot.requestLayout();
        if (preview.equals(original) || s.preferencesDirectory.isEmpty()) preview = null;
        else persist(original, preview);
        return true;
    }

    private void persist(FloatingKeyboardAppearance before, FloatingKeyboardAppearance after) {
        String directory = s.preferencesDirectory;
        saving = true;
        try {
            s.preferencesWorker.execute(() -> {
                JSONObject result = null;
                try {
                    JSONObject snapshot = s.nativeValue(NativeClient.loadPreferences(directory));
                    after.writeChanges(snapshot.getJSONObject("preferences"), before);
                    result = s.nativeValue(NativeClient.savePreferences(directory, snapshot.getLong("revision"), snapshot.toString()));
                } catch (JSONException | RuntimeException | LinkageError ignored) { }
                JSONObject accepted = result;
                s.main.post(() -> finishSave(directory, accepted));
            });
        } catch (RuntimeException error) {
            finishSave(directory, null);
        }
    }

    private void finishSave(String directory, JSONObject result) {
        saving = false;
        preview = null;
        if (!directory.equals(s.preferencesDirectory)) return;
        if (result == null) s.noticeUi("浮动键盘设置未能保存");
        else s.acceptKeyboardPanelPreferences(result);
        if (s.keyboardSurface != null) apply();
    }

    private Rect safeBounds() {
        Rect inset = s.imeBottomBar.insets();
        return new Rect(inset.left, inset.top, s.keyboardRoot.getWidth() - inset.right,
            s.keyboardRoot.getHeight() - inset.bottom);
    }

    private static int clampPosition(int value, int start, int end, int size) {
        return Math.max(start, Math.min(value, end - size));
    }

    private GradientDrawable background() {
        GradientDrawable shape = new GradientDrawable();
        shape.setCornerRadius(s.pixels(12));
        shape.setColor(color(s.imeStyler.themed(s.skin).keyBackground()));
        return shape;
    }

    private static int color(String value) { return Color.parseColor(value); }

    private final class SettingsButton extends View {
        private final Paint paint = new Paint(Paint.ANTI_ALIAS_FLAG);

        SettingsButton() {
            super(s);
            setContentDescription("浮动键盘设置");
            setBackground(background());
            setFocusable(true);
        }

        @Override public void onInitializeAccessibilityNodeInfo(AccessibilityNodeInfo info) {
            super.onInitializeAccessibilityNodeInfo(info);
            info.setClassName(Button.class.getName());
        }

        @Override protected void onDraw(Canvas canvas) {
            int size = s.pixels(20);
            KeyboardIconPaths.draw(canvas, paint, KeyboardIconPaths.Icon.SETTINGS,
                (getWidth() - size) / 2f, (getHeight() - size) / 2f, size,
                color(s.imeStyler.themed(s.skin).keyForeground()));
        }
    }
}
