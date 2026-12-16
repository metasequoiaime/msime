package app.msime.android;

import android.widget.ScrollView;
import java.util.List;

/** 本机历史只建首屏和预读卡片，滚近底部再续。每批 12 张，单列和双列都在完整行之间分批。 */
final class ImeClipboardCardList {
    private static final int BATCH = 12;

    interface Renderer {
        void render(int from, int to);
    }

    private final MSIMEInputService s;
    private List<ClipboardHistory.Item> items = List.of();
    private int built;
    private Renderer renderer;
    private boolean posted;

    ImeClipboardCardList(MSIMEInputService service) {
        s = service;
    }

    void clearRenderer() {
        renderer = null;
    }

    void reset() {
        clearRenderer();
        items = List.of();
        built = 0;
    }

    void show(List<ClipboardHistory.Item> next, Renderer render) {
        // 从详情返回、多选或换肤重画时，保留已浏览的范围，避免滚动位置因列表缩短被截回。
        if (!items.equals(next)) built = 0;
        items = next;
        renderer = render;
        built = Math.min(next.size(), Math.max(built, BATCH));
        render.render(0, built);
        scheduleAppend();
    }

    void scheduleAppend() {
        if (posted || renderer == null || built >= items.size()) return;
        posted = true;
        s.main.post(() -> {
            posted = false;
            ScrollView scroll = s.clipboardScroll;
            if (renderer == null || built >= items.size() || scroll == null || !scroll.isShown()) return;
            int height = scroll.getHeight();
            if (height <= 0 || scroll.getScrollY() + 2L * height < s.clipboardPanel.getHeight()) return;
            int from = built;
            built = Math.min(items.size(), built + BATCH);
            renderer.render(from, built);
        });
    }
}
