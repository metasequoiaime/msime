package app.msime.android.test;

import android.app.Activity;
import android.app.Instrumentation;
import android.content.Context;
import android.content.ContextWrapper;
import android.content.Intent;
import android.content.res.Configuration;
import android.content.res.Resources;
import android.graphics.Paint;
import android.graphics.Rect;
import android.graphics.Typeface;
import android.os.LocaleList;
import android.view.View;
import android.view.ViewGroup;
import android.widget.FrameLayout;
import java.lang.reflect.Field;
import java.lang.reflect.Method;
import java.util.ArrayList;
import java.util.EnumMap;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;
import java.util.concurrent.ExecutorService;
import java.util.concurrent.atomic.AtomicReference;
import org.json.JSONObject;

/**
 * 键面跟着输入法配置里的整份语言列表画（{@code KeyFaceEnvironment#textLocales}）：同一个字在不同语言下可以是不同的字形，全角标点 ，。、：；？！ 在简体、英文手机上靠左下或靠左，在繁体手机上居中；日文、韩文手机上 ，。、 同简体、：；？！ 同繁体，汉字标签各有自己的字形。手机用哪一种看列表里第一个中日韩语言，排在前面的英文、法文不挡（2026-11-29 在模拟器上量过）。
 *
 * <p>每种键盘在它显示的文字所属语言下检查（{@link #PASSES}），语言列表经配置上下文设给离屏输入法服务，和产品从输入法配置读的是同一条路，从不改进程的默认值、也不靠字体回退：
 *
 * <ul>
 * <li>前提：这台机器上这几种字形确实不同（{@link GlyphClass}，英文与简体相同），每一遍和每一份列表画出的是它该是的那一种（{@link #LISTS}）；1000 像素量的墨迹框已经准了，与 2000 像素量的相差不到 1 像素（{@code KeyFaceDomain#REFERENCE_PX}）。</li>
 * <li>每一遍：产品建的每个键组都拿到了整份列表（不是只取第一项），画笔画出的字形与直接设这份列表的画笔相同。</li>
 * <li>跨遍：同一种键盘在不同语言下每个键组的大小（字号、左移、标签区、退让、提示、图标）完全相同。不同时报出角色和它内容域里随语言变了字形的字，由人决定怎么办。墨迹的上下沿随字形的形状差一点（汉字标签最多 0.03 个字号），只打出来。</li>
 * <li>换语言：已经建好的键盘只换输入法配置的语言、不重建键行，下一次渲染后所有键组（包括底行这些建键行时不换的组）都换成了新列表的画笔。画笔记的是建它时的语言，不会自己跟。</li>
 * </ul>
 *
 * <p>表在代码里，夜间完整运行和 {@code smoke.sh --key-faces} 不带参数就跑它。本机试别的组合时用 {@code -e face_locales}，格式见 {@link #parse}；CI 从不依赖它。
 */
final class KeyFaceLocaleChecks {
    /** 一份语言列表画出的字形：英文（不设中日韩语言时的默认）、简体、繁体、日文、韩文。 */
    enum GlyphClass { DEF, SC, TW, JP, KR }

    /** 每种字形的参照：只设这一个语言的画笔。 */
    private static final Map<GlyphClass, String> REFERENCE = new EnumMap<>(Map.of(GlyphClass.DEF, "en-US",
        GlyphClass.SC, "zh-CN", GlyphClass.TW, "zh-TW", GlyphClass.JP, "ja-JP", GlyphClass.KR, "ko-KR"));
    /** 用来分辨字形的字：标点分开简体和繁体，「分词」的汉字字形分开日文、韩文和简体。 */
    private static final String[] PROBES = {"，", "。", "、", "：", "？", "！", "分词", "返回", "空白"};
    private static final float PROBE_PX = 1000f;

    /** 一种键盘：名字、引擎视图、是不是英文键盘（{@code dedicatedEnglish}）。 */
    record Keyboard(String name, String view, boolean english) { }

    /** 一遍：键盘、整份语言列表（语言标记，逗号分开）、这份列表该画出的字形。 */
    record LocalePass(String id, List<Keyboard> keyboards, String locales, GlyphClass expects) { }

    /** 字形层面的一行：只量字，不建键盘。 */
    record ListRow(String locales, GlyphClass expects) { }

    static final List<Keyboard> ENGLISH = List.of(new Keyboard("英文 26 键", "{\"scheme\":0}", true));
    static final List<Keyboard> CHINESE = List.of(
        new Keyboard("26 键", "{\"scheme\":0}", false),
        new Keyboard("14 键", "{\"scheme\":0,\"key_grid\":\"fourteen_key\"}", false),
        new Keyboard("18 键", "{\"scheme\":0,\"key_grid\":\"eighteen_key\"}", false),
        new Keyboard("拼音九键", "{\"scheme\":0,\"nine_key\":true}", false),
        new Keyboard("笔画", "{\"scheme\":9}", false),
        new Keyboard("手写", "{\"scheme\":0,\"touch_keyboard_layout\":\"handwriting\"}", false),
        new Keyboard("大千注音", "{\"scheme\":6}", false),
        new Keyboard("注音九键", "{\"scheme\":6,\"touch_keyboard_layout\":\"nine_key\"}", false));
    static final List<Keyboard> JAPANESE = List.of(
        new Keyboard("日语九键", "{\"scheme\":3,\"touch_keyboard_layout\":\"nine_key\"}", false),
        new Keyboard("日语罗马字", "{\"scheme\":3}", false));
    static final List<Keyboard> KOREAN = List.of(new Keyboard("韩文", "{\"scheme\":4}", false));

    /**
     * 每种键盘在它显示的文字所属语言下各一遍（决策 D49）：英文键盘 en-US；中文键盘（含 123、#+= 层）zh-CN 和 zh-TW，标点只有这两种字形；日文 ja-JP、韩文 ko-KR，它们的标点不出这两种之外，但汉字标签和谚文有自己的字形。
     */
    static final List<LocalePass> PASSES = List.of(
        new LocalePass("en", ENGLISH, "en-US", GlyphClass.DEF),
        new LocalePass("zh-cn", CHINESE, "zh-CN", GlyphClass.SC),
        new LocalePass("zh-tw", CHINESE, "zh-TW", GlyphClass.TW),
        new LocalePass("ja", JAPANESE, "ja-JP", GlyphClass.JP),
        new LocalePass("ko", KOREAN, "ko-KR", GlyphClass.KR));

    /** 手机上真实会有的列表：第一个中日韩语言决定字形，前面的英文、法文不挡；没有中日韩语言时同英文。都在模拟器上量过。 */
    static final List<ListRow> LISTS = List.of(
        new ListRow("en-US,zh-TW", GlyphClass.TW),
        new ListRow("ko-KR,zh-TW", GlyphClass.KR),
        new ListRow("fr-FR,zh-TW", GlyphClass.TW),
        new ListRow("zh-CN,zh-TW", GlyphClass.SC),
        new ListRow("ja-JP,zh-CN", GlyphClass.JP),
        new ListRow("fr-FR", GlyphClass.DEF));

    private static final int[] WIDTHS_DP = {411, 320};
    /** 字母层、123 层、#+= 层。 */
    private static final String[] LAYERS = {"字母层", "123 层", "#+= 层"};

    private final Instrumentation test;
    private final List<LocalePass> passes;
    private final List<String> problems = new ArrayList<>();
    private final Map<GlyphClass, String> references = new EnumMap<>(GlyphClass.class);
    /** 大小相同、只有墨迹上下沿随字形变了的组，打出来备查。 */
    private final List<String> inkShifts = new ArrayList<>();
    private Class<?> type;
    private Object service;
    private LocaleContext base;

    private KeyFaceLocaleChecks(Instrumentation test, List<LocalePass> passes) {
        this.test = test;
        this.passes = passes;
    }

    static void verify(Instrumentation test) throws Exception { verify(test, null); }

    /** {@code override} 不为空时代替 {@link #PASSES}（{@code -e face_locales}，只在本机试用）。 */
    static void verify(Instrumentation test, String override) throws Exception {
        new KeyFaceLocaleChecks(test, override == null || override.isEmpty() ? PASSES : parse(override)).run();
    }

    /**
     * {@code -e face_locales} 的格式：几遍用分号隔开，每遍是「键盘/语言列表/字形」，键盘是 english、chinese、japanese、korean 或 all，例如 {@code chinese/en-US,zh-TW/TW;korean/ko-KR/KR}。
     */
    static List<LocalePass> parse(String override) {
        List<LocalePass> parsed = new ArrayList<>();
        for (String entry : override.split(";")) {
            String[] parts = entry.trim().split("/");
            if (parts.length != 3) throw new IllegalArgumentException("face_locales entry must be keyboards/locales/class: " + entry);
            List<Keyboard> keyboards = switch (parts[0]) {
                case "english" -> ENGLISH;
                case "chinese" -> CHINESE;
                case "japanese" -> JAPANESE;
                case "korean" -> KOREAN;
                case "all" -> concat(ENGLISH, CHINESE, JAPANESE, KOREAN);
                default -> throw new IllegalArgumentException("unknown keyboard set " + parts[0]);
            };
            parsed.add(new LocalePass(parts[0] + "@" + parts[1], keyboards, parts[1], GlyphClass.valueOf(parts[2])));
        }
        return parsed;
    }

    @SafeVarargs
    private static List<Keyboard> concat(List<Keyboard>... sets) {
        List<Keyboard> all = new ArrayList<>();
        for (List<Keyboard> set : sets) all.addAll(set);
        return all;
    }

    private void run() throws Exception {
        long started = System.nanoTime();
        premises();
        Activity activity = test.startActivitySync(new Intent().setClassName(test.getTargetContext(),
            "app.msime.android.home.HomeActivity").addFlags(Intent.FLAG_ACTIVITY_NEW_TASK | Intent.FLAG_ACTIVITY_CLEAR_TASK));
        AtomicReference<Throwable> failure = new AtomicReference<>();
        FrameLayout[] holder = new FrameLayout[1];
        // 键盘、宽度、键层、角色 → 第一次见到它的那一遍和那时的参数。
        Map<String, String[]> seen = new LinkedHashMap<>();
        try {
            onMain(failure, () -> holder[0] = create(activity, passes.get(0).locales()));
            for (LocalePass pass : passes) {
                onMain(failure, () -> base.use(pass.locales()));
                for (Keyboard keyboard : pass.keyboards()) for (int widthDp : WIDTHS_DP) for (String layer : LAYERS) {
                    if (failure.get() != null) break;
                    // 每种状态单独在主线程上跑一次，中间把主线程让出来，免得被判成无响应。
                    onMain(failure, () -> {
                        String where = pass.id() + " " + keyboard.name() + " " + widthDp + "dp " + layer;
                        show(holder[0], keyboard, widthDp, layer, true);
                        inspect(pass, keyboard.name() + " " + widthDp + "dp " + layer, where, seen);
                    });
                }
            }
            switchLocale(failure, holder);
        } finally {
            test.runOnMainSync(() -> { if (service != null) destroy(); });
            test.runOnMainSync(activity::finish);
            for (int waited = 0; waited < 50 && !activity.isDestroyed(); waited++) Thread.sleep(100);
            test.waitForIdleSync();
        }
        if (failure.get() != null) throw new AssertionError("键面语言检查没跑完：" + failure.get(), failure.get());
        for (String shift : inkShifts) System.out.println("key face locales: ink extent " + shift);
        System.out.println("key face locales: " + passes.size() + " passes, " + LISTS.size() + " lists, " + inkShifts.size()
            + " ink-extent shifts, " + problems.size() + " problems, " + (System.nanoTime() - started) / 1_000_000 + " ms");
        for (String problem : problems) System.out.println("key face locales: problem " + problem);
        if (!problems.isEmpty()) {
            List<String> shown = problems.subList(0, Math.min(problems.size(), 25));
            throw new AssertionError(problems.size() + " 处键面语言问题：" + String.join("；", shown));
        }
    }

    /** 字形层面的前提：只量字，不建键盘。 */
    private void premises() {
        for (GlyphClass glyphs : GlyphClass.values()) references.put(glyphs, fingerprint(paint(Typeface.DEFAULT, REFERENCE.get(glyphs))));
        // 英文同简体；简体、繁体、日文、韩文两两不同，否则这台机器上分不出它们，后面的检查都不成立。
        if (!references.get(GlyphClass.DEF).equals(references.get(GlyphClass.SC)))
            problems.add("英文和简体的字形应相同：" + diff(references.get(GlyphClass.DEF), references.get(GlyphClass.SC)));
        GlyphClass[] distinct = {GlyphClass.SC, GlyphClass.TW, GlyphClass.JP, GlyphClass.KR};
        for (int a = 0; a < distinct.length; a++) for (int b = a + 1; b < distinct.length; b++)
            if (references.get(distinct[a]).equals(references.get(distinct[b])))
                problems.add(distinct[a] + " 和 " + distinct[b] + " 在这台机器上画出同样的字形，分不出这两种语言");
        for (ListRow row : LISTS) {
            String got = fingerprint(paint(Typeface.DEFAULT, row.locales()));
            GlyphClass drawn = classify(got);
            if (drawn != row.expects() && !(row.expects() == GlyphClass.DEF && drawn == GlyphClass.SC))
                problems.add("语言列表 " + row.locales() + " 应画 " + row.expects() + " 字形，画的是 " + drawn);
        }
        for (LocalePass pass : passes) {
            GlyphClass drawn = classify(fingerprint(paint(Typeface.DEFAULT, pass.locales())));
            if (drawn != pass.expects() && !(pass.expects() == GlyphClass.DEF && drawn == GlyphClass.SC))
                problems.add(pass.id() + "（" + pass.locales() + "）应画 " + pass.expects() + " 字形，画的是 " + drawn);
        }
        // 1000 像素量的墨迹框已经准了：与 2000 像素量的缩小一半相差不到 1 像素（0.001 个字号）。100 像素量的框比整像素取整差得更多（小字号有微调，2026-12-04 量到「，」的右沿差 0.014 个字号），这是内容域改用 1000 像素量的原因，打出来备查。
        for (GlyphClass glyphs : new GlyphClass[] {GlyphClass.SC, GlyphClass.TW}) {
            Paint paint = paint(Typeface.DEFAULT, REFERENCE.get(glyphs));
            float worst = 0;
            for (String text : PROBES) {
                Rect at = bounds(paint, text, PROBE_PX), twice = bounds(paint, text, 2 * PROBE_PX), small = bounds(paint, text, PROBE_PX / 10);
                int[] a = {at.left, at.top, at.right, at.bottom};
                float[] b = {twice.left / 2f, twice.top / 2f, twice.right / 2f, twice.bottom / 2f};
                int[] c = {small.left * 10, small.top * 10, small.right * 10, small.bottom * 10};
                for (int i = 0; i < 4; i++) {
                    if (Math.abs(a[i] - b[i]) > 1)
                        problems.add(glyphs + "「" + text + "」1000 像素的墨迹框 " + at + " 与 2000 像素的一半 " + twice + " 差过 1 像素");
                    worst = Math.max(worst, Math.abs(a[i] - c[i]) / PROBE_PX);
                }
            }
            System.out.println("key face locales: " + glyphs + " 100 px ink boxes differ from 1000 px by up to " + worst + " em");
        }
    }

    /** 这个画笔下几个分辨字的墨迹框，1000 像素。 */
    private static String fingerprint(Paint paint) {
        StringBuilder out = new StringBuilder();
        for (String text : PROBES) out.append(text).append(bounds(paint, text, PROBE_PX).toShortString()).append(' ');
        return out.toString();
    }

    private static Rect bounds(Paint paint, String text, float sizePx) {
        paint.setTextSize(sizePx);
        Rect rect = new Rect();
        paint.getTextBounds(text, 0, text.length(), rect);
        return rect;
    }

    private static Paint paint(Typeface typeface, String locales) {
        Paint paint = new Paint(Paint.ANTI_ALIAS_FLAG);
        paint.setTypeface(typeface);
        paint.setTextLocales(LocaleList.forLanguageTags(locales));
        return paint;
    }

    /** 和哪一种参照相同；简体和英文相同时算简体，都不同时为 {@code null}。 */
    private GlyphClass classify(String fingerprint) {
        for (GlyphClass glyphs : new GlyphClass[] {GlyphClass.SC, GlyphClass.TW, GlyphClass.JP, GlyphClass.KR})
            if (references.get(glyphs).equals(fingerprint)) return glyphs;
        return null;
    }

    private static String diff(String a, String b) { return a + " ≠ " + b; }

    /**
     * 这一屏的每个键组：拿到的是不是整份列表，画笔画出的字形是不是与直接设这份列表的画笔相同；参数记下来，同一种键盘在别的语言下见过时必须完全相同。
     */
    private void inspect(LocalePass pass, String state, String where, Map<String, String[]> seen) throws Exception {
        String expected = LocaleList.forLanguageTags(pass.locales()).toLanguageTags();
        for (Map.Entry<?, ?> entry : groups().entrySet()) {
            Object role = entry.getKey(), group = entry.getValue();
            Object environment = call(group, "environment");
            String locales = (String) call(environment, "textLocales");
            Object measurer = call(group, "measurer");
            if (!expected.equals(locales) || !expected.equals(call(measurer, "textLocales"))) {
                problems.add(where + "：" + role + " 的语言列表是 " + locales + "，应是 " + expected);
                continue;
            }
            Paint main = (Paint) measurer.getClass().getMethod("paint", slotClass()).invoke(measurer, slot("MAIN"));
            if (!fingerprint(main).equals(fingerprint(paint(main.getTypeface(), pass.locales()))))
                problems.add(where + "：" + role + " 的画笔画出的字形与直接设 " + pass.locales() + " 的画笔不同");
            Object params = call(group, "params");
            if (params == null) continue;
            String key = state + " " + role;
            String[] first = seen.get(key);
            String sizes = sizes(params), ink = inkExtent(params);
            if (first == null) {
                seen.put(key, new String[] {pass.locales(), sizes, ink});
            } else if (!first[1].equals(sizes)) {
                problems.add(key + "：大小在 " + first[0] + " 和 " + pass.locales() + " 下不同（" + first[1] + " / " + sizes
                    + "），内容域里字形不同的字：" + variantTexts(call(group, "domain"), first[0], pass.locales(), main.getTypeface()));
            } else if (!first[2].equals(ink)) {
                // 墨迹上下沿随字形差一点：汉字标签的繁体、日文字形比简体略高或略低（量过最多 0.03 个字号），字号不变，基线跟着墨迹挪不到 1 像素。只记下来，不算问题。
                inkShifts.add(key + " " + first[0] + "→" + pass.locales() + " " + first[2] + "→" + ink + " "
                    + variantTexts(call(group, "domain"), first[0], pass.locales(), main.getTypeface()));
            }
        }
    }

    /**
     * 组的大小：退让方式、主标签的字号、左移和标签区，两个提示的字号和离边距离，图标大小。不含墨迹的上下沿（{@code inkTopPx}、{@code inkBottomPx}），那是字形的形状，见 {@link #inkExtent}。
     */
    private static String sizes(Object params) throws Exception {
        Object main = call(params, "main");
        StringBuilder out = new StringBuilder().append(call(params, "strategy")).append(" main ").append(call(main, "sizePx"))
            .append(' ').append(call(main, "shiftXPx")).append(' ').append(call(main, "boxTopPx")).append(' ')
            .append(call(main, "boxBottomInsetPx"));
        for (String name : new String[] {"topRight", "bottom"}) {
            Object hint = call(params, name);
            out.append(' ').append(name).append(' ');
            if (hint == null) out.append('-');
            else out.append(call(hint, "sizePx")).append(' ').append(call(hint, "insetPx")).append(' ').append(call(hint, "insetXPx"));
        }
        return out.append(" icon ").append(call(params, "iconPx")).toString();
    }

    /** 主标签墨迹的上下沿（像素，相对基线）。 */
    private static String inkExtent(Object params) throws Exception {
        Object main = call(params, "main");
        return call(main, "inkTopPx") + ".." + call(main, "inkBottomPx");
    }

    /** 内容域里在两份列表下墨迹框不同的字：组的参数随语言变了时，是它们之一定的字号。 */
    @SuppressWarnings("unchecked")
    private static String variantTexts(Object domain, String a, String b, Typeface typeface) throws Exception {
        Map<Object, List<String>> texts = (Map<Object, List<String>>) call(domain, "texts");
        Paint first = paint(typeface, a), second = paint(typeface, b);
        List<String> differ = new ArrayList<>();
        for (Map.Entry<Object, List<String>> entry : texts.entrySet())
            for (String text : entry.getValue())
                if (!bounds(first, text, PROBE_PX).equals(bounds(second, text, PROBE_PX))) differ.add(entry.getKey() + "「" + text + "」");
        return differ.isEmpty() ? "无" : String.join(" ", differ);
    }

    /**
     * 换语言：在 en-US 下建好 26 键，只换输入法配置里的语言列表、不重建键行，渲染一次；所有键组都应换成了 zh-TW 的画笔，底行这些建键行时不换的组也一样。
     */
    private void switchLocale(AtomicReference<Throwable> failure, FrameLayout[] holder) {
        if (failure.get() != null) return;
        Keyboard keyboard = CHINESE.get(0);
        onMain(failure, () -> {
            base.use("en-US");
            show(holder[0], keyboard, WIDTHS_DP[0], LAYERS[0], true);
            base.use("zh-TW");
            show(holder[0], keyboard, WIDTHS_DP[0], LAYERS[0], false);
            String expected = LocaleList.forLanguageTags("zh-TW").toLanguageTags();
            int bottomRow = 0;
            for (Map.Entry<?, ?> entry : groups().entrySet()) {
                Object role = entry.getKey();
                Object measurer = call(entry.getValue(), "measurer");
                if (!expected.equals(call(measurer, "textLocales")))
                    problems.add("换语言后 " + role + " 仍用 " + call(measurer, "textLocales") + " 的画笔（没有重建键行）");
                if ("BOTTOM_ROW".equals(String.valueOf(call(role, "lifetime")))) bottomRow++;
            }
            if (bottomRow == 0) problems.add("换语言检查没有见到底行的键组");
        });
    }

    private Map<?, ?> groups() throws Exception {
        Object faces = field(type, "imeKeyFaces").get(service);
        return (Map<?, ?>) method(faces.getClass(), "groups").invoke(faces);
    }

    private Class<?> slotClass() throws Exception {
        return test.getTargetContext().getClassLoader().loadClass("app.msime.android.KeyFaceSlot");
    }

    @SuppressWarnings({"unchecked", "rawtypes"})
    private Object slot(String name) throws Exception { return Enum.valueOf((Class) slotClass(), name); }

    private static Object call(Object target, String name) throws Exception {
        return method(target.getClass(), name).invoke(target);
    }

    private interface Step { void run() throws Exception; }

    private void onMain(AtomicReference<Throwable> failure, Step step) {
        test.runOnMainSync(() -> {
            try { step.run(); }
            catch (Exception | AssertionError error) { if (failure.get() == null) failure.set(error); }
        });
    }

    /**
     * 离屏输入法服务的基础上下文：资源取自一个按语言列表建的配置上下文，检查可以随时换掉它，模拟系统换了语言而服务和键行都还在。其余一切照目标应用的上下文。
     */
    private static final class LocaleContext extends ContextWrapper {
        private Resources resources;

        LocaleContext(Context target) { super(target); }

        void use(String locales) {
            Configuration config = new Configuration(getBaseContext().getResources().getConfiguration());
            config.setLocales(LocaleList.forLanguageTags(locales));
            resources = getBaseContext().createConfigurationContext(config).getResources();
        }

        @Override public Resources getResources() { return resources == null ? super.getResources() : resources; }
    }

    private FrameLayout create(Activity activity, String locales) throws Exception {
        Context target = test.getTargetContext();
        base = new LocaleContext(target);
        base.use(locales);
        type = target.getClassLoader().loadClass("app.msime.android.MSIMEInputService");
        service = type.getConstructor().newInstance();
        method(ContextWrapper.class, "attachBaseContext", Context.class).invoke(service, base);
        type.getMethod("onCreate").invoke(service);
        View root = (View) type.getMethod("onCreateInputView").invoke(service);
        if (root.getParent() instanceof ViewGroup parent) parent.removeView(root);
        FrameLayout holder = new FrameLayout(activity);
        holder.addView(root, new FrameLayout.LayoutParams(1, ViewGroup.LayoutParams.WRAP_CONTENT));
        activity.setContentView(holder);
        return holder;
    }

    private void destroy() {
        try { type.getMethod("onDestroy").invoke(service); }
        catch (ReflectiveOperationException ignored) { /* 清理离屏服务。 */ }
        for (Field member : type.getDeclaredFields()) {
            if (!ExecutorService.class.isAssignableFrom(member.getType())) continue;
            try { member.setAccessible(true); ((ExecutorService) member.get(service)).shutdownNow(); }
            catch (ReflectiveOperationException ignored) { /* 清理工作线程。 */ }
        }
        service = null;
    }

    /** 按引擎视图和键层渲染一次，量到 {@code widthDp} 宽并画一遍；{@code rebuild} 为假时不重建键行（换语言检查）。 */
    private void show(FrameLayout holder, Keyboard keyboard, int widthDp, String layer, boolean rebuild) throws Exception {
        ClassLoader loader = test.getTargetContext().getClassLoader();
        if (rebuild) {
            field(type, "view").set(service, new JSONObject(keyboard.view()));
            field(type, "dedicatedEnglish").set(service, keyboard.english());
            Class<?> layers = loader.loadClass("app.msime.android.KeyboardLayout$Layer");
            field(type, "keyboardLayer").set(service, layers.getField(layer.equals(LAYERS[0]) ? "LETTERS" : "SYMBOLS").get(null));
            Object letters = field(type, "imeLetterRows").get(service);
            field(letters.getClass(), "moreSymbols").set(letters, layer.equals(LAYERS[2]));
            method(letters.getClass(), "rebuildKeyRows").invoke(letters);
        }
        method(type, "render").invoke(service);
        View root = holder.getChildAt(0);
        int width = Math.round(widthDp * test.getTargetContext().getResources().getDisplayMetrics().density);
        root.getLayoutParams().width = width;
        root.measure(View.MeasureSpec.makeMeasureSpec(width, View.MeasureSpec.EXACTLY),
            View.MeasureSpec.makeMeasureSpec(0, View.MeasureSpec.UNSPECIFIED));
        root.layout(0, 0, width, root.getMeasuredHeight());
        android.graphics.Bitmap bitmap = android.graphics.Bitmap.createBitmap(Math.max(1, width),
            Math.max(1, root.getMeasuredHeight()), android.graphics.Bitmap.Config.ARGB_8888);
        root.draw(new android.graphics.Canvas(bitmap));
        bitmap.recycle();
    }

    private static Field field(Class<?> type, String name) throws Exception {
        for (Class<?> at = type; at != null; at = at.getSuperclass()) {
            try {
                Field field = at.getDeclaredField(name);
                field.setAccessible(true);
                return field;
            } catch (NoSuchFieldException ignored) { /* 往父类找。 */ }
        }
        throw new NoSuchFieldException(name);
    }

    private static Method method(Class<?> type, String name, Class<?>... parameters) throws Exception {
        for (Class<?> at = type; at != null; at = at.getSuperclass()) {
            try {
                Method method = at.getDeclaredMethod(name, parameters);
                method.setAccessible(true);
                return method;
            } catch (NoSuchMethodException ignored) { /* 往父类找。 */ }
        }
        throw new NoSuchMethodException(name);
    }
}
