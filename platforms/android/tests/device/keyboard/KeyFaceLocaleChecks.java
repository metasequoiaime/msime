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
import java.util.List;
import java.util.Map;
import java.util.concurrent.ExecutorService;
import java.util.concurrent.atomic.AtomicReference;
import org.json.JSONObject;

/**
 * 键面跟着输入法配置里的整份语言列表画（{@code KeyFaceEnvironment#textLocales}）：全角标点 ，。、 在简体、英文手机上靠左下，在繁体手机上居中；手机用哪一种看列表里第一个中日韩语言，排在前面的英文不挡。语言列表经配置上下文设给离屏输入法服务，和产品从输入法配置读的是同一条路，从不改进程的默认值。
 *
 * <ul>
 * <li>前提：这台机器上简体和繁体的「，」确实是两种字形，{@code en-US,zh-TW} 画的是繁体的那一种；否则下面的检查分不出对错。</li>
 * <li>整份列表：在 {@code en-US,zh-TW} 下建 26 键，产品建的每个键组都拿到了整份列表（只取第一项会画成简体的字形），画笔画出的是繁体的「，」。</li>
 * <li>换语言：只把输入法配置的语言换成 zh-CN、不重建键行，下一次渲染后所有键组（包括底行这些建键行时不换的组）都换成了新列表的画笔。画笔记的是建它时的语言，不会自己跟。</li>
 * </ul>
 *
 * <p>同一个键在两种字形下一样大、标点落在同一处由 JVM 的 {@code KeyFaceSolverSmoke.localeVariants} 逐个模板核对，画出来的墨迹中点由 {@link KeyFaceGroupChecks} 在 zh-CN 和 zh-TW 下各核对一遍。
 */
final class KeyFaceLocaleChecks {
    private static final String WHOLE_LIST = "en-US,zh-TW";
    private static final String SWITCHED = "zh-CN";
    private static final String PROBE = "，";
    private static final String KEYBOARD = "{\"scheme\":0}";
    private static final int WIDTH_DP = 411;

    private final Instrumentation test;
    private final List<String> problems = new ArrayList<>();
    private Class<?> type;
    private Object service;
    private LocaleContext base;

    private KeyFaceLocaleChecks(Instrumentation test) {
        this.test = test;
    }

    static void verify(Instrumentation test) throws Exception {
        new KeyFaceLocaleChecks(test).run();
    }

    private void run() throws Exception {
        Rect simplified = bounds(paint(Typeface.DEFAULT, "zh-CN")), traditional = bounds(paint(Typeface.DEFAULT, "zh-TW"));
        if (simplified.equals(traditional))
            throw new AssertionError("简体和繁体的「，」在这台机器上是同一种字形，分不出语言列表：" + simplified);
        if (!bounds(paint(Typeface.DEFAULT, WHOLE_LIST)).equals(traditional))
            throw new AssertionError("语言列表 " + WHOLE_LIST + " 应画繁体的「，」");
        Activity activity = test.startActivitySync(new Intent().setClassName(test.getTargetContext(),
            "app.msime.android.home.HomeActivity").addFlags(Intent.FLAG_ACTIVITY_NEW_TASK | Intent.FLAG_ACTIVITY_CLEAR_TASK));
        AtomicReference<Throwable> failure = new AtomicReference<>();
        try {
            test.runOnMainSync(() -> {
                try {
                    FrameLayout holder = create(activity, WHOLE_LIST);
                    show(holder, true);
                    inspect(WHOLE_LIST, "建键盘后");
                    // 只换输入法配置里的语言列表、不重建键行，渲染一次。
                    base.use(SWITCHED);
                    show(holder, false);
                    inspect(SWITCHED, "换语言后（没有重建键行）");
                } catch (Exception | AssertionError error) { failure.set(error); }
            });
        } finally {
            test.runOnMainSync(() -> { if (service != null) destroy(); });
            test.runOnMainSync(activity::finish);
            for (int waited = 0; waited < 50 && !activity.isDestroyed(); waited++) Thread.sleep(100);
            test.waitForIdleSync();
        }
        if (failure.get() != null) throw new AssertionError("键面语言检查没跑完：" + failure.get(), failure.get());
        if (!problems.isEmpty()) throw new AssertionError(problems.size() + " 处键面语言问题：" + String.join("；", problems));
    }

    /**
     * 这一屏的每个键组：环境和量字器拿到的是不是整份列表 {@code locales}，画笔画出的「，」是不是与直接设这份列表的画笔相同；见到了底行的组。
     */
    private void inspect(String locales, String when) throws Exception {
        String expected = LocaleList.forLanguageTags(locales).toLanguageTags();
        int bottomRow = 0;
        for (Map.Entry<?, ?> entry : groups().entrySet()) {
            Object role = entry.getKey(), group = entry.getValue();
            Object measurer = call(group, "measurer");
            if ("BOTTOM_ROW".equals(String.valueOf(call(role, "lifetime")))) bottomRow++;
            if (!expected.equals(call(call(group, "environment"), "textLocales")) || !expected.equals(call(measurer, "textLocales"))) {
                problems.add(when + " " + role + " 的语言列表是 " + call(measurer, "textLocales") + "，应是 " + expected);
                continue;
            }
            Paint main = (Paint) measurer.getClass().getMethod("paint", slotClass()).invoke(measurer, slot("MAIN"));
            if (!bounds(main).equals(bounds(paint(main.getTypeface(), locales))))
                problems.add(when + " " + role + " 的画笔画出的「，」与直接设 " + locales + " 的画笔不同");
        }
        if (bottomRow == 0) problems.add(when + "没有见到底行的键组");
    }

    /** 这个画笔下「，」的墨迹框，1000 像素。 */
    private static Rect bounds(Paint paint) {
        paint.setTextSize(1000f);
        Rect rect = new Rect();
        paint.getTextBounds(PROBE, 0, PROBE.length(), rect);
        return rect;
    }

    private static Paint paint(Typeface typeface, String locales) {
        Paint paint = new Paint(Paint.ANTI_ALIAS_FLAG);
        paint.setTypeface(typeface);
        paint.setTextLocales(LocaleList.forLanguageTags(locales));
        return paint;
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

    /** 渲染一次 26 键的字母层，量到 {@link #WIDTH_DP} 宽并画一遍；{@code rebuild} 为假时不重建键行（换语言检查）。 */
    private void show(FrameLayout holder, boolean rebuild) throws Exception {
        ClassLoader loader = test.getTargetContext().getClassLoader();
        if (rebuild) {
            field(type, "view").set(service, new JSONObject(KEYBOARD));
            field(type, "dedicatedEnglish").set(service, false);
            Class<?> layers = loader.loadClass("app.msime.android.KeyboardLayout$Layer");
            field(type, "keyboardLayer").set(service, layers.getField("LETTERS").get(null));
            Object letters = field(type, "imeLetterRows").get(service);
            field(letters.getClass(), "moreSymbols").set(letters, false);
            method(letters.getClass(), "rebuildKeyRows").invoke(letters);
        }
        method(type, "render").invoke(service);
        View root = holder.getChildAt(0);
        int width = Math.round(WIDTH_DP * test.getTargetContext().getResources().getDisplayMetrics().density);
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
