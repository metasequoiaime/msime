package app.msime.android;

import app.msime.android.LayoutPolicy;


import app.msime.android.core.InputViewValuePolicy;
import android.graphics.Color;
import android.graphics.drawable.ColorDrawable;
import android.graphics.drawable.GradientDrawable;
import android.graphics.drawable.InsetDrawable;
import android.os.Bundle;
import android.util.TypedValue;
import android.view.Gravity;
import android.view.MotionEvent;
import android.view.View;
import android.widget.Button;
import android.widget.FrameLayout;
import android.widget.LinearLayout;
import android.widget.PopupMenu;
import android.widget.PopupWindow;
import android.widget.TextView;
import org.json.JSONArray;
import org.json.JSONException;
import org.json.JSONObject;

/** 26 键以外的键区：手写、九键、笔画、注音 9 键、日语九键（含 flick 与长按选项）、侧栏与九键拼音 / 注音读音选择；从 MSIMEInputService 原样搬出。 */
final class ImeLayoutRows {
    private final MSIMEInputService s;
    /** 拼音九键侧栏里的标点列；拼音列出现时让出位置。换了布局后它已不在侧栏里，按父视图判断。 */
    private View nineKeyPunctuation;
    /** 无键帽符号栏单独的底轨；用明确的上下 margin 对齐三行字母键帽。 */
    private View sidebarRailSurface;
    /** 拼音选择当前挂在哪里；读音行里的按钮要按读音行的行高单独排。 */
    private SpellingPlacement spellingPlacement = SpellingPlacement.SIDEBAR;
    private Button letterOptionsAnchor;
    private LinearLayout letterOptions;
    private final java.util.List<Button> letterOptionButtons = new java.util.ArrayList<>();
    private int letterOptionIndex = -1;
    private boolean letterOptionsEntered;

    ImeLayoutRows(MSIMEInputService s) {
        this.s = s;
    }

    /** 键盘服务自己的停笔防抖（MSIMEInputService.HANDWRITING_DEBOUNCE_MILLIS）；识别等待时间比它长时由这里补足差值。 */
    static final long SERVICE_HANDWRITING_DEBOUNCE_MILLIS = 550;
    /** 叠写自动上屏后，「已上屏」提示停留多久再回到书写提示。 */
    static final long HANDWRITING_COMMITTED_NOTICE_MILLIS = 1500;
    private HandwritingPreferences handwritingPreferences = HandwritingPreferences.defaults();
    private Runnable pendingInk;
    private Runnable handwritingNoticeReset;
    private long pinyinGeneration;
    private final java.util.concurrent.ExecutorService pinyinWorker =
        java.util.concurrent.Executors.newSingleThreadExecutor(runnable -> {
            Thread thread = new Thread(runnable, "msime-handwriting-pinyin");
            thread.setDaemon(true);
            return thread;
        });

    /** 服务销毁时调用：作废还没回来的手写拼音并停掉它的线程。 */
    void shutdown() {
        resetForInput();
        pinyinWorker.shutdownNow();
    }

    /** 输入目标或键盘视图结束时调用：不让旧输入框的停笔任务和提示写回新面板。 */
    void resetForInput() {
        cancelPendingInk();
        cancelHandwritingNotice();
        pinyinGeneration++;
    }

    /** 读本地设置里的手写细项；没写过的取默认值。 */
    HandwritingPreferences readHandwritingPreferences() {
        AndroidLocalSettings.Snapshot settings = s.localSettings;
        return HandwritingPreferences.of(settings.choice(AndroidLocalSettings.HANDWRITING_MODE),
            settings.integer(AndroidLocalSettings.HANDWRITING_DELAY_MS),
            settings.bool(AndroidLocalSettings.HANDWRITING_SHOW_PINYIN),
            settings.choice(AndroidLocalSettings.HANDWRITING_STROKE_COLOR),
            settings.integer(AndroidLocalSettings.HANDWRITING_STROKE_WIDTH));
    }

    /**
     * 手写键区：书写区（「在此手写，停笔后选字」）铺满键区宽度，竖屏有四行键高（{@link KeyboardGeometry#handwritingRows}）。⌫、「重写」和标点在底行（{@link KeyboardActionRow#designEntries}：123 | ， | 空格 | 。 | 中 | 重写 | ⌫ | ↵，逗号长按 ？、句号长按 ！），由底行构建负责。
     *
     * <p>按 `touch_handwriting` 生效：单字一字一识别；叠写停笔后识别并自动上屏首选、清空画布；行写整行一次识别并把光标前的上文交给识别器。识别等待时间比服务的防抖长时补足差值；识别后可在书写区下方显示首选的拼音；笔迹颜色与粗细跟偏好。
     */
    void rebuildHandwritingRows() {
        cancelPendingInk();
        handwritingPreferences = readHandwritingPreferences();
        s.handwritingStatus = ViewPolicy.centeredText(s, "在此手写，停笔后选字", 13);
        KeyboardTypographyPolicy.setKeyTextSize(s.handwritingStatus, 13);
        s.handwritingStatus.setContentDescription("手写状态");
        ViewPolicy.setNonInteractive(s.handwritingStatus);

        LinearLayout row = LayoutPolicy.row(s);

        FrameLayout area = new FrameLayout(s);
        // 卡片的布局监听用这次建出的画布，不读 s.handwritingCanvas：离开手写时 deactivateHandwriting 把字段清空，旧卡片仍可能再走一次布局，读字段会空指针（0.6.0 崩溃分组 950520c320652963）；重建手写后读字段又会把旧卡片的位置写进新画布。
        HandwritingCanvas canvas = new HandwritingCanvas(s);
        s.handwritingCanvas = canvas;
        s.handwritingCanvas.applySkin(s.handwritingSkin);
        s.handwritingCanvas.setInk(handwritingPreferences.inkColor(),
            s.pixels(handwritingPreferences.strokeWidth()));
        area.addView(s.handwritingCanvas, LayoutPolicy.frameMatchParentParams());

        FrameLayout cardFrame = new FrameLayout(s);
        ViewPolicy.setNonInteractive(cardFrame);
        FrameLayout.LayoutParams cardParams = LayoutPolicy.frameMatchParentParams();
        int inset = s.pixels(3);
        cardParams.setMargins(inset, inset, inset, inset);
        area.addView(cardFrame, cardParams);
        cardFrame.addOnLayoutChangeListener((view, left, top, right, bottom,
                oldLeft, oldTop, oldRight, oldBottom) -> canvas.setCardRect(
                    left, top, right, bottom));
        cardFrame.addView(s.handwritingStatus, LayoutPolicy.frameMatchWidthWrapParams(
            Gravity.CENTER));

        s.handwritingDownload = new Button(s);
        ViewPolicy.setAllCapsFalse(s.handwritingDownload);
        KeyboardTypographyPolicy.setKeyTextSize(s.handwritingDownload, KeyboardTypographyPolicy.DEFAULT_KEY_TEXT_SP);
        ViewPolicy.setSingleLine(s.handwritingDownload);
        bindFeedbackAction(s.handwritingDownload, s::downloadHandwritingModel);
        FrameLayout.LayoutParams downloadParams = LayoutPolicy.frameMatchWidthHeightPx(s.pixels(48));
        downloadParams.gravity = Gravity.CENTER;
        downloadParams.leftMargin = s.pixels(16);
        downloadParams.rightMargin = s.pixels(16);
        cardFrame.addView(s.handwritingDownload, downloadParams);
        // 书写区占满整行；卡片四周内缩的 3 dp 正好是默认键距的一半，左右边缘与上下各行的键对齐。
        row.addView(area, LayoutPolicy.weightedMatchParentParams(1f));
        // 竖屏比其他布局多一行键高，横屏保留三行（KeyboardGeometry.handwritingRows），与 iOS、HarmonyOS 同一条规则。
        s.imeStyler.adjustRowBlockHeight(row, KeyboardGeometry.handwritingRows(
            s.getResources().getConfiguration().orientation == android.content.res.Configuration.ORIENTATION_LANDSCAPE));
        s.keyRows.addView(row);

        s.handwritingRecognizer = new HandwritingResultTap(HandwritingRecognizerFactory.create(s),
            (revision, candidates) -> s.main.post(() -> onHandwritingRecognized(revision, candidates)));
        s.handwritingCanvas.setListener(new HandwritingCanvas.Listener() {
            @Override public void onStrokeBegan() {
                cancelPendingInk();
                cancelHandwritingNotice();
                s.invalidateHandwritingRecognition();
                s.showHandwritingStatus("书写中…");
            }

            @Override public void onInkChanged(long revision,
                    java.util.List<java.util.List<HandwritingInk.Point>> strokes) {
                handwritingInkChanged(revision, strokes);
            }
        });
        s.refreshHandwritingAvailability();
    }

    /** 停笔：行写时先把上文交给识别器；识别等待时间比服务的防抖长时先等差值，再交给服务的识别流程。 */
    private void handwritingInkChanged(long revision,
                                       java.util.List<java.util.List<HandwritingInk.Point>> strokes) {
        cancelPendingInk();
        if (s.handwritingRecognizer != null) {
            s.handwritingRecognizer.setPreContext(
                handwritingPreferences.mode() == HandwritingPreferences.Mode.LINE
                        ? HandwritingRecognizer.preContext(s.connection) : "");
        }
        long extra = handwritingPreferences.extraDelay(SERVICE_HANDWRITING_DEBOUNCE_MILLIS);
        if (extra == 0 || strokes.isEmpty()) {
            s.handwritingInkChanged(revision, strokes);
            return;
        }
        s.invalidateHandwritingRecognition();
        s.showHandwritingStatus("停笔后识别…");
        Runnable task = new Runnable() {
            @Override public void run() {
                if (pendingInk != this) return;
                pendingInk = null;
                if (s.handwritingCanvas == null || s.handwritingCanvas.revision() != revision) return;
                s.handwritingInkChanged(revision, strokes);
            }
        };
        pendingInk = task;
        s.main.postDelayed(task, extra);
    }

    void cancelPendingInk() {
        if (pendingInk != null) s.main.removeCallbacks(pendingInk);
        pendingInk = null;
    }

    private void cancelHandwritingNotice() {
        if (handwritingNoticeReset != null) s.main.removeCallbacks(handwritingNoticeReset);
        handwritingNoticeReset = null;
    }

    /** 识别结果到了（主线程，排在服务显示候选之后）：叠写自动上屏首选并清空画布；需要时显示首选的拼音。 */
    private void onHandwritingRecognized(long revision, java.util.List<String> values) {
        if (!s.handwritingActive() || s.handwritingCanvas == null
                || s.handwritingCanvas.revision() != revision) return;
        java.util.List<String> candidates = HandwritingRecognizer.sanitizeCandidates(values);
        if (candidates.isEmpty()) return;
        String first = candidates.get(0);
        if (handwritingPreferences.mode() == HandwritingPreferences.Mode.OVERLAP) {
            if (s.connection == null) return;
            long targetSession = s.session;
            s.command(2);
            if (targetSession != s.session || !s.handwritingActive()) return;
            if (!s.commitText(s.chineseOutput(first, s.view), TypingSource.HANDWRITING)) return;
            s.clearHandwriting();
            showHandwritingNotice("已上屏：" + first, first, s.handwritingCanvas.revision());
            return;
        }
        if (handwritingPreferences.showPinyin()) showHandwritingNotice(null, first, revision);
    }

    /**
     * 在书写区显示一条识别提示：叠写上屏后显示「已上屏：字」，过一会儿回到书写提示；打开了「识别后显示拼音」时在后面接上拼音（内置词库查出的规范读音）。
     *
     * @param prefix 先显示的文字；null 表示只显示「字 拼音」
     */
    private void showHandwritingNotice(String prefix, String text, long revision) {
        cancelHandwritingNotice();
        if (prefix != null) s.showHandwritingStatus(prefix);
        boolean committed = prefix != null;
        if (committed) {
            Runnable reset = new Runnable() {
                @Override public void run() {
                    if (handwritingNoticeReset != this) return;
                    handwritingNoticeReset = null;
                    if (s.handwritingCanvas != null && !s.handwritingCanvas.hasInk())
                        s.showHandwritingStatus("在此手写，停笔后选字");
                }
            };
            handwritingNoticeReset = reset;
            s.main.postDelayed(reset, HANDWRITING_COMMITTED_NOTICE_MILLIS);
        }
        if (!handwritingPreferences.showPinyin()) return;
        String resources = s.emojiResources;
        if (resources == null || resources.isEmpty()) return;
        long generation = ++pinyinGeneration;
        try {
            pinyinWorker.execute(() -> {
                String pinyin = pinyinOf(text, resources);
                if (pinyin.isEmpty()) return;
                s.main.post(() -> {
                    if (generation != pinyinGeneration || s.handwritingCanvas == null
                            || s.handwritingCanvas.revision() != revision) return;
                    if (committed && handwritingNoticeReset == null) return;
                    s.showHandwritingStatus((committed ? prefix : text) + "  " + pinyin);
                });
            });
        } catch (java.util.concurrent.RejectedExecutionException ignored) {
            // 键盘正在退出，不再显示拼音。
        }
    }

    /** 内置词库里这个词的规范读音（多个音节以空格分开）；查不到时为空串。在工作线程调用。 */
    static String pinyinOf(String text, String resources) {
        try {
            JSONObject root = new JSONObject(NativeClient.dictionaryHansEntries(text, resources));
            JSONObject value = JsonPolicy.objectValue(root);
            JSONArray entries = value == null ? null : value.optJSONArray("entries");
            JSONObject entry = entries == null || entries.length() == 0 ? null : entries.optJSONObject(0);
            return entry == null ? ""
                : TextPolicy.trimmed(JsonPolicy.strictStringOrEmpty(entry.opt("key"))
                    .replace('\'', ' '));
        } catch (JSONException | RuntimeException | LinkageError error) {
            return "";
        }
    }

    void addNineKey(LinearLayout parent, Button key) {
        boolean horizontal = parent.getOrientation() == LinearLayout.HORIZONTAL;
        parent.addView(key, LayoutPolicy.weightedCrossAxisFillParams(horizontal, 1));
    }

    /** 无键帽符号栏保留底轨；独立键帽下不再叠加整列背景。 */
    void applySidebarRail() {
        if (s.nineKeySidebar == null) return;
        if (builtSidebarCapped) {
            ViewPolicy.setPaddingIfChanged(s.nineKeySidebar, 0, 0, 0, 0);
            if (sidebarRailSurface != null) ViewPolicy.clearBackground(sidebarRailSurface);
            else ViewPolicy.clearBackground(s.nineKeySidebar);
            return;
        }
        GradientDrawable rail = DrawablePolicy.rounded(
            Color.parseColor(s.skin.sidebarBackground()), s.pixels(s.skin.cornerRadius()));
        int rowInset = s.halfSpacingPixels(s.touchRowSpacingTenths);
        // 左右按键距内缩，底轨边缘与它下面的 符 和网格键的键帽对齐。整个侧栏按这个间距内缩，而不只是底色那一层：可滚动的符号列和挂进来的拼音列一起缩进去，看到的底轨、点得到的范围和读屏报的范围是同一块。只缩底色时，符号列仍铺满整列，比底轨和下面的 符 各宽出半个键距（Pixel 3 XL 上左右各 11 px）。
        int columnInset = s.halfSpacingPixels(s.touchKeySpacingTenths);
        ViewPolicy.setPaddingIfChanged(s.nineKeySidebar, columnInset, rowInset, columnInset, rowInset);
        if (sidebarRailSurface == null) {
            // 兼容旧的侧栏实例；新实例走下面的独立底轨视图。背景不受内边距影响，仍按同样的间距内缩着画。
            ViewPolicy.setBackground(s.nineKeySidebar, rowInset == 0 && columnInset == 0
                ? rail : new InsetDrawable(rail, columnInset, rowInset, columnInset, rowInset));
            return;
        }
        // 底轨视图填满内缩后的侧栏，不再另加外边距。
        ViewPolicy.setBackground(sidebarRailSurface, rail);
        if (sidebarRailSurface.getLayoutParams() instanceof FrameLayout.LayoutParams params) {
            params.setMargins(0, 0, 0, 0);
            sidebarRailSurface.setLayoutParams(params);
        }
    }

    /** 当前键行建出来时用的左侧符号和它属于哪个键面；设置改了以后 {@link #sidebarStale} 据此判断要不要重建。 */
    private java.util.List<String> builtSidebarSymbols;
    private boolean builtSidebarDigits;
    /** 数字九宫格建出来时的标点写法；字母键面为 null。 */
    private NumberPadPunctuation.Style builtPadPunctuation;
    private boolean builtSidebarCapped;
    /** 符号栏是按右侧大回车外框建的：字母键面的出厂表末尾多一个 ！（{@link NineKeySidebarPolicy#letterSymbols(java.util.List, boolean)}）。 */
    private boolean builtSidebarTallReturn;

    /** 共享偏好里的左侧符号（空表时是出厂的那张表）：字母键面一张，九宫格数字键盘另一张（`touch_nine_key_sidebar_symbols`、`touch_nine_key_digit_sidebar_symbols`，键盘每次读偏好时更新）。 */
    java.util.List<String> sidebarSymbols(boolean digits) {
        return sidebarSymbols(digits, false);
    }

    /** 同上；{@code tallReturn} 为真（右侧大回车外框）时字母键面的出厂表末尾多一个 ！，自定义的表原样使用。数字九宫格的表按当前语言换写法（{@link NumberPadPunctuation}）：英文和写半角标点的方案里是半角，日文里逗号是「、」；半角写法下出厂表末尾再接 `; ' " $` 这些半角符号，自定义的表不接。 */
    java.util.List<String> sidebarSymbols(boolean digits, boolean tallReturn) {
        java.util.List<String> symbols = NineKeySidebarPolicy.sidebarSymbols(digits, s.nineKeySidebarSymbols, s.nineKeyDigitSidebarSymbols,
            tallReturn);
        return digits ? NumberPadPunctuation.symbols(symbols, s.numberPadPunctuation(),
            NineKeySidebarPolicy.custom(s.nineKeyDigitSidebarSymbols, NineKeySidebarPolicy.DEFAULT_DIGIT_SYMBOLS)) : symbols;
    }

    /** 九键、14 键或笔画的符号栏与设置不一致时，下一次渲染重建键行；数字九宫格上切了中/英、换了方案或开关了中文标点，左列和右列 ！ 的写法变了，同样重建。 */
    boolean sidebarStale() {
        return s.nineKeySidebar != null && builtSidebarSymbols != null
            && (!builtSidebarSymbols.equals(sidebarSymbols(builtSidebarDigits, builtSidebarTallReturn))
                || builtSidebarDigits && builtPadPunctuation != s.numberPadPunctuation());
    }

    /**
     * 九键与笔画键盘左侧的符号栏：数字键面默认一屏四项，笔画三项，其他键面最多五项，更多的上下滚动；点按原样上屏（全角模式下转全角），完整符号对的光标停在中间。{@code capped} 为假时整栏是一条按皮肤侧栏色画的底轨，符号不画键帽（字母层与 iOS 的 `drawBareInSidebar` 相同，数字层的运算符同样如此）；为真时每个符号一个键帽，目前没有键面这样画。
     *
     * <p>{@code tallReturn} 为真时按右侧大回车外框取符号（{@link #sidebarSymbols(boolean, boolean)}）。{@code zeroShortcut} 为真时，接到默认字母表末尾的 ！（{@link NineKeySidebarPolicy#appendedExclamationIndex}）带上拼音九键右列 ！ 原来的手势：右上角印 0，上滑滑出 0，长按选上标 ⁰ 或下标 ₀，否则大回车外框的字母层就没有直接输入 0 的地方了。笔画右列的 ！ 本来没有这个手势（笔画网格里有 0 键），笔画不带。
     */
    private FrameLayout symbolSidebar(boolean digits, boolean capped, boolean tallReturn, boolean zeroShortcut) {
        return symbolSidebar(digits, capped,
            digits ? NineKeySidebarPolicy.DIGIT_VISIBLE_ROWS : NineKeySidebarPolicy.VISIBLE_ROWS, tallReturn, zeroShortcut);
    }

    private FrameLayout symbolSidebar(boolean digits, boolean capped, int visibleRows) {
        return symbolSidebar(digits, capped, visibleRows, false, false);
    }

    private FrameLayout symbolSidebar(boolean digits, boolean capped, int visibleRows, boolean tallReturn,
            boolean zeroShortcut) {
        java.util.List<String> symbols = sidebarSymbols(digits, tallReturn);
        // 数字九宫格左列的出厂项（含半角写法接上的符号）和数字键同一条上屏路径；用户自定义的表项按字面上屏，与 iOS 相同。
        boolean factoryDigits = digits
            && !NineKeySidebarPolicy.custom(s.nineKeyDigitSidebarSymbols, NineKeySidebarPolicy.DEFAULT_DIGIT_SYMBOLS);
        int zeroIndex = zeroShortcut ? NineKeySidebarPolicy.appendedExclamationIndex(digits,
            s.nineKeySidebarSymbols, tallReturn) : -1;
        NineKeySymbolRail rail = new NineKeySymbolRail(s, visibleRows);
        // 整栏一个键组：字号全栏一个，每个符号按自己的墨迹居中，「，」「。」「、」放大画（KeyFaceTemplates.SIDE_SYMBOLS）。
        s.imeKeyFaces.beginSideSymbols(symbols, zeroIndex >= 0 ? symbols.get(zeroIndex) : null);
        rail.setContentDescription("符号栏，可上下滑动");
        for (int index = 0; index < symbols.size(); index++) {
            String symbol = symbols.get(index);
            Button key;
            if (index == zeroIndex) {
                // 与标准外框右列的 ！ 同一种键：bindSuperscriptShortcut 接管长按，这一格不再长按修改符号栏。
                NineKeyDigitButton exclamation = s.keyId(s.nineKeyGridKey(symbol, "符号 " + symbol,
                    () -> commitNineKeyLiteral(symbol)), "SoftPunctuation");
                exclamation.setDigitText(SuperscriptShortcutPolicy.ZERO);
                s.imeLetterRows.bindNineKeySuperscriptShortcut(exclamation, symbol);
                key = exclamation;
            } else {
                // 长按提示接在 keyboardKey 的描述后面，保留所有键共用的「按键 」前缀：读屏靠它念出这是一个键，设备验收也按它找键。
                key = s.keyId(s.keyboardKey(symbol, "符号 " + symbol + "；长按快速修改符号栏",
                    factoryDigits ? () -> commitNumberPadText(symbol) : () -> commitNineKeyLiteral(symbol)), "SoftPunctuation");
                // 长按打开「按键布局」并直接进入这一张表的编辑页（#10223），参数是这张表的共享偏好名。
                key.setOnLongClickListener(ignored -> {
                    Bundle args = new Bundle();
                    args.putString(NineKeySidebarPolicy.EDIT_ARGUMENT, digits
                        ? NineKeySidebarPolicy.DIGIT_PREFERENCE
                        : NineKeySidebarPolicy.LETTER_PREFERENCE);
                    s.openHostPage("KEY_LAYOUT_STYLES", args);
                    return true;
                });
            }
            s.imeKeyFaces.attach(key, index == zeroIndex ? KeyFaceRole.SIDE_CORNER : KeyFaceRole.SIDE_SYMBOLS);
            // 独立键帽与无键帽底轨按布局区分，避免按钮和整列背景叠加。
            if (key instanceof KeyboardPressButton press)
                press.setKeyboardRole(capped ? KeyboardKeyRole.KEY : KeyboardKeyRole.PLAIN);
            rail.addSymbol(key);
        }
        FrameLayout sidebar = new FrameLayout(s);
        s.nineKeySidebar = sidebar;
        sidebarRailSurface = new View(s);
        sidebar.addView(sidebarRailSurface, LayoutPolicy.frameMatchParentParams());
        builtSidebarSymbols = symbols;
        builtSidebarDigits = digits;
        builtPadPunctuation = digits ? s.numberPadPunctuation() : null;
        builtSidebarCapped = capped;
        builtSidebarTallReturn = tallReturn;
        applySidebarRail();
        sidebar.addView(rail, LayoutPolicy.frameMatchParentParams());
        // 拼音九键的拼音列挂进同一个侧栏时盖住整条符号栏，renderNineKeySpellings 据此让出符号栏；笔画键盘不挂拼音列，父容器对不上，不受影响。
        nineKeyPunctuation = rail;
        return sidebar;
    }

    /** 九宫格建出来时是否画着九键双拼、按的是哪些键面；没画九键双拼时为 null。拼音九键和九键双拼是同一个触屏布局，布局编号不变时要靠它判断键面过期（{@link #shuangpinStale}）。 */
    private java.util.List<NineKeyShuangpinKeypad.Face> builtShuangpinFaces;
    /** 当前键行是 {@link #rebuildNineKeyRows} 建的。 */
    private boolean builtNineKeyGrid;

    /** 按实际绘制的网格选择高度分摊，包含其他键面借用的数字页。 */
    boolean nineKeyGridDrawn() { return builtNineKeyGrid; }

    /** 当前键行是九键外框（{@link #rebuildNineKeyRows} 或 {@link #rebuildStrokeRows} 建的），以及建的时候是否画了右侧大回车、带没带地球键。 */
    private boolean builtNineFrame;
    private boolean builtTallReturn;
    private boolean builtTallReturnGlobe;
    /** 右侧大回车外框建的时候九宫格下方那一行的中/英是否排在空格左边（`touch_language_key_side`）。 */
    private boolean builtTallReturnLanguageLeft;
    /** 建九键数字层（不是右侧大回车）时右列最下面一格放的是不是空格（{@link TouchKeyStyle.NumberPadSpace#inRightColumn}）；没建数字层时为 null。 */
    private Boolean builtSpaceInColumn;

    /** 键行换成别的布局时调用。 */
    void forgetNineKeyGrid() {
        builtNineKeyGrid = false;
        builtShuangpinFaces = null;
        builtNineFrame = false;
        builtTallReturn = false;
        builtSpaceInColumn = null;
    }

    /** 当前键面该画右侧大回车外框（{@link KeyboardActionRow#drawsTallReturn}）：拼音九键、笔画和它们的数字九宫格，选了右侧大回车且不是密码框、数字框。26 键等借用的数字九宫格按借出键面的样式算，永远不画。 */
    boolean tallReturnDrawn() {
        int layout = s.displayedTouchLayout(s.view);
        return KeyboardActionRow.drawsTallReturn(layout, s.bottomRowStyle(layout));
    }

    /** 九键外框建出来时的右侧大回车与现在该画的不一致（换了样式、进出密码框），或者大回车外框九宫格下方那一行的地球键、中/英在空格哪一边变了：下一次渲染重建键行。 */
    boolean tallReturnStale() {
        if (!builtNineFrame) return false;
        boolean tall = tallReturnDrawn();
        return tall != builtTallReturn
            || tall && (builtTallReturnGlobe != s.offersGlobeKey() || builtTallReturnLanguageLeft != s.languageKeyLeft);
    }

    /** 九键数字层建出来时右列最下面一格（空格还是 ！）与现在的数字键盘空格位置不一致（设置页换了 `touch_number_pad_space`）：下一次渲染重建键行。 */
    boolean numberPadSpaceStale() {
        return builtSpaceInColumn != null && builtSpaceInColumn != s.numberPadSpace.inRightColumn();
    }

    /** 笔画外框左右两列与中间笔画网格的宽度份额。 */
    private static final float STROKE_SIDE_WEIGHT = StrokeKeyboardLayout.SIDE_COLUMN_WEIGHT;
    private static final float STROKE_GRID_WEIGHT = StrokeKeyboardLayout.GRID_WEIGHT;

    /**
     * 右侧大回车外框底行的一格：一个带底行高度角色的容器（{@link KeyboardHeightRole#bottomRow}），与标准外框下方的功能行同高。外框整块按「三行加底行」定高，上面的部分按权重分到剩下的高度，所以符号栏、九宫格和右列上两格与标准外框里的三行一样高。
     */
    private LinearLayout tallReturnBottomCell(boolean horizontal) {
        LinearLayout cell = horizontal ? LayoutPolicy.keyRow(s) : LayoutPolicy.column(s);
        cell.setTag(KeyboardHeightRole.bottomRow());
        return cell;
    }

    /** 底行一格的布局参数：整列宽、先按一行键高给高度，{@link ImeStyler#applyKeyboardGeometry} 再按高度角色改成实际高度。 */
    private LinearLayout.LayoutParams tallReturnBottomParams(float weight) {
        LinearLayout.LayoutParams params = LayoutPolicy.matchWidthHeightPx(s.pixels(KeyboardGeometry.KEY_ROW_HEIGHT_DP));
        params.weight = weight;
        return params;
    }

    /**
     * 数字层的左列：运算符底轨占网格前两行（一整条底色，可上下滚动），#+= 是一个键、占第三行，与网格和右列逐行对齐。此前 #+= 固定 40 dp、运算符各画一个小键帽，栏高被它挤成两行多一点，四五个小键帽与网格的行对不上，最下面一个还被渐隐截掉一半。
     */
    private void addNumberPadSidebar(LinearLayout left, FrameLayout sidebar, Button more) {
        left.addView(sidebar, LayoutPolicy.weightedWidthParams(2));
        // #+= 先放进一个没有外边距的行，与网格的每一行同样结构：直接按权重分时 LinearLayout 先扣掉键的上下外边距，底轨会比网格前两行矮、#+= 偏高。
        LinearLayout row = LayoutPolicy.row(s);
        addNineKey(row, more);
        left.addView(row, LayoutPolicy.weightedWidthParams(1));
    }

    /**
     * 右侧大回车外框的左列：符号栏占三行（数字层是运算符底轨占前两行、#+= 占第三行，{@link #addNumberPadSidebar}），底行那一格是与左列同宽的 符。
     */
    private LinearLayout tallReturnLeftColumn(FrameLayout sidebar, Button more) {
        LinearLayout left = LayoutPolicy.column(s);
        if (more != null) addNumberPadSidebar(left, sidebar, more);
        else left.addView(sidebar, LayoutPolicy.weightedWidthParams(1));
        LinearLayout cell = tallReturnBottomCell(true);
        s.imeBottomRow.placeKey(cell, KeyboardActionRow.DesignSlot.SYMBOL_PANEL, s.symbolPanelButton,
            LayoutPolicy.weightedMatchParentParams(1));
        left.addView(cell, tallReturnBottomParams(0));
        return left;
    }

    /**
     * 右侧大回车外框的中列：九宫格（或笔画网格）占三行，正下方是与它同宽的 123 |（地球）| 空格 | 中/英（{@link KeyboardActionRow#tallReturnEntries}；中/英放在空格左边时是 123 |（地球）| 中/英 | 空格）。数字层是切换键 |（地球）| 0 | 空格 | 中/英（左边时 切换键 |（地球）| 中/英 | 0 | 空格），空格就是常驻的空格键，长按语音和拖动光标的手势跟着它走。
     */
    private LinearLayout tallReturnMiddleColumn(LinearLayout grid, float gridShare, boolean digits) {
        LinearLayout middle = LayoutPolicy.column(s);
        middle.addView(grid, LayoutPolicy.weightedWidthParams(1));
        LinearLayout cell = tallReturnBottomCell(true);
        boolean globe = s.offersGlobeKey();
        builtTallReturnGlobe = globe;
        boolean languageLeft = s.languageKeyLeft;
        builtTallReturnLanguageLeft = languageLeft;
        java.util.List<KeyboardActionRow.DesignEntry> entries = KeyboardActionRow.tallReturnEntries(gridShare, globe,
            s.localSettings.bool(AndroidLocalSettings.SWAP_LANGUAGE_NUMBER_KEYS), digits, languageLeft);
        // 九键双拼字母层的 0 跟在空格后面，从空格里让出宽度：中列要与九宫格等宽。
        if (!digits && s.nineKeyShuangpinDrawn()) entries = KeyboardActionRow.withShuangpinZero(entries, true);
        for (KeyboardActionRow.DesignEntry entry : entries) {
            Button key = s.imeBottomRow.actionRowKey(entry.slot());
            if (key == null) continue;
            s.imeBottomRow.placeKey(cell, entry.slot(), key, LayoutPolicy.weightedMatchParentParams(entry.weight()));
        }
        middle.addView(cell, tallReturnBottomParams(0));
        return middle;
    }

    /**
     * 右侧大回车外框右列最下面的回车：一格底行高度的容器再按权重分到与上面每格同样的一份，回车铺满它，于是从第三行的顶边一直画到底行的底边，中间没有缝。中/英不在它左边，不让出点击区。
     *
     * <p>右列上面已经放好的键（⌫、重输或数字层的小数点）带着键距外边距；它们和回车格直接按权重分高度时，LinearLayout 先把外边距从剩余高度里扣掉，这几个键就比九宫格的行矮、和网格错开。所以先把它们挪进一个没有外边距的格子，这个格子按它们的权重和与回车格分高度，里面再按各自的权重分，和九宫格的行一样高。
     */
    private void addTallReturnKey(LinearLayout actions) {
        LinearLayout upper = LayoutPolicy.column(s);
        float weight = 0;
        while (actions.getChildCount() > 0) {
            android.view.View key = actions.getChildAt(0);
            LinearLayout.LayoutParams params = (LinearLayout.LayoutParams) key.getLayoutParams();
            weight += params.weight;
            actions.removeViewAt(0);
            upper.addView(key, params);
        }
        actions.addView(upper, LayoutPolicy.weightedWidthParams(weight));
        // 回车格跨右列的两行，不能挂单行 bottomRow 角色。
        LinearLayout cell = LayoutPolicy.column(s);
        s.imeBottomRow.placeKey(cell, KeyboardActionRow.DesignSlot.RETURN, s.enterButton,
            LayoutPolicy.weightedCrossAxisFillParams(false, 1));
        // 跨两行的回车另一组：↵ 和同一列的 ⌫ 一样大，字以这一列的功能键为上限（KeyFaceTemplates.TALL_RETURN）。
        s.imeKeyFaces.attachTallReturn(s.enterButton);
        actions.addView(cell, LayoutPolicy.weightedWidthParams(weight));
    }

    /**
     * 外框接管了底行的键，功能行当场按空排布重排（隐藏自己），和 123 / #+= 设计层一样不等下一次渲染：偏好重读时换了键面（{@link MSIMEInputService} 的 applyPreferencesSnapshot）只重建键行、不一定接着渲染，功能行就会留着上一个键面剩下的键（例如 26 键的逗号）。
     */
    private void hideActionRowForTallReturn() {
        s.actionRowSignature = "";
        s.imeBottomRow.updateActionRow();
    }

    /** 九宫格的键面过期了：拼音九键和九键双拼之间换了（布局编号相同，`apply` 不会重建），或者九键双拼换了表。 */
    boolean shuangpinStale() {
        if (!builtNineKeyGrid) return false;
        boolean drawn = s.keyboardLayer == KeyboardLayout.Layer.LETTERS && s.nineKeyShuangpinDrawn();
        if (drawn != (builtShuangpinFaces != null)) return true;
        return drawn && !s.nineKeyShuangpinFaces().equals(builtShuangpinFaces);
    }

    private final RandomDigitOrderPolicy randomDigits = new RandomDigitOrderPolicy();
    private final Button[] numberDigitKeys = new Button[10];
    /** 数字键面最近一次按哪种资格画的，{@link #syncNumberDigitFaces} 靠它发现资格变了。 */
    private boolean numberDigitFacesEligible;

    boolean randomDigitsEntryVisible() {
        return s.toolbarItemVisible(s.localSettings.bool(AndroidLocalSettings.TOOLBAR_RANDOM_DIGITS),
                ToolbarOrderPolicy.Item.RANDOM_DIGITS)
            && !s.toolbarHidden
            && !s.dedicatedEnglish
            && InputSchemeTraits.isChinese(InputViewValuePolicy.scheme(s.view, -1))
            && "none".equals(InputViewValuePolicy.textOr(s.view, "local_mode", "none"));
    }

    /** 随入口占工具栏一行的依据：只看设置和当前中文方案，不看此刻的中/英和临时模式，切换时键盘高度不跳。 */
    boolean randomDigitsKeepsToolbarRow() {
        return s.toolbarItemVisible(s.localSettings.bool(AndroidLocalSettings.TOOLBAR_RANDOM_DIGITS),
                ToolbarOrderPolicy.Item.RANDOM_DIGITS)
            && InputSchemeTraits.isChinese(InputViewValuePolicy.scheme(s.view, -1));
    }

    boolean randomDigitsEnabled() { return randomDigits.enabled(); }

    void toggleRandomDigits() {
        randomDigits.setEnabled(!randomDigits.enabled());
        refreshNumberDigits();
        s.render();
    }

    void disableRandomDigits() {
        if (!randomDigits.enabled()) return;
        randomDigits.setEnabled(false);
        refreshNumberDigits();
    }

    private boolean randomDigitsEligible() {
        return randomDigitsEntryVisible() && s.imeLetterRows.numberPadDrawn();
    }

    void bindNumberDigit(Button key, int slot) {
        numberDigitKeys[slot] = key;
        s.bindCountedAction(key, () -> {
            String digit = Integer.toString(randomDigits.digit(slot, randomDigitsEligible()));
            // 与标准顺序同一条上屏路径：本地模式、越南语和藏文里由会话收下数字，其余按字面上屏。
            commitNumberPadText(digit);
            randomDigits.afterDigit(randomDigitsEligible());
            refreshNumberDigits();
        });
        refreshNumberDigits();
    }

    /**
     * 数字页没有重建、随机资格却变了（在数字页上进出临时模式、切中/英或藏起工具栏）：键面还停在上一种排列，点下去上屏的却是另一个数字，所以每次渲染按当前资格对一次。不在数字页或随机没开时什么也不做。
     */
    void syncNumberDigitFaces() {
        if (!randomDigits.enabled() || !s.imeLetterRows.numberPadDrawn()) return;
        if (randomDigitsEligible() != numberDigitFacesEligible) refreshNumberDigits();
    }

    private void refreshNumberDigits() {
        if (!s.imeLetterRows.numberPadDrawn()) return;
        boolean eligible = randomDigitsEligible();
        numberDigitFacesEligible = eligible;
        boolean nineKey = s.displayedTouchLayout(s.view) == MSIMEInputService.QUANPIN_NINE_KEY_LAYOUT;
        for (int slot = 0; slot < numberDigitKeys.length; slot++) {
            Button key = numberDigitKeys[slot];
            if (key == null) continue;
            int digit = randomDigits.digit(slot, eligible);
            String face = Integer.toString(digit);
            if (!face.contentEquals(key.getText())) key.setText(face);
            String description = "按键 数字 " + digit;
            if (!description.contentEquals(key.getContentDescription())) key.setContentDescription(description);
            s.keyId(key, nineKey ? KeyPressIds.forNineKeyDigit(digit)
                : KeyPressIds.forCharacter((char) ('0' + digit)));
        }
    }

    void rebuildNineKeyRows() {
        dismissNineKeyHoldOptions();
        // 右侧大回车：外框连同底行是一整块（像注音九键一样没有单独的功能行），回车从右列第三行跨到底行。
        boolean tallReturn = tallReturnDrawn();
        builtNineFrame = true;
        builtTallReturn = tallReturn;
        builtSpaceInColumn = null;
        LinearLayout container = LayoutPolicy.keyRow(s);
        if (tallReturn) s.imeStyler.adjustBottomRowBlockHeight(container);
        else container.setTag(KeyboardHeightRole.nineKeyGrid());
        s.keyRows.addView(container, LayoutPolicy.matchWidthHeightPx(
            s.pixels(KeyboardGeometry.KEY_ROW_HEIGHT_DP * (tallReturn ? KeyboardHeightPolicy.KEYBOARD_ROW_COUNT : 3))));

        boolean digits = s.keyboardLayer == KeyboardLayout.Layer.SYMBOLS;
        // 数字九宫格也沿用分离式键盘的左右布局：左侧保留常用符号栏，数字网格和功能列放到右侧，中间空隙与 26 键共用同一项设置。
        boolean splitDigits = digits && s.splitKeyboardDrawn();
        java.util.Arrays.fill(numberDigitKeys, null);
        boolean borrowed = s.displayedTouchLayout(s.view) != MSIMEInputService.QUANPIN_NINE_KEY_LAYOUT;
        // 右侧大回车外框的列宽按画着的键面取：笔画的数字层借的是这块九宫格，沿用笔画外框的份额，和它的字母层是同一个外框，切层时 符、切换键和回车不横移。
        int frameLayout = s.displayedTouchLayout(s.view);
        float tallSide = KeyboardActionRow.tallReturnSideWeight(frameLayout);
        float tallGrid = KeyboardActionRow.tallReturnGridWeight(frameLayout);
        SplitKeyboardPolicy.NumberPadSplit splitFrame = splitDigits
            ? splitNumberPad(tallReturn ? tallSide : NineKeyLayout.SIDE_COLUMN_WEIGHT,
                tallReturn ? tallGrid : NineKeyLayout.GRID_WEIGHT)
            : null;
        // 左列是一整条底轨、符号不画键帽（字母层与 iOS 相同）；数字层的运算符底轨占前两行，#+= 占第三行。左列符号可滚动和自定义；数字层右列是删除、小数点和最下面一格：空格在右列时（Android 原来的排法）是带语音手势的空格、0 移到底行中间，空格在底行时是 ！（借用数字页同样如此，见 `touch_number_pad_space`）。
        FrameLayout sidebar = symbolSidebar(digits, false, tallReturn, true);
        attachSpellings(sidebar, SpellingPlacement.SIDEBAR);
        if (tallReturn) {
            Button more = null;
            if (digits) {
                more = s.keyId(s.keyboardKey("#+=", "切换到更多符号", s.imeLetterRows::showMoreSymbols), "SoftLayer");
                s.imeKeyFaces.attachFunction(more);
            }
            if (splitFrame != null) {
                container.addView(tallReturnLeftColumn(sidebar, more),
                    LayoutPolicy.weightedMatchParentParams(splitFrame.leftWeight()));
                container.addView(splitNumberPadGap(), LayoutPolicy.weightedMatchParentParams(splitFrame.gapWeight()));
            } else {
                container.addView(tallReturnLeftColumn(sidebar, more), LayoutPolicy.weightedMatchParentParams(tallSide));
            }
        } else if (digits) {
            LinearLayout left = LayoutPolicy.column(s);
            Button more = s.keyId(s.keyboardKey("#+=", "切换到更多符号", s.imeLetterRows::showMoreSymbols), "SoftLayer");
            s.imeKeyFaces.attachFunction(more);
            addNumberPadSidebar(left, sidebar, more);
            container.addView(left, LayoutPolicy.weightedMatchParentParams(
                splitFrame != null ? splitFrame.leftWeight() : NineKeyLayout.SIDE_COLUMN_WEIGHT));
            if (splitFrame != null) container.addView(splitNumberPadGap(),
                LayoutPolicy.weightedMatchParentParams(splitFrame.gapWeight()));
        } else container.addView(sidebar, LayoutPolicy.weightedMatchParentParams(NineKeyLayout.SIDE_COLUMN_WEIGHT));

        LinearLayout grid = LayoutPolicy.column(s);
        boolean composing = s.hasEngineComposition();
        // 九键双拼：字母键面换成表里的声母和韵母，见 addShuangpinGrid；数字键面与拼音九键相同。
        boolean shuangpin = !digits && s.nineKeyShuangpinDrawn();
        builtNineKeyGrid = true;
        builtShuangpinFaces = shuangpin ? s.nineKeyShuangpinFaces() : null;
        if (shuangpin) addShuangpinGrid(grid);
        for (java.util.List<NineKeyLayout.Key> keys : shuangpin ? java.util.List.<java.util.List<NineKeyLayout.Key>>of() : NineKeyLayout.rows()) {
            LinearLayout row = LayoutPolicy.keyRow(s);
            for (NineKeyLayout.Key key : keys) {
                String description = NineKeyLayout.description(key, digits, composing, s.nineKeyCompositionAction);
                // 数字层按字面上屏，不把数字交给拼音组码或选词。
                NineKeyDigitButton keyButton = s.nineKeyGridKey(
                    NineKeyLayout.face(key, digits, composing, s.nineKeyCompositionAction), description,
                    digits ? () -> commitNumberPadText(NineKeyLayout.digitInput(key))
                        : NineKeyLayout.offersPunctuation(key, false) ? () -> symbolKey(key)
                        : () -> s.character(key.input()));
                KeyboardTypographyPolicy.setFittedKeyTextSize(keyButton, 14,
                    digits ? 22 : KeyboardTypographyPolicy.NINE_KEY_LABEL_TEXT_SP);
                if (NineKeyLayout.offersPunctuation(key, digits)) s.nineKeySymbolKey = keyButton;
                // 常规键面借用网格时仍记普通数字键，避免统计页凭空多出拼音九键。
                s.keyId(keyButton, borrowed ? KeyPressIds.forCharacter(NineKeyLayout.digitInput(key).charAt(0))
                    : KeyPressIds.forNineKeyDigit(key.digit()));
                // 九格都印长按可输入的数字；1 短按是常用标点（放进候选条）或分词，不把 1 送进拼音引擎。
                keyButton.setDigitText(digits ? "" : NineKeyLayout.digitInput(key));
                if (!digits) {
                    keyButton.setContentDescription("按键 " + description + "；长按输入 " + key.digit()
                        + (NineKeyLayout.offersPunctuation(key, false) ? "" : " 或字母"));
                    keyButton.setOnLongClickListener(ignored -> {
                        // 长按只算这格的一次按键，随后选择菜单不重复统计。
                        s.countKey(keyButton);
                        showNineKeyHoldOptions(keyButton, NineKeyLayout.digitInput(key),
                            NineKeyLayout.offersPunctuation(key, false) ? ""
                                : key.label().toLowerCase(java.util.Locale.ROOT), true);
                        return true;
                    });
                }
                if (digits) bindNumberDigit(keyButton, key.digit() - 1);
                else bindNineKeyFlick(keyButton, key);
                if (digits) s.imeKeyFaces.attach(keyButton, KeyFaceRole.NINE_DIGITS);
                else s.imeKeyFaces.attach(keyButton, KeyFaceRole.NINE_LETTERS);
                addNineKey(row, keyButton);
            }
            grid.addView(row, LayoutPolicy.weightedWidthParams(1));
        }
        if (tallReturn) {
            LinearLayout middle = tallReturnMiddleColumn(grid, KeyboardActionRow.tallReturnGridShare(frameLayout), digits);
            if (splitFrame != null) container.addView(middle, LayoutPolicy.weightedMatchParentParams(splitFrame.gridWeight()));
            else container.addView(middle, LayoutPolicy.weightedMatchParentParams(KeyboardActionRow.tallReturnGridWeight(frameLayout)));
        } else if (splitFrame != null) {
            container.addView(grid, LayoutPolicy.weightedMatchParentParams(splitFrame.gridWeight()));
        } else container.addView(grid, LayoutPolicy.weightedMatchParentParams(NineKeyLayout.GRID_WEIGHT));

        LinearLayout actions = LayoutPolicy.column(s);
        Runnable deleteAction = borrowed ? s::deleteFromHandwriting : () -> {
            if (s.connection != null && !s.command(0)) s.deleteCodePointBeforeCursor();
        };
        Button delete = s.keyId(s.backspaceKey(deleteAction), "Backspace");
        s.imeLetterRows.bindBackspaceRepeat(delete, deleteAction);
        if (delete instanceof KeyboardPressButton press) press.setKeyboardRole(KeyboardKeyRole.ACCENT);
        addNineKey(actions, delete);
        s.imeKeyFaces.attachFunction(delete);
        if (tallReturn) {
            // 右侧大回车：⌫ 下面一格在字母层是重输，数字层是按字面上屏的小数点（空格在中列 0 的右边，与 iOS、鸿蒙相同）。右列原来最下面的 ！ 去掉，接到符号栏默认表的末尾。回车占第三行和底行。
            if (digits) addNineKey(actions, nineKeyDecimalKey());
            else addNineKey(actions, nineKeyRewriteKey());
            if (digits) attachLastNineDigit(actions);
            addTallReturnKey(actions);
            if (splitFrame != null) container.addView(actions, LayoutPolicy.weightedMatchParentParams(splitFrame.actionsWeight()));
            else container.addView(actions, LayoutPolicy.weightedMatchParentParams(tallSide));
            hideActionRowForTallReturn();
            return;
        }
        if (digits) {
            // 小数点按字面上屏；0 由底行提供。
            addNineKey(actions, nineKeyDecimalKey());
            attachLastNineDigit(actions);
            boolean spaceInColumn = s.numberPadSpace.inRightColumn();
            builtSpaceInColumn = spaceInColumn;
            // 空格在右列：移动原空格键，保留点按、长按语音与光标手势。空格在底行（0 的左边或右边）：这一格放 ！，与 iOS、鸿蒙数字层右列相同。
            if (spaceInColumn) adoptBarKey(actions, s.spaceButton, KeyboardKeyRole.KEY);
            else addNineKey(actions, nineKeyDigitExclamationKey());
            // 重建数字网格时空格换了父容器，即使底行签名相同也要重新确认归属。
            s.actionRowSignature = "";
            container.addView(actions, LayoutPolicy.weightedMatchParentParams(
                splitFrame != null ? splitFrame.actionsWeight() : NineKeyLayout.SIDE_COLUMN_WEIGHT));
            return;
        }
        addNineKey(actions, nineKeyRewriteKey());
        java.util.List<String> punctuation = NineKeyLayout.punctuation();
        String last = punctuation.get(punctuation.size() - 1);
        NineKeyDigitButton exclamation = s.keyId(s.nineKeyGridKey(last, "符号 " + last,
            () -> commitNineKeyLiteral(last)), "SoftPunctuation");
        // 上滑 14 dp 滑出 0，与 123 / #+= 层的 ！ 相同，在右上角沿用九键数字提示，点按和长按行为不变。
        exclamation.setDigitText("0");
        s.imeLetterRows.bindNineKeySuperscriptShortcut(exclamation, last);
        KeyboardTypographyPolicy.setKeyTextSize(exclamation, KeyboardTypographyPolicy.NINE_KEY_LABEL_TEXT_SP);
        exclamation.setKeyboardRole(KeyboardKeyRole.ACCENT);
        s.imeKeyFaces.attach(exclamation, KeyFaceRole.NINE_LETTERS);
        addNineKey(actions, exclamation);
        container.addView(actions, LayoutPolicy.weightedMatchParentParams(NineKeyLayout.SIDE_COLUMN_WEIGHT));
    }

    /** 数字九宫格分离时插在左侧符号栏与右侧数字区之间的中缝。 */
    private View splitNumberPadGap() {
        View gap = new View(s);
        ViewPolicy.hideFromAccessibility(gap);
        return gap;
    }

    /** 数字九宫格与 26 键共用同一套可用宽度、中缝比例和宽屏上限规则。 */
    private SplitKeyboardPolicy.NumberPadSplit splitNumberPad(float sideWeight, float gridWeight) {
        return SplitKeyboardPolicy.numberPadSplit(sideWeight, gridWeight,
            s.imeLetterRows.splitWidthDp(),
            s.splitKeyboardGapPercent(), s.splitKeyboardGapExplicit());
    }

    /** 空格在底行时数字层右列最下面一格的 ！：按字面上屏，记 `SoftPunctuation`，写法随数字九宫格的标点（{@link NumberPadPunctuation}，英文里是 `!`），不带字母层那个键上滑出 0 的手势（0 就在底行）。 */
    private Button nineKeyDigitExclamationKey() {
        java.util.List<String> punctuation = NineKeyLayout.punctuation();
        String last = NumberPadPunctuation.face(punctuation.get(punctuation.size() - 1), s.numberPadPunctuation());
        NineKeyDigitButton exclamation = s.keyId(s.nineKeyGridKey(last, "符号 " + last,
            () -> commitNineKeyLiteral(last)), "SoftPunctuation");
        KeyboardTypographyPolicy.setKeyTextSize(exclamation, KeyboardTypographyPolicy.NINE_KEY_LABEL_TEXT_SP);
        exclamation.setKeyboardRole(KeyboardKeyRole.ACCENT);
        s.imeKeyFaces.attach(exclamation, KeyFaceRole.NINE_DIGITS);
        return exclamation;
    }

    /** 刚放进 {@code column} 的键（数字九宫格右列的小数点）放进九键数字组；侧边数字键盘（ImeSidePad）也用 {@link #nineKeyDecimalKey}，那里不放。 */
    private void attachLastNineDigit(LinearLayout column) {
        s.imeKeyFaces.attach((Button) column.getChildAt(column.getChildCount() - 1), KeyFaceRole.NINE_DIGITS);
    }

    /** 数字层右列的小数点：按字面上屏 `.`，记 `Period`；标准外框和右侧大回车外框都放在 ⌫ 下面，大屏单手的侧边数字键盘（ImeSidePad）放在底行最左。 */
    Button nineKeyDecimalKey() {
        Button period = s.keyId(s.keyboardKey(".", "小数点", () -> commitNumberPadText(".")), "Period");
        KeyboardTypographyPolicy.setKeyTextSize(period, 22);
        if (period instanceof KeyboardPressButton press) press.setKeyboardRole(KeyboardKeyRole.KEY);
        return period;
    }

    /** 重输：组字时丢掉整串数字和选过的拼音，和搜狗、讯飞九键右列的「重输」在同一个位置。这一格曾经改成「拆分」、重输挪到长按 ⌫，用户照习惯按这里清空却得到一个音节分界，长按 ⌫ 也没人知道；拆分现在是组字时的 1 键「分词」（symbolKey）。长按 ⌫ 清空照旧保留。没在组字时什么也不发生。 */
    private Button nineKeyRewriteKey() {
        Button rewrite = s.keyboardKey(NineKeyCompositionActionPolicy.REWRITE_FACE, "重新输入拼音", () -> {
            if (s.hasEngineComposition()) s.discardComposition();
        });
        KeyboardTypographyPolicy.setKeyTextSize(rewrite, KeyboardTypographyPolicy.NINE_KEY_ACTION_TEXT_SP);
        if (rewrite instanceof KeyboardPressButton press) press.setKeyboardRole(KeyboardKeyRole.ACCENT);
        s.imeKeyFaces.attachFunction(rewrite);
        return rewrite;
    }

    /**
     * 九键双拼（#6572）的数字网格：1–9 三行，与拼音九键同一个外框，左列符号栏、右列 ⌫ / 重输 / ！ 逐行对齐。
     *
     * <p>每个数字键以数字为主标签，附单行简短提示（{@link NineKeyShuangpinKeypad#compactHint}），点按把数字交给引擎；表没用到的键印着数字本身，点按什么也不送。九键双拼的 1 常常放着韵母（米旮旯、辜氏都用它），所以没有拼音九键 1 键的「@#」常用标点；组字时的「分词」是底行最左的 符（{@link #symbolPanelKey}），0 在底行空格右边（{@link #bindShuangpinZero}），与 iOS、鸿蒙相同。键上的长按和滑动只属于拼音九键（它们给的是键上的字母），这里不绑。
     */
    private void addShuangpinGrid(LinearLayout grid) {
        java.util.List<NineKeyShuangpinKeypad.Face> faces = s.nineKeyShuangpinFaces();
        for (java.util.List<NineKeyLayout.Key> keys : NineKeyLayout.rows()) {
            LinearLayout row = LayoutPolicy.keyRow(s);
            for (NineKeyLayout.Key key : keys) addNineKey(row, shuangpinKey(faces, (char) ('0' + key.digit())));
            grid.addView(row, LayoutPolicy.weightedWidthParams(1));
        }
    }

    /** 九键双拼字母层此刻要不要把底行的 符 当「分词」：正在组字。九键双拼的 1 是组码键，分词借 符 的位置，与 14 键第三排左端的「符/分词」同一个做法；空闲时它照旧打开符号面板。判断在符键的键面规格里（KeyFaceSpecs.SYMBOL_PANEL），点按、读屏和键面用同一个。 */
    boolean shuangpinSeparatorShown() {
        return FourteenKeyLayout.separatorFace(true).equals(
            KeyFaceSpecs.SYMBOL_PANEL.state(s.imeKeyFaces.layout(), s.imeKeyFaces.live()));
    }

    /** 底行 符 的点按：九键双拼组字时把 ' 送给引擎（在已打的数字末尾定一个音节分界，8 分词 4 是 zh 和 g 两个声母），其余时候打开符号面板。 */
    void symbolPanelKey() {
        if (shuangpinSeparatorShown()) s.character('\'', false);
        else s.imePanels.showSymbolPanel();
    }

    /** 底行 符 的键面跟着组字状态在「符」和「分词」之间换，render 时调用；只有九键双拼字母层会换成「分词」，离开后换回（KeyFaceSpecs.SYMBOL_PANEL）。 */
    private void updateSymbolPanelSeparator() {
        Button key = s.symbolPanelButton;
        if (key == null) return;
        CharSequence before = key.getText();
        s.imeKeyFaces.show(key, KeyFaceSpecs.SYMBOL_PANEL);
        if (before != null && before.toString().contentEquals(key.getText())) return;
        key.setContentDescription(symbolPanelContentDescription());
    }

    /** 底行 符 的无障碍描述；九键双拼组字时沿用分词描述。 */
    String symbolPanelContentDescription() {
        return shuangpinSeparatorShown()
            ? "按键 " + NineKeyLayout.description(NineKeyLayout.rows().get(0).get(0), false, true)
            : "打开符号面板";
    }

    /** 九键双拼字母层底行的 0（空格右边，{@link KeyboardActionRow#withShuangpinZero}）：数字作主标签，表用到 0 时附简短提示。 */
    void bindShuangpinZero(Button zero) {
        NineKeyShuangpinKeypad.Face face = NineKeyShuangpinKeypad.face(s.nineKeyShuangpinFaces(), '0');
        if (!"0".contentEquals(zero.getText())) zero.setText("0");
        if (zero instanceof NineKeyDigitButton key)
            key.setHintText(face == null ? "" : NineKeyShuangpinKeypad.compactHint(face));
        zero.setContentDescription("按键 " + (face == null ? "数字 0" : NineKeyShuangpinKeypad.description(face)));
        s.keyId(zero, "Nine0");
        s.bindCountedAction(zero, face == null ? () -> commitNineKeyLiteral("0") : () -> s.character('0'));
    }
    /** 九键双拼的一个数字键：数字作主标签，表用到它时附简短提示、点按送这个数字；没用到时只印数字，0 原样上屏，其他键不送。 */
    private NineKeyDigitButton shuangpinKey(java.util.List<NineKeyShuangpinKeypad.Face> faces, char digit) {
        NineKeyShuangpinKeypad.Face face = NineKeyShuangpinKeypad.face(faces, digit);
        String digitText = String.valueOf(digit);
        NineKeyDigitButton key;
        if (face != null) {
            // 数字独占主行，只保留一行简短提示，不再把完整声韵母表铺满键帽。
            key = s.nineKeyGridKey(digitText, NineKeyShuangpinKeypad.description(face),
                () -> s.character(digit));
            String hint = NineKeyShuangpinKeypad.compactHint(face);
            KeyboardTypographyPolicy.setKeyTextSize(key, 22);
            key.setHintText(hint);
        } else {
            key = s.nineKeyGridKey(digitText, "数字 " + digit,
                digit == '0' ? () -> commitNineKeyLiteral("0") : () -> {});
        }
        s.keyId(key, digit == '0' ? "Nine0" : KeyPressIds.forNineKeyDigit(digit - '0'));
        s.imeKeyFaces.attach(key, KeyFaceRole.NINE_SHUANGPIN);
        return key;
    }

    /**
     * 笔画键盘：九键外框（标点侧栏、⌫ 列、固定高度）中间换成 {@link StrokeKeyboardLayout} 的 2×3 笔画网格。
     *
     * <p>笔画键直接走 character()，不走 type()：type() 会套用 Shift 大小写，也会把 ASCII 标点交给标点路径。九键的拼音选择条只属于拼音九键，这里不挂（挂上去要先从旧侧栏摘下，否则 addView 会抛异常）。
     */
    void rebuildStrokeRows() {
        dismissNineKeyHoldOptions();
        // 右侧大回车与拼音九键共用九键样式，外框画法相同（{@link #rebuildNineKeyRows}）。
        boolean tallReturn = tallReturnDrawn();
        builtNineFrame = true;
        builtTallReturn = tallReturn;
        builtSpaceInColumn = null;
        LinearLayout container = LayoutPolicy.keyRow(s);
        if (tallReturn) s.imeStyler.adjustBottomRowBlockHeight(container);
        else s.imeStyler.adjustThreeRowBlockHeight(container);
        s.keyRows.addView(container, LayoutPolicy.matchWidthHeightPx(
            s.pixels(KeyboardGeometry.KEY_ROW_HEIGHT_DP * (tallReturn ? KeyboardHeightPolicy.KEYBOARD_ROW_COUNT : 3))));

        // 外框和拼音九键一样三行对齐：左列是和拼音九键同一张可滚动的符号表，！ 在右列最下；中间两行笔画下面再一行 @#、0、句点。原来左列四个、中间两行、右列三个，三列互不对齐，看起来像少了一行。右侧大回车没有右列的 ！，它接在符号表末尾，符号栏和拼音九键一样一屏最多五项，四个符号均分整栏。
        java.util.List<String> symbols = NineKeyLayout.punctuation();
        // 笔画字母层的左列与九键同样是一整条底轨。
        FrameLayout sidebar = tallReturn ? symbolSidebar(false, false, true, false) : symbolSidebar(false, false, 3);
        container.addView(tallReturn ? tallReturnLeftColumn(sidebar, null) : sidebar,
            LayoutPolicy.weightedMatchParentParams(STROKE_SIDE_WEIGHT));

        LinearLayout grid = LayoutPolicy.column(s);
        for (java.util.List<StrokeKeyboardLayout.Key> keys : StrokeKeyboardLayout.rows()) {
            LinearLayout row = LayoutPolicy.keyRow(s);
            for (StrokeKeyboardLayout.Key key : keys) {
                Button keyButton = s.keyboardKey(StrokeKeyboardLayout.face(key),
                    StrokeKeyboardLayout.accessibilityLabel(key), () -> strokeKey(key));
                keyButton.setContentDescription(StrokeKeyboardLayout.accessibilityLabel(key));
                // 键面只画笔画符号，字号由笔画组定（矮键时随键高缩小），名称保留在无障碍描述里。
                s.imeKeyFaces.attach(keyButton, KeyFaceRole.STROKES);
                if (keyButton instanceof KeyboardPressButton press)
                    press.setKeyboardRole(KeyboardKeyRole.KEY);
                s.keyId(keyButton, KeyPressIds.forCharacter(key.input()));
                if (key.input() == StrokeKeyboardLayout.WILDCARD) s.strokeWildcardKey = keyButton;
                addNineKey(row, keyButton);
            }
            grid.addView(row, LayoutPolicy.weightedWidthParams(1));
        }
        LinearLayout lastRow = LayoutPolicy.keyRow(s);
        Button symbolsKey = s.keyId(s.keyboardKey("@#", "符号", s.imePanels::showSymbolPanel), KeyPressIds.forNineKeyDigit(1));
        Button zero = s.keyId(s.keyboardKey("0", "数字 0", () -> commitNineKeyLiteral("0")), "Nine0");
        String periodFace = ChineseSymbolFaces.face(".", s.sendsChinesePunctuation());
        Button period = s.keyId(s.keyboardKey(periodFace, "句点", this::commitNineKeyPeriod), "Period");
        // 和右列的 ！ 一组，与拼音九键的 @#、！ 同字号；「。」按自己的墨迹居中、放大画（KeyFaceTemplates.STROKE_KEYS）。
        for (Button key : java.util.List.of(symbolsKey, zero, period)) {
            if (key instanceof KeyboardPressButton press) press.setKeyboardRole(KeyboardKeyRole.KEY);
            s.imeKeyFaces.attach(key, KeyFaceRole.STROKE_KEYS);
            addNineKey(lastRow, key);
        }
        grid.addView(lastRow, LayoutPolicy.weightedWidthParams(1));
        container.addView(tallReturn ? tallReturnMiddleColumn(grid,
                KeyboardActionRow.tallReturnGridShare(KeyboardLayout.STROKE_LAYOUT), false) : grid,
            LayoutPolicy.weightedMatchParentParams(STROKE_GRID_WEIGHT));

        LinearLayout actions = LayoutPolicy.column(s);
        Runnable deleteAction = () -> {
            if (s.connection != null && !s.command(0)) s.deleteCodePointBeforeCursor();
        };
        Button delete = s.keyId(s.backspaceKey(deleteAction), "Backspace");
        s.imeLetterRows.bindBackspaceRepeat(delete, deleteAction);
        if (delete instanceof KeyboardPressButton press) press.setKeyboardRole(KeyboardKeyRole.ACCENT);
        addNineKey(actions, delete);
        s.imeKeyFaces.attachFunction(delete);
        // 右列和拼音九键一样三等分（⌫、拆分、！）、与三行网格逐行对齐；原来 ⌫ 独占两行，看起来像别的键盘拼进来的。笔画不需要拆分，中间这格是「重输」：丢掉已打的整串笔画。
        Button rewrite = s.keyboardKey(NineKeyCompositionActionPolicy.REWRITE_FACE, "重新输入笔画", () -> {
            if (s.hasEngineComposition()) s.discardComposition();
        });
        KeyboardTypographyPolicy.setKeyTextSize(rewrite, KeyboardTypographyPolicy.NINE_KEY_ACTION_TEXT_SP);
        if (rewrite instanceof KeyboardPressButton press) press.setKeyboardRole(KeyboardKeyRole.ACCENT);
        s.imeKeyFaces.attachFunction(rewrite);
        addNineKey(actions, rewrite);
        if (tallReturn) {
            // 右侧大回车：！ 去掉，回车占第三行和底行。
            addTallReturnKey(actions);
            container.addView(actions, LayoutPolicy.weightedMatchParentParams(STROKE_SIDE_WEIGHT));
            updateStrokeWildcardKey();
            hideActionRowForTallReturn();
            return;
        }
        String last = symbols.get(symbols.size() - 1);
        Button exclamation = s.keyId(s.keyboardKey(last, "符号 " + last,
            () -> commitNineKeyLiteral(last)), "SoftPunctuation");
        if (exclamation instanceof KeyboardPressButton press) press.setKeyboardRole(KeyboardKeyRole.ACCENT);
        s.imeKeyFaces.attach(exclamation, KeyFaceRole.STROKE_KEYS);
        addNineKey(actions, exclamation);
        container.addView(actions, LayoutPolicy.weightedMatchParentParams(STROKE_SIDE_WEIGHT));
        updateStrokeWildcardKey();
    }

    /**
     * 把底栏的一个常驻键（123、中/英、空格、换行）挂进本布局的一列：先从原来的父视图摘下，按底栏同样的规矩给角色和样式，放进底栏同一个键组（字号由组定）。没有底栏的布局（注音九键）切走时，{@link ImeBottomRow#updateActionRow} 会把它们收回底栏。
     */
    private void adoptBarKey(LinearLayout parent, Button key, KeyboardKeyRole role) {
        if (key == null) return;
        if (key.getParent() instanceof android.view.ViewGroup previous) previous.removeView(key);
        if (key instanceof KeyboardPressButton press) press.setKeyboardRole(role);
        s.imeStyler.styleButton(key, role, s.skin);
        s.imeKeyFaces.attachBottomRow(key, key == s.spaceButton ? KeyboardActionRow.DesignSlot.SPACE
            : key == s.enterButton ? KeyboardActionRow.DesignSlot.RETURN
            : key == s.languageButton ? KeyboardActionRow.DesignSlot.LANGUAGE : KeyboardActionRow.DesignSlot.LAYER);
        ViewPolicy.show(key);
        addNineKey(parent, key);
    }

    /**
     * 注音 9 键：与拼音九键、笔画同一个三行高的外框，左列五个声调键，中间 1-9 三行音键加最后一行 @#、0、，。（四行挤进三行高，和大千的四行一样），右列 ⌫（两格高）、？、！。底行照常是 {@link KeyboardActionRow#designEntries}，逗号句号已在网格里，底行不再放。
     *
     * <p>音键和声调键直接走 character()，不走 type()：type() 会套用 Shift 大小写。音键发送数字，声调键发送 z x c v b，Engine 的注音九键编辑器把它们读作 ˉ ˊ ˇ ˋ ˙；底行空格同样是一声。读音选择条不放进左列（声调键在组字时要一直可按），而是叠在候选行上：注音的候选只在打开列表后才出现，列表关着时那一行是空的，render 在选择条显示时把候选滚动区让成不可见。
     */
    void rebuildZhuyinNineKeyRows() {
        dismissNineKeyHoldOptions();
        LinearLayout container = LayoutPolicy.keyRow(s);
        // 和日语九键一样不要底栏，四行都在这一块里，总高度是三行九键加一条底栏，与其他九键键盘一样高：四行挤进三行高时键太扁。底栏的 123、中/英、空格、换行挪进两侧的列。
        s.imeStyler.adjustBottomRowBlockHeight(container);
        s.keyRows.addView(container, LayoutPolicy.matchWidthHeightPx(
            s.pixels(KeyboardGeometry.KEY_ROW_HEIGHT_DP * KeyboardHeightPolicy.KEYBOARD_ROW_COUNT)));

        LinearLayout tones = LayoutPolicy.column(s);
        for (ZhuyinNineKeyLayout.Tone tone : ZhuyinNineKeyLayout.tones()) {
            String label = ZhuyinNineKeyLayout.accessibilityLabel(tone);
            Button key = s.keyId(s.keyboardKey(tone.face(), label, () -> {
                if (s.connection != null && ZhuyinInputPolicy.toneKeySends(
                        s.view == null ? "" : InputViewValuePolicy.editingText(s.view)))
                    s.character(tone.input(), false);
            }), tone.keyId());
            key.setContentDescription(label);
            // 声调符号本身只是一道短笔画：声调组按大字号画，每个按自己的墨迹居中（KeyFaceTemplates.ZHUYIN_TONES）。
            s.imeKeyFaces.attach(key, KeyFaceRole.ZHUYIN_TONES);
            if (key instanceof KeyboardPressButton press) press.setKeyboardRole(KeyboardKeyRole.KEY);
            addNineKey(tones, key);
        }
        container.addView(tones, LayoutPolicy.weightedMatchParentParams(NineKeyLayout.SIDE_COLUMN_WEIGHT));

        LinearLayout grid = LayoutPolicy.column(s);
        for (java.util.List<ZhuyinNineKeyLayout.Key> keys : ZhuyinNineKeyLayout.rows()) {
            LinearLayout row = LayoutPolicy.keyRow(s);
            for (ZhuyinNineKeyLayout.Key key : keys) addNineKey(row, zhuyinNineKeySoundKey(key));
            grid.addView(row, LayoutPolicy.weightedWidthParams(1));
        }
        // 最后一行：123（数字与符号层，？！ 和其他符号都在那里）、0（仍在 8 的正下方）、逗号和句号各占半格。
        LinearLayout lastRow = LayoutPolicy.keyRow(s);
        LanguageCyclePosition cycle = s.imeLetterRows.cyclePosition();
        boolean swapped = s.localSettings.bool(AndroidLocalSettings.SWAP_LANGUAGE_NUMBER_KEYS);
        LinearLayout first = cycle == LanguageCyclePosition.LEFT ? LayoutPolicy.keyRow(s) : lastRow;
        adoptBarKey(first, swapped ? s.languageButton : s.layerButton, KeyboardKeyRole.ACCENT);
        if (first != lastRow) lastRow.addView(first, LayoutPolicy.weightedMatchParentParams(1));
        addNineKey(lastRow, zhuyinNineKeySoundKey(ZhuyinNineKeyLayout.zero()));
        LinearLayout marks = LayoutPolicy.keyRow(s);
        boolean chinese = s.sendsChinesePunctuation();
        String commaFace = ChineseSymbolFaces.face(",", chinese);
        Button comma = s.keyId(s.keyboardKey(commaFace, "逗号", () -> {
            if (s.dedicatedEnglish || !s.punctuation(',')) commitNineKeyLiteral(",");
        }), KeyPressIds.forCharacter(','));
        String periodFace = ChineseSymbolFaces.face(".", chinese);
        Button period = s.keyId(s.keyboardKey(periodFace, "句点", this::commitNineKeyPeriod), "Period");
        for (Button key : java.util.List.of(comma, period)) {
            // 全角「，」「。」的墨迹只占字身左下角：逗号句号组把它们按自己的墨迹居中、放大画（KeyFaceTemplates.ZHUYIN_MARKS）。
            s.imeKeyFaces.attach(key, KeyFaceRole.ZHUYIN_MARKS);
            if (key instanceof KeyboardPressButton press) press.setKeyboardRole(KeyboardKeyRole.KEY);
        }
        // 交换后语言键与逗号分左格；未交换时语言键与逗号分右格，句号移到原语言键所在的侧栏。
        addNineKey(cycle == LanguageCyclePosition.LEFT ? first : marks, comma);
        if (cycle == LanguageCyclePosition.RIGHT) adoptBarKey(marks, s.languageButton, KeyboardKeyRole.ACCENT);
        else addNineKey(marks, period);
        lastRow.addView(marks, LayoutPolicy.weightedMatchParentParams(1));
        grid.addView(lastRow, LayoutPolicy.weightedWidthParams(1));
        container.addView(grid, LayoutPolicy.weightedMatchParentParams(NineKeyLayout.GRID_WEIGHT));

        // 右列与网格的四行对齐：⌫、中/英、空格、换行。后三个是底栏那几个常驻键，连同它们的手势、图标和「确认」状态一起挪过来。
        LinearLayout actions = LayoutPolicy.column(s);
        Runnable deleteAction = () -> {
            if (s.connection != null && !s.command(0)) s.deleteCodePointBeforeCursor();
        };
        Button delete = s.keyId(s.backspaceKey(deleteAction), "Backspace");
        s.imeLetterRows.bindBackspaceRepeat(delete, deleteAction);
        if (delete instanceof KeyboardPressButton press) press.setKeyboardRole(KeyboardKeyRole.ACCENT);
        addNineKey(actions, delete);
        s.imeKeyFaces.attachFunction(delete);
        if (cycle == LanguageCyclePosition.RIGHT) addNineKey(actions, period);
        else adoptBarKey(actions, swapped ? s.layerButton : s.languageButton, KeyboardKeyRole.ACCENT);
        adoptBarKey(actions, s.spaceButton, KeyboardKeyRole.KEY);
        adoptBarKey(actions, s.enterButton, s.imeBottomRow.returnKeyRole());
        container.addView(actions, LayoutPolicy.weightedMatchParentParams(NineKeyLayout.SIDE_COLUMN_WEIGHT));

        // 挂在最后，盖在候选滚动区上面。
        if (s.candidateViewport != null) attachSpellings(s.candidateViewport, SpellingPlacement.CANDIDATE_ROW);
    }

    /** 拼音选择使用九键侧栏、注音九键候选行或 14/18 键读音行。 */
    enum SpellingPlacement { SIDEBAR, CANDIDATE_ROW, READING_ROW }

    /** 14 键和 18 键都没有左侧符号栏；拼音选择挂到读音行、读音右边，与 iOS、鸿蒙相同（#11040）。组字时拼音和候选同时出现，选择条不能叠在候选行上，否则会盖住候选、抢走候选的点按。 */
    void attachGridSpellingsToReadingRow() {
        if (s.candidateHeader != null) attachSpellings(s.candidateHeader, SpellingPlacement.READING_ROW);
    }

    /** 换挂载位置时先摘下旧容器、清空按钮，避免父视图和按钮尺寸沿用另一种布局。 */
    private void attachSpellings(android.view.ViewGroup parent, SpellingPlacement placement) {
        if (s.nineKeySpellings == null || s.nineKeySpellingScroll == null) return;
        if (s.nineKeySpellingScroll.getParent() instanceof android.view.ViewGroup previous)
            previous.removeView(s.nineKeySpellingScroll);
        if (s.nineKeySpellings.getParent() instanceof android.view.ViewGroup holder)
            holder.removeView(s.nineKeySpellings);
        s.nineKeySpellings.removeAllViews();
        s.nineKeySpellingButtons.clear();
        boolean candidateRow = placement != SpellingPlacement.SIDEBAR;
        FrameLayout scroll;
        if (candidateRow) {
            android.widget.HorizontalScrollView row = new android.widget.HorizontalScrollView(s);
            row.setHorizontalScrollBarEnabled(false);
            row.setFillViewport(true);
            scroll = row;
        } else {
            android.widget.ScrollView column = new android.widget.ScrollView(s);
            column.setVerticalScrollBarEnabled(false);
            scroll = column;
        }
        s.nineKeySpellings.setOrientation(candidateRow ? LinearLayout.HORIZONTAL : LinearLayout.VERTICAL);
        ViewPolicy.setGravity(s.nineKeySpellings,
            candidateRow ? Gravity.CENTER_VERTICAL : Gravity.NO_GRAVITY);
        scroll.addView(s.nineKeySpellings, new FrameLayout.LayoutParams(
            candidateRow ? FrameLayout.LayoutParams.WRAP_CONTENT : FrameLayout.LayoutParams.MATCH_PARENT,
            candidateRow ? FrameLayout.LayoutParams.MATCH_PARENT : FrameLayout.LayoutParams.WRAP_CONTENT));
        ViewPolicy.hide(scroll);
        s.nineKeySpellingScroll = scroll;
        s.nineKeySpellingGeneration = -1;
        spellingPlacement = placement;
        if (placement == SpellingPlacement.READING_ROW) {
            // 紧接在读音后面，和读音各分一半宽度：读音最多占半行，长了截尾；没有拼音可选时选择条收起，读音占满整行。
            int index = s.preedit != null && s.preedit.getParent() instanceof View frame
                ? parent.indexOfChild(frame) + 1 : parent.getChildCount();
            parent.addView(scroll, index, new LinearLayout.LayoutParams(0, LinearLayout.LayoutParams.MATCH_PARENT, 1));
        } else {
            parent.addView(scroll, LayoutPolicy.frameMatchParentParams());
        }
    }

    /**
     * 注音 9 键的一个音键：注音分组在上、数字在下，发送数字。
     *
     * <p>四个全宽注音在默认字号下比一个音键扣掉键距和内边距后的宽度还宽，第一行会折成两行、整个键面变成三行被裁。所以左右内边距收到 2dp，限定两行，并让整个键面在 7–14sp 之间等比缩到放得下（第二行一直是第一行的一半）。
     */
    private Button zhuyinNineKeySoundKey(ZhuyinNineKeyLayout.Key key) {
        String label = ZhuyinNineKeyLayout.accessibilityLabel(key);
        // 注音符号是主标签，发送的数字是底部的小字，字号由音键组定（KeyFaceTemplates.ZHUYIN_SOUNDS）。
        BottomLabelKey button = s.keyboardKey(new BottomLabelKey(s), key.symbols(), label, () -> {
            if (s.connection != null) s.character(key.input(), false);
        });
        s.keyId(button, ZhuyinNineKeyLayout.keyId(key));
        button.setBottomText(String.valueOf(key.digit()));
        s.imeKeyFaces.attach(button, KeyFaceRole.ZHUYIN_SOUNDS);
        button.setContentDescription(label);
        button.setKeyboardRole(KeyboardKeyRole.KEY);
        return button;
    }

    /** 笔画键送出它的字母；Engine 不收的键（空组合时的通配）什么也不写，免得往输入框里漏一个 x。 */
    void strokeKey(StrokeKeyboardLayout.Key key) {
        if (s.connection == null) return;
        if (!StrokeKeyboardLayout.sends(key.input(), s.hasEngineComposition())) return;
        s.character(key.input(), false);
    }

    /**
     * 拼音九键的 1 键：组字时是「分词」，把 ' 送给引擎，在已打的数字末尾定一个音节分界，只定在哪里断、不定是哪个拼音：94 分词 26 仍可以是 xi'an（西安）或 yi'an，但不再是 xian（先）；读音栏显示成 94'26，⌫ 先删分界再删数字。没在组字时是「@#」，把当前模式的常用标点放进候选条（{@link ImeNineKeyQuickPunctuation}），符号面板改从底行最左边的 符 打开。
     */
    private void symbolKey(NineKeyLayout.Key key) {
        if (NineKeyLayout.separatesSyllables(key, false, s.hasEngineComposition(), s.nineKeyCompositionAction)) {
            s.character('\'', false);
        } else if (s.hasEngineComposition()
                && NineKeyCompositionActionPolicy.REWRITE.equals(s.nineKeyCompositionAction)) {
            s.discardComposition();
        } else {
            s.imeNineKeyQuickPunctuation.show();
        }
    }

    /** 1 键的键面跟着组字状态在「@#」和「分词」之间换，render 时调用。 */
    void updateNineKeySymbolKey() {
        updateSymbolPanelSeparator();
        if (s.nineKeySymbolKey == null) return;
        boolean digits = s.keyboardLayer == KeyboardLayout.Layer.SYMBOLS;
        NineKeyLayout.Key key = NineKeyLayout.rows().get(0).get(0);
        boolean composing = s.hasEngineComposition();
        CharSequence before = s.nineKeySymbolKey.getText();
        s.imeKeyFaces.show(s.nineKeySymbolKey, KeyFaceSpecs.NINE_ONE);
        if (before != null && before.toString().contentEquals(s.nineKeySymbolKey.getText())) return;
        s.nineKeySymbolKey.setContentDescription("按键 " + NineKeyLayout.description(key, digits, composing, s.nineKeyCompositionAction)
            + (digits || s.nineKeyShuangpinDrawn() ? "" : "；长按输入 1"));
    }

    void updateStrokeWildcardKey() {
        if (s.strokeWildcardKey == null) return;
        ViewPolicy.setEnabled(s.strokeWildcardKey,
            StrokeKeyboardLayout.sends(StrokeKeyboardLayout.WILDCARD, s.hasEngineComposition()));
    }

    /** 拼音九键的四向 flick 和长按拖选由独立监听器接管。 */
    private void bindNineKeyFlick(NineKeyDigitButton keyButton, NineKeyLayout.Key key) {
        keyButton.setOnTouchListener(new NineKeyFlickTouchListener(s, this, keyButton, key));
    }

    /**
     * 长按弹出九键上的字面字符，像 Apple 的长按弹窗：印着的数字加小写字母。选中后先结束组字再上屏（{@link #commitNineKeyHoldOption}）。14 键、18 键的选项见 {@link #showGridLetterOptions}。
     */
    void showNineKeyHoldOptions(Button anchor, String digit, String letters) {
        showNineKeyHoldOptions(anchor, digit, letters, false);
    }

    /**
     * 同 {@link #showNineKeyHoldOptions(Button, String, String)}；`trackDrag` 为真时，弹窗跟着弹出它的这次按压拖选（{@link #moveLetterOptions}、{@link #finishLetterOptions}），由拼音九键的滑动和长按使用（#10443）。
     */
    void showNineKeyHoldOptions(Button anchor, String digit, String letters, boolean trackDrag) {
        dismissNineKeyHoldOptions();
        if (s.keyboardRoot == null) return;
        java.util.List<String> choices = new java.util.ArrayList<>(letters.length() + 1);
        if (!digit.isEmpty()) choices.add(digit);
        for (int index = 0; index < letters.length(); index++)
            choices.add(String.valueOf(letters.charAt(index)));
        LinearLayout options = showChoiceOptions(anchor, choices, this::commitNineKeyHoldOption);
        if (trackDrag) trackLetterOptions(anchor, options);
    }

    /** 中文字母的选项保留点选，并把原按键后续的移动用于拖选。 */
    void showLetterOptions(Button anchor, String input) {
        String lower = input.toLowerCase(java.util.Locale.ROOT);
        String upper = input.toUpperCase(java.util.Locale.ROOT);
        String hint = s.imeLetterRows.letterHintFace(input);
        java.util.List<String> choices = new java.util.ArrayList<>();
        choices.add(lower);
        if (!upper.equals(lower)) choices.add(upper);
        if (hint != null) choices.add(hint);
        LinearLayout options = showChoiceOptions(anchor, choices, choice -> {
            if (choice.equals(hint)) commitLetterHint(input);
            else commitNineKeyHoldOption(choice);
        });
        trackLetterOptions(anchor, options);
    }

    /** 中英文字母菜单共用原按键的连续手势，保留松手后再点选。 */
    private void trackLetterOptions(Button anchor, LinearLayout options) {
        if (options == null) return;
        letterOptionsAnchor = anchor;
        letterOptions = options;
        collectLetterOptionButtons(options);
    }

    /** 弹窗以多行容器排版，拖选只跟踪其中实际可提交的按钮。 */
    private void collectLetterOptionButtons(android.view.ViewGroup group) {
        for (int index = 0; index < group.getChildCount(); index++) {
            View child = group.getChildAt(index);
            if (child instanceof Button button) letterOptionButtons.add(button);
            else if (child instanceof android.view.ViewGroup nested) collectLetterOptionButtons(nested);
        }
    }

    /** 弹窗可能贴着屏幕边缘移动，用每个选项布局后的屏幕坐标命中。 */
    void moveLetterOptions(Button anchor, MotionEvent event) {
        if (letterOptionsAnchor != anchor || letterOptions == null) return;
        int selected = -1;
        android.graphics.Rect bounds = new android.graphics.Rect();
        int[] location = new int[2];
        for (int index = 0; index < letterOptionButtons.size(); index++) {
            Button option = letterOptionButtons.get(index);
            option.getLocationOnScreen(location);
            bounds.set(location[0], location[1], location[0] + option.getWidth(), location[1] + option.getHeight());
            if (option.isShown() && bounds.contains((int) event.getRawX(), (int) event.getRawY())) {
                selected = index;
                break;
            }
        }
        // 长按后的轻微抖动不算拖选；进入过选项后，滑出才转为取消选择。
        letterOptionsEntered |= selected >= 0;
        if (selected == letterOptionIndex) return;
        letterOptionIndex = selected;
        for (int index = 0; index < letterOptionButtons.size(); index++) {
            Button option = letterOptionButtons.get(index);
            option.setSelected(index == selected);
            s.imeStyler.styleButton(option, false);
        }
    }

    /** 未进入选项的长按仍等下一次点选；进入过则在原手势内选中一次或关闭。 */
    boolean finishLetterOptions(Button anchor, MotionEvent event) {
        if (letterOptionsAnchor != anchor || letterOptions == null || !letterOptionsEntered) return false;
        moveLetterOptions(anchor, event);
        Button selected = letterOptionIndex < 0 ? null
            : letterOptionButtons.get(letterOptionIndex);
        if (selected == null) dismissNineKeyHoldOptions();
        else selected.performClick();
        return true;
    }

    /** 当前弹窗是不是由 `anchor` 这次按压弹出、正等着拖选。 */
    boolean tracksLetterOptions(Button anchor) {
        return letterOptionsAnchor == anchor && letterOptions != null;
    }

    void cancelLetterOptions(Button anchor) {
        if (letterOptionsAnchor == anchor) dismissNineKeyHoldOptions();
    }

    /**
     * 14 键、18 键字母键的选项（#11063）：这一键的小写字母、大写字母和角标符号，例如 QW 键是 `q w Q W ；`，L 键是 `l L “`。只在空闲时弹出（组字中长按和反向滑动都是点按），选字母上屏字面字母，选符号与滑出符号同一条路（{@link #commitGridLetterHint}）。弹窗跟着弹出它的这次按压拖选。
     *
     * @param letters 这一键的小写字母
     * @param hint {@link GridLetterHintTable#hint} 的结果；null 时只列字母
     * @param face 符号的键面（{@link GridLetterHintTable#face}）
     */
    void showGridLetterOptions(Button anchor, String letters, String hint, String face) {
        java.util.List<String> choices = new java.util.ArrayList<>(2 * letters.length() + 1);
        for (int index = 0; index < letters.length(); index++) choices.add(String.valueOf(letters.charAt(index)));
        String upper = letters.toUpperCase(java.util.Locale.ROOT);
        for (int index = 0; index < upper.length(); index++) choices.add(String.valueOf(upper.charAt(index)));
        if (hint != null && face != null) choices.add(face);
        LinearLayout options = showChoiceOptions(anchor, choices, choice -> {
            if (hint != null && choice.equals(face)) commitGridLetterHint(hint);
            else commitNineKeyHoldOption(choice);
        });
        trackLetterOptions(anchor, options);
    }

    /** 14 键、18 键滑出的角标符号和选项里的符号：与 26 键同一条 Engine 标点路由（{@link #commitLetterHint}）。 */
    void commitGridLetterHint(String hint) {
        commitHint(hint);
    }

    /** 直接滑出角标与选项中的符号共用 Engine 标点路由，保留组字转换、引号和成对补全。 */
    void commitLetterHint(String input) {
        if (s.imeLetterRows.alternatePinyinHints()) {
            String symbol = PinyinSymbolLayout.input(input, s.sendsChinesePunctuation(), s.punctuationMarks());
            if (PinyinSymbolLayout.literal(symbol)) {
                dismissNineKeyHoldOptions();
                commitNineKeyLiteral(symbol);
            } else commitHint(symbol);
            return;
        }
        commitHint(LetterHintTable.hint(input, s.dedicatedEnglish, s.englishSwipeSymbols));
    }

    private void commitHint(String hint) {
        dismissNineKeyHoldOptions();
        if (hint == null) return;
        // 日语方案的角标与键面走同一张日文表：表内的 ASCII 标点交给 Engine 上屏，表外按字面上屏，中文标点开关不参与。
        boolean japanese = s.japaneseKeyfaces();
        boolean routed = japanese ? LetterHintTable.routesThroughEngine(hint, true)
            : s.sendsChinesePunctuation() && LetterHintTable.routesThroughEngine(hint, false);
        boolean engine = routed && s.punctuation(hint.charAt(0));
        if (!engine) commitNineKeyLiteral(hint);
    }

    /** 123 符号页「！」键长按的上标、下标选项。 */
    void showSuperscriptOptions(Button anchor) {
        dismissNineKeyHoldOptions();
        if (s.keyboardRoot == null) return;
        showTextOptions(anchor, SuperscriptShortcutPolicy.variants());
    }

    /** 英文长按提供字符变体，O 另保留进入拼音键盘的动作。 */
    void showEnglishLetterOptions(Button anchor, String input) {
        LinearLayout options = showChoiceOptions(anchor, EnglishLetterHoldPolicy.choices(input, s.englishSwipeSymbols), choice -> {
            if (EnglishLetterHoldPolicy.PINYIN_KEYBOARD.equals(choice)) {
                dismissNineKeyHoldOptions();
                s.toggleInputLanguage();
            } else commitNineKeyHoldOption(choice);
        });
        trackLetterOptions(anchor, options);
    }

    /** 显示不依赖具体键位的短文本选项，并复用九键长按弹窗的生命周期。 */
    private void showTextOptions(Button anchor, java.util.List<String> choices) {
        showChoiceOptions(anchor, choices, this::commitNineKeyHoldOption);
    }

    /** 按选项上的字面上屏，中文标点模式也能输入半角句点和下划线。 */
    void showChinesePeriodOptions(Button anchor) {
        showChoiceOptions(anchor, java.util.List.of("：", "～", ".", "_"), choice -> {
            dismissNineKeyHoldOptions();
            if (s.connection == null) return;
            s.command(2);
            s.commitText(choice);
        });
    }

    private LinearLayout showChoiceOptions(Button anchor, java.util.List<String> choices,
            java.util.function.Consumer<String> action) {
        dismissNineKeyHoldOptions();
        s.imeLetterRows.hideKeyPreview();
        if (s.keyboardRoot == null || choices.isEmpty()) return null;
        s.imeKeyFeedback.playFeedback(anchor);
        LinearLayout options = LayoutPolicy.column(s);
        options.setContentDescription("字母和符号选项");
        int padding = s.pixels(5);
        int cellWidth = s.pixels(36);
        int gap = s.pixels(2);
        int columns = Math.max(1, Math.min(5,
            (s.keyboardRoot.getWidth() - 2 * padding + gap) / (cellWidth + gap)));
        ViewPolicy.setSymmetricPadding(options, padding, padding);
        GradientDrawable surface = DrawablePolicy.outlined(
            Color.parseColor(s.skin.background()), s.pixels(10),
            DimensionPolicy.atLeastOnePixel(s, 1), Color.parseColor(s.skin.accent()));
        ViewPolicy.setBackground(options, surface);
        LinearLayout row = null;
        for (int index = 0; index < choices.size(); index++) {
            if (index % columns == 0) {
                row = LayoutPolicy.row(s);
                options.addView(row);
            }
            String choice = choices.get(index);
            Button option = s.keyboardKey(choice, "输入 " + choice,
                () -> action.accept(choice));
            option.setText(CandidateSymbolLabel.apply(s, choice, 0, choice.length()));
            option.setContentDescription("⮕".equals(choice) ? "切换到拼音键盘" : "输入 " + choice);
            ViewPolicy.clearPadding(option);
            LinearLayout.LayoutParams params = LayoutPolicy.linearParamsPx(
                s.pixels(36), s.pixels(38));
            if (row.getChildCount() > 0) params.setMarginStart(gap);
            row.addView(option, params);
        }

        options.measure(View.MeasureSpec.makeMeasureSpec(0, View.MeasureSpec.UNSPECIFIED),
            View.MeasureSpec.makeMeasureSpec(0, View.MeasureSpec.UNSPECIFIED));
        final PopupWindow[] holder = new PopupWindow[1];
        // 弹窗不能取焦点：输入法里一个可取焦点的窗口会把焦点从宿主的输入框抢走，编辑器一失焦系统就收起整个键盘。点外面关闭由 `setOutsideTouchable` 负责。
        PopupWindow popup = new PopupWindow(options, options.getMeasuredWidth(),
            options.getMeasuredHeight(), false);
        holder[0] = popup;
        popup.setBackgroundDrawable(new ColorDrawable(Color.TRANSPARENT));
        popup.setOutsideTouchable(true);
        popup.setClippingEnabled(true);
        ViewPolicy.setElevation(popup, s.pixels(4));
        popup.setOnDismissListener(() -> {
            if (s.nineKeyHoldPopup == holder[0]) s.nineKeyHoldPopup = null;
            if (letterOptions == options) clearLetterOptions();
        });
        s.nineKeyHoldPopup = popup;
        int[] rootPosition = new int[2];
        int[] anchorPosition = new int[2];
        s.keyboardRoot.getLocationOnScreen(rootPosition);
        anchor.getLocationOnScreen(anchorPosition);
        int width = options.getMeasuredWidth();
        int height = options.getMeasuredHeight();
        int x = Math.max(rootPosition[0], Math.min(anchorPosition[0] + (anchor.getWidth() - width) / 2,
            rootPosition[0] + s.keyboardRoot.getWidth() - width));
        // 弹窗是自己的子窗口，画在键盘之上：顶排键的选项照常浮在键的上方、伸出面板上沿，只在屏幕可用区的上沿（状态栏、刘海之下）停住，不再压回键区盖住按键；API 29 及以下子窗口被输入法窗口裁剪，那里还停在窗口上沿（KeyOptionsPlacement.limit）。
        int[] windowPosition = new int[2];
        anchor.getRootView().getLocationOnScreen(windowPosition);
        int y = KeyOptionsPlacement.top(anchorPosition[1], height, s.pixels(6),
            KeyOptionsPlacement.limit(screenSafeTop(anchor), windowPosition[1], android.os.Build.VERSION.SDK_INT),
            rootPosition[1] + s.keyboardRoot.getHeight());
        // showAtLocation 的坐标相对 IME 父窗口；按锚点换算偏移，避免把屏幕坐标重复加上窗口原点。
        popup.showAsDropDown(anchor, x - anchorPosition[0],
            y - anchorPosition[1] - anchor.getHeight());
        // 弹窗是独立的窗口，「防止截屏」要单独给它加 FLAG_SECURE（#10098）。
        ScreenCaptureProtection.apply(popup);
        return options;
    }

    /** 屏幕可用区的上沿（屏幕坐标）：可见显示区的上沿，和全屏窗口（API 28、浮动键盘）收到的系统栏、刘海让位里较低的那个。 */
    private static int screenSafeTop(View view) {
        android.graphics.Rect visible = new android.graphics.Rect();
        view.getWindowVisibleDisplayFrame(visible);
        int top = Math.max(0, visible.top);
        android.view.WindowInsets insets = view.getRootWindowInsets();
        if (insets != null) {
            top = Math.max(top, WindowLayout.systemBars(insets).top);
            if (insets.getDisplayCutout() != null) top = Math.max(top, insets.getDisplayCutout().getSafeInsetTop());
        }
        return top;
    }

    private void clearLetterOptions() {
        letterOptionsAnchor = null;
        letterOptions = null;
        letterOptionButtons.clear();
        letterOptionIndex = -1;
        letterOptionsEntered = false;
    }

    void commitNineKeyHoldOption(String text) {
        dismissNineKeyHoldOptions();
        if (s.connection == null) return;
        s.command(2);
        s.commitText(s.fullWidthOutput(text));
    }

    void dismissNineKeyHoldOptions() {
        clearLetterOptions();
        if (s.nineKeyHoldPopup != null) {
            s.nineKeyHoldPopup.dismiss();
            s.nineKeyHoldPopup = null;
        }
    }

    static String japaneseKeyLabel(JapaneseNineKeyLayout.Key key) {
        return key.kana().get(0);
    }

    void inputJapaneseStroke(String input) {
        if (s.session == 0 || input.isEmpty()) return;
        for (int index = 0; index < input.length(); index++) s.character(input.charAt(index));
    }

    /** 九键的一个假名背后是一串罗马字（ち 是 chi），引擎的退格一次只删一个字母；接着删到读音末尾不再挂着半截罗马字，按一次就删掉一整个假名。看的是画出来的读音 `display_reading`：な（`na`）删掉 `a` 剩下的 `n` 在那里还是字母，会接着删掉，而确定用的 `reading` 已把它当成ん。 */
    void deleteJapaneseKana() {
        resetJapaneseToggle();
        if (s.connection == null) return;
        if (!s.command(0)) {
            s.deleteCodePointBeforeCursor();
            return;
        }
        for (int extra = 1; extra < JapaneseNineKeyLayout.LONGEST_STROKE && s.view != null
                && JapaneseNineKeyLayout.endsWithPendingRomaji(InputViewValuePolicy.textOr(s.view, "display_reading",
                    InputViewValuePolicy.text(s.view, "reading"))); extra++) {
            if (!s.command(0)) return;
        }
    }

    // ---- 连点切换假名（トグル入力） ----
    private JapaneseNineKeyLayout.Key toggleKey;
    private int toggleDirection;
    private long toggleAt;
    private String toggleEditing = "";
    private String toggleLiteral = "";

    /** 结束当前连点序列，下一次轻点从键面假名开始。 */
    void resetJapaneseToggle() {
        toggleKey = null;
    }

    /** 上一次连点留下的假名还原样在那里：组字没被别的输入改过，或标点仍是光标前那一个字。中间打过别的字、删过、选过候选，都从新的一个假名开始。时间窗只管「再点同一个键算不算接着切换」（`withinWindow`）；→ 是明确的意图，不受它限制。 */
    private boolean japaneseToggleCurrent(boolean withinWindow) {
        if (!s.japaneseToggleInputEnabled || toggleKey == null || s.connection == null || s.view == null) return false;
        if (withinWindow && !JapaneseNineKeyLayout.withinToggleWindow(
                android.os.SystemClock.uptimeMillis() - toggleAt)) return false;
        String editing = InputViewValuePolicy.editingText(s.view);
        if (toggleLiteral.isEmpty()) return editing.equals(toggleEditing);
        CharSequence before = InputConnectionGuard.textBeforeCursor(s.connection, toggleLiteral.length());
        return editing.isEmpty() && before != null && toggleLiteral.contentEquals(before);
    }

    private void recordJapaneseToggle(JapaneseNineKeyLayout.Key key, int direction) {
        toggleKey = key;
        toggleDirection = direction;
        toggleAt = android.os.SystemClock.uptimeMillis();
        toggleEditing = s.view == null ? "" : InputViewValuePolicy.editingText(s.view);
        toggleLiteral = "";
        if (key.strokes().get(direction).isEmpty() && s.connection != null) {
            CharSequence before = InputConnectionGuard.textBeforeCursor(s.connection, 1);
            toggleLiteral = before == null ? "" : before.toString();
        }
    }

    /** 开启连点切换时，同一个键在 {@link JapaneseNineKeyLayout#TOGGLE_WINDOW_MS} 内再点会把刚打的假名换成下一个（あ→い→う…）。关闭时和数字符号层一样，每次都追加键面字符。 */
    void tapJapaneseKey(JapaneseNineKeyLayout.Key key) {
        if (s.keyboardLayer == KeyboardLayout.Layer.SYMBOLS || !s.japaneseToggleInputEnabled) {
            resetJapaneseToggle();
            selectJapaneseKey(key, 0);
            return;
        }
        if (key == toggleKey && japaneseToggleCurrent(true)) {
            stepJapaneseToggle(1);
            return;
        }
        resetJapaneseToggle();
        selectJapaneseKey(key, 0);
        recordJapaneseToggle(key, 0);
    }

    /** 撤掉上一次连点打出的假名（组字里删掉它的罗马字，标点删掉光标前那个字），换成循环里后 `step` 位的那个。 */
    private void stepJapaneseToggle(int step) {
        JapaneseNineKeyLayout.Key key = toggleKey;
        int next = JapaneseNineKeyLayout.toggleStep(JapaneseNineKeyLayout.toggleCycle(key), toggleDirection, step);
        String stroke = key.strokes().get(toggleDirection);
        if (stroke.isEmpty()) {
            s.deleteBeforeCursorForReplacement();
        } else {
            for (int index = 0; index < stroke.length(); index++) {
                if (!s.command(0)) break;
            }
        }
        selectJapaneseKey(key, next);
        recordJapaneseToggle(key, next);
    }

    /** ◀：结束连点切换；没有组字时把光标左移一格。组字里的光标按罗马字移动，会停在半个假名里，所以组字时不动。 */
    void moveJapaneseCaretLeft() {
        resetJapaneseToggle();
        if (s.connection == null) return;
        if (s.view == null || InputViewValuePolicy.editingText(s.view).isEmpty())
            s.sendEditorKeyEvents(android.view.KeyEvent.KEYCODE_DPAD_LEFT);
    }

    /** →：结束连点切换，下一次轻点同一个键打新的假名（ああ）；不在切换、也没有组字时把光标右移一格。 */
    void advanceJapaneseToggle() {
        boolean toggling = japaneseToggleCurrent(false);
        resetJapaneseToggle();
        if (toggling || s.connection == null) return;
        if (s.view == null || InputViewValuePolicy.editingText(s.view).isEmpty())
            s.sendEditorKeyEvents(android.view.KeyEvent.KEYCODE_DPAD_RIGHT);
    }

    void selectJapaneseKey(JapaneseNineKeyLayout.Key key, int direction) {
        if (direction < 0 || direction >= key.kana().size()) return;
        if (key.kana().get(direction).isEmpty()) return;
        String stroke = key.strokes().get(direction);
        if (stroke.isEmpty()) commitNineKeyLiteral(key.kana().get(direction));
        else inputJapaneseStroke(stroke);
    }

    /** 上一次连点留下的键；组字已被别的输入改过时为 null，此后轻点从键面上的假名重新开始。时间窗由 {@link JapaneseNineKeyLayout#tapDirection} 判断。 */
    private JapaneseNineKeyLayout.Key currentJapaneseToggleKey() {
        return japaneseToggleCurrent(false) ? toggleKey : null;
    }

    /** 此刻轻点 `key` 会打出的方向（{@link JapaneseNineKeyLayout#tapDirection}）。按下时的提示中间格照它显示，免得提示写着 あ、松手却打出 い。 */
    int japaneseTapDirection(JapaneseNineKeyLayout.Key key) {
        return JapaneseNineKeyLayout.tapDirection(key, s.keyboardLayer == KeyboardLayout.Layer.SYMBOLS,
            currentJapaneseToggleKey(), toggleDirection, android.os.SystemClock.uptimeMillis() - toggleAt);
    }

    /** `key` 的连点时间窗还剩多少毫秒，不在连点这个键时为 -1（{@link JapaneseNineKeyLayout#toggleRemainingMillis}）。 */
    long japaneseToggleRemainingMillis(JapaneseNineKeyLayout.Key key) {
        return JapaneseNineKeyLayout.toggleRemainingMillis(key, s.keyboardLayer == KeyboardLayout.Layer.SYMBOLS,
            currentJapaneseToggleKey(), android.os.SystemClock.uptimeMillis() - toggleAt);
    }

    void showJapaneseFlickPreview(Button button, JapaneseNineKeyLayout.Key key, int direction, int tapDirection) {
        if (s.japaneseFlickPreview != null && s.keyboardRoot != null)
            s.japaneseFlickPreview.show(button, key, direction, tapDirection);
    }

    /** 不管提示属于哪个键都收起：键盘收起、换布局时用。 */
    void hideJapaneseFlickPreview() {
        if (s.japaneseFlickPreview != null) s.japaneseFlickPreview.hide();
    }

    /** 松开或取消 `button` 时用：提示此刻画的是 `button` 才收起。两只拇指交替按时，先按的键松开不会把后按、还按着的键的提示收掉。 */
    void hideJapaneseFlickPreview(Button button) {
        if (s.japaneseFlickPreview != null) s.japaneseFlickPreview.hideFor(button);
    }

    /** 提示此刻是否显示着（不论属于哪个键）；没有提示浮层时当作显示着，免得按住时每次移动都去重画。 */
    boolean japaneseFlickPreviewShown() {
        return s.japaneseFlickPreview == null || s.japaneseFlickPreview.showing();
    }

    /** 提示此刻是否画的是 `button`。 */
    boolean japaneseFlickPreviewShownFor(Button button) {
        return s.japaneseFlickPreview != null && s.japaneseFlickPreview.showingFor(button);
    }

    void bindJapaneseFlick(Button button, JapaneseNineKeyLayout.Key key) {
        final float[] origin = new float[2];
        final int[] direction = new int[1];
        // 按下就显示提示（#6716）：它只占被按的键和四周几 dp（JapaneseFlickGuideGeometry），不再盖住相邻的键，所以轻点也显示，不必像原来的大十字那样等到长按时长才出来。中间格是此刻轻点会打出的假名，每次画都重新算（另一只拇指在这期间打了字，连点就断了）；连点时间窗在按住期间到期时换回键面上的假名。
        Runnable toggleExpired = () -> {
            // 提示此刻画的是别的键（另一只拇指后按的）就不抢回来，这个键下一次移动时再画。
            if (japaneseFlickPreviewShownFor(button))
                showJapaneseFlickPreview(button, key, direction[0], japaneseTapDirection(key));
        };
        button.setOnTouchListener((ignored, event) -> {
            switch (event.getActionMasked()) {
                case MotionEvent.ACTION_DOWN -> {
                    origin[0] = event.getX();
                    origin[1] = event.getY();
                    direction[0] = 0;
                    button.setPressed(true);
                    button.removeCallbacks(toggleExpired);
                    long remaining = japaneseToggleRemainingMillis(key);
                    if (remaining >= 0) button.postDelayed(toggleExpired, remaining + 1);
                    showJapaneseFlickPreview(button, key, direction[0], japaneseTapDirection(key));
                    return true;
                }
                case MotionEvent.ACTION_MOVE -> {
                    int next = JapaneseNineKeyLayout.direction(
                        event.getX() - origin[0], event.getY() - origin[1], s.pixels(12));
                    // 方向变了才重画；后按的键先松开、把提示收掉了时，还按着的这个键下一次移动就把自己的提示画回来。
                    if (next != direction[0] || !japaneseFlickPreviewShown()) {
                        direction[0] = next;
                        showJapaneseFlickPreview(button, key, direction[0], japaneseTapDirection(key));
                    }
                    return true;
                }
                case MotionEvent.ACTION_UP -> {
                    button.setPressed(false);
                    button.removeCallbacks(toggleExpired);
                    hideJapaneseFlickPreview(button);
                    if (direction[0] == 0) button.performClick();
                    else {
                        s.imeKeyFeedback.playFeedback(button);
                        s.countKey(button);
                        resetJapaneseToggle();
                        selectJapaneseKey(key, direction[0]);
                    }
                    return true;
                }
                case MotionEvent.ACTION_CANCEL -> {
                    button.setPressed(false);
                    button.removeCallbacks(toggleExpired);
                    hideJapaneseFlickPreview(button);
                    return true;
                }
                default -> {
                    return true;
                }
            }
        });
    }

    Button japaneseKey(JapaneseNineKeyLayout.Key key) {
        String description = key.kana().stream().filter(label -> !label.isEmpty())
            .collect(java.util.stream.Collectors.joining("、"));
        String label = japaneseKeyLabel(key);
        Button button = s.keyboardKey(label, description,
            () -> tapJapaneseKey(key));
        // 字号由假名组定（KeyFaceTemplates.JAPANESE_KANA）；符号层上的数字另一组。
        s.imeKeyFaces.attach(button, s.keyboardLayer == KeyboardLayout.Layer.SYMBOLS ? KeyFaceRole.JAPANESE_DIGITS : KeyFaceRole.JAPANESE_KANA);
        button.setContentDescription("轻点输入" + key.kana().get(0)
            + (s.japaneseToggleInputEnabled ? "，连续轻点依次切换" : "")
            + "；左、上、右、下滑动选择其他假名");
        bindJapaneseFlick(button, key);
        if (button instanceof KeyboardPressButton press) press.setKeyboardRole(KeyboardKeyRole.KEY);
        return button;
    }

    void showJapaneseBracketOptions(Button anchor) {
        PopupMenu popup = new PopupMenu(s, anchor);
        for (String bracket : JapaneseNineKeyLayout.digitBrackets()) {
            popup.getMenu().add(bracket).setOnMenuItemClickListener(ignored -> {
                s.imeKeyFeedback.playFeedback(anchor);
                commitNineKeyLiteral(bracket);
                return true;
            });
        }
        popup.show();
    }

    Button japaneseVariantsKey() {
        boolean symbols = s.keyboardLayer == KeyboardLayout.Layer.SYMBOLS;
        Button variants = s.keyboardKey(s.imeKeyFaces.text(KeyFaceSpecs.JAPANESE_VARIANTS),
            symbols ? "括号；长按选择其他括号" : "小假名、浊音和半浊音", () -> {});
        s.japaneseVariantsButton = variants;
        if (variants instanceof KeyboardPressButton press) press.setKeyboardRole(KeyboardKeyRole.KEY);
        // 放进功能键组：一行、放不下时缩小；原来固定 14 sp，窄键盘加大字体时折成两行。
        s.imeKeyFaces.attachFunction(variants, KeyFaceSpecs.JAPANESE_VARIANTS);
        // 符号层上轻点直接输入第一个括号，长按才弹出全部括号；假名层不接长按，松手照常切换变体。
        bindFeedbackAction(variants, () -> {
            if (s.keyboardLayer == KeyboardLayout.Layer.SYMBOLS) {
                commitNineKeyLiteral(JapaneseNineKeyLayout.digitBrackets().get(0));
            } else {
                s.command(MSIMEInputService.CYCLE_KANA_VARIANT_COMMAND);
            }
        });
        variants.setOnLongClickListener(ignored -> {
            if (s.keyboardLayer != KeyboardLayout.Layer.SYMBOLS) return false;
            s.imeKeyFeedback.playFeedback(variants);
            showJapaneseBracketOptions(variants);
            return true;
        });
        return variants;
    }

    private void bindFeedbackAction(Button button, Runnable action) {
        ViewPolicy.bindClick(button, () -> {
            s.imeKeyFeedback.playFeedback(button);
            action.run();
        });
    }

    void addJapaneseSideKey(LinearLayout column, Button button, float weight) {
        // 侧列是功能键（123、符、英、切换、⌫、空白）。角色不显式给时由描述推导，假名键的描述被判成功能面、侧列反倒成了字母面，整块配色主次颠倒。回车的角色由 updateReturnKey 跟着组字状态改。
        if (button instanceof KeyboardPressButton press) press.setKeyboardRole(KeyboardKeyRole.ACCENT);
        // 侧列只占外框的 3/20，键盘收窄或大字体时固定字号的「空白」「改行」会折成两行。文字键（含改行）放进功能键组：一行、全组一个字号、放不下时缩小；键面会变的几个按各自的键面规格放进去。◀ → ⌫ 是图标（⌫ 由调用方放进组）。
        if (button == s.japaneseReturnKey) {
            s.imeKeyFaces.attachFunction(button, KeyFaceSpecs.JAPANESE_RETURN);
        } else if (button == s.japaneseSpaceKey) {
            s.imeKeyFaces.attachFunction(button, KeyFaceSpecs.JAPANESE_SPACE);
        } else if (button == s.japaneseLanguageKey) {
            s.imeKeyFaces.attachFunction(button, KeyFaceSpecs.LANGUAGE);
        } else if (button == s.japaneseSymbolsKey) {
            s.imeKeyFaces.attachFunction(button, KeyFaceSpecs.JAPANESE_LAYER);
        } else if (!(button instanceof KeyboardIconKey)) {
            s.imeKeyFaces.attachFunction(button);
        }
        column.addView(button, LayoutPolicy.weightedCrossAxisFillParams(
            column.getOrientation() == LinearLayout.HORIZONTAL, weight));
    }

    /**
     * 日语九键左列的 符：点按打开符号面板，记作 `SoftSymbol`。{@code emojiLongPress} 为真时（顶部工具栏没有表情按钮，{@link MSIMEInputService#japaneseSideEmojiKey}）长按打开表情浏览，原来单独占一格的 ☺ 并进这里，左列不会多出第六格；工具栏有表情按钮时不接长按，两处入口不重复。
     */
    private Button japaneseSymbolPanelKey(boolean emojiLongPress) {
        Button symbol = s.keyId(s.keyboardKey("符",
            emojiLongPress ? "打开符号面板；长按打开表情浏览" : "打开符号面板", () -> {
                s.imePanels.showSymbolPanel();
                s.render();
            }), "SoftSymbol");
        if (emojiLongPress) {
            symbol.setOnLongClickListener(ignored -> {
                s.imeKeyFeedback.playFeedback(symbol);
                s.imePanels.showEmojiPicker();
                // 与底行的表情键相同：刷新工具栏的返回动作，隐藏工具栏时面板要临时显示它。
                s.render();
                return true;
            });
        }
        return symbol;
    }

    void rebuildJapaneseNineKeyRows() {
        s.imeKeyFaces.useJapaneseFunctions();
        LinearLayout container = LayoutPolicy.keyRow(s);
        // 日语九键没有底栏，四行（あ行到わ行加 小゛゜ 那一行）都在这一块里：按三行算高度时每行只剩三十来 dp，假名被裁掉下半截，底栏的位置又空着。
        s.imeStyler.adjustBottomRowBlockHeight(container);
        s.keyRows.addView(container, LayoutPolicy.matchWidthHeightPx(
            s.pixels(KeyboardGeometry.KEY_ROW_HEIGHT_DP * KeyboardHeightPolicy.KEYBOARD_ROW_COUNT)));

        LinearLayout modeColumn = LayoutPolicy.column(s);
        s.japaneseSymbolsKey = s.keyId(s.keyboardKey(s.imeKeyFaces.text(KeyFaceSpecs.JAPANESE_LAYER), "切换到数字和符号", () -> {
            s.keyboardLayer = s.keyboardLayer == KeyboardLayout.Layer.SYMBOLS
                ? KeyboardLayout.Layer.LETTERS : KeyboardLayout.Layer.SYMBOLS;
            s.imeLetterRows.rebuildKeyRows();
            s.render();
        }), "SoftLayer");
        // 左列：◀ 光标左移、→ 结束连点切换（或光标右移），再是 123、符、切换，各占一格，最多五格，与日语 26 键一样有符号面板的入口（#10439）。打开「交换语言键与数字键」时 123 换到右列，语言键放在左列最下一格（符、切换各上移一格），和其他键盘交换后一样落在键盘左下角（#10437）。
        addJapaneseSideKey(modeColumn, s.iconKey(KeyboardIconKey.Kind.CURSOR_LEFT, "◀",
            "光标左移", this::moveJapaneseCaretLeft), 1);
        addJapaneseSideKey(modeColumn, s.iconKey(KeyboardIconKey.Kind.TOGGLE_NEXT, "→",
            "结束连点切换，开始下一个假名；没有组字时光标右移", this::advanceJapaneseToggle), 1);
        boolean swapLanguageNumber = s.localSettings.bool(AndroidLocalSettings.SWAP_LANGUAGE_NUMBER_KEYS);
        LanguageCyclePosition cycle = s.imeLetterRows.cyclePosition();
        // 打开「中英键轮换其他语言」时这个键也按轮换走（日语之后是下一种其他语言或回到中文），键面写它要切到的语言；否则从日语只能到英文、英文再轮回日语，回不到中文。它和新设计底行一样放在空格与回车之间。
        Button language = s.keyId(s.keyboardKey(s.imeKeyFaces.text(KeyFaceSpecs.LANGUAGE), s.japaneseLanguageKeyDescription(),
            s::languageKeyTapped), "SoftLanguage");
        s.bindInputMethodPicker(language);
        s.japaneseLanguageKey = language;
        if (!swapLanguageNumber) addJapaneseSideKey(modeColumn, s.japaneseSymbolsKey, 1);
        addJapaneseSideKey(modeColumn, japaneseSymbolPanelKey(s.japaneseSideEmojiKey()), 1);
        if (s.offersGlobeKey()) {
            Button globe = s.keyId(s.keyboardKey("切换", "切换到下一个输入法",
                s::switchToNextInputMethodAfterCommit), "SoftGlobe");
            s.bindInputMethodPicker(globe);
            addJapaneseSideKey(modeColumn, globe, 1);
        }
        if (swapLanguageNumber && cycle == LanguageCyclePosition.ORIGINAL) addJapaneseSideKey(modeColumn, language, 1);
        container.addView(modeColumn, LayoutPolicy.weightedMatchParentParams(NineKeyLayout.SIDE_COLUMN_WEIGHT));

        LinearLayout grid = LayoutPolicy.column(s);
        java.util.List<JapaneseNineKeyLayout.Key> keys = s.keyboardLayer == KeyboardLayout.Layer.SYMBOLS
            ? JapaneseNineKeyLayout.digitKeys() : JapaneseNineKeyLayout.keys();
        for (int rowIndex = 0; rowIndex < 4; rowIndex++) {
            LinearLayout row = LayoutPolicy.keyRow(s);
            if (rowIndex < 3) {
                for (int column = 0; column < 3; column++) {
                    int index = rowIndex * 3 + column;
                    addNineKey(row, s.keyId(japaneseKey(keys.get(index)),
                        KeyPressIds.forJapaneseKeyIndex(index)));
                }
            } else {
                // 轮换键只分走靠侧栏的一格的一半，わ 键仍与中列对齐。
                if (cycle == LanguageCyclePosition.LEFT) addJapaneseSideKey(row, language, 0.5f);
                row.addView(japaneseVariantsKey(), LayoutPolicy.weightedMatchParentParams(
                    cycle == LanguageCyclePosition.LEFT && !s.imeFrame.splitCycleLanguageInSidePad() ? 0.5f : 1f));
                addNineKey(row, s.keyId(japaneseKey(keys.get(9)), KeyPressIds.forJapaneseKeyIndex(9)));
                row.addView(s.keyId(japaneseKey(keys.get(10)), KeyPressIds.forJapaneseKeyIndex(10)),
                    LayoutPolicy.weightedMatchParentParams(cycle == LanguageCyclePosition.RIGHT ? 0.5f : 1f));
                if (cycle == LanguageCyclePosition.RIGHT) addJapaneseSideKey(row, language, 0.5f);
            }
            grid.addView(row, LayoutPolicy.weightedWidthParams(1));
        }
        container.addView(grid, LayoutPolicy.weightedMatchParentParams(NineKeyLayout.GRID_WEIGHT));

        LinearLayout side = LayoutPolicy.column(s);
        Runnable deleteAction = this::deleteJapaneseKana;
        Button delete = s.keyId(s.backspaceKey(deleteAction), "Backspace");
        s.imeLetterRows.bindBackspaceRepeat(delete, deleteAction);
        addJapaneseSideKey(side, delete, 1);
        s.imeKeyFaces.attachFunction(delete);
        s.japaneseSpaceKey = s.keyId(s.keyboardKey(s.imeKeyFaces.text(KeyFaceSpecs.JAPANESE_SPACE), "空白；左右滑动移动光标", s::space), "Space");
        s.imeBottomRow.bindSpaceCursor(s.japaneseSpaceKey);
        addJapaneseSideKey(side, s.japaneseSpaceKey, 1);
        if (swapLanguageNumber) addJapaneseSideKey(side, s.japaneseSymbolsKey, 1);
        else if (cycle == LanguageCyclePosition.ORIGINAL) addJapaneseSideKey(side, language, 1);
        s.japaneseReturnKey = s.keyId(s.keyboardKey("改行", "改行", s::enter), "Enter");
        addJapaneseSideKey(side, s.japaneseReturnKey, 2);
        container.addView(side, LayoutPolicy.weightedMatchParentParams(NineKeyLayout.SIDE_COLUMN_WEIGHT));
        s.updateReturnKey();
    }

    void commitNineKeyLiteral(String text) {
        if (s.connection == null) return;
        // 英文 ASCII 保留纠错边界；¥、…、、等非 ASCII 角标沿下方的字面路径提交。
        if (s.dedicatedEnglish && text.length() == 1 && text.charAt(0) >= 32 && text.charAt(0) <= 126) {
            s.commitEnglishLiteral(text.charAt(0));
            return;
        }
        s.command(2);
        s.commitLiteralText(s.fullWidthOutput(text));
    }

    /**
     * 数字九宫格上的数字、0、小数点、左列出厂项和第五排补充行的一个键：本地模式、越南语和藏文里 Engine 此刻把它当拼写时（{@link NumberPadPunctuation#typesThroughSession}）先作为字符交给会话（{@link MSIMEInputService#character(int, boolean)}，与硬件数字行的拼写路径相同），会话收下就留在组字里；不收时和其余所有情况一样按字面上屏（{@link #commitNineKeyLiteral}）。大屏单手的侧边数字键盘只挂在九键一族的中文字母层旁边（`OneHandSidePadPolicy.shown`，本地模式画的是 26 键），仍按字面。
     */
    void commitNumberPadText(String text) {
        if (s.view != null && NumberPadPunctuation.typesThroughSession(text,
                InputViewValuePolicy.textOr(s.view, "local_mode", "none"), s.letterCaseSchemeActive(),
                s.tibetanSchemeActive(), InputViewValuePolicy.editingText(s.view),
                InputViewValuePolicy.textOr(s.view, "spelling_symbols", ""))
                && s.character(text.charAt(0), false)) return;
        commitNineKeyLiteral(text);
    }

    void commitNineKeyPeriod() {
        if (s.dedicatedEnglish || !s.punctuation('.')) commitNineKeyLiteral(".");
    }

    void chooseNineKeySpelling(long session, long generation, int index) {
        if (session == 0 || session != s.session || s.view == null
                || CandidateGlossPolicy.strictOr(s.view.opt("session"), Long.MIN_VALUE) != session
                || CandidateGlossPolicy.strictOr(s.view.opt("generation"), Long.MIN_VALUE) != generation)
            return;
        try {
            s.apply(s.timedEngineCall(() -> NativeClient.chooseNineKeySpelling(s.session, generation, index)));
            // 选读音不是打字：同一帧里先带着延后的模型重解，免得先画出不带模型的顺序、停顿后又换回来。
            s.settlePauseRerankNow();
        }
        catch (JSONException | LinkageError error) { s.fail(error); }
    }

    /** 拼音栏里一项的高度：侧栏三行键高里放得下五六项，多的纵向滚动。 */
    static final int SPELLING_ROW_DP = 36;

    /** `nine_key_spellings` 里非空的各项及它们在数组里的下标（选择时交给引擎的是下标）。 */
    record Spellings(long generation, java.util.List<String> values, java.util.List<Integer> indices) {
        static Spellings of(JSONObject view) {
            JSONArray spellings = view == null ? null : view.optJSONArray("nine_key_spellings");
            long generation = view == null ? -1 : CandidateGlossPolicy.strictOr(view.opt("generation"), -1);
            int count = spellings == null ? 0 : spellings.length();
            java.util.List<String> values = new java.util.ArrayList<>(count);
            java.util.List<Integer> indices = new java.util.ArrayList<>(count);
            for (int index = 0; index < count; index++) {
                String spelling = InputViewValuePolicy.text(spellings.opt(index));
                if (!spelling.isEmpty()) {
                    values.add(spelling);
                    indices.add(index);
                }
            }
            return new Spellings(generation, java.util.List.copyOf(values), java.util.List.copyOf(indices));
        }
    }

    /** 侧栏拼音列的一项：和标点列一样是侧栏底上不带键帽的字，宽度铺满侧栏。 */
    Button spellingColumnButton(LinearLayout column, Runnable action) {
        Button key = s.button(column, "", action);
        if (key instanceof KeyboardPressButton press) press.setKeyboardRole(KeyboardKeyRole.PLAIN);
        KeyboardTypographyPolicy.setKeyTextSize(key, 14);
        ViewPolicy.setSingleLine(key);
        // 最长的拼音（zhuang、shuang）在窄侧栏里等比缩小字号放下，而不是被侧栏边缘切掉（#5591）。
        ViewPolicy.setAutoSizeSp(key, 9, 14, 1);
        ViewPolicy.clearMinimumHeight(key);
        ViewPolicy.setHorizontalPadding(key, s.pixels(2));
        key.setLayoutParams(LayoutPolicy.matchWidthHeightPx(s.pixels(SPELLING_ROW_DP)));
        return key;
    }

    /** 读音行里的一项拼音：不画键帽、用强调色，与同一行的「漢」同字号；读音行的行高已按「漢」量过，所以放得下，不撑高读音行。 */
    private void readingRowSpelling(Button key) {
        if (key instanceof KeyboardPressButton press) press.setKeyboardRole(KeyboardKeyRole.GLYPH);
        s.imeStyler.styleButton(key, KeyboardKeyRole.GLYPH, s.skin);
        KeyboardTypographyPolicy.setKeyTextSize(key, 12);
        ViewPolicy.setSingleLine(key);
        ViewPolicy.clearMinimumSize(key);
        LayoutPolicy.setSymmetricPaddingDp(key, s, 6, 0);
    }

    /** `suppressed`：显示诊断提示时不出选择条（与候选行一样让位给提示）。 */
    void renderNineKeySpellings(boolean suppressed) {
        if (s.nineKeySpellings == null || s.nineKeySpellingScroll == null) return;
        int layout = s.displayedTouchLayout(s.view);
        // 注音 9 键的选择条列出当前要钉住的那个音节的各个读音（ㄋㄧˇ、ㄌㄧˇ），拼音九键的列出拼音。
        boolean zhuyin = layout == KeyboardLayout.ZHUYIN_NINE_KEY_LAYOUT;
        boolean fourteenKey = layout == MSIMEInputService.FOURTEEN_KEY_LAYOUT;
        boolean eighteenKey = layout == KeyboardLayout.EIGHTEEN_KEY_LAYOUT;
        Spellings spellings = Spellings.of(s.view);
        boolean visible = !suppressed && s.keyboardLayer == KeyboardLayout.Layer.LETTERS
            && (MSIMEInputService.drawsKeyGrid(layout) || zhuyin)
            && !spellings.values().isEmpty();
        if (visible) ViewPolicy.show(s.nineKeySpellingScroll);
        else ViewPolicy.hide(s.nineKeySpellingScroll);
        // 拼音列盖住整条侧栏：标点列让出来（仍占位，侧栏宽度不变），没有拼音可选时再露出来。
        if (nineKeyPunctuation != null && nineKeyPunctuation.getParent() == s.nineKeySpellingScroll.getParent()) {
            if (visible) ViewPolicy.setInvisible(nineKeyPunctuation);
            else ViewPolicy.show(nineKeyPunctuation);
        }
        s.nineKeySpellingScroll.setContentDescription(zhuyin ? "注音读音选择"
            : fourteenKey ? "14 键拼音选择" : eighteenKey ? "18 键拼音选择" : "九键拼音选择");
        if (!visible) {
            s.nineKeySpellingIndices = java.util.List.of();
            s.nineKeySpellingGeneration = -1;
            for (Button key : s.nineKeySpellingButtons) ViewPolicy.hide(key);
            return;
        }
        boolean column = s.nineKeySpellings.getOrientation() == LinearLayout.VERTICAL;
        // 换了一组拼音（新的一代）时回到第一项：第一项是引擎的首选。
        if (column && spellings.generation() != s.nineKeySpellingGeneration)
            s.nineKeySpellingScroll.scrollTo(0, 0);
        s.nineKeySpellingGeneration = spellings.generation();
        java.util.List<String> values = spellings.values();
        s.nineKeySpellingIndices = spellings.indices();
        while (s.nineKeySpellingButtons.size() < values.size()) {
            int slot = s.nineKeySpellingButtons.size();
            Runnable choose = () -> {
                if (slot < s.nineKeySpellingIndices.size()) {
                    chooseNineKeySpelling(s.session, s.nineKeySpellingGeneration,
                        s.nineKeySpellingIndices.get(slot));
                }
            };
            Button key;
            if (column) {
                key = spellingColumnButton(s.nineKeySpellings, choose);

            } else {
                key = s.button(s.nineKeySpellings, "", choose);
                LinearLayout.LayoutParams params = (LinearLayout.LayoutParams) key.getLayoutParams();
                params.width = LinearLayout.LayoutParams.WRAP_CONTENT;
                params.weight = 0;
                if (spellingPlacement == SpellingPlacement.READING_ROW) {
                    params.height = LinearLayout.LayoutParams.MATCH_PARENT;
                    readingRowSpelling(key);
                }
                key.setLayoutParams(params);
            }
            key.setContentDescription("选择拼音");
            s.nineKeySpellingButtons.add(key);
        }
        for (int slot = 0; slot < s.nineKeySpellingButtons.size(); slot++) {
            Button key = s.nineKeySpellingButtons.get(slot);
            boolean slotVisible = slot < values.size();
            if (slotVisible) ViewPolicy.show(key);
            else ViewPolicy.hide(key);
            if (slotVisible) {
                String spelling = values.get(slot);
                key.setText(spelling);
                // 放下网格辅助码的分隔符后这里是辅助码的整串解释，不是拼音。
                key.setContentDescription(s.gridHelpcodeDisplay().isEmpty()
                    ? NineKeyPanelPolicy.spellingDescription(spelling, zhuyin)
                    : GridHelpcodePolicy.choiceDescription(spelling));
            }
        }
    }
}
