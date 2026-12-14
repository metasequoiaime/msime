package app.msime.android.test;

import android.app.Activity;
import android.app.Instrumentation;
import android.content.Context;
import android.content.ContextWrapper;
import android.content.Intent;
import android.content.SharedPreferences;
import android.view.View;
import android.view.ViewGroup;
import android.widget.FrameLayout;
import java.lang.reflect.Field;
import java.lang.reflect.Method;
import java.util.ArrayList;
import java.util.HashMap;
import java.util.List;
import java.util.Map;
import java.util.TreeMap;
import java.util.concurrent.ExecutorService;
import java.util.concurrent.atomic.AtomicReference;
import org.json.JSONObject;

/**
 * 真实键盘上的键组：离屏建一个输入法服务，按引擎视图依次画各种键盘（26 键、14/18 键、拼音九键、笔画、大千注音、注音九键、日语九键、韩文），每种在 411/360/320/240 dp 宽下各画字母层空闲、字母层组字和 123 层三种状态，每次都走一遍渲染。检查两件事：
 *
 * <ul>
 * <li>键画上的字都在它的组列出来的内容域里（{@code KeyFaceGroup.strayCount} 不增加）：列表漏了的字要等画上时才补进组，键会在打字中途变小。</li>
 * <li>作用相同的键一样大：角色表里没写明有意宽窄不一（{@code KeyFaceRole.mixedWidths}）的组，最宽和最窄、最高和最矮的键都差不过一成五。全组按最小的键格定字号，差得多时大键上的字显得小。</li>
 * <li>设置页的键盘缩略图（{@code KeyboardMiniature}）画的就是这副键盘：26 键、14 键、18 键和拼音九键在 411、360、320 dp 宽的字母层空闲时（26、14、18 键再加一遍打开数字行的），按同样的设置、同样的宽排出缩略图，每个键帽框都与真键盘上的一个键差不过 1 px，没有对不上的键；同一角色的组字号和图标边长相同；候选行那一条与键盘的顶栏一样高（差不过 1 px）。</li>
 * <li>带提示的键（{@code KeyHintButton} 和它的子类：字母键、九键、底行的句号、文本编辑面板的全选）都在键组里：提示只由键组画，键组之外的键不再有自己的排法，漏放进组的键会丢掉角标和底部提示。整棵输入视图都查，包括建好后藏着的面板。</li>
 * </ul>
 *
 * <p>只看产品自己建的组；{@link KeyFaceGroupChecks} 的合成键会有意换上列表外的字，所以这里先跑、按前后的计数差判断。
 */
final class KeyFaceLayoutChecks {
    private static final int[] WIDTHS_DP = {411, 360, 320, 240};
    private static final float MAX_SPREAD = 1.15f;
    /** 名字、引擎视图（与按键放得下的检查同一组）。scheme：0 全拼，3 日文，4 韩文，6 注音，9 笔画。 */
    private static final String[][] LAYOUTS = {
        {"26 键", "{\"scheme\":0}"},
        {"14 键", "{\"scheme\":0,\"key_grid\":\"fourteen_key\"}"},
        {"18 键", "{\"scheme\":0,\"key_grid\":\"eighteen_key\"}"},
        {"拼音九键", "{\"scheme\":0,\"nine_key\":true}"},
        {"笔画", "{\"scheme\":9}"},
        {"大千注音", "{\"scheme\":6}"},
        {"注音九键", "{\"scheme\":6,\"touch_keyboard_layout\":\"nine_key\"}"},
        {"日语九键", "{\"scheme\":3,\"touch_keyboard_layout\":\"nine_key\"}"},
        {"韩文", "{\"scheme\":4}"},
    };
    /** 再打开数字行比一遍缩略图的布局。 */
    private static final List<String> NUMBER_ROW_LAYOUTS = List.of("26 键", "14 键", "18 键");

    private final Instrumentation test;
    private final List<String> problems = new ArrayList<>();
    /** 每个角色见过的最大键格差（宽、高），打印出来供核对角色表。 */
    private final Map<String, float[]> spreads = new TreeMap<>();
    private Class<?> type;
    private Object service;

    private KeyFaceLayoutChecks(Instrumentation test) { this.test = test; }

    static void verify(Instrumentation test) throws Exception { new KeyFaceLayoutChecks(test).run(); }

    private void run() throws Exception {
        Activity activity = test.startActivitySync(new Intent().setClassName(test.getTargetContext(),
            "app.msime.android.home.HomeActivity").addFlags(Intent.FLAG_ACTIVITY_NEW_TASK | Intent.FLAG_ACTIVITY_CLEAR_TASK));
        AtomicReference<Throwable> failure = new AtomicReference<>();
        // 每种状态单独在主线程上跑一次，中间把主线程让出来：一次跑完一百多种状态会挡住输入事件，被系统判成无响应。
        FrameLayout[] holder = new FrameLayout[1];
        int[] strays = new int[1];
        boolean[] numberRowBefore = new boolean[1];
        // 服务把画过的布局记进共享偏好，下次新建的服务在引擎视图到之前按它建键行；这里最后画的是韩文，不放回去的话，后面的套件新建的服务会先建出韩文键行（底行没有逗号滑动）。
        SharedPreferences hints = test.getTargetContext().getSharedPreferences("keyboard-layout-hint", Context.MODE_PRIVATE);
        Map<String, ?> savedHints = new HashMap<>(hints.getAll());
        try {
            onMain(failure, () -> {
                holder[0] = create(activity);
                numberRowBefore[0] = field(type, "numberRowEnabled").getBoolean(service);
                strays[0] = strayCount();
            });
            for (String[] layout : LAYOUTS) {
                for (int widthDp : WIDTHS_DP) {
                    for (String state : new String[] {"空闲", "组字", "123 层", "数字行"}) {
                        if (failure.get() != null) break;
                        // 数字行只画在 26、14、18 键上（KeyboardLayout.drawsNumberRow）。
                        if (state.equals("数字行") && !NUMBER_ROW_LAYOUTS.contains(layout[0])) continue;
                        onMain(failure, () -> {
                            String where = layout[0] + " " + widthDp + "dp " + state;
                            JSONObject view = new JSONObject(layout[1]);
                            if (state.equals("组字")) view.put("editing_text", "a");
                            boolean digits = state.equals("数字行");
                            field(type, "numberRowEnabled").setBoolean(service, digits || numberRowBefore[0]);
                            show(holder[0], view, widthDp, state.equals("123 层"));
                            int now = strayCount();
                            if (now != strays[0])
                                problems.add(where + "：" + (now - strays[0]) + " 段字不在键组的内容域里（见 logcat 的 key face list misses）");
                            strays[0] = now;
                            inspect(where);
                            ungrouped(where, holder[0].getChildAt(0));
                            if (state.equals("空闲") || digits)
                                compareMiniature(where, layout[0], widthDp, digits, holder[0].getChildAt(0));
                        });
                    }
                }
            }
        } finally {
            test.runOnMainSync(() -> { if (service != null) destroy(); });
            test.runOnMainSync(activity::finish);
            restore(hints, savedHints);
            // 等这个界面真的关掉、失焦事件派完再返回：随后的检查会长时间占着主线程，失焦事件排在后面超过 5 秒就被判成无响应。
            for (int waited = 0; waited < 50 && !activity.isDestroyed(); waited++) Thread.sleep(100);
            test.waitForIdleSync();
        }
        if (failure.get() != null) throw new AssertionError("键组布局检查没跑完：" + failure.get(), failure.get());
        for (Map.Entry<String, float[]> entry : spreads.entrySet())
            System.out.println("key face spread " + entry.getKey() + " width ×" + entry.getValue()[0] + " height ×"
                + entry.getValue()[1]);
        if (!problems.isEmpty()) {
            List<String> shown = problems.subList(0, Math.min(problems.size(), 25));
            throw new AssertionError(problems.size() + " 处键组问题：" + String.join("；", shown));
        }
    }

    private interface Step { void run() throws Exception; }

    /** 把共享偏好放回跑之前的内容（这个文件里只有整数和字符串）。 */
    private static void restore(SharedPreferences preferences, Map<String, ?> saved) {
        SharedPreferences.Editor editor = preferences.edit().clear();
        for (Map.Entry<String, ?> entry : saved.entrySet()) {
            if (entry.getValue() instanceof Integer value) editor.putInt(entry.getKey(), value);
            else if (entry.getValue() instanceof String value) editor.putString(entry.getKey(), value);
        }
        editor.commit();
    }

    /** 在主线程上跑一步，出错时记下第一个错误。 */
    private void onMain(AtomicReference<Throwable> failure, Step step) {
        test.runOnMainSync(() -> {
            try { step.run(); }
            catch (Exception | AssertionError error) { if (failure.get() == null) failure.set(error); }
        });
    }

    /** 新建一个离屏输入法服务，键盘放进一个可改宽度的容器。 */
    private FrameLayout create(Activity activity) throws Exception {
        Context target = test.getTargetContext();
        type = target.getClassLoader().loadClass("app.msime.android.MSIMEInputService");
        service = type.getConstructor().newInstance();
        method(ContextWrapper.class, "attachBaseContext", Context.class).invoke(service, target);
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

    /** 按引擎视图和键层重建键行和底行、走一遍渲染，量到 {@code widthDp} 宽。 */
    private void show(FrameLayout holder, JSONObject view, int widthDp, boolean symbols) throws Exception {
        field(type, "view").set(service, view);
        Class<?> layer = test.getTargetContext().getClassLoader().loadClass("app.msime.android.KeyboardLayout$Layer");
        field(type, "keyboardLayer").set(service, layer.getField(symbols ? "SYMBOLS" : "LETTERS").get(null));
        Object letters = field(type, "imeLetterRows").get(service);
        method(letters.getClass(), "rebuildKeyRows").invoke(letters);
        method(type, "render").invoke(service);
        View root = holder.getChildAt(0);
        int width = Math.round(widthDp * test.getTargetContext().getResources().getDisplayMetrics().density);
        root.getLayoutParams().width = width;
        int widthSpec = View.MeasureSpec.makeMeasureSpec(width, View.MeasureSpec.EXACTLY);
        int heightSpec = View.MeasureSpec.makeMeasureSpec(0, View.MeasureSpec.UNSPECIFIED);
        root.measure(widthSpec, heightSpec);
        root.layout(0, 0, width, root.getMeasuredHeight());
        // 画一遍：键在绘制前核对自己的字在不在内容域里（KeyFaceRenderer）。
        android.graphics.Bitmap bitmap = android.graphics.Bitmap.createBitmap(Math.max(1, width),
            Math.max(1, root.getMeasuredHeight()), android.graphics.Bitmap.Config.ARGB_8888);
        root.draw(new android.graphics.Canvas(bitmap));
        bitmap.recycle();
    }

    /** 角色表里应当一样大的组：最宽和最窄、最高和最矮的键差不过一成五。 */
    private void inspect(String where) throws Exception {
        Object faces = field(type, "imeKeyFaces").get(service);
        Map<?, ?> groups = (Map<?, ?>) method(faces.getClass(), "groups").invoke(faces);
        for (Map.Entry<?, ?> entry : groups.entrySet()) {
            Object role = entry.getKey();
            float[] spread = (float[]) entry.getValue().getClass().getMethod("spread").invoke(entry.getValue());
            if (spread[0] == 0) continue;
            float[] seen = spreads.computeIfAbsent(String.valueOf(role), name -> new float[2]);
            seen[0] = Math.max(seen[0], spread[0]);
            seen[1] = Math.max(seen[1], spread[1]);
            Object mixed = role.getClass().getMethod("mixedWidths").invoke(role);
            if (mixed == null && (spread[0] > MAX_SPREAD || spread[1] > MAX_SPREAD)) {
                int[] range = (int[]) entry.getValue().getClass().getMethod("cellRange").invoke(entry.getValue());
                problems.add(where + "：" + role + " 的键宽窄不一（宽 " + range[0] + "–" + range[1] + " px ×" + spread[0]
                    + "，高 " + range[2] + "–" + range[3] + " px ×" + spread[1] + "）");
            }
        }
    }

    /**
     * 设置页的键盘缩略图与这副真键盘逐键对照（见类说明）。缩略图按服务此刻的共享偏好读设置（{@code KeyboardMiniatureSettings.read}），按真键盘的宽排；键帽框都换算到键区左上角（真键盘的 {@code keyRows}，缩略图的候选行下沿）。
     */
    private void compareMiniature(String where, String layoutName, int widthDp, boolean numberRow, View root) throws Exception {
        String kindName = switch (layoutName) {
            case "26 键" -> "TWENTY_SIX";
            case "14 键", "18 键" -> "FOURTEEN";
            case "拼音九键" -> "NINE";
            default -> null;
        };
        if (kindName == null || widthDp < 320) return;
        boolean eighteen = layoutName.equals("18 键");
        Context target = test.getTargetContext();
        ClassLoader loader = target.getClassLoader();
        JSONObject snapshot = (JSONObject) field(type, "preferencesSnapshot").get(service);
        JSONObject preferences = snapshot == null ? null : snapshot.optJSONObject("preferences");
        // 离屏的服务没有偏好快照，也就没应用过偏好：释义按「没有偏好」关着（applyCandidateGlossPreference）。缩略图照这副键盘的设置读。
        if (preferences == null) preferences = new JSONObject().put("candidate_english_gloss", false);
        Class<?> settingsType = loader.loadClass("app.msime.android.home.KeyboardMiniatureSettings");
        Object settings = settingsType.getMethod("read", Context.class, JSONObject.class).invoke(null, target, preferences);
        Class<?> policy = loader.loadClass("app.msime.android.home.KeyLayoutStylesPolicy");
        Class<?> kindType = loader.loadClass("app.msime.android.home.KeyLayoutStylesPolicy$Kind");
        Class<?> rowType = loader.loadClass("app.msime.android.TouchKeyStyle$Row");
        Object kind = kindType.getField(kindName).get(null);
        Object standard = rowType.getField("STANDARD").get(null);
        Object rows = policy.getMethod("keyboard", kindType, rowType, boolean.class, boolean.class)
            .invoke(null, kind, standard, numberRow, eighteen);
        Class<?> skinType = loader.loadClass("app.msime.android.KeyboardSkin");
        Object miniature = settingsType.getMethod("build", Context.class, skinType, kindType, boolean.class, rowType,
                List.class, int.class)
            .invoke(settings, target, field(type, "skin").get(service), kind, eighteen, standard, rows, root.getWidth());
        int band = (int) miniature.getClass().getMethod("topBand").invoke(miniature);
        // 键盘的顶栏：读音行、工具栏那一行（或最近复制）、候选行和补齐空白里此刻显示着的。
        int keyboardBand = 0;
        for (String name : new String[] {"candidateHeader", "shortcutToolbar", "recentClipRow", "candidateLine",
                "candidateHeightSpacer"}) {
            View part = (View) field(type, name).get(service);
            if (part != null && part.getVisibility() == View.VISIBLE) keyboardBand += part.getHeight();
        }
        if (Math.abs(keyboardBand - band) > 1)
            problems.add(where + "：缩略图的候选行那一条 " + band + " px，键盘的顶栏 " + keyboardBand + " px");

        // 真键盘上的键：键区（键行和底行）里看得见的按键，按键区左上角换算。
        View keyRows = (View) field(type, "keyRows").get(service);
        int[] origin = new int[2];
        keyRows.getLocationInWindow(origin);
        Class<?> press = loader.loadClass("app.msime.android.KeyboardPressButton");
        List<int[]> real = new ArrayList<>();
        List<String> realNames = new ArrayList<>();
        collectKeys(root, press, origin, real, realNames);
        boolean[] matched = new boolean[real.size()];
        List<?> miniatureKeys = (List<?>) miniature.getClass().getMethod("keys").invoke(miniature);
        // 一副键盘最少也有二十来个键（拼音九键 20 个，含左列三个符号）：少于 15 个说明缩略图没排出来，对照会空过。
        if (miniatureKeys.size() < 15) problems.add(where + "：缩略图只排出 " + miniatureKeys.size() + " 个键");
        int pairs = 0;
        for (Object key : miniatureKeys) {
            Class<?> keyType = key.getClass();
            int left = (int) keyType.getMethod("left").invoke(key);
            int top = (int) keyType.getMethod("top").invoke(key) - band;
            int right = (int) keyType.getMethod("right").invoke(key);
            int bottom = (int) keyType.getMethod("bottom").invoke(key) - band;
            Object face = keyType.getMethod("face").invoke(key);
            String name = keyType.getMethod("id").invoke(key) + "「" + face.getClass().getMethod("mainText").invoke(face) + "」";
            int best = -1;
            int bestDistance = Integer.MAX_VALUE;
            for (int index = 0; index < real.size(); index++) {
                int[] box = real.get(index);
                int distance = Math.max(Math.max(Math.abs(box[0] - left), Math.abs(box[1] - top)),
                    Math.max(Math.abs(box[2] - right), Math.abs(box[3] - bottom)));
                if (distance < bestDistance) {
                    bestDistance = distance;
                    best = index;
                }
            }
            if (best >= 0 && bestDistance <= 1) {
                matched[best] = true;
                pairs++;
                continue;
            }
            problems.add(where + "：缩略图的 " + name + " [" + left + "," + top + "," + right + "," + bottom
                + "] 在真键盘上没有对应的键" + (best < 0 ? "" : "（最近的是「" + realNames.get(best) + "」"
                + java.util.Arrays.toString(real.get(best)) + "）"));
        }
        android.util.Log.i("KeyboardMiniatureCheck", where + " matched " + pairs + " of " + miniatureKeys.size()
            + " miniature keys, keyboard has " + real.size());
        for (int index = 0; index < real.size(); index++)
            if (!matched[index]) problems.add(where + "：真键盘的「" + realNames.get(index) + "」"
                + java.util.Arrays.toString(real.get(index)) + " 在缩略图上没有");

        // 同一角色的组：主标签字号和图标边长相同。
        Object faces = field(type, "imeKeyFaces").get(service);
        Map<?, ?> keyboardGroups = (Map<?, ?>) method(faces.getClass(), "groups").invoke(faces);
        Map<?, ?> miniatureGroups = (Map<?, ?>) miniature.getClass().getMethod("groups").invoke(miniature);
        for (Map.Entry<?, ?> entry : miniatureGroups.entrySet()) {
            Object keyboardGroup = keyboardGroups.get(entry.getKey());
            if (keyboardGroup == null) continue;
            float[] expected = sizes(keyboardGroup);
            float[] actual = sizes(entry.getValue());
            if (expected == null || actual == null) continue;
            if (Math.abs(expected[0] - actual[0]) > .5f || Math.abs(expected[1] - actual[1]) > .5f)
                problems.add(where + "：" + entry.getKey() + " 缩略图字号 " + actual[0] + " px、图标 " + actual[1]
                    + " px，键盘是 " + expected[0] + " px、" + expected[1] + " px");
        }
    }

    /** 组此刻的主标签字号和图标边长（px）；还没有参数时为 null。 */
    private static float[] sizes(Object group) throws Exception {
        Object params = group.getClass().getMethod("params").invoke(group);
        if (params == null) return null;
        Object main = params.getClass().getMethod("main").invoke(params);
        return new float[] {(float) main.getClass().getMethod("sizePx").invoke(main),
            (float) params.getClass().getMethod("iconPx").invoke(params)};
    }

    /** {@code view} 下面看得见的按键，键帽框按 {@code origin}（键区左上角）换算；键区上面的工具栏按钮不算。 */
    private static void collectKeys(View view, Class<?> press, int[] origin, List<int[]> boxes, List<String> names) {
        if (view.getVisibility() != View.VISIBLE) return;
        if (press.isInstance(view) && view.getWidth() > 0 && view.getHeight() > 0) {
            int[] at = new int[2];
            view.getLocationInWindow(at);
            int left = at[0] - origin[0];
            int top = at[1] - origin[1];
            if (top >= 0) {
                boxes.add(new int[] {left, top, left + view.getWidth(), top + view.getHeight()});
                CharSequence text = view instanceof android.widget.TextView label ? label.getText() : "";
                names.add(String.valueOf(text));
            }
        }
        if (view instanceof ViewGroup group)
            for (int index = 0; index < group.getChildCount(); index++)
                collectKeys(group.getChildAt(index), press, origin, boxes, names);
    }

    /** {@code view} 和它下面所有不在键组里的带提示键，每个记一条。 */
    private void ungrouped(String where, View view) throws Exception {
        Class<?> hinted = test.getTargetContext().getClassLoader().loadClass("app.msime.android.KeyHintButton");
        if (hinted.isInstance(view) && method(hinted, "faceGroup").invoke(view) == null)
            problems.add(where + "：" + view.getClass().getSimpleName() + "「" + ((android.widget.TextView) view).getText()
                + "」不在键组里");
        if (view instanceof ViewGroup group)
            for (int index = 0; index < group.getChildCount(); index++) ungrouped(where, group.getChildAt(index));
    }

    private int strayCount() throws Exception {
        return (int) test.getTargetContext().getClassLoader().loadClass("app.msime.android.KeyFaceGroup")
            .getMethod("strayCount").invoke(null);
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
