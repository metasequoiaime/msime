package app.msime.android.test;

import android.app.Activity;
import android.app.Instrumentation;
import android.content.Context;
import android.graphics.Rect;
import android.os.Bundle;
import android.view.Gravity;
import android.view.View;
import android.view.ViewGroup;
import android.widget.Button;
import android.widget.FrameLayout;
import android.widget.HorizontalScrollView;
import android.widget.LinearLayout;
import android.widget.ScrollView;
import java.io.File;
import java.nio.file.Files;
import java.util.Comparator;
import java.lang.reflect.Constructor;
import java.lang.reflect.Field;
import java.lang.reflect.Method;
import java.util.Map;
import java.util.concurrent.ExecutorService;

/** 对安装产品实际测量窄屏、宽屏、算式胶囊和重排，保证工具按固定格宽和间距聚在行尾、放不下时从最前面的工具起横向滚动，滚动不带走两端按钮。 */
public final class ToolbarEdgesDeviceSmoke extends Instrumentation {
    private boolean clipboardModeOnly;
    @Override public void onCreate(Bundle arguments) {
        clipboardModeOnly = arguments != null && "true".equals(arguments.getString("clipboard-mode-only"));
        super.onCreate(arguments); start();
    }

    @Override public void onStart() {
        Throwable[] failure = new Throwable[1];
        runOnMainSync(() -> {
            Object service = null;
            try {
                ClassLoader loader = getTargetContext().getClassLoader();
                Class<?> type = loader.loadClass("app.msime.android.MSIMEInputService");
                service = type.getConstructor().newInstance();
                Method attach = android.content.ContextWrapper.class.getDeclaredMethod("attachBaseContext", Context.class);
                attach.setAccessible(true);
                attach.invoke(service, getTargetContext());
                type.getMethod("onCreate").invoke(service);
                type.getMethod("onCreateInputView").invoke(service);
                if (clipboardModeOnly) {
                    ClipboardModeDeviceChecks.run(getTargetContext(), type, service, loader);
                    return;
                }
                Button undo = (Button) field(type, "undoShortcutButton").get(service);
                Button redo = (Button) field(type, "redoShortcutButton").get(service);
                check(!undo.isEnabled() && !redo.isEnabled(), "history controls enabled without editor");
                Object historyToolbar = field(type, "imeToolbar").get(service);
                method(historyToolbar.getClass(), "performHistory", boolean.class).invoke(historyToolbar, false);
                method(historyToolbar.getClass(), "performHistory", boolean.class).invoke(historyToolbar, true);
                Button more = (Button) field(type, "moreButton").get(service);
                Button dismiss = (Button) field(type, "dismissShortcutButton").get(service);
                HorizontalScrollView scroll = (HorizontalScrollView) field(type, "shortcutScroll").get(service);
                LinearLayout bar = (LinearLayout) field(type, "shortcutBar").get(service);
                check(!inside(more, scroll) && !inside(dismiss, scroll), "toolbar edges still scroll with tools");
                // 语音按钮曾被当作退役按钮从工具栏上拆下，却仍被设成可见（#10142）；它要挂在中间区，跟着排序移动。
                Button voice = (Button) field(type, "voiceShortcutButton").get(service);
                check(voice.getParent() == bar, "voice button is not one of the toolbar tools");
                ViewGroup row = (ViewGroup) scroll.getParent();
                row.setVisibility(View.VISIBLE);
                String[] fields = {"emojiShortcutButton", "phraseShortcutButton", "clipboardShortcutButton",
                    "skinButton", "schemeButton", "floatingShortcutButton", "textEditShortcutButton"};
                Button[] buttons = new Button[fields.length];
                for (int index = 0; index < fields.length; index++)
                    buttons[index] = (Button) field(type, fields[index]).get(service);
                Object calculator = field(type, "imeCalculator").get(service);
                Button result = (Button) method(calculator.getClass(), "chip").invoke(calculator);
                float density = getTargetContext().getResources().getDisplayMetrics().density;
                // 排法（.agents/notes/implemented/bug-fix/2026-11-12-touch-toolbar-cluster.md）：工具是 40dp 的格子、相邻两格间隔 8dp，放得下时整串贴着滚动区的行尾，放不下时从行首排起。位置按 ToolbarClusterPolicy 算，这里拿真实布局逐个对。
                Class<?> cluster = loader.loadClass("app.msime.android.ToolbarClusterPolicy");
                Method toolOffset = cluster.getMethod("toolOffset", int.class, int.class, int.class, int.class, int.class, int.class);
                Method scrollRange = cluster.getMethod("scrollRange", int.class, int.class, int.class, int.class, int.class);
                int cell = Math.round(40 * density), gap = Math.round(8 * density);
                // 先超宽再收窄，覆盖旧滚动偏移在布局变化后被重新钳制的路径。
                for (int widthDp : new int[] {600, 320, 240, 600}) {
                    for (boolean showResult : new boolean[] {false, true}) {
                        for (Button button : buttons) button.setVisibility(View.VISIBLE);
                        result.setText("= 12345678901234");
                        result.setVisibility(showResult ? View.VISIBLE : View.GONE);
                        layout(row, Math.round(widthDp * density), Math.round(64 * density));
                        scroll.scrollTo(0, 0);
                        Rect left = bounds(row, more), right = bounds(row, dismiss);
                        check(Math.abs(left.width() - 44 * density) <= 1, "brand touch width changed");
                        check(left.left >= 0 && right.right <= row.getWidth(), "toolbar edge clipped");
                        check(Math.abs(right.width() - 44 * density) <= 1, "dismiss touch width changed");
                        String at = widthDp + "/" + showResult;
                        // 原来每个工具带权重等分剩余宽度，只要求不窄于 40dp；现在格宽固定，宽屏上也不拉宽。
                        for (Button button : buttons)
                            check(button.getWidth() == cell, "tool is not one fixed cell wide at " + at + ": " + button.getWidth());
                        Rect port = bounds(row, scroll);
                        int chip = showResult ? result.getWidth() : 0;
                        check(!showResult || bounds(row, result).left == port.left,
                            "calculator chip left the start of the scroll area at " + at);
                        int range = (Integer) scrollRange.invoke(null, port.width(), chip, buttons.length, cell, gap);
                        for (int index = 0; index < buttons.length; index++) {
                            int expected = (Integer) toolOffset.invoke(null, index, port.width(), chip, buttons.length, cell, gap);
                            check(bounds(row, buttons[index]).left - port.left == expected,
                                "tool " + index + " is off the cluster grid at " + at + ": "
                                    + (bounds(row, buttons[index]).left - port.left) + " != " + expected);
                        }
                        if (range == 0) {
                            // 放得下：最后一个工具贴着滚动区的行尾，第一个工具前面是空白，不再从行首铺开。
                            check(bounds(row, buttons[buttons.length - 1]).right == port.right,
                                "fitting tools are not flush with the end at " + at);
                            check(bounds(row, buttons[0]).left - port.left >= gap, "fitting tools lost their leading gap at " + at);
                        } else if (!showResult) {
                            // 放不下：滚动位置 0 时用户排在最前面的工具整个露在滚动区里。
                            Rect first = bounds(row, buttons[0]);
                            check(first.left == port.left + gap && first.right <= port.right,
                                "first tool is not visible at the scroll start at " + at + ": " + first.toShortString());
                        }
                        if (widthDp == 600 && !showResult) check(range == 0, "wide toolbar should not need to scroll");
                        scroll.scrollTo(Math.max(0, bar.getWidth() - scroll.getWidth()), 0);
                        if (widthDp <= 320) check(scroll.getScrollX() > 0, "narrow toolbar cannot scroll");
                        else if (range == 0) check(scroll.getScrollX() == 0, "fitting toolbar still scrolls at " + at);
                        check(left.equals(bounds(row, more)) && right.equals(bounds(row, dismiss)),
                            "scroll moved fixed toolbar edges");
                        Rect last = bounds(row, buttons[buttons.length - 1]);
                        Rect viewport = bounds(row, scroll);
                        check(last.left >= viewport.left && last.right <= viewport.right,
                            "last tool is clipped at scroll end: " + widthDp + "/" + showResult
                                + " last=" + last.toShortString() + " viewport=" + viewport.toShortString()
                                + " scroll=" + scroll.getScrollX() + " content=" + bar.getWidth());
                    }
                }
                checkClipboardHeader(type, service, loader, density);
                // 用真实排序入口移动同一组按钮，检查算式仍是第一项、动作对象未被重建。
                Class<?> snapshot = loader.loadClass("app.msime.android.AndroidLocalSettings$Snapshot");
                Constructor<?> constructor = snapshot.getDeclaredConstructor(Map.class);
                constructor.setAccessible(true);
                field(type, "localSettings").set(service, constructor.newInstance(Map.of(
                    "platform.android.toolbar_order", "voice,text_edit,floating,scheme,skin,clipboard,phrase,emoji")));
                Object toolbar = field(type, "imeToolbar").get(service);
                method(toolbar.getClass(), "applyShortcutOrder").invoke(toolbar);
                check(bar.getChildAt(0) == result, "calculator lost first position");
                // 结果胶囊后面多了一格可伸缩空白，工具从第 2 个子视图排起（原来是第 1 个）。
                check(!(bar.getChildAt(1) instanceof Button), "stretch space lost its place after the calculator chip");
                check(bar.getChildAt(2) == voice, "voice button did not follow the saved order");
                for (int index = 0; index < buttons.length; index++)
                    check(bar.getChildAt(index + 3) == buttons[buttons.length - index - 1],
                        "custom order changed tool identity");
                for (int index = 1; index < buttons.length; index++) buttons[index].setVisibility(View.GONE);
                voice.setVisibility(View.GONE);
                result.setVisibility(View.GONE);
                layout(row, Math.round(320 * density), Math.round(64 * density));
                check(scroll.getScrollX() == 0, "hidden tools left stale scroll offset");
                // 原来只剩一个工具时它独占整个滚动区；现在仍是一格宽，贴着行尾。
                check(buttons[0].getWidth() == cell && bounds(row, buttons[0]).right == bounds(row, scroll).right,
                    "single visible tool is not one cell at the end: " + bounds(row, buttons[0]).toShortString());
                checkToolbarHeightStability(type, service, loader, density);
                checkCandidateBarHeight(type, service, loader);
                CompactCandidateHeightDeviceChecks.run(type, service, density);
                checkVoiceTileRetained(type, service);
                checkLongSpaceGestureAfterRecreation(type, service, loader);
                ToolbarPinnedDeviceCheck.run(type, service, loader);
                ClipboardModeDeviceChecks.run(getTargetContext(), type, service, loader);
                CandidateDisplayPreferenceDeviceChecks.run(type, service, loader, density);
            } catch (Exception | AssertionError error) { failure[0] = error; }
            finally {
                if (service != null) {
                    try { service.getClass().getMethod("onDestroy").invoke(service); }
                    catch (ReflectiveOperationException ignored) { /* 清理隔离服务。 */ }
                    for (Field member : service.getClass().getDeclaredFields()) {
                        if (!ExecutorService.class.isAssignableFrom(member.getType())) continue;
                        try { member.setAccessible(true); ((ExecutorService) member.get(service)).shutdownNow(); }
                        catch (ReflectiveOperationException ignored) { /* 清理测试工作线程。 */ }
                    }
                }
            }
        });
        Bundle result = new Bundle();
        Throwable error = failure[0];
        result.putString("stream", error == null
            ? clipboardModeOnly
                ? "MSIME_DEVICE_SMOKE_PASSED: clipboard mode redraw, local tab, isolated history counts and undo boundary\n"
                : "MSIME_DEVICE_SMOKE_PASSED: toolbar fixed edges, end cluster and scroll start at 240/320/600dp, calculator, order with voice, hidden tools, resize, sticky clipboard header and mode isolation\n"
            : "MSIME_DEVICE_SMOKE_FAILED: toolbar layout (" + error.getClass().getSimpleName() + ")"
                + (error instanceof AssertionError ? " " + error.getMessage() : "") + "\n");
        finish(error == null ? Activity.RESULT_OK : Activity.RESULT_CANCELED, result);
    }

    /** #11108：独立工具栏在 90%–150% 间切换时，空闲行与九键组字候选区共用同一总高。 */
    private static void checkToolbarHeightStability(Class<?> type, Object service, ClassLoader loader,
            float density) throws Exception {
        Class<?> snapshot = loader.loadClass("app.msime.android.AndroidLocalSettings$Snapshot");
        Constructor<?> constructor = snapshot.getDeclaredConstructor(Map.class);
        constructor.setAccessible(true);
        ViewGroup region = (ViewGroup) field(type, "candidateCanvasRegion").get(service);
        View header = (View) field(type, "candidateHeader").get(service);
        View line = (View) field(type, "candidateLine").get(service);
        View toolbar = (View) field(type, "shortcutToolbar").get(service);
        Field settings = field(type, "localSettings");
        Method update = method(type, "updateCandidateViewportHeight");
        try {
            for (int percent : new int[] {50, 70, 90, 100, 150}) {
                settings.set(service, constructor.newInstance(Map.of(
                    "platform.android.toolbar_size_percent", percent)));
                header.setVisibility(View.GONE);
                line.setVisibility(View.GONE);
                toolbar.setVisibility(View.VISIBLE);
                update.invoke(service);
                int idle = measureHeight(region, density);
                header.setVisibility(View.VISIBLE);
                line.setVisibility(View.VISIBLE);
                toolbar.setVisibility(View.GONE);
                update.invoke(service);
                int composing = measureHeight(region, density);
                check(idle == composing,
                    "toolbar height changed at " + percent + "%: idle=" + idle + ", composing=" + composing);
            }
        } finally {
            settings.set(service, constructor.newInstance(Map.of()));
            header.setVisibility(View.GONE);
            line.setVisibility(View.GONE);
            toolbar.setVisibility(View.VISIBLE);
            update.invoke(service);
        }
    }

    private static void checkCandidateBarHeight(Class<?> type, Object service, ClassLoader loader) throws Exception {
        Constructor<?> constructor = loader.loadClass("app.msime.android.AndroidLocalSettings$Snapshot")
            .getDeclaredConstructor(Map.class);
        constructor.setAccessible(true);
        Field settings = field(type, "localSettings");
        Field scale = field(type, "candidateScalePercent");
        Field reserved = field(type, "spellingHeaderReserved");
        Object original = settings.get(service);
        int originalScale = scale.getInt(service);
        boolean originalReserved = reserved.getBoolean(service);
        View header = (View) field(type, "candidateHeader").get(service);
        View line = (View) field(type, "candidateLine").get(service);
        View toolbar = (View) field(type, "shortcutToolbar").get(service);
        View expand = (View) field(type, "expandCandidates").get(service);
        Object shortcuts = field(type, "imeToolbar").get(service);
        Method drawn = method(shortcuts.getClass(), "edgeDrawPercent");
        Method update = method(type, "updateCandidateViewportHeight");
        try {
            header.setVisibility(View.GONE);
            line.setVisibility(View.GONE);
            toolbar.setVisibility(View.VISIBLE);
            scale.setInt(service, 50);
            reserved.setBoolean(service, false);
            settings.set(service, constructor.newInstance(Map.of()));
            update.invoke(service);
            int plainLine = line.getLayoutParams().height;
            int plainToolbar = toolbar.getLayoutParams().height;
            int plainExpand = expand.getLayoutParams().height;
            int plainIcons = (int) drawn.invoke(shortcuts);
            check(plainIcons < 100, "small candidate bar did not shrink the toolbar icons");
            settings.set(service, constructor.newInstance(Map.of(
                "platform.android.candidate_bar_height_percent", 200)));
            update.invoke(service);
            int raised = line.getLayoutParams().height;
            check(raised > plainLine, "candidate line did not grow: " + plainLine + " -> " + raised);
            check(toolbar.getLayoutParams().height > plainToolbar, "idle row did not grow with the candidate line");
            check((int) drawn.invoke(shortcuts) == plainIcons, "toolbar icons grew with the candidate line");
            check(expand.getLayoutParams().height == raised && raised > plainExpand,
                "expand button did not follow the raised line");
        } finally {
            settings.set(service, original);
            scale.setInt(service, originalScale);
            reserved.setBoolean(service, originalReserved);
            header.setVisibility(View.GONE);
            line.setVisibility(View.GONE);
            toolbar.setVisibility(View.VISIBLE);
            update.invoke(service);
        }
    }

    private static int measureHeight(ViewGroup view, float density) {
        view.measure(View.MeasureSpec.makeMeasureSpec(Math.round(600 * density), View.MeasureSpec.EXACTLY),
            View.MeasureSpec.makeMeasureSpec(0, View.MeasureSpec.UNSPECIFIED));
        return view.getMeasuredHeight();
    }

    /** 同一服务重建键盘视图后，新逗号键仍要接收下滑；用合成编辑器收集实际提交字符。长空格是中文 26 键的底行样式（共享偏好 touch_twenty_six_key_style），这里直接换上服务持有的样式，英文 26 键不受它影响，所以用中文模式。 */
    private void checkLongSpaceGestureAfterRecreation(Class<?> type, Object service, ClassLoader loader)
            throws Exception {
        Class<?> styles = loader.loadClass("app.msime.android.TouchKeyStyle$Styles");
        Object longSpace = styles.getMethod("parse", String.class, String.class, String.class)
            .invoke(null, "long_space", null, null);
        Field stylesField = field(type, "touchKeyStyles");
        Object previous = stylesField.get(service);
        boolean previousEnglish = field(type, "dedicatedEnglish").getBoolean(service);
        StringBuilder committed = new StringBuilder();
        android.view.inputmethod.InputConnection connection =
            (android.view.inputmethod.InputConnection) java.lang.reflect.Proxy.newProxyInstance(
                android.view.inputmethod.InputConnection.class.getClassLoader(),
                new Class<?>[] {android.view.inputmethod.InputConnection.class}, (proxy, call, args) -> {
                    if (call.getName().equals("commitText")) committed.append((CharSequence) args[0]);
                    if (call.getReturnType() == boolean.class) return true;
                    if (call.getReturnType() == int.class) return 0;
                    return null;
                });
        try {
            for (int generation = 0; generation < 2; generation++) {
                if (generation > 0) type.getMethod("onCreateInputView").invoke(service);
                stylesField.set(service, longSpace);
                field(type, "dedicatedEnglish").setBoolean(service, false);
                field(type, "editorInputType").setInt(service, android.text.InputType.TYPE_CLASS_TEXT);
                field(type, "touchLayoutHint").setInt(service, 0);
                field(type, "connection").set(service, connection);
                // 键行按建时的布局记下「画着的是哪块键盘」，底行跟它走；服务建键行时读的是共享偏好里上次的布局（别的套件可能留下韩文等），换成 26 键后要重建一次。
                Object rows = field(type, "imeLetterRows").get(service);
                method(rows.getClass(), "rebuildKeyRows").invoke(rows);
                method(type, "updateQuickPunctuation").invoke(service);
                Button comma = (Button) field(type, "quickPunctuationButton").get(service);
                comma.setEnabled(true);
                comma.layout(0, 0, 200, 200);
                long down = android.os.SystemClock.uptimeMillis();
                float density = getTargetContext().getResources().getDisplayMetrics().density;
                // 门槛是字母键滑动输入符号的 14 dp；滑过它再留余量，另取一段不到门槛的上移当作点按时的手指漂移。
                int distance = Math.round(14 * density) + 20;
                int drift = Math.round(8 * density);
                int[] actions = {android.view.MotionEvent.ACTION_DOWN, android.view.MotionEvent.ACTION_MOVE,
                    android.view.MotionEvent.ACTION_UP};
                // 下滑是 #9881 要的方向；上滑与字母键滑动输入符号的默认方向一致，两个方向都要提交句号。
                for (int direction : new int[] {1, -1}) {
                    committed.setLength(0);
                    for (int index = 0; index < actions.length; index++) {
                        android.view.MotionEvent event = android.view.MotionEvent.obtain(down, down + index * 20,
                            actions[index], 40, index == 0 ? 100 : 100 + direction * distance, 0);
                        try { comma.dispatchTouchEvent(event); }
                        finally { event.recycle(); }
                    }
                    // 没有会话时句点原样上屏，有会话时引擎按中文标点给出「。」。
                    check(committed.toString().equals(".") || committed.toString().equals("。"),
                        "long-space comma " + (direction > 0 ? "down" : "up") + " swipe lost after input-view generation "
                            + generation + ": " + committed);
                    down = android.os.SystemClock.uptimeMillis();
                }
                // 点逗号时手指往上带一点（不到门槛）不是滑动，不能出句号。
                committed.setLength(0);
                for (int index = 0; index < actions.length; index++) {
                    android.view.MotionEvent event = android.view.MotionEvent.obtain(down, down + index * 20,
                        actions[index], 40, index == 0 ? 100 : 100 - drift, 0);
                    try { comma.dispatchTouchEvent(event); }
                    finally { event.recycle(); }
                }
                check(!committed.toString().contains(".") && !committed.toString().contains("。"),
                    "long-space comma tap drift became a period after input-view generation " + generation + ": " + committed);
                down = android.os.SystemClock.uptimeMillis();
                // 滑出句号后又滑回起点（#11822）：松手什么都不输入。
                committed.setLength(0);
                int[] back = {android.view.MotionEvent.ACTION_DOWN, android.view.MotionEvent.ACTION_MOVE,
                    android.view.MotionEvent.ACTION_MOVE, android.view.MotionEvent.ACTION_UP};
                int[] backY = {100, 100 - distance, 100, 100};
                for (int index = 0; index < back.length; index++) {
                    android.view.MotionEvent event = android.view.MotionEvent.obtain(down, down + index * 20,
                        back[index], 40, backY[index], 0);
                    try { comma.dispatchTouchEvent(event); }
                    finally { event.recycle(); }
                }
                check(!committed.toString().contains(".") && !committed.toString().contains("。"),
                    "long-space comma swipe back to the start still typed a period after input-view generation "
                        + generation + ": " + committed);
                down = android.os.SystemClock.uptimeMillis();
            }
            checkSymbolVisibility(type, service, loader);
        } finally {
            stylesField.set(service, previous);
            field(type, "dedicatedEnglish").setBoolean(service, previousEnglish);
        }
    }

    /** 在刚重建的长空格键盘上切换两个开关，插图用合成位图，避免依赖后台解码的时机。 */
    private void checkSymbolVisibility(Class<?> type, Object service, ClassLoader loader) throws Exception {
        Field settings = field(type, "localSettings");
        Object original = settings.get(service);
        Constructor<?> snapshot = loader.loadClass("app.msime.android.AndroidLocalSettings$Snapshot")
            .getDeclaredConstructor(Map.class);
        snapshot.setAccessible(true);
        Object stickers = field(type, "imeStickers").get(service);
        Field left = field(stickers.getClass(), "symbolReturnLeft");
        Field right = field(stickers.getClass(), "symbolReturnRight");
        Object oldLeft = left.get(stickers), oldRight = right.get(stickers);
        Object panel = field(type, "symbolPanel").get(service);
        View[] images = (View[]) field(panel.getClass(), "headerMascots").get(panel);
        View button = (View) field(type, "symbolShortcutButton").get(service);
        Method apply = method(type, "applyLocalSettings");
        Method render = method(type, "render");
        Method rowHidden = method(type, "toolbarRowHidden");
        Field english = field(type, "dedicatedEnglish");
        android.graphics.Bitmap image = android.graphics.Bitmap.createBitmap(8, 8, android.graphics.Bitmap.Config.ARGB_8888);
        try {
            left.set(stickers, image);
            right.set(stickers, image);
            for (boolean key : new boolean[] {false, true}) {
                for (boolean art : new boolean[] {false, true}) {
                    settings.set(service, snapshot.newInstance(Map.of("platform.android.toolbar_hidden", true,
                        "platform.android.toolbar_symbol", key, "platform.android.symbol_return_mascots", art)));
                    apply.invoke(service);
                    render.invoke(service);
                    check(button.getVisibility() == (key ? View.VISIBLE : View.GONE), "symbol key visibility");
                    check(button.isEnabled(), "symbol key unavailable with editor and no engine");
                    for (View side : images)
                        check(side.getVisibility() == (art ? View.VISIBLE : View.GONE), "symbol header visibility");
                    check((boolean) rowHidden.invoke(service) == !key, "long-space toolbar height");
                    english.setBoolean(service, true);
                    check((boolean) rowHidden.invoke(service) == !key, "English toolbar height changed");
                    english.setBoolean(service, false);
                }
            }
        } finally {
            english.setBoolean(service, false);
            left.set(stickers, oldLeft);
            right.set(stickers, oldRight);
            settings.set(service, original);
            apply.invoke(service);
            render.invoke(service);
        }
    }

    /** 用隔离历史驱动产品的真实渲染，记录卡片滚动时顶栏仍留在原位。 */
    private void checkClipboardHeader(Class<?> type, Object service, ClassLoader loader, float density)
            throws Exception {
        File directory = Files.createTempDirectory(getTargetContext().getCacheDir().toPath(),
            "clipboard-sticky-").toFile();
        Field history = field(type, "clipboardHistory");
        Object original = history.get(service);
        boolean enabled = field(type, "clipboardHistoryEnabled").getBoolean(service);
        // 删除前的系统认证（#10408）会拉起认证界面、异步才删；这里验收的是删除与撤销的渲染，关掉门禁让删除同步完成，门禁本身由 `check-host.sh` 和 `ClipboardDeleteAuthenticationPolicySmoke` 钉住。
        Field deleteAuthentication = field(type, "clipboardDeleteAuthenticationEnabled");
        boolean deleteAuthenticationEnabled = deleteAuthentication.getBoolean(service);
        Field connection = field(type, "connection");
        Object originalConnection = connection.get(service);
        try {
            Class<?> storeType = loader.loadClass("app.msime.android.ClipboardHistoryStore");
            Object store = storeType.getConstructor(File.class).newInstance(directory);
            for (int index = 0; index < 30; index++)
                storeType.getMethod("add", String.class).invoke(store, "合成剪贴板记录 " + index);
            history.set(service, store);
            field(type, "clipboardHistoryEnabled").setBoolean(service, true);
            deleteAuthentication.setBoolean(service, false);
            Object panels = field(type, "imePanels").get(service);
            renderClipboard(panels);
            ViewGroup surface = (ViewGroup) field(type, "clipboardSurface").get(service);
            ViewGroup header = (ViewGroup) field(type, "clipboardHeader").get(service);
            ScrollView scroll = (ScrollView) field(type, "clipboardScroll").get(service);
            ViewGroup cards = (ViewGroup) field(type, "clipboardPanel").get(service);
            surface.setVisibility(View.VISIBLE);
            for (int widthDp : new int[] {320, 600}) {
                layout(surface, Math.round(widthDp * density), Math.round(300 * density));
                scroll.scrollTo(0, 0);
                method(panels.getClass(), "updateClipboardBackToTop").invoke(panels);
                Button backToTop = (Button) field(type, "clipboardBackToTop").get(service);
                check(backToTop.getVisibility() == View.GONE, "back to top is visible before scrolling");
                check(header.getChildCount() > 0 && cards.getChildCount() > 1,
                    "clipboard renderer did not create header and synthetic cards");
                Rect fixed = bounds(surface, header);
                Rect first = bounds(surface, cards.getChildAt(0));
                check(first.top >= fixed.bottom, "clipboard cards overlap fixed header");
                scroll.scrollTo(0, cards.getHeight());
                check(scroll.getScrollY() > 0, "synthetic clipboard history did not overflow");
                method(panels.getClass(), "updateClipboardBackToTop").invoke(panels);
                check(backToTop.getVisibility() == View.VISIBLE, "back to top did not appear after scrolling");
                check(fixed.equals(bounds(surface, header)), "clipboard scrolling moved header");
                check(bounds(surface, cards.getChildAt(0)).top < first.top,
                    "clipboard scrolling did not move history cards");
                check(backToTop.performClick(), "back to top action was not handled");
                check(scroll.getScrollY() == 0, "back to top did not reset history position");
                method(panels.getClass(), "updateClipboardBackToTop").invoke(panels);
                check(backToTop.getVisibility() == View.GONE, "back to top stayed visible at top");
            }
            checkClipboardClearConfirm(panels, header, surface, density);
            checkClipboardMoreMenu(type, service, panels, header, cards, surface, density);
            checkClipboardDetailActionAlignment(type, service, panels, cards, surface, loader, density);
            checkClipboardUndoFloating(type, service, panels, header, surface, scroll, cards, density);
            checkClipboardDeleteRestoresPanelAfterAuthentication(type, service, panels, surface);
            checkClipboardSingleDeleteUndo(type, service, panels, cards);
            checkClipboardOptions(type, service, panels, header, loader);
            check((Boolean) method(panels.getClass(), "clipboardPanelOpen").invoke(panels),
                "visible clipboard surface is not reported open");
            method(type, "render").invoke(service);
            Object bottomBar = field(type, "imeBottomBar").get(service);
            Button bottomClipboard = (Button) field(bottomBar.getClass(), "clipboardButton").get(bottomBar);
            Button topClipboard = (Button) field(type, "clipboardShortcutButton").get(service);
            check(bottomClipboard.isSelected(), "clipboard bottom bar button is not selected while panel is open");
            check(topClipboard.isSelected(), "clipboard toolbar button is not selected while panel is open");
            // 用真实编辑器接收插入；调用返回后立即检查，不补刷新或模拟下一次按键。
            android.widget.EditText editor = new android.widget.EditText(getTargetContext());
            editor.setInputType(android.text.InputType.TYPE_CLASS_TEXT);
            android.view.inputmethod.InputConnection editorConnection =
                editor.onCreateInputConnection(new android.view.inputmethod.EditorInfo());
            check(editorConnection != null, "synthetic clipboard editor has no input connection");
            connection.set(service, editorConnection);
            String inserted = "合成剪贴板插入";
            method(type, "insertClipboardText", String.class).invoke(service, inserted);
            check(editor.getText().toString().equals(inserted), "clipboard insertion did not reach the editor");
            check(surface.getVisibility() == View.GONE
                    && !(Boolean) method(panels.getClass(), "clipboardPanelOpen").invoke(panels),
                "clipboard insertion did not close the panel");
            check(!topClipboard.isSelected(), "clipboard toolbar button stayed selected after insertion closed panel");
            check(!bottomClipboard.isSelected(), "clipboard bottom bar button stayed selected after insertion closed panel");
            method(panels.getClass(), "showClipboardHistory").invoke(panels);
            method(type, "render").invoke(service);
            check(bottomClipboard.isSelected(), "clipboard bottom bar button did not select after reopening panel");
            check(bottomClipboard.performClick(), "clipboard bottom bar button did not handle the click");
            check(surface.getVisibility() == View.GONE
                    && !(Boolean) method(panels.getClass(), "clipboardPanelOpen").invoke(panels),
                "clipboard bottom bar button did not close the visible panel");
            check(!bottomClipboard.isSelected(), "clipboard bottom bar button stayed selected after closing panel");
            method(type, "closeClipboardHistory").invoke(service);
            check(surface.getVisibility() == View.GONE
                    && !(Boolean) method(panels.getClass(), "clipboardPanelOpen").invoke(panels),
                "clipboard close left fixed header or panel state visible");
        } finally {
            history.set(service, original);
            field(type, "clipboardHistoryEnabled").setBoolean(service, enabled);
            deleteAuthentication.setBoolean(service, deleteAuthenticationEnabled);
            connection.set(service, originalConnection);
            try (var paths = Files.walk(directory.toPath())) {
                for (var path : paths.sorted(Comparator.reverseOrder()).collect(java.util.stream.Collectors.toList())) Files.delete(path);
            }
        }
    }

    /** 用真实面板渲染覆盖按钮开启和工具栏隐藏的四种组合，不因快捷入口而删除语音磁贴。 */
    private static void checkVoiceTileRetained(Class<?> type, Object service) throws Exception {
        Object panel = field(type, "imeFunctionPanel").get(service);
        Field hiddenField = field(type, "toolbarHidden"), voiceField = field(type, "touchVoiceShortcutEnabled");
        boolean hiddenBefore = hiddenField.getBoolean(service), voiceBefore = voiceField.getBoolean(service);
        try {
            for (boolean hidden : new boolean[] {false, true}) for (boolean voice : new boolean[] {false, true}) {
                hiddenField.setBoolean(service, hidden);
                voiceField.setBoolean(service, voice);
                method(panel.getClass(), "renderMoreTools").invoke(panel);
                java.util.List<?> ids = (java.util.List<?>) field(panel.getClass(), "renderedItemIds").get(panel);
                check(ids.stream().anyMatch(id -> "VOICE_INPUT".equals(id.toString())), "语音磁贴不能随工具栏入口隐藏");
            }
        } finally {
            hiddenField.setBoolean(service, hiddenBefore);
            voiceField.setBoolean(service, voiceBefore);
        }
    }

    /**
     * 确认清空的顶行在窄键盘上也要整行落在键盘宽度以内：问句、「取消」「清空」都有宽高，按钮不出右边界（#10030）。
     *
     * <p>顶行原来套在 HorizontalScrollView 里按 UNSPECIFIED 宽度量，整行约 270dp；240dp 宽时「清空」被挤到右侧屏外，要横滑才点得到。
     */
    private static void checkClipboardClearConfirm(Object panels, ViewGroup header, ViewGroup surface,
            float density) throws Exception {
        Field pending = field(panels.getClass(), "clipboardClearPending");
        Method render = method(panels.getClass(), "renderClipboardHistory");
        pending.setBoolean(panels, true);
        try {
            renderClipboard(panels);
            for (int widthDp : new int[] {240, 320, 600}) {
                layout(surface, Math.round(widthDp * density), Math.round(300 * density));
                View question = descendant(header, view -> view instanceof android.widget.TextView
                    && !(view instanceof Button)
                    && "确认清空全部记录（含固定项）？".contentEquals(((android.widget.TextView) view).getText()));
                View cancel = descendant(header, view -> view instanceof Button
                    && "取消".contentEquals(((Button) view).getText()));
                // 「取消」等按钮没有无障碍描述，getContentDescription() 是 null，`String.contentEquals(null)` 会抛 NPE，要用可比 null 的比较。
                View confirm = descendant(header, view -> view instanceof Button
                    && describedAs(view, "确认清空剪贴板历史"));
                check(question != null && cancel != null && confirm != null,
                    "clipboard clear confirm row is missing its question or buttons at " + widthDp + "dp");
                int right = header.getWidth() - header.getPaddingRight();
                for (View part : new View[] {question, cancel, confirm}) {
                    Rect area = bounds(header, part);
                    check(area.width() > 0 && area.height() > 0,
                        "clipboard clear confirm part is not drawn at " + widthDp + "dp: " + area.toShortString());
                    check(area.left >= header.getPaddingLeft() && area.right <= right,
                        "clipboard clear confirm part leaves the keyboard width at " + widthDp + "dp: "
                            + area.toShortString() + " outside " + header.getPaddingLeft() + ".." + right);
                }
                check(bounds(header, cancel).right <= bounds(header, confirm).left,
                    "clipboard clear cancel and confirm overlap at " + widthDp + "dp");
            }
            // 「提示明显」的另一半：确认按钮必须是回车键的强调键帽，「取消」仍是普通文字按钮。只量几何时，去掉 RETURN 也照样通过。
            View cancel = descendant(header, view -> view instanceof Button
                && "取消".contentEquals(((Button) view).getText()));
            View confirm = descendant(header, view -> view instanceof Button
                && describedAs(view, "确认清空剪贴板历史"));
            Class<?> press = confirm.getClass().getClassLoader().loadClass("app.msime.android.KeyboardPressButton");
            Method role = method(press, "keyboardRole");
            check(press.isInstance(confirm) && "RETURN".equals(String.valueOf(role.invoke(confirm))),
                "clipboard clear confirm is not drawn as the emphasized return key cap");
            check(press.isInstance(cancel) && !"RETURN".equals(String.valueOf(role.invoke(cancel))),
                "clipboard clear cancel took the emphasized return key cap");
        } finally {
            pending.setBoolean(panels, false);
            renderClipboard(panels);
        }
    }
    /**
     * 顶行只留本机、云端、计数、搜索、多选和「更多」，常见宽度下一行放得下、不用横滑；分类、导出、清空在「更多」展开的菜单里（#10037）。
     *
     * <p>菜单项必须是普通键帽，字色就是当前皮肤的按键前景色：深色模式下菜单文字和底色融成一片是报告里特别提醒的问题，只查几何时把菜单项换成别的样式也会通过。
     *
     * <p>菜单浮在列表上面，不是列表的一行（#10969）：打开前后列表的滚动位置和卡片位置都不变，菜单不在卡片所在的面板里，也不占满一整行；点菜单以外的浮层空白处收起菜单。原来菜单插在面板最上面，打开时列表先滚回顶部，卡片被推下去约 140 dp，左边留一大块空白。
     */
    private static void checkClipboardMoreMenu(Class<?> type, Object service, Object panels, ViewGroup header,
            ViewGroup cards, ViewGroup surface, float density) throws Exception {
        Field open = field(panels.getClass(), "clipboardMoreOpen");
        Field pending = field(panels.getClass(), "clipboardClearPending");
        Method render = method(panels.getClass(), "renderClipboardHistory");
        try {
            open.setBoolean(panels, false);
            renderClipboard(panels);
            for (int widthDp : new int[] {360, 600}) {
                layout(surface, Math.round(widthDp * density), Math.round(300 * density));
                for (String moved : new String[] {"管理剪贴板分类", "导出全部剪贴板历史", "清空剪贴板历史"})
                    check(descendant(surface, view -> describedAs(view, moved)) == null,
                        "clipboard " + moved + " is still drawn while the more menu is closed");
                View row = descendant(header, view -> view instanceof android.widget.HorizontalScrollView);
                ViewGroup scroll = (ViewGroup) row;
                check(scroll != null && scroll.getChildAt(0).getWidth() <= scroll.getWidth(),
                    "clipboard header still needs horizontal scrolling at " + widthDp + "dp");
                View more = descendant(header, view -> view instanceof Button
                    && describedAs(view, "更多剪贴板操作"));
                check(more != null, "clipboard header has no more button at " + widthDp + "dp");
                Rect area = bounds(header, more);
                check(area.width() > 0 && area.height() > 0 && area.right <= header.getWidth() - header.getPaddingRight(),
                    "clipboard more button leaves the keyboard width at " + widthDp + "dp: " + area.toShortString());
            }
            checkClipboardMorePinned(panels, header, surface, density);
            ScrollView scroll = (ScrollView) field(type, "clipboardScroll").get(service);
            ViewGroup overlay = (ViewGroup) field(type, "clipboardMoreOverlay").get(service);
            int width = Math.round(360 * density);
            int height = Math.round(300 * density);
            layout(surface, width, height);
            check(overlay.getVisibility() == View.GONE, "clipboard more overlay is shown while the menu is closed");
            // 先把列表滚到中间：原来打开菜单会滚回顶部，再把卡片往下推。
            int scrolled = Math.round(60 * density);
            scroll.scrollTo(0, scrolled);
            check(scroll.getScrollY() == scrolled, "synthetic clipboard history did not scroll before opening the menu");
            Rect cardBefore = bounds(surface, clipboardCardViews(cards).get(0));
            View more = descendant(header, view -> view instanceof Button
                && describedAs(view, "更多剪贴板操作"));
            check(more.performClick() && open.getBoolean(panels), "clipboard more button did not open the menu");
            layout(surface, width, height);
            check(scroll.getScrollY() == scrolled,
                "opening the clipboard more menu scrolled the list: " + scrolled + " -> " + scroll.getScrollY());
            Rect cardAfter = bounds(surface, clipboardCardViews(cards).get(0));
            check(cardAfter.equals(cardBefore), "opening the clipboard more menu moved the cards: "
                + cardBefore.toShortString() + " -> " + cardAfter.toShortString());
            // 菜单容器没有无障碍说明（免得 TalkBack 多停一个不能操作的节点），按菜单里「分类」那一项找回容器。
            View category = descendant(surface, view -> describedAs(view, "管理剪贴板分类"));
            check(category != null && category.getParent() instanceof ViewGroup,
                "clipboard more menu is not drawn on the clipboard surface");
            View menu = (View) category.getParent();
            check(menu.getContentDescription() == null,
                "clipboard more menu container has its own accessibility stop");
            check(!inside(menu, cards) && !inside(menu, scroll) && menu.getParent() == overlay,
                "clipboard more menu is still a row of the scrolling list instead of floating over it");
            // 浮层盖住顶行以下的整个列表区，并排在「返回顶部」「撤销」之上：开着时点列表区任何地方都落在浮层上，不会插入下面的卡片。
            Rect overlayArea = bounds(surface, overlay);
            Rect headerArea = bounds(surface, header);
            check(overlay.getVisibility() == View.VISIBLE && overlay.isClickable()
                    && overlayArea.top >= headerArea.bottom - 1 && overlayArea.top <= headerArea.bottom + 1
                    && overlayArea.left == 0 && overlayArea.right == width && overlayArea.bottom == height,
                "clipboard more overlay does not cover the list below the header: " + overlayArea.toShortString());
            View topmost = surface.getChildAt(surface.getChildCount() - 1);
            check(topmost == overlay && overlay.getZ() > ((View) field(type, "clipboardBackToTop").get(service)).getZ()
                    && overlay.getZ() > ((View) field(type, "clipboardUndoButton").get(service)).getZ(),
                "clipboard more overlay is not drawn above the floating buttons");
            Rect menuArea = bounds(surface, menu);
            check(menuArea.width() < width / 2,
                "clipboard more menu spans the keyboard instead of floating at the right: " + menuArea.toShortString());
            Rect moreArea = bounds(surface, descendant(header, view -> view instanceof Button
                && describedAs(view, "更多剪贴板操作")));
            check(menuArea.top >= moreArea.bottom && menuArea.right <= surface.getWidth(),
                "clipboard more menu is not below the more button: " + menuArea.toShortString());
            Object skin = field(type, "skin").get(service);
            int foreground = android.graphics.Color.parseColor(
                (String) skin.getClass().getMethod("keyForeground").invoke(skin));
            // 菜单容器是系统的 LinearLayout，它的类加载器是启动类加载器，找不到应用类，会抛 ClassNotFoundException；要用加载服务类的那个加载器。
            Class<?> press = type.getClassLoader().loadClass("app.msime.android.KeyboardPressButton");
            Method role = method(press, "keyboardRole");
            for (String item : new String[] {"管理剪贴板分类", "导出全部剪贴板历史", "清空剪贴板历史"}) {
                View button = descendant((ViewGroup) menu, view -> describedAs(view, item));
                check(button != null, "clipboard more menu has no " + item);
                Rect itemArea = bounds(surface, button);
                check(itemArea.width() > 0 && itemArea.height() > 0 && itemArea.right <= surface.getWidth(),
                    "clipboard more menu item is not drawn inside the keyboard: " + item + " " + itemArea.toShortString());
                check(press.isInstance(button) && "KEY".equals(String.valueOf(role.invoke(button))),
                    "clipboard more menu item is not a plain key cap: " + item);
                check(((Button) button).getCurrentTextColor() == foreground,
                    "clipboard more menu item does not use the skin's key label colour: " + item);
            }
            // 系统深浅色切换时 onConfigurationChanged 只换皮肤再走 applySkin，不重画剪贴板面板；外框要由换肤那一遍补画，不能只在 renderClipboardHistory 末尾画一次。
            menu.setBackground(null);
            Object styler = field(type, "imeStyler").get(service);
            method(styler.getClass(), "applySkin").invoke(styler);
            Object restyled = field(type, "skin").get(service);
            check(menu.getBackground() instanceof android.graphics.drawable.GradientDrawable frame
                    && frame.getColor() != null
                    && frame.getColor().getDefaultColor() == android.graphics.Color.parseColor(
                        (String) restyled.getClass().getMethod("background").invoke(restyled)),
                "clipboard more menu frame is not restyled by the skin pass");
            View clear = descendant((ViewGroup) menu, view -> describedAs(view, "清空剪贴板历史"));
            check(clear.performClick() && pending.getBoolean(panels) && !open.getBoolean(panels),
                "clipboard more menu clear did not close the menu and ask for confirmation");
            check(descendant(surface, view -> describedAs(view, "管理剪贴板分类")) == null
                    && overlay.getVisibility() == View.GONE,
                "clipboard more menu stayed open after choosing clear");
            pending.setBoolean(panels, false);
            renderClipboard(panels);
            // 点菜单以外的浮层空白处：和系统溢出菜单一样只收起菜单。
            View reopen = descendant(header, view -> view instanceof Button && describedAs(view, "更多剪贴板操作"));
            check(reopen.performClick() && open.getBoolean(panels) && overlay.getVisibility() == View.VISIBLE,
                "clipboard more button did not reopen the menu");
            check(overlay.performClick() && !open.getBoolean(panels) && overlay.getVisibility() == View.GONE
                    && descendant(surface, view -> describedAs(view, "管理剪贴板分类")) == null,
                "tapping outside the clipboard more menu did not close it");
            checkClipboardMoreDetailReturn(type, service, panels, cards, surface, density);
        } finally {
            open.setBoolean(panels, false);
            pending.setBoolean(panels, false);
            renderClipboard(panels);
        }
    }
    /** 菜单开着时进入一条记录的详情再返回：菜单已收起，返回后刚看的那条要停在离开时的位置。 */
    private static void checkClipboardMoreDetailReturn(Class<?> type, Object service, Object panels,
            ViewGroup cards, ViewGroup surface, float density) throws Exception {
        Field open = field(panels.getClass(), "clipboardMoreOpen");
        Field saved = field(panels.getClass(), "clipboardDetailScrollY");
        ScrollView scroll = (ScrollView) field(type, "clipboardScroll").get(service);
        int width = Math.round(360 * density);
        int height = Math.round(300 * density);
        int target = 5;
        try {
            open.setBoolean(panels, true);
            renderClipboard(panels);
            layout(surface, width, height);
            check(descendant(surface, view -> describedAs(view, "管理剪贴板分类")) != null,
                "clipboard more menu is not open before opening a record's details");
            java.util.List<View> records = clipboardCardViews(cards);
            check(records.size() > target, "synthetic clipboard history has too few cards");
            View record = records.get(target);
            scroll.scrollTo(0, bounds(cards, record).top - Math.round(40 * density));
            check(scroll.getScrollY() > 0, "clipboard history did not scroll before opening details");
            int before = bounds(surface, record).top;
            Class<?> itemType = type.getClassLoader().loadClass("app.msime.android.ClipboardHistory$Item");
            String recordText = ((android.widget.TextView) record).getText().toString();
            Object item = itemType.getConstructor(String.class, long.class, boolean.class)
                .newInstance(recordText, 1700000000000L, false);
            Class<?> originType = type.getClassLoader().loadClass("app.msime.android.ClipboardDetailPolicy$Origin");
            Object listOrigin = originType.getField("LIST").get(null);
            method(panels.getClass(), "openClipboardDetail", itemType, originType).invoke(panels, item, listOrigin);
            check(!open.getBoolean(panels), "clipboard detail did not close the more menu");
            ViewGroup header = (ViewGroup) field(type, "clipboardHeader").get(service);
            layout(surface, width, height);
            check(header.getVisibility() == View.GONE && header.getChildCount() == 0,
                "clipboard detail still draws the removed top back button or title");
            FrameLayout.LayoutParams detailScrollParams =
                (FrameLayout.LayoutParams) scroll.getLayoutParams();
            check(detailScrollParams.topMargin == 0,
                "clipboard detail still reserves the removed top header height");
            long touchTime = android.os.SystemClock.uptimeMillis();
            android.view.MotionEvent down = android.view.MotionEvent.obtain(
                touchTime, touchTime, android.view.MotionEvent.ACTION_DOWN, width / 2f, 1f, 0);
            android.view.MotionEvent up = android.view.MotionEvent.obtain(
                touchTime, touchTime + 20, android.view.MotionEvent.ACTION_UP, width / 2f, 1f, 0);
            boolean downHandled;
            boolean upHandled;
            try {
                downHandled = surface.dispatchTouchEvent(down);
                upHandled = surface.dispatchTouchEvent(up);
            } finally {
                down.recycle();
                up.recycle();
            }
            check(downHandled && upHandled && surface.isClickable(),
                "clipboard detail top area touch was not consumed by the clipboard panel");
            check(descendant(surface, view -> view instanceof Button
                    && describedAs(view, "返回剪贴板历史列表")) != null,
                "clipboard detail lost its accessible bottom return action");
            check(descendant(surface, view -> view instanceof android.widget.TextView
                    && "记录详情".contentEquals(((android.widget.TextView) view).getText())) == null,
                "clipboard detail title is still present after removing the top header");
            int restored = saved.getInt(panels);
            method(panels.getClass(), "returnFromClipboardDetail").invoke(panels);
            layout(surface, width, height);
            scroll.scrollTo(0, restored);
            java.util.List<View> returned = clipboardCardViews(cards);
            check(returned.size() > target, "clipboard history did not come back after details");
            int after = bounds(surface, returned.get(target)).top;
            check(after == before, "clipboard record moved after returning from details with the more menu open: "
                + before + " -> " + after);
        } finally {
            method(panels.getClass(), "clearClipboardDetail").invoke(panels);
        }
    }
    private static java.util.List<View> describedViews(ViewGroup root, String text) {
        java.util.List<View> result = new java.util.ArrayList<>();
        for (int index = 0; index < root.getChildCount(); index++) {
            View child = root.getChildAt(index);
            if (describedAs(child, text)) result.add(child);
            if (child instanceof ViewGroup group) result.addAll(describedViews(group, text));
        }
        return result;
    }

    /** 关闭分类时回到完整列表，关掉撤销后真实删除不再保留快照或启动倒数。 */
    private static void checkClipboardOptions(Class<?> type, Object service, Object panels,
            ViewGroup header, ClassLoader loader) throws Exception {
        Field settings = field(type, "localSettings");
        Object original = settings.get(service);
        Constructor<?> snapshot = loader.loadClass("app.msime.android.AndroidLocalSettings$Snapshot")
            .getDeclaredConstructor(Map.class);
        snapshot.setAccessible(true);
        Method render = method(panels.getClass(), "renderClipboardHistory");
        Field category = field(panels.getClass(), "clipboardCategory");
        Object history = field(type, "clipboardHistory").get(service);
        Method load = history.getClass().getMethod("load");
        String target = "合成剪贴板记录 6";
        try {
            settings.set(service, snapshot.newInstance(Map.of(
                "platform.android.clipboard_undo_enabled", false,
                "platform.android.clipboard_categories_visible", false)));
            category.set(panels, "");
            renderClipboard(panels);
            check(category.get(panels) == null, "hidden category still filters the history");
            check(descendant(header, view -> describedAs(view, "选择本机剪贴板分类")) == null,
                "hidden category picker still visible");
            check(descendant(header, view -> describedAs(view, "剪贴板分类 本机")) != null,
                "local tab disappeared together with categories");
            Object before = item(load.invoke(history), target);
            check(before != null, "missing synthetic history item");
            method(type, "removeClipboardItemAfterAuthentication", before.getClass(), boolean.class)
                .invoke(service, before, false);
            check(item(load.invoke(history), target) == null, "disabling undo prevented deletion");
            check(field(type, "clipboardUndoTexts").get(service) == null
                && ((View) field(type, "clipboardUndoButton").get(service)).getVisibility() == View.GONE,
                "disabled undo kept a snapshot or a floating action");
        } finally {
            settings.set(service, original);
            if (item(load.invoke(history), target) == null)
                history.getClass().getMethod("add", String.class).invoke(history, target);
            renderClipboard(panels);
        }
        check(descendant(header, view -> describedAs(view, "选择本机剪贴板分类")) != null,
            "default category picker not restored");
    }

    /** #11288：详情底部「插入」「返回」随本机设置保持左对齐或右对齐。 */
    private static void checkClipboardDetailActionAlignment(Class<?> type, Object service, Object panels,
            ViewGroup cards, ViewGroup surface, ClassLoader loader, float density) throws Exception {
        Field localSettings = field(type, "localSettings");
        Object originalSettings = localSettings.get(service);
        Method apply = method(type, "applyLocalSettings");
        Method render = method(panels.getClass(), "renderClipboardHistory");
        Method returnFromDetail = method(panels.getClass(), "returnFromClipboardDetail");
        Class<?> snapshot = loader.loadClass("app.msime.android.AndroidLocalSettings$Snapshot");
        Constructor<?> constructor = snapshot.getDeclaredConstructor(Map.class);
        constructor.setAccessible(true);
        int width = Math.round(360 * density);
        int height = Math.round(300 * density);
        try {
            for (String choice : new String[] {"left", "right"}) {
                localSettings.set(service, constructor.newInstance(Map.of(
                    "platform.android.clipboard_detail_action_alignment", choice)));
                apply.invoke(service);
                renderClipboard(panels);
                layout(surface, width, height);
                java.util.List<View> records = clipboardCardViews(cards);
                check(!records.isEmpty(), "clipboard detail alignment has no synthetic records");
                View record = records.get(0);
                long downTime = android.os.SystemClock.uptimeMillis();
                int[] gestures = {android.view.MotionEvent.ACTION_DOWN,
                    android.view.MotionEvent.ACTION_MOVE, android.view.MotionEvent.ACTION_UP};
                // 详情入口已改为卡片右滑，沿真实触摸路径打开，仍覆盖出厂左对齐。
                for (int index = 0; index < gestures.length; index++) {
                    android.view.MotionEvent event = android.view.MotionEvent.obtain(downTime,
                        downTime + index * 40, gestures[index],
                        index == 0 ? 20 * density : 180 * density, record.getHeight() / 2f, 0);
                    try { record.dispatchTouchEvent(event); }
                    finally { event.recycle(); }
                }
                layout(surface, width, height);
                View insert = descendant(surface, view -> describedAs(view, "插入这条剪贴板记录"));
                check(insert != null && insert.getParent() instanceof LinearLayout,
                    "clipboard detail action row is missing for " + choice);
                LinearLayout actions = (LinearLayout) insert.getParent();
                int actual = Gravity.getAbsoluteGravity(actions.getGravity(), actions.getLayoutDirection())
                    & Gravity.HORIZONTAL_GRAVITY_MASK;
                int expected = "right".equals(choice) ? Gravity.RIGHT : Gravity.LEFT;
                check(actual == expected,
                    "clipboard detail action row alignment is " + actual + ", expected " + expected
                        + " for " + choice);
                View last = actions.getChildAt(actions.getChildCount() - 1);
                int leftGap = insert.getLeft() - actions.getPaddingLeft();
                int rightGap = actions.getWidth() - actions.getPaddingRight() - last.getRight();
                check("right".equals(choice) ? rightGap < leftGap : leftGap < rightGap,
                    "clipboard detail action buttons did not move to " + choice);
                returnFromDetail.invoke(panels);
            }
        } finally {
            localSettings.set(service, originalSettings);
            apply.invoke(service);
            renderClipboard(panels);
        }
    }

    private static java.util.List<View> clipboardCardViews(ViewGroup root) {
        java.util.List<View> result = new java.util.ArrayList<>();
        for (int index = 0; index < root.getChildCount(); index++) {
            View child = root.getChildAt(index);
            CharSequence description = child.getContentDescription();
            if (description != null && description.toString().contains("左滑删除")
                    && description.toString().contains("长按管理")) result.add(child);
            if (child instanceof ViewGroup group) result.addAll(clipboardCardViews(group));
        }
        return result;
    }

    /**
     * 键盘窄到顶行内容比键盘宽、左边那些按钮要横滑时，「更多」钉在横向滚动外面，仍整个落在键盘宽度以内（#10037）。
     *
     * <p>只在 360dp 量「顶行不需横滑」，恰好避开了会超宽的情形：「更多」原来是横向滚动里最后一个，最先被挤出屏外。删除后的「撤销」原来也在顶行里，240dp 时靠它把顶行撑宽；它改成浮在面板右下角以后（#10073），从 240dp 往下收窄键盘，直到顶行确实超宽再量。
     */
    private static void checkClipboardMorePinned(Object panels, ViewGroup header, ViewGroup surface, float density)
            throws Exception {
        Method render = method(panels.getClass(), "renderClipboardHistory");
        try {
            renderClipboard(panels);
            ViewGroup scroll = null;
            int widthDp = 240;
            for (; widthDp >= 120; widthDp -= 20) {
                layout(surface, Math.round(widthDp * density), Math.round(300 * density));
                scroll = (ViewGroup) descendant(header, view -> view instanceof android.widget.HorizontalScrollView);
                check(scroll != null, "clipboard header has no horizontal scroll at " + widthDp + "dp");
                if (scroll.getChildAt(0).getWidth() > scroll.getWidth()) break;
            }
            check(widthDp >= 120,
                "clipboard header never overflows down to 120dp; the pinned more button is untested");
            View more = descendant(header, view -> view instanceof Button && describedAs(view, "更多剪贴板操作"));
            check(more != null && !inside(more, scroll), "clipboard more button scrolls with the header row");
            Rect area = bounds(header, more);
            check(area.width() > 0 && area.height() > 0 && area.left >= header.getPaddingLeft()
                    && area.right <= header.getWidth() - header.getPaddingRight(),
                "clipboard more button leaves the keyboard width at " + widthDp + "dp: " + area.toShortString());
        } finally {
            renderClipboard(panels);
        }
    }

    /**
     * 多选删除后的「撤销」浮在剪贴板面板右下角、不在顶行里，按钮上从设置的秒数开始倒数，点了恢复记录，到期收起；和「返回顶部」同时出现时两者不重叠（#10073）。
     *
     * <p>整段跑在 `runOnMainSync` 里，删除时投递的倒数回调不会在断言之间执行；到期用改截止时刻再手动走一次倒数来模拟。
     */
    private static void checkClipboardUndoFloating(Class<?> type, Object service, Object panels, ViewGroup header,
            ViewGroup surface, ScrollView scroll, ViewGroup cards, float density) throws Exception {
        Field seconds = field(type, "clipboardUndoSeconds");
        int previousSeconds = seconds.getInt(service);
        Object history = field(type, "clipboardHistory").get(service);
        Method load = history.getClass().getMethod("load");
        Method remove = method(type, "removeClipboardItems", java.util.List.class, Runnable.class);
        Method hasUndo = method(type, "hasClipboardUndo");
        Method updateBackToTop = method(panels.getClass(), "updateClipboardBackToTop");
        Button undo = (Button) field(type, "clipboardUndoButton").get(service);
        Button backToTop = (Button) field(type, "clipboardBackToTop").get(service);
        String target = "合成剪贴板记录 3";
        try {
            check(undo.getVisibility() == View.GONE, "clipboard undo is visible before any deletion");
            seconds.setInt(service, 7);
            boolean[] removed = new boolean[1];
            remove.invoke(service, java.util.List.of(target), (Runnable) () -> removed[0] = true);
            check(removed[0], "clipboard deletion did not report completion to the selection panel");
            check(!containsText(load.invoke(history), target), "clipboard deletion did not remove the record");
            // 删除后面板丢掉旧快照、转后台重读（#12144），整段跑在 `runOnMainSync` 里读完的回调不会执行，这里补上读完后的那次重画，列表才有卡片可滚。
            renderClipboard(panels);
            check(undo.getVisibility() == View.VISIBLE, "clipboard undo did not appear after a deletion");
            check("撤销（7 秒）".contentEquals(undo.getText()),
                "clipboard undo does not count down from the configured 7 seconds: " + undo.getText());
            check(undo.getParent() == surface && !inside(undo, header) && !inside(undo, scroll),
                "clipboard undo is not floating on the panel surface");
            check(descendant(header, view -> describedAs(view, "撤销刚才删除的剪贴板记录")) == null,
                "clipboard header still has the old undo button");
            // 「撤销」要用回车键的强调键帽，字色是当前皮肤的回车键前景色，并且由换肤那一遍重新上色（深浅色切换时不重建按钮）；只量几何时换成普通键帽或漏了换肤也照样通过。
            Class<?> press = type.getClassLoader().loadClass("app.msime.android.KeyboardPressButton");
            check(press.isInstance(undo) && "RETURN".equals(String.valueOf(method(press, "keyboardRole").invoke(undo))),
                "clipboard undo is not drawn as the emphasized return key cap");
            undo.setTextColor(android.graphics.Color.MAGENTA);
            Object styler = field(type, "imeStyler").get(service);
            method(styler.getClass(), "applySkin").invoke(styler);
            Object skin = field(type, "skin").get(service);
            check(undo.getCurrentTextColor() == android.graphics.Color.parseColor(
                    (String) skin.getClass().getMethod("returnForeground").invoke(skin)),
                "clipboard undo is not restyled with the skin's return key label colour");
            for (int widthDp : new int[] {320, 600}) {
                int width = Math.round(widthDp * density);
                int height = Math.round(300 * density);
                layout(surface, width, height);
                scroll.scrollTo(0, cards.getHeight());
                updateBackToTop.invoke(panels);
                // 「返回顶部」的位置随「撤销」改了边距，要重新量一次。
                layout(surface, width, height);
                check(backToTop.getVisibility() == View.VISIBLE, "back to top did not appear while undo is shown");
                Rect undoArea = bounds(surface, undo);
                Rect topArea = bounds(surface, backToTop);
                check(undoArea.height() >= Math.round(48 * density) - 1
                        && undoArea.right <= width && undoArea.bottom <= height
                        && undoArea.right >= width - Math.round(16 * density)
                        && undoArea.bottom >= height - Math.round(16 * density),
                    "clipboard undo is not a large button in the lower-right corner at " + widthDp + "dp: "
                        + undoArea.toShortString());
                check(!Rect.intersects(undoArea, topArea) && topArea.bottom <= undoArea.top,
                    "back to top overlaps clipboard undo at " + widthDp + "dp: " + topArea.toShortString()
                        + " vs " + undoArea.toShortString());
                // 列表底部给「撤销」让出位置：滚到底时最后一行卡片整个落在按钮上方，点得到、横滑也够得着。
                Rect last = bounds(surface, cards.getChildAt(cards.getChildCount() - 1));
                check(last.bottom <= undoArea.top,
                    "clipboard undo covers the last card when scrolled to the bottom at " + widthDp + "dp: "
                        + last.toShortString() + " vs " + undoArea.toShortString());
                scroll.scrollTo(0, 0);
                updateBackToTop.invoke(panels);
            }
            check(undo.performClick(), "clipboard undo did not handle the click");
            check(containsText(load.invoke(history), target), "clipboard undo did not restore the deleted record");
            check(undo.getVisibility() == View.GONE && !(Boolean) hasUndo.invoke(service),
                "clipboard undo stayed after restoring");

            removed[0] = false;
            remove.invoke(service, java.util.List.of(target), (Runnable) () -> removed[0] = true);
            check(removed[0], "the second clipboard deletion did not report completion to the selection panel");
            renderClipboard(panels);
            check(undo.getVisibility() == View.VISIBLE, "clipboard undo did not appear after the second deletion");
            field(type, "clipboardUndoDeadline").setLong(service, android.os.SystemClock.uptimeMillis() - 1);
            method(type, "tickClipboardUndo").invoke(service);
            check(undo.getVisibility() == View.GONE && !(Boolean) hasUndo.invoke(service),
                "clipboard undo did not disappear when the countdown reached zero");
            check(!containsText(load.invoke(history), target), "an expired undo restored the record");
            check(cards.getPaddingBottom() == cards.getPaddingTop(),
                "clipboard list kept the extra bottom room after undo expired: " + cards.getPaddingBottom());
            layout(surface, Math.round(320 * density), Math.round(300 * density));
            scroll.scrollTo(0, cards.getHeight());
            updateBackToTop.invoke(panels);
            layout(surface, Math.round(320 * density), Math.round(300 * density));
            Rect corner = bounds(surface, backToTop);
            check(corner.bottom >= surface.getHeight() - Math.round(16 * density),
                "back to top did not return to the corner after undo expired: " + corner.toShortString());
            scroll.scrollTo(0, 0);
            history.getClass().getMethod("add", String.class).invoke(history, target);
        } finally {
            seconds.setInt(service, previousSeconds);
            field(type, "clipboardUndoTexts").set(service, null);
            android.os.Handler main = (android.os.Handler) field(type, "main").get(service);
            main.removeCallbacks((Runnable) field(type, "clipboardUndoTick").get(service));
            renderClipboard(panels);
        }
    }

    /** 认证 Activity 收起输入法窗口后，删除成功返回时要把原来打开的剪贴板面板和撤销入口带回来（#11105）。 */
    private static void checkClipboardDeleteRestoresPanelAfterAuthentication(
            Class<?> type, Object service, Object panels, ViewGroup surface) throws Exception {
        Object history = field(type, "clipboardHistory").get(service);
        java.lang.reflect.Method load = history.getClass().getMethod("load");
        java.lang.reflect.Method render = method(panels.getClass(), "renderClipboardHistory");
        Button undo = (Button) field(type, "clipboardUndoButton").get(service);
        String target = "合成剪贴板记录 6";
        Object before = item(load.invoke(history), target);
        check(before != null, "synthetic clipboard record for authentication restore is missing");
        try {
            surface.setVisibility(View.VISIBLE);
            renderClipboard(panels);
            check(((View) surface).getVisibility() == View.VISIBLE,
                "clipboard panel was not visible before authentication restore setup");
            surface.setVisibility(View.GONE);
            java.lang.reflect.Method remove = method(type, "removeClipboardItemAfterAuthentication",
                before.getClass(), boolean.class);
            remove.invoke(service, before, true);
            check(surface.getVisibility() == View.VISIBLE,
                "clipboard panel did not return after authenticated deletion");
            check(undo.getVisibility() == View.VISIBLE,
                "clipboard undo was not visible after authenticated deletion returned");
            check(undo.performClick(), "clipboard undo did not handle the restored panel click");
            check(item(load.invoke(history), target) != null,
                "clipboard undo did not restore the item after authenticated deletion");
        } finally {
            field(type, "clipboardUndoTexts").set(service, null);
            android.os.Handler main = (android.os.Handler) field(type, "main").get(service);
            main.removeCallbacks((Runnable) field(type, "clipboardUndoTick").get(service));
            if (item(load.invoke(history), target) == null)
                history.getClass().getMethod("add", String.class).invoke(history, target);
            surface.setVisibility(View.VISIBLE);
            renderClipboard(panels);
        }
    }

    /**
     * 单条删除也能撤销（#10080）：左滑露出的垃圾桶和长按操作行里的「删除」各删一次，浮动「撤销」都出现，点了恢复原来的时间戳和固定状态；到期后撤销不再出现，记录也不会回来。
     *
     * <p>两个入口都从真实渲染出的控件点下去，不直接调 `removeClipboardItem`，入口换成别的删除路径时这里会失败。被删的那条先固定，排在列表最前面，也顺带核对撤销保留了固定状态。
     */
    private static void checkClipboardSingleDeleteUndo(Class<?> type, Object service, Object panels, ViewGroup cards)
            throws Exception {
        Object history = field(type, "clipboardHistory").get(service);
        Method load = history.getClass().getMethod("load");
        Method setPinned = history.getClass().getMethod("setPinned", String.class, boolean.class);
        Method render = method(panels.getClass(), "renderClipboardHistory");
        Method hasUndo = method(type, "hasClipboardUndo");
        Field swiped = field(panels.getClass(), "clipboardSwipedText");
        Field managed = field(panels.getClass(), "clipboardActionText");
        Button undo = (Button) field(type, "clipboardUndoButton").get(service);
        String target = "合成剪贴板记录 5";
        try {
            setPinned.invoke(history, target, true);
            Object before = item(load.invoke(history), target);
            check(before != null && (Boolean) before.getClass().getMethod("pinned").invoke(before),
                "the synthetic clipboard record was not pinned before deletion");

            // 左滑垃圾桶：渲染时按 clipboardSwipedText 把这一条画成打开着，只有打开的那一格垃圾桶可见。
            swiped.set(panels, target);
            renderClipboard(panels);
            View trash = descendant(cards, view -> view.getVisibility() == View.VISIBLE
                && describedAs(view, "删除这条剪贴板记录"));
            check(trash != null, "the swiped clipboard card shows no trash button");
            check(trash.performClick(), "clipboard trash did not handle the click");
            check(item(load.invoke(history), target) == null, "swipe deletion did not remove the record");
            check(undo.getVisibility() == View.VISIBLE, "clipboard undo did not appear after a swipe deletion");
            check(undo.performClick(), "clipboard undo did not handle the click after a swipe deletion");
            check(sameItem(before, item(load.invoke(history), target)),
                "undo after a swipe deletion did not restore the timestamp and pin");
            check(undo.getVisibility() == View.GONE && !(Boolean) hasUndo.invoke(service),
                "clipboard undo stayed after restoring a swipe deletion");

            // 长按后的操作行：渲染时按 clipboardActionText 在这一条下面画出操作行，点其中的「删除」。
            managed.set(panels, target);
            renderClipboard(panels);
            View delete = actionRowDelete(cards);
            check(delete != null, "the clipboard action row has no delete button");
            check(delete.performClick(), "clipboard action row delete did not handle the click");
            check(item(load.invoke(history), target) == null, "action row deletion did not remove the record");
            check(undo.getVisibility() == View.VISIBLE, "clipboard undo did not appear after an action row deletion");
            check(undo.performClick(), "clipboard undo did not handle the click after an action row deletion");
            check(sameItem(before, item(load.invoke(history), target)),
                "undo after an action row deletion did not restore the timestamp and pin");
            check(undo.getVisibility() == View.GONE && !(Boolean) hasUndo.invoke(service),
                "clipboard undo stayed after restoring an action row deletion");

            // 到期：再删一次，把截止时刻改到过去后走一次倒数，按钮收起，记录不回来。
            managed.set(panels, target);
            renderClipboard(panels);
            check(actionRowDelete(cards).performClick(), "clipboard action row delete did not handle the second click");
            check(undo.getVisibility() == View.VISIBLE, "clipboard undo did not appear after the second single deletion");
            field(type, "clipboardUndoDeadline").setLong(service, android.os.SystemClock.uptimeMillis() - 1);
            method(type, "tickClipboardUndo").invoke(service);
            check(undo.getVisibility() == View.GONE && !(Boolean) hasUndo.invoke(service),
                "clipboard undo did not disappear when a single deletion's countdown reached zero");
            check(item(load.invoke(history), target) == null, "an expired single-deletion undo restored the record");
        } finally {
            swiped.set(panels, null);
            managed.set(panels, null);
            field(type, "clipboardUndoTexts").set(service, null);
            android.os.Handler main = (android.os.Handler) field(type, "main").get(service);
            main.removeCallbacks((Runnable) field(type, "clipboardUndoTick").get(service));
            if (item(load.invoke(history), target) == null)
                history.getClass().getMethod("add", String.class).invoke(history, target);
            setPinned.invoke(history, target, false);
            renderClipboard(panels);
        }
    }

    /** 操作行（读屏说明「剪贴板记录操作」）里的「删除」按钮；没有画出操作行时为 null。 */
    private static View actionRowDelete(ViewGroup cards) {
        View row = descendant(cards, view -> describedAs(view, "剪贴板记录操作"));
        if (!(row instanceof ViewGroup actions)) return null;
        return descendant(actions, view -> view instanceof Button button && "删除".contentEquals(button.getText()));
    }

    /** 历史里文字为 `text` 的那一条；没有时为 null。 */
    private static Object item(Object items, String text) throws Exception {
        for (Object item : (java.util.List<?>) items)
            if (text.equals(item.getClass().getMethod("text").invoke(item))) return item;
        return null;
    }

    /** 两条记录的文字、时间戳和固定状态都相同。 */
    private static boolean sameItem(Object expected, Object actual) throws Exception {
        if (expected == null || actual == null) return false;
        for (String getter : new String[] {"text", "timestamp", "pinned"}) {
            Method read = expected.getClass().getMethod(getter);
            if (!java.util.Objects.equals(read.invoke(expected), read.invoke(actual))) return false;
        }
        return true;
    }

    private static boolean containsText(Object items, String text) throws Exception {
        for (Object item : (java.util.List<?>) items)
            if (text.equals(item.getClass().getMethod("text").invoke(item))) return true;
        return false;
    }
    /** 无障碍说明等于 `text` 的视图；容器没有说明，`String.contentEquals(null)` 会抛空指针。 */
    private static boolean describedAs(View view, String text) {
        CharSequence description = view.getContentDescription();
        return description != null && text.contentEquals(description);
    }
    private static View descendant(ViewGroup root, java.util.function.Predicate<View> match) {
        for (int index = 0; index < root.getChildCount(); index++) {
            View child = root.getChildAt(index);
            if (match.test(child)) return child;
            if (child instanceof ViewGroup group) {
                View found = descendant(group, match);
                if (found != null) return found;
            }
        }
        return null;
    }
    private static void layout(View row, int width, int height) {
        row.measure(View.MeasureSpec.makeMeasureSpec(width, View.MeasureSpec.EXACTLY),
            View.MeasureSpec.makeMeasureSpec(height, View.MeasureSpec.EXACTLY));
        row.layout(0, 0, width, height);
    }
    private static boolean inside(View view, ViewGroup ancestor) {
        for (android.view.ViewParent parent = view.getParent(); parent != null; parent = parent.getParent())
            if (parent == ancestor) return true;
        return false;
    }
    private static Rect bounds(ViewGroup parent, View view) {
        Rect result = new Rect();
        view.getDrawingRect(result);
        parent.offsetDescendantRectToMyCoords(view, result);
        return result;
    }
    private static Field field(Class<?> type, String name) throws Exception {
        Field field = type.getDeclaredField(name); field.setAccessible(true); return field;
    }
    private static Method method(Class<?> type, String name, Class<?>... parameters) throws Exception {
        Method method = type.getDeclaredMethod(name, parameters); method.setAccessible(true); return method;
    }
    /** 异步读取后测试直接调用同步绘制：先按当前历史存储填入快照，再重画。 */
    private static void renderClipboard(Object panels) throws Exception {
        Object service = field(panels.getClass(), "s").get(panels);
        Object history = field(service.getClass(), "clipboardHistory").get(service);
        Object items = history == null ? null : history.getClass().getMethod("load").invoke(history);
        field(panels.getClass(), "clipboardHistorySnapshot").set(panels, items);
        field(panels.getClass(), "clipboardHistoryLoading").setBoolean(panels, false);
        method(panels.getClass(), "renderClipboardHistory").invoke(panels);
    }
    private static void check(boolean condition, String message) {
        if (!condition) throw new AssertionError(message);
    }
}
