package app.msime.android.test;

import android.app.Activity;
import android.app.Instrumentation;
import android.content.Context;
import android.os.Bundle;
import android.view.inputmethod.InputConnection;
import android.widget.Button;
import java.io.File;
import java.lang.reflect.Field;
import java.lang.reflect.InvocationTargetException;
import java.lang.reflect.Method;
import java.lang.reflect.Proxy;
import java.nio.charset.StandardCharsets;
import java.nio.file.Files;
import java.util.concurrent.ExecutorService;
import org.json.JSONObject;

/** 在安装产品中创建合成原生会话，检查旧菜单操作不会把可继续输入的会话停止。 */
public final class StaleCandidateDeviceSmoke extends Instrumentation {
    private String stage = "prepare synthetic session";
    private boolean nextWord;
    private boolean sourceMarks;
    @Override public void onCreate(Bundle arguments) {
        nextWord = arguments != null && "true".equals(arguments.getString("next-word"));
        sourceMarks = arguments != null && "true".equals(arguments.getString("source-marks"));
        super.onCreate(arguments);
        start();
    }

    @Override public void onStart() {
        Bundle result = new Bundle();
        Throwable[] failure = new Throwable[1];
        runOnMainSync(() -> {
            Object service = null;
            long session = 0;
            Class<?> nativeType = null;
            try {
                ClassLoader loader = getTargetContext().getClassLoader();
                Class<?> type = loader.loadClass("app.msime.android.MSIMEInputService");
                nativeType = loader.loadClass("app.msime.android.NativeClient");
                service = type.getConstructor().newInstance();
                Method attach = android.content.ContextWrapper.class.getDeclaredMethod(
                    "attachBaseContext", android.content.Context.class);
                attach.setAccessible(true);
                attach.invoke(service, getTargetContext());
                stage = "initialize installed service";
                type.getMethod("onCreate").invoke(service);
                type.getMethod("onCreateInputView").invoke(service);
                JSONObject options = new JSONObject(new String(Files.readAllBytes(new File(
                    getTargetContext().getFilesDir(), "runtime-options.json").toPath()), StandardCharsets.UTF_8));
                options.getJSONObject("preferences").put("scheme", "quanpin")
                    .put("learning", false).put("cloud_candidates", false);
                if (nextWord) {
                    preparePrediction(options);
                    checkSinglePredictionRound(nativeType, options);
                }
                JSONObject initial = value(nativeType.getMethod("create", String.class).invoke(null, options.toString()));
                session = initial.getLong("session");
                value(nativeType.getMethod("focus", long.class, boolean.class).invoke(null, session, true));
                if (nextWord) {
                    checkPrediction(type, nativeType, service, session, options.getJSONObject("preferences"));
                    return;
                }
                Method character = nativeType.getMethod("character", long.class, int.class, boolean.class);
                JSONObject old = value(character.invoke(null, session, (int) 'n', false)).getJSONObject("view");
                old = value(character.invoke(null, session, (int) 'i', false)).getJSONObject("view");
                if (sourceMarks) {
                    // 云候选与 AI 候选的来源标记，复用这个入口（见 CandidateSourceMarkDeviceChecks）。
                    CandidateSourceMarkDeviceChecks.run(getTargetContext(), loader, type, service, old, next -> stage = next);
                    return;
                }
                JSONObject id = old.getJSONArray("candidates").getJSONObject(0).getJSONObject("id");
                field(type, "view").set(service, old);
                Object candidates = field(type, "imeCandidates").get(service);
                // 换代以后按文字找回同一个词：这里换成当前一代一定没有的文字，覆盖「找不到就只提示、不上屏」这一支（#11816）。
                JSONObject vanished = new JSONObject(old.getJSONArray("candidates").getJSONObject(0).toString());
                vanished.put("text", "旧候选已不在这一代");
                Method expanded = candidates.getClass().getDeclaredMethod("expandedCandidateButton", JSONObject.class);
                expanded.setAccessible(true);
                Button staleButton = (Button) expanded.invoke(candidates, vanished);
                Method newStrip = candidates.getClass().getDeclaredMethod("newStripCandidateButton");
                newStrip.setAccessible(true);
                stage = "候选条边缘和间隙触摸";
                CandidateTouchRowDeviceChecks.run((android.widget.LinearLayout) field(type, "candidates").get(service),
                    (Button) newStrip.invoke(candidates), (Button) newStrip.invoke(candidates));
                CandidateTouchRowDeviceChecks.runRaised(
                    (android.widget.LinearLayout) field(type, "candidates").get(service),
                    (Button) loader.loadClass("app.msime.android.KeyboardPressButton")
                        .getConstructor(Context.class).newInstance(getTargetContext()));
                Button staleStrip = (Button) newStrip.invoke(candidates);
                // 实例是 ContactCandidateButton 子类，反射查找必须使用方法声明的 KeyboardPressButton 参数。
                Method bindStrip = candidates.getClass().getDeclaredMethod("bindStripCandidateButton",
                    loader.loadClass("app.msime.android.KeyboardPressButton"), JSONObject.class,
                    JSONObject.class, int.class);
                bindStrip.setAccessible(true);
                bindStrip.invoke(candidates, staleStrip, old, vanished, 0);
                JSONObject current = value(character.invoke(null, session, (int) 'h', false)).getJSONObject("view");
                check(current.getLong("generation") != id.getLong("generation"), "generation advanced");
                field(type, "session").setLong(service, session);
                field(type, "view").set(service, current);
                field(type, "touchLayoutHint").setInt(service, 0);
                int[] writes = new int[2];
                InputConnection connection = (InputConnection) Proxy.newProxyInstance(
                    InputConnection.class.getClassLoader(), new Class<?>[] {InputConnection.class},
                    (proxy, call, arguments) -> {
                        if (call.getName().equals("commitText")) writes[0]++;
                        if (call.getName().equals("setComposingText")) writes[1]++;
                        if (call.getReturnType() == boolean.class) return true;
                        if (call.getReturnType() == int.class) return 0;
                        return null;
                    });
                field(type, "connection").set(service, connection);
                Class<?> action = loader.loadClass("app.msime.android.CandidateManagementAction");
                Method edit = type.getDeclaredMethod("editCandidate", JSONObject.class, action);
                edit.setAccessible(true);
                stage = "stale menu preserves session";
                for (Object item : action.getEnumConstants()) {
                    Throwable callbackError = null;
                    try { edit.invoke(service, id, item); }
                    catch (InvocationTargetException error) { callbackError = error.getCause(); }
                    stage = "stale menu session retained";
                    check(field(type, "session").getLong(service) == session, "stale menu stopped session");
                    stage = "stale menu callback ignored";
                    check(callbackError == null, "stale menu entered failure path");
                    check(field(type, "view").get(service) == current, "stale menu changed view");
                }
                stage = "stale expanded button preserves session";
                staleButton.performClick();
                check(field(type, "session").getLong(service) == session, "stale expanded button stopped session");
                check(field(type, "view").get(service) == current, "stale expanded button changed view");
                stage = "stale continuous strip preserves session";
                staleStrip.performClick();
                check(field(type, "session").getLong(service) == session, "stale strip stopped session");
                check(field(type, "view").get(service) == current, "stale strip changed view");
                stage = "current generation rejects a different word or source";
                JSONObject visibleRow = current.getJSONArray("candidates").getJSONObject(0);
                JSONObject wrongText = new JSONObject(visibleRow.toString()).put("text", "合成失配词面");
                int source = visibleRow.getInt("source");
                JSONObject wrongSource = new JSONObject(visibleRow.toString()).put("source", source == 0 ? 1 : 0);
                field(type, "candidatePanelOpen").setBoolean(service, true);
                ((Button) expanded.invoke(candidates, wrongText)).performClick();
                ((Button) expanded.invoke(candidates, wrongSource)).performClick();
                check(field(type, "candidatePanelOpen").getBoolean(service), "rejected selection closed panel");
                check(field(type, "session").getLong(service) == session, "rejected selection stopped session");
                check(field(type, "view").get(service) == current, "rejected selection changed view");
                check(writes[0] == 0 && writes[1] == 0, "rejected selection wrote editor");
                field(type, "candidatePanelOpen").setBoolean(service, false);
                stage = "transition rejects a string handled flag";
                Method apply = type.getDeclaredMethod("apply", String.class);
                apply.setAccessible(true);
                JSONObject transition = new JSONObject().put("view", current).put("handled", "true");
                try {
                    apply.invoke(service, new JSONObject().put("ok", true).put("value", transition).toString());
                    throw new AssertionError("string handled flag accepted");
                } catch (InvocationTargetException expected) {
                    check(expected.getCause() instanceof org.json.JSONException parse
                        && "Invalid boolean: handled".equals(parse.getMessage()), "wrong protocol field rejected");
                }
                check(writes[0] == 0 && writes[1] == 0, "malformed transition wrote editor");
                // 长按候选打开的释义卡片（#10915）取代了原来带着候选快照上屏译文的长按菜单：卡片属于打开它时的组字，组字一变就关，关掉以后它的按钮再也点不到，不会把旧组字的译文写进编辑器。
                stage = "stale gloss card closes";
                Object card = field(type, "imeGlossCard").get(service);
                Class<?> targetType = loader.loadClass("app.msime.android.ImeGlossCard$Target");
                java.lang.reflect.Constructor<?> target = targetType.getDeclaredConstructors()[0];
                target.setAccessible(true);
                JSONObject first = current.getJSONArray("candidates").getJSONObject(0);
                Method open = card.getClass().getDeclaredMethod("open", targetType);
                open.setAccessible(true);
                Method visible = card.getClass().getDeclaredMethod("visible");
                visible.setAccessible(true);
                Method sync = card.getClass().getDeclaredMethod("sync");
                sync.setAccessible(true);
                check((Boolean) open.invoke(card, target.newInstance(first.getString("text"), first.getString("text"),
                    first.optInt("source", 0), first, first.getJSONObject("id"), "")), "gloss card opened");
                check((Boolean) visible.invoke(card), "gloss card visible");
                field(type, "view").set(service, old);
                sync.invoke(card);
                check(!(Boolean) visible.invoke(card), "gloss card outlived its composition");
                field(type, "view").set(service, current);
                check(field(type, "session").getLong(service) == session, "stale gloss card stopped session");
                stage = "stale spelling preserves session";
                Object rows = field(type, "imeLayoutRows").get(service);
                Method spelling = rows.getClass().getDeclaredMethod("chooseNineKeySpelling", long.class, long.class, int.class);
                spelling.setAccessible(true);
                spelling.invoke(rows, session, id.getLong("generation"), 0);
                spelling.invoke(rows, session + 1, current.getLong("generation"), 0);
                check(field(type, "session").getLong(service) == session, "stale spelling stopped session");
                check(field(type, "view").get(service) == current, "stale spelling changed view");
                check(writes[0] == 0 && writes[1] == 0, "stale callbacks wrote editor");
                stage = "fresh input remains usable";
                JSONObject next = value(character.invoke(null, session, (int) 'a', false)).getJSONObject("view");
                check(next.getLong("generation") != current.getLong("generation"), "fresh input advanced");
                field(type, "view").set(service, next);
                stage = "fresh expanded candidate writes editor";
                Button freshButton = (Button) expanded.invoke(candidates,
                    next.getJSONArray("candidates").getJSONObject(0));
                freshButton.performClick();
                check(writes[0] == 1, "fresh candidate committed");
                check(field(type, "session").getLong(service) == session, "fresh candidate stopped session");
                stage = "reused strip button binds the fresh candidate";
                character.invoke(null, session, (int) 'n', false);
                JSONObject rebound = value(character.invoke(null, session, (int) 'i', false)).getJSONObject("view");
                field(type, "view").set(service, rebound);
                bindStrip.invoke(candidates, staleStrip, rebound,
                    rebound.getJSONArray("candidates").getJSONObject(0), 0);
                staleStrip.performClick();
                check(writes[0] == 2, "reused strip candidate committed");
                check(field(type, "session").getLong(service) == session, "reused strip stopped session");
            } catch (Exception | AssertionError error) { failure[0] = error; }
            finally {
                if (nativeType != null && session != 0) {
                    try { nativeType.getMethod("destroy", long.class).invoke(null, session); }
                    catch (ReflectiveOperationException ignored) { /* 旧实现可能已停止合成会话。 */ }
                }
                if (service != null) {
                    try { service.getClass().getMethod("onDestroy").invoke(service); }
                    catch (ReflectiveOperationException ignored) { /* 清理测试服务，不显示窗口。 */ }
                }
                if (service != null) for (Field member : service.getClass().getDeclaredFields()) {
                    if (!ExecutorService.class.isAssignableFrom(member.getType())) continue;
                    try { member.setAccessible(true); ((ExecutorService) member.get(service)).shutdownNow(); }
                    catch (ReflectiveOperationException ignored) { /* 清理隔离对象的工作线程。 */ }
                }
            }
        });
        result.putString("stream", failure[0] == null
            ? sourceMarks ? "MSIME_DEVICE_SMOKE_PASSED: correction marks, cloud and AI source marks, spoken source, preferences, line height and strip sample\n"
            : nextWord ? "MSIME_DEVICE_SMOKE_PASSED: post-commit prediction picks, single-round mode, letter gestures, editor echo, cursor and privacy\n"
                : "MSIME_DEVICE_SMOKE_PASSED: stale and mismatched candidates preserve session without editor writes; fresh candidate commits\n"
            : "MSIME_DEVICE_SMOKE_FAILED: " + stage + " (" + failure[0].getClass().getSimpleName() + ")\n");
        finish(failure[0] == null ? Activity.RESULT_OK : Activity.RESULT_CANCELED, result);
    }

    private void preparePrediction(JSONObject options) throws Exception {
        // 每次使用独立词序，重复运行不能让前一次的合成学习改变候选排序。
        File directory = Files.createTempDirectory(
            getTargetContext().getCacheDir().toPath(), "next-word-device-").toFile();
        File dictionary = new File(directory, "msime-pinyin.db");
        try (android.database.sqlite.SQLiteDatabase database = android.database.sqlite.SQLiteDatabase.openOrCreateDatabase(dictionary, null)) {
            database.execSQL("DROP TABLE IF EXISTS tbl_1_c");
            database.execSQL("DROP TABLE IF EXISTS tbl_2_c");
            database.execSQL("CREATE TABLE tbl_1_c(key TEXT,jp TEXT,value TEXT,weight INTEGER)");
            database.execSQL("INSERT INTO tbl_1_c VALUES('chi','c','吃',1000)");
            database.execSQL("CREATE TABLE tbl_2_c(key TEXT,jp TEXT,value TEXT,weight INTEGER)");
            database.execSQL("INSERT INTO tbl_2_c VALUES('chi''fan','cf','吃饭',100)");
            database.execSQL("INSERT INTO tbl_2_c VALUES('chi''hao','ch','吃好',90)");
            database.execSQL("CREATE TABLE tbl_3_c(key TEXT,jp TEXT,value TEXT,weight INTEGER)");
            database.execSQL("INSERT INTO tbl_3_c VALUES('chi''fan''cai','cfc','吃饭菜',70)");
        }
        options.put("dictionaries", directory.getAbsolutePath()).put("user_data", directory.getAbsolutePath());
        options.remove("preferences_directory");
        options.getJSONObject("preferences").remove("next_word_prediction_space_selects");
        options.getJSONObject("preferences").put("next_word_prediction", true).put("learning", true)
            .put("traditional_chinese_output", false);
    }

    private JSONObject prediction(Class<?> nativeType, long session) throws Exception {
        Method character = nativeType.getMethod("character", long.class, int.class, boolean.class);
        JSONObject current = null;
        for (char letter : "chi".toCharArray())
            current = value(character.invoke(null, session, (int) letter, false)).getJSONObject("view");
        JSONObject id = current.getJSONArray("candidates").getJSONObject(0).getJSONObject("id");
        JSONObject selected = value(nativeType.getMethod("select", long.class, long.class, long.class)
            .invoke(null, session, id.getLong("generation"), id.getLong("index")));
        check("吃".equals(selected.getString("commit")), "合成首字未上屏");
        JSONObject suggestions = selected.getJSONObject("view");
        check(suggestions.optBoolean("prediction", false), "缺少空闲联想");
        check(suggestions.getString("editing_text").isEmpty(), "联想进入组字");
        check(suggestions.getJSONArray("candidates").length() > 0, "未产生后续词");
        return suggestions;
    }

    private void checkPrediction(Class<?> type, Class<?> nativeType, Object service, long session, JSONObject preferences) throws Exception {
        stage = "synthetic next word appears";
        JSONObject suggestions = prediction(nativeType, session);
        field(type, "session").setLong(service, session);
        field(type, "view").set(service, suggestions);
        field(type, "touchLayoutHint").setInt(service, 0);
        field(type, "traditionalChineseOutput").setBoolean(service, false);
        Method confirms = type.getDeclaredMethod("returnKeyConfirms"); confirms.setAccessible(true);
        Method management = type.getDeclaredMethod("candidateManagementEnabled"); management.setAccessible(true);
        check(!(Boolean) confirms.invoke(service), "联想改变回车动作");
        check(!(Boolean) management.invoke(service), "联想开放普通词库管理");
        stage = "own selection echo retains prediction";
        Object echo = field(type, "selectionEcho").get(service);
        echo.getClass().getMethod("reset", int.class, int.class).invoke(echo, 0, 0);
        echo.getClass().getMethod("commit", int.class).invoke(echo, 1);
        echo.getClass().getMethod("expect").invoke(echo);
        Method update = type.getDeclaredMethod("updateEditorSelection", int.class, int.class,
            int.class, int.class, int.class, int.class); update.setAccessible(true);
        update.invoke(service, 0, 0, 1, 1, -1, -1);
        check(((JSONObject) field(type, "view").get(service)).optBoolean("prediction", false), "自己的上屏回声清掉联想");
        stage = "external cursor clears prediction";
        update.invoke(service, 1, 1, 0, 0, -1, -1);
        check(!((JSONObject) field(type, "view").get(service)).optBoolean("prediction", false), "外部光标移动保留联想");
        stage = "explicit next word writes editor";
        suggestions = prediction(nativeType, session);
        field(type, "view").set(service, suggestions);
        int[] writes = {0};
        InputConnection connection = (InputConnection) Proxy.newProxyInstance(
            InputConnection.class.getClassLoader(), new Class<?>[] {InputConnection.class},
            (proxy, call, arguments) -> {
                if (call.getName().equals("commitText")) {
                    stage = "explicit next word commits suffix only";
                    check("饭".contentEquals((CharSequence) arguments[0]), "联想上屏包含前缀"); writes[0]++;
                }
                if (call.getReturnType() == boolean.class) return true;
                if (call.getReturnType() == int.class) return 0;
                return null;
            });
        field(type, "connection").set(service, connection);
        Object candidates = field(type, "imeCandidates").get(service);
        Method button = candidates.getClass().getDeclaredMethod("expandedCandidateButton", JSONObject.class);
        button.setAccessible(true);
        ((Button) button.invoke(candidates, suggestions.getJSONArray("candidates").getJSONObject(0))).performClick();
        stage = "explicit next word calls editor once";
        check(writes[0] == 1, "点选联想没有上屏");
        checkKeyPicks(type, nativeType, service, session, preferences);
        stage = "private mode clears native and Java prediction";
        field(type, "view").set(service, prediction(nativeType, session));
        field(type, "incognitoEnabled").setBoolean(service, true);
        Method mark = type.getDeclaredMethod("markPrivateSession"); mark.setAccessible(true); mark.invoke(service);
        check(!((JSONObject) field(type, "view").get(service)).optBoolean("prediction", false), "隐私模式留下旧 Java 候选");
        JSONObject current = value(nativeType.getMethod("view", long.class).invoke(null, session));
        check(!current.optBoolean("prediction", false), "隐私模式留下原生候选");
    }

    private void checkSinglePredictionRound(Class<?> nativeType, JSONObject options) throws Exception {
        stage = "默认连续续词";
        JSONObject isolatedOptions = new JSONObject(options.toString());
        JSONObject preferences = isolatedOptions.getJSONObject("preferences").put("learning", false);
        preferences.remove("next_word_prediction_once");
        JSONObject initial = value(nativeType.getMethod("create", String.class).invoke(null, isolatedOptions.toString()));
        long session = initial.getLong("session");
        try {
            value(nativeType.getMethod("focus", long.class, boolean.class).invoke(null, session, true));
            Method pick = nativeType.getMethod("select", long.class, long.class, long.class);
            JSONObject id = nextWordId(prediction(nativeType, session), "饭");
            JSONObject selected = value(pick.invoke(null, session, id.getLong("generation"), id.getLong("index")));
            check("饭".equals(selected.getString("commit")), "默认联想未上屏");
            nextWordId(selected.getJSONObject("view"), "菜");

            stage = "热更新为仅联想一次并选中已有候选";
            JSONObject idBeforeUpdate = nextWordId(prediction(nativeType, session), "饭");
            JSONObject snapshot = new JSONObject().put("format_version", 1).put("revision", 1)
                .put("preferences", preferences.put("next_word_prediction_once", true));
            Method update = nativeType.getMethod("updatePreferences", long.class, String.class);
            value(update.invoke(null, session, snapshot.toString()));
            selected = value(pick.invoke(null, session, idBeforeUpdate.getLong("generation"), idBeforeUpdate.getLong("index")));
            check("饭".equals(selected.getString("commit")), "热更新后原候选未上屏");
            JSONObject view = selected.getJSONObject("view");
            check(!view.optBoolean("prediction", false) && view.getJSONArray("candidates").length() == 0,
                "仅联想一次仍显示后续联想");

            stage = "普通上屏开始新一轮联想";
            nextWordId(prediction(nativeType, session), "饭");
        } finally {
            nativeType.getMethod("destroy", long.class).invoke(null, session);
        }
    }

    private static JSONObject nextWordId(JSONObject view, String text) throws Exception {
        check(view.optBoolean("prediction", false), "缺少联想候选");
        org.json.JSONArray rows = view.getJSONArray("candidates");
        for (int index = 0; index < rows.length(); index++) {
            JSONObject row = rows.getJSONObject(index);
            if (text.equals(row.getString("text"))) return row.getJSONObject("id");
        }
        throw new AssertionError("缺少合成联想词 " + text);
    }

    /** 联想显示时，触屏空格键走产品的 space()，选首条且不再插入空格；数字键走 type()，选本页对应的一条，越过本页的数字照常输入并清掉联想。 */
    private void checkKeyPicks(Class<?> type, Class<?> nativeType, Object service, long session, JSONObject preferences) throws Exception {
        java.util.List<String> commits = new java.util.ArrayList<>();
        InputConnection connection = (InputConnection) Proxy.newProxyInstance(
            InputConnection.class.getClassLoader(), new Class<?>[] {InputConnection.class},
            (proxy, call, arguments) -> {
                if (call.getName().equals("commitText")) commits.add(String.valueOf(arguments[0]));
                if (call.getReturnType() == boolean.class) return true;
                if (call.getReturnType() == int.class) return 0;
                return null;
            });
        field(type, "connection").set(service, connection);
        Method space = type.getDeclaredMethod("space"); space.setAccessible(true);
        Method typeKey = type.getDeclaredMethod("type", char.class); typeKey.setAccessible(true);

        stage = "space picks the first next word";
        JSONObject suggestions = prediction(nativeType, session);
        field(type, "view").set(service, suggestions);
        String first = suggestions.getJSONArray("candidates").getJSONObject(0).getString("text");
        commits.clear();
        space.invoke(service);
        check(commits.size() == 1 && first.equals(commits.get(0)), "空格没有只上屏首条联想：" + commits);

        stage = "关闭空格选词后只输入一个空格并清空联想";
        JSONObject snapshot = new JSONObject().put("format_version", 1).put("revision", 1)
            .put("preferences", preferences.put("next_word_prediction_space_selects", false));
        Method update = nativeType.getMethod("updatePreferences", long.class, String.class);
        value(update.invoke(null, session, snapshot.toString()));
        field(type, "view").set(service, prediction(nativeType, session));
        commits.clear();
        space.invoke(service);
        check(commits.size() == 1 && " ".equals(commits.get(0)), "关闭空格选词后未单独输入空格");
        check(!((JSONObject) field(type, "view").get(service)).optBoolean("prediction", false), "输入空格后留下 Java 联想");
        JSONObject current = value(nativeType.getMethod("view", long.class).invoke(null, session));
        check(!current.optBoolean("prediction", false), "输入空格后留下原生联想");
        preferences.remove("next_word_prediction_space_selects");
        value(update.invoke(null, session, snapshot.put("revision", 2).toString()));

        stage = "digit picks the matching next word";
        suggestions = prediction(nativeType, session);
        field(type, "view").set(service, suggestions);
        check(suggestions.getJSONArray("candidates").length() >= 2, "联想少于两条");
        String second = suggestions.getJSONArray("candidates").getJSONObject(1).getString("text");
        commits.clear();
        typeKey.invoke(service, '2');
        check(commits.size() == 1 && second.equals(commits.get(0)), "数字 2 没有只上屏第二条联想：" + commits);

        stage = "digit past the page types the digit";
        suggestions = prediction(nativeType, session);
        field(type, "view").set(service, suggestions);
        check(suggestions.getJSONArray("candidates").length() < 9, "联想多于八条，9 落在本页内");
        commits.clear();
        typeKey.invoke(service, '9');
        check(commits.size() == 1 && commits.get(0).matches("[9９]"), "越过本页的数字没有照常输入：" + commits);
        check(!((JSONObject) field(type, "view").get(service)).optBoolean("prediction", false), "照常输入的数字留下联想");

        stage = "prediction keeps letter long-press and swipe";
        ((android.view.View) field(type, "candidateViewport").get(service)).setVisibility(android.view.View.VISIBLE);
        Object letterRows = field(type, "imeLetterRows").get(service);
        Method tapsOnly = letterRows.getClass().getDeclaredMethod("candidateTapsOnly"); tapsOnly.setAccessible(true);
        suggestions = prediction(nativeType, session);
        field(type, "view").set(service, suggestions);
        check(!(Boolean) tapsOnly.invoke(letterRows), "联想时字母键长按和滑动退化成点按");
        Method character = nativeType.getMethod("character", long.class, int.class, boolean.class);
        field(type, "view").set(service, value(character.invoke(null, session, (int) 'c', false)).getJSONObject("view"));
        check((Boolean) tapsOnly.invoke(letterRows), "组字时字母键长按和滑动没有按点按处理");
        nativeType.getMethod("command", long.class, int.class).invoke(null, session, 3);

        stage = "corner character during prediction types it and clears prediction";
        suggestions = prediction(nativeType, session);
        field(type, "view").set(service, suggestions);
        Object layoutRows = field(type, "imeLayoutRows").get(service);
        Method cornerHint = layoutRows.getClass().getDeclaredMethod("commitLetterHint", String.class);
        cornerHint.setAccessible(true);
        commits.clear();
        cornerHint.invoke(layoutRows, "w");
        check(commits.size() == 1 && commits.get(0).matches("[2２]"), "联想时 W 的键角没有输入 2：" + commits);
        check(!((JSONObject) field(type, "view").get(service)).optBoolean("prediction", false), "键角字符上屏后留下联想");
    }

    private static Field field(Class<?> type, String name) throws Exception {
        Field field = type.getDeclaredField(name); field.setAccessible(true); return field;
    }
    private static JSONObject value(Object response) throws Exception {
        JSONObject result = new JSONObject((String) response);
        check(result.getBoolean("ok"), "native operation rejected");
        return result.getJSONObject("value");
    }
    private static void check(boolean condition, String description) {
        if (!condition) throw new AssertionError(description);
    }
}
