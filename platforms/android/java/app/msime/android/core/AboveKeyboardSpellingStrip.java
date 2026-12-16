package app.msime.android;

import android.graphics.Region;
import android.graphics.drawable.GradientDrawable;
import android.view.Gravity;
import android.view.View;
import android.widget.FrameLayout;
import android.widget.LinearLayout;
import android.widget.TextView;

/** 停靠面板左上方的拼写条，只把自身加入输入法触摸区。 */
final class AboveKeyboardSpellingStrip {
    private final MSIMEInputService service;
    private final int[] location = new int[2];
    private LinearLayout container;
    private CompositionEditorView strip;
    private TextView page;
    private GradientDrawable background;
    private int backgroundColor;
    private boolean requested;

    AboveKeyboardSpellingStrip(MSIMEInputService service) {
        this.service = service;
    }

    void reset() {
        requested = false;
        container = null;
        strip = null;
        page = null;
        background = null;
    }

    boolean render(boolean show, String display, String editing, String keypad, int caret,
            boolean keyGrid, int color, int foreground, int accent) {
        requested = show;
        if (!show) {
            if (container != null) ViewPolicy.hide(container);
            return false;
        }
        if (strip == null && !install()) return false;
        boolean fits = position();
        ViewPolicy.setVisibleIfChanged(container, fits);
        if (!fits) return false;
        if (backgroundColor != color) {
            background.setColor(color);
            backgroundColor = color;
        }
        CharSequence pageNumber = service.candidatePage == null ? "" : service.candidatePage.getText();
        page.setText(pageNumber);
        page.setTextColor(accent);
        ViewPolicy.setVisibleIfChanged(page, pageNumber.length() > 0);
        strip.update(display, editing, keypad, caret, keyGrid, foreground, accent);
        return true;
    }

    void hide() {
        requested = false;
        if (container != null) ViewPolicy.hide(container);
    }

    void onPanelLayout() {
        if (requested && container != null && position() != ViewPolicy.isVisible(container)) {
            service.keyboardRoot.removeCallbacks(refresh);
            service.keyboardRoot.post(refresh);
        }
    }

    private final Runnable refresh = this::refreshAfterLayout;
    private void refreshAfterLayout() {
        if (requested) service.render();
    }

    boolean visible() {
        return container != null && container.isShown() && container.getWidth() > 0 && container.getHeight() > 0;
    }

    void includeTouchableRegion(Region region) {
        if (!visible()) return;
        container.getLocationInWindow(location);
        region.op(location[0], location[1], location[0] + container.getWidth(),
            location[1] + container.getHeight(), Region.Op.UNION);
    }

    private boolean install() {
        FrameLayout layer = service.imeOverlayHost.layer(OverlayLayer.READING_STRIP);
        if (layer == null) return false;
        container = LayoutPolicy.row(service);
        container.setGravity(Gravity.CENTER_VERTICAL);
        container.setLayoutDirection(View.LAYOUT_DIRECTION_LTR);
        strip = new CompositionEditorView(service, service::moveCompositionCaret);
        strip.setContentDescription("键盘外拼写");
        container.addView(strip, new LinearLayout.LayoutParams(0, LinearLayout.LayoutParams.MATCH_PARENT, 1));
        page = ViewPolicy.textLabel(service, "", ReadingRowSizing.STATUS_TEXT_SP);
        page.setPadding(service.pixels(4), 0, service.pixels(8), 0);
        container.addView(page, new LinearLayout.LayoutParams(
            LinearLayout.LayoutParams.WRAP_CONTENT, LinearLayout.LayoutParams.WRAP_CONTENT));
        background = new GradientDrawable();
        background.setCornerRadius(service.pixels(8));
        backgroundColor = 0;
        container.setBackground(background);
        ViewPolicy.hide(container);
        layer.addView(container, new FrameLayout.LayoutParams(0, strip.lineHeight(), Gravity.TOP | Gravity.LEFT));
        return true;
    }

    private boolean position() {
        View panel = service.keyboardSurface;
        int width = Math.min(panel.getWidth(), service.pixels(280));
        int top = panel.getTop() - strip.lineHeight();
        if (width <= 0 || top < 0) return false;
        android.view.ViewGroup.LayoutParams params = container.getLayoutParams();
        if (params.width != width) {
            params.width = width;
            container.setLayoutParams(params);
        }
        container.setTranslationX(panel.getLeft());
        container.setTranslationY(top);
        return true;
    }
}
