package app.msime.android;

import android.content.Context;
import android.graphics.Color;
import android.os.Build;
import android.view.Gravity;
import android.view.MotionEvent;
import android.view.View;
import android.view.ViewGroup;
import android.widget.FrameLayout;
import android.widget.LinearLayout;
import android.widget.ScrollView;
import android.widget.TextView;
import java.util.EnumMap;

public final class ToolbarEditorView extends LinearLayout {
    public interface Listener {
        void changed(ToolbarEditPolicy.Layout before, ToolbarEditPolicy.Layout after);
    }

    public static final String HOW_TO = "按住图标拖动排序，点减号移除，点下面的图标加入；最边上的一个是常驻按钮";
    private static final String PANEL_HOW_TO = "按住拖动排序，点减号移除，点下面的图标加入；最边上的常驻";
    private static final int SCROLLBAR_DP = 4;
    private static final int TILE_DP = 76;
    private static final int TILE_ICON_DP = 44;

    private final Listener listener;
    private final TextView done;
    private final KeyboardBrandButton brand;
    private final KeyboardShortcutButton symbol;
    private final ToolbarStripView strip;
    private final TextView note;
    private final TextView left;
    private final TextView right;
    private final LinearLayout sides;
    private final TextView reset;
    private final ScrollView scroll;
    private final EnumMap<ToolbarOrderPolicy.Item, Tile> tiles = new EnumMap<>(ToolbarOrderPolicy.Item.class);
    private ToolbarEditPolicy.Layout layout = ToolbarEditPolicy.factory();
    private KeyboardSkin skin;
    private boolean hiddenToolbar;
    private boolean editable = true;

    public ToolbarEditorView(Context context, Runnable close, Listener listener) {
        super(context);
        this.listener = listener;
        setOrientation(VERTICAL);
        LinearLayout header = LayoutPolicy.row(context);
        ViewPolicy.setCenteredVertically(header);
        LayoutPolicy.setPaddingDp(header, context, 6, 0, 6, 0);
        if (close == null) {
            done = null;
            brand = new KeyboardBrandButton(context);
            brand.useToolbarDesign();
            flat(brand);
            brand.setClickable(false);
            brand.setFocusable(false);
            brand.setImportantForAccessibility(IMPORTANT_FOR_ACCESSIBILITY_NO);
            header.addView(brand, new LinearLayout.LayoutParams(dp(40), dp(40)));
        } else {
            brand = null;
            done = label(context, "✓", 20);
            ViewPolicy.setUiDescription(done, "完成");
            ViewPolicy.bindClick(done, close);
            header.addView(done, new LinearLayout.LayoutParams(dp(40), dp(40)));
        }
        symbol = new KeyboardShortcutButton(context, KeyboardShortcutIconPolicy.Icon.SYMBOL);
        ViewPolicy.setUiDescription(symbol, "符号键");
        flat(symbol);
        symbol.setClickable(false);
        symbol.setFocusable(false);
        symbol.setVisibility(GONE);
        header.addView(symbol, new LinearLayout.LayoutParams(dp(40), dp(40)));
        strip = new ToolbarStripView(context, new ToolbarStripView.Actions() {
            @Override public void place(ToolbarOrderPolicy.Item item, int index) {
                apply(ToolbarEditPolicy.place(layout, item, index));
            }

            @Override public void remove(ToolbarOrderPolicy.Item item) {
                apply(ToolbarEditPolicy.remove(layout, item));
            }
        });
        ViewPolicy.setUiDescription(strip, "工具栏上的按钮");
        header.addView(strip, new LinearLayout.LayoutParams(0, LinearLayout.LayoutParams.WRAP_CONTENT, 1));
        addView(header, LayoutPolicy.matchWidthWrapParams());

        LinearLayout body = LayoutPolicy.column(context);
        LayoutPolicy.setPaddingDp(body, context, 4, 4, 4, 8);
        note = label(context, "", 12);
        body.addView(note, LayoutPolicy.matchWidthWrapParams());
        sides = LayoutPolicy.row(context);
        left = label(context, "靠左", 14);
        right = label(context, "靠右", 14);
        ViewPolicy.bindClick(left, () -> apply(ToolbarEditPolicy.withSide(layout, ToolbarEditPolicy.Side.LEFT)));
        ViewPolicy.bindClick(right, () -> apply(ToolbarEditPolicy.withSide(layout, ToolbarEditPolicy.Side.RIGHT)));
        sides.addView(left, new LinearLayout.LayoutParams(dp(88), dp(36)));
        sides.addView(right, new LinearLayout.LayoutParams(dp(88), dp(36)));
        LinearLayout.LayoutParams sideParams = LayoutPolicy.wrapParams();
        sideParams.gravity = Gravity.CENTER_HORIZONTAL;
        sideParams.topMargin = dp(4);
        sideParams.bottomMargin = dp(8);
        body.addView(sides, sideParams);
        Grid grid = new Grid(context);
        for (ToolbarOrderPolicy.Item item : ToolbarOrderPolicy.DEFAULT_ORDER) {
            Tile tile = new Tile(context, item);
            tiles.put(item, tile);
            grid.addView(tile);
        }
        body.addView(grid, LayoutPolicy.matchWidthWrapParams());
        reset = label(context, "恢复默认", 14);
        ViewPolicy.bindClick(reset, () -> apply(ToolbarEditPolicy.factory()));
        LinearLayout.LayoutParams resetParams = new LinearLayout.LayoutParams(
            LinearLayout.LayoutParams.WRAP_CONTENT, dp(40));
        resetParams.gravity = Gravity.END;
        reset.setPadding(dp(16), 0, dp(16), 0);
        body.addView(reset, resetParams);
        if (close == null) {
            scroll = null;
            addView(body, LayoutPolicy.matchWidthWrapParams());
        } else {
            scroll = new ScrollView(context);
            scroll.setScrollbarFadingEnabled(false);
            scroll.setScrollBarSize(dp(SCROLLBAR_DP));
            scroll.addView(body, LayoutPolicy.scrollMatchWidthWrapParams());
            addView(scroll, new LinearLayout.LayoutParams(LinearLayout.LayoutParams.MATCH_PARENT, 0, 1));
            setClickable(true);
        }
    }

    public void show(ToolbarEditPolicy.Layout next) {
        layout = next;
        render();
    }

    public void setSurroundings(boolean symbolShown, boolean toolbarHidden, int sizePercent, boolean editable) {
        this.hiddenToolbar = toolbarHidden;
        this.editable = editable;
        symbol.setVisibility(symbolShown ? VISIBLE : GONE);
        symbol.setSizePercent(sizePercent);
        if (brand != null) brand.setSizePercent(sizePercent);
        strip.setSkin(skin, sizePercent);
        strip.setEnabled(editable);
        setAlpha(editable ? 1f : .38f);
        render();
    }

    public void setSkin(KeyboardSkin skin, int sizePercent) {
        this.skin = skin;
        strip.setSkin(skin, sizePercent);
        render();
    }

    private void apply(ToolbarEditPolicy.Layout next) {
        if (!editable) return;
        ToolbarEditPolicy.Layout before = layout;
        layout = next;
        render();
        if (!before.equals(next)) listener.changed(before, next);
    }

    private void render() {
        strip.show(layout);
        boolean symbolShown = symbol.getVisibility() == VISIBLE;
        String message = hiddenToolbar ? symbolShown ? "工具栏已隐藏" : "工具栏已隐藏，只显示候选条"
            : ToolbarEditPolicy.rowHidden(layout, symbolShown)
                ? "没有打开的工具按钮，工具栏不显示，只显示候选条"
                : done == null ? "" : PANEL_HOW_TO;
        ViewPolicy.setUiText(note, message);
        ViewPolicy.setVisible(note, !message.isEmpty());
        boolean onLeft = layout.side() == ToolbarEditPolicy.Side.LEFT;
        ViewPolicy.setUiDescription(left, onLeft ? "靠左，已选中" : "靠左");
        ViewPolicy.setUiDescription(right, onLeft ? "靠右" : "靠右，已选中");
        left.setSelected(onLeft);
        right.setSelected(!onLeft);
        for (Tile tile : tiles.values()) tile.render();
        paint();
    }

    private void paint() {
        if (skin == null) return;
        int foreground = Color.parseColor(skin.keyForeground());
        int secondary = Color.parseColor(skin.secondary());
        int key = Color.parseColor(skin.keyBackground());
        int accent = Color.parseColor(skin.toolbarActiveIcon());
        int accentSoft = Color.parseColor(skin.toolbarActiveBackground());
        float radius = dp(18);
        if (scroll != null && Build.VERSION.SDK_INT >= Build.VERSION_CODES.Q)
            scroll.setVerticalScrollbarThumbDrawable(DrawablePolicy.rounded(secondary, dp(SCROLLBAR_DP) / 2f));
        if (done != null) {
            done.setTextColor(accent);
            done.setBackground(DrawablePolicy.circle(accentSoft));
        }
        symbol.setIconColors(Color.parseColor(skin.toolbarIcon()), accent);
        note.setTextColor(secondary);
        note.setGravity(Gravity.CENTER);
        sides.setBackground(DrawablePolicy.rounded(key, radius));
        for (TextView side : new TextView[] {left, right}) {
            side.setTextColor(side.isSelected() ? accent : secondary);
            side.setBackground(side.isSelected() ? DrawablePolicy.rounded(accentSoft, radius) : null);
        }
        reset.setTextColor(accent);
        for (Tile tile : tiles.values()) {
            boolean on = layout.shows(tile.item);
            tile.circle.setBackground(DrawablePolicy.circle(on ? accentSoft : key));
            tile.icon.setIconColors(on ? accent : foreground, on ? accent : foreground);
            tile.icon.setTextColor(on ? accent : foreground);
            tile.name.setTextColor(on ? accent : secondary);
        }
    }

    private static void flat(View button) {
        ViewPolicy.clearBackground(button);
        ViewPolicy.clearStateListAnimator(button);
    }

    static KeyboardShortcutButton icon(Context context, ToolbarOrderPolicy.Item item) {
        KeyboardShortcutButton icon = new KeyboardShortcutButton(context, item == ToolbarOrderPolicy.Item.DISMISS
            ? KeyboardShortcutIconPolicy.Icon.DISMISS : KeyboardShortcutIconPolicy.forLabel(item.label));
        icon.setText(item.label);
        ViewPolicy.clearBackground(icon);
        ViewPolicy.clearMinimumSize(icon);
        ViewPolicy.clearStateListAnimator(icon);
        icon.setClickable(false);
        icon.setFocusable(false);
        icon.setImportantForAccessibility(IMPORTANT_FOR_ACCESSIBILITY_NO);
        return icon;
    }

    private static TextView label(Context context, String text, int sizeSp) {
        TextView view = ViewPolicy.textLabel(context, null, sizeSp);
        ViewPolicy.setUiText(view, text);
        view.setGravity(Gravity.CENTER);
        return view;
    }

    private final class Tile extends LinearLayout {
        final ToolbarOrderPolicy.Item item;
        final FrameLayout circle;
        final KeyboardShortcutButton icon;
        final TextView name;

        Tile(Context context, ToolbarOrderPolicy.Item item) {
            super(context);
            this.item = item;
            setOrientation(VERTICAL);
            setGravity(Gravity.CENTER_HORIZONTAL);
            circle = new FrameLayout(context);
            icon = icon(context, item);
            circle.addView(icon, new FrameLayout.LayoutParams(dp(TILE_ICON_DP), dp(TILE_ICON_DP), Gravity.CENTER));
            addView(circle, new LinearLayout.LayoutParams(dp(TILE_ICON_DP), dp(TILE_ICON_DP)));
            name = ToolbarEditorView.label(context, item.label, 12);
            name.setImportantForAccessibility(IMPORTANT_FOR_ACCESSIBILITY_NO);
            addView(name, LayoutPolicy.matchWidthWrapParams());
            LayoutPolicy.setPaddingDp(this, context, 2, 4, 2, 4);
            ViewPolicy.bindClick(this, () -> apply(ToolbarEditPolicy.toggle(layout, item)));
            setFocusable(true);
        }

        void render() {
            ViewPolicy.setUiDescription(this, item.label + (layout.shows(item) ? "，已加入" : "，未加入"));
            setEnabled(!layout.shows(item) || ToolbarEditPolicy.removable(layout, item));
        }

        @Override public boolean onInterceptTouchEvent(MotionEvent event) {
            return true;
        }
    }

    private static final class Grid extends ViewGroup {
        private int columns = 1;
        private int rowHeight;

        Grid(Context context) {
            super(context);
        }

        @Override protected void onMeasure(int widthSpec, int heightSpec) {
            int width = MeasureSpec.getSize(widthSpec);
            columns = Math.max(3, width / Math.max(1, DimensionPolicy.pixels(getContext(), TILE_DP)));
            rowHeight = 0;
            for (int index = 0; index < getChildCount(); index++) {
                View child = getChildAt(index);
                child.measure(MeasureSpec.makeMeasureSpec(width / columns, MeasureSpec.EXACTLY),
                    MeasureSpec.makeMeasureSpec(0, MeasureSpec.UNSPECIFIED));
                rowHeight = Math.max(rowHeight, child.getMeasuredHeight());
            }
            setMeasuredDimension(width, rowHeight * ((getChildCount() + columns - 1) / columns));
        }

        @Override protected void onLayout(boolean changed, int left, int top, int right, int bottom) {
            int width = (right - left) / columns;
            for (int index = 0; index < getChildCount(); index++) {
                int x = index % columns * width;
                int y = index / columns * rowHeight;
                getChildAt(index).layout(x, y, x + width, y + rowHeight);
            }
        }
    }

    private int dp(int value) {
        return DimensionPolicy.pixels(getContext(), value);
    }
}
