package app.msime.android.test;

import android.content.Context;
import android.content.ContextWrapper;
import android.content.SharedPreferences;
import android.database.sqlite.SQLiteDatabase;
import android.os.SystemClock;
import java.io.File;
import java.lang.reflect.Constructor;
import java.lang.reflect.Method;
import java.nio.charset.StandardCharsets;
import java.nio.file.Files;
import java.util.Comparator;
import java.util.List;
import org.json.JSONObject;

/**
 * 由 {@code DictionaryImportDeviceSmoke -e entry_edit true} 运行（测试包的 instrumentation 已满 100 个，Android 15 拒绝再多一个）。
 *
 * <p>词库页修改、删除词条经安装产品的 {@code DictionaryCollectionsStore.editWord} 和 JNI 落到真实 Engine：自己的词改词、编码、权重和删除；随词库安装的词被拒、原样不动；键盘会话占着词库时排进队列、会话结束后应用；会话在等待时间里结束则直接写进去。词库是合成的。
 */
final class DictionaryEntryEditDeviceCheck {
    private Class<?> nativeClient;
    private Class<?> store;
    private Constructor<?> wordConstructor;
    private Context context;
    private String stage = "prepare synthetic dictionary";

    /** 跑完整个检查，成功返回结果行，失败返回带阶段的失败行。 */
    String run(Context target) {
        File root = null;
        long session = 0;
        try {
            ClassLoader loader = target.getClassLoader();
            nativeClient = loader.loadClass("app.msime.android.NativeClient");
            store = loader.loadClass("app.msime.android.DictionaryCollectionsStore");
            Class<?> word = loader.loadClass("app.msime.android.DictionaryCollectionsStore$Word");
            wordConstructor = word.getConstructor(String.class, String.class, String.class, long.class, String.class);
            root = Files.createTempDirectory(target.getCacheDir().toPath(), "synthetic-entry-edit-").toFile();
            for (String name : new String[] {"resources", "user", "cache", "dictionaries", "preferences"}) {
                check(new File(root, name).mkdir(), "synthetic directory");
            }
            for (String name : new String[] {"resources", "dictionaries"}) {
                try (SQLiteDatabase db = SQLiteDatabase.openOrCreateDatabase(new File(root, name + "/msime-pinyin.db"), null)) {
                    db.execSQL("CREATE TABLE tbl_2_n(key TEXT,jp TEXT,value TEXT,weight INTEGER)");
                    db.execSQL("CREATE TABLE tbl_2_s(key TEXT,jp TEXT,value TEXT,weight INTEGER)");
                    db.execSQL("CREATE TABLE tbl_3_s(key TEXT,jp TEXT,value TEXT,weight INTEGER)");
                    db.execSQL("CREATE TABLE quick_parases(key TEXT,value TEXT,weight INTEGER)");
                    db.execSQL("CREATE TABLE tbl_1_m(key TEXT,jp TEXT,value TEXT,weight INTEGER)");
                    db.execSQL("CREATE INDEX fixture_tbl_1_m_key ON tbl_1_m(key)");
                    db.execSQL("INSERT INTO tbl_1_m VALUES('mei','m','没',1000)");
                    db.execSQL("INSERT INTO tbl_1_m VALUES('mei','m','美',500)");
                }
            }
            JSONObject preferences = value("loadPreferences", new Class<?>[] {String.class},
                new File(root, "preferences").getPath()).getJSONObject("preferences");
            preferences.put("learning", false);
            JSONObject options = new JSONObject().put("api_version", 1).put("preferences", preferences);
            for (String[] entry : new String[][] {{"resources", "resources"}, {"user_data", "user"},
                    {"cache", "cache"}, {"dictionaries", "dictionaries"}, {"preferences_directory", "preferences"}}) {
                options.put(entry[0], new File(root, entry[1]).getPath());
            }
            String optionsText = options.toString();
            Files.write(new File(root, "runtime-options.json").toPath(), optionsText.getBytes(StandardCharsets.UTF_8));
            File files = root;
            context = new ContextWrapper(target) {
                @Override public File getFilesDir() { return files; }
                @Override public Context getApplicationContext() { return this; }
                @Override public SharedPreferences getSharedPreferences(String name, int mode) {
                    return super.getSharedPreferences("synthetic-entry-edit-" + name, mode);
                }
            };

            stage = "list bundled rows with their source";
            Object shipped = find("mei", "美");
            check(shipped != null && "bundled".equals(field(shipped, "source")), "bundled row not listed as bundled");

            stage = "add a user word through the queue";
            Object added = word("pinyin", "shui'shan", "水杉", 10000, "user");
            check(ok(store.getMethod("queueWord", Context.class, added.getClass()).invoke(null, context, added)), "queue add");
            drain(optionsText);
            Object mine = find("shuishan", "水杉");
            check(mine != null && "user".equals(field(mine, "source")), "user word not listed as user");

            stage = "edit a user word's text, code and weight";
            Object edited = word("pinyin", "shui'shan'shu", "水杉树", 20, "user");
            check("APPLIED".equals(outcome(edit(mine, edited))), "user edit not applied directly");
            check(find("shuishan", "水杉") == null, "old user word still listed");
            Object stored = find("shuishanshu", "水杉树");
            check(stored != null && (long) field(stored, "weight") == 20, "edited user word not listed");

            stage = "bundled rows stay read-only";
            Object refusedEdit = edit(shipped, word("pinyin", (String) field(shipped, "key"), "美", 7, "bundled"));
            Object refusedDelete = edit(shipped, null);
            check(!ok(refusedEdit) && !ok(refusedDelete), "bundled row accepted an edit");
            Object untouched = find("mei", "美");
            check(untouched != null && (long) field(untouched, "weight") == (long) field(shipped, "weight"), "bundled row changed");

            stage = "busy session queues a user edit";
            session = value("create", new Class<?>[] {String.class}, optionsText).getLong("session");
            value("focus", new Class<?>[] {long.class, boolean.class}, session, true);
            long started = SystemClock.uptimeMillis();
            Object queued = edit(stored, word("pinyin", "shui'shan'shu", "水杉树", 30, "user"));
            check("QUEUED".equals(outcome(queued)), "busy user edit not queued");
            check(SystemClock.uptimeMillis() - started >= 900, "busy user edit did not wait for the keyboard");
            destroy(session);
            session = 0;
            drain(optionsText);
            Object applied = find("shuishanshu", "水杉树");
            check(applied != null && (long) field(applied, "weight") == 30, "queued user edit not applied after the session");

            stage = "user delete waits for a session that closes";
            long closing = value("create", new Class<?>[] {String.class}, optionsText).getLong("session");
            value("focus", new Class<?>[] {long.class, boolean.class}, closing, true);
            session = closing;
            // 会话在建它的线程上销毁，所以删除放到另一条线程上等，这条线程稍后关会话。
            Object[] waitedResult = new Object[1];
            Throwable[] waitedError = new Throwable[1];
            Thread editor = new Thread(() -> {
                try { waitedResult[0] = edit(applied, null); } catch (Throwable error) { waitedError[0] = error; }
            });
            editor.start();
            SystemClock.sleep(300);
            check(editor.isAlive(), "delete did not wait for the busy session");
            destroy(closing);
            session = 0;
            editor.join();
            if (waitedError[0] != null) throw new AssertionError("waited delete threw: " + waitedError[0]);
            Object waited = waitedResult[0];
            check("APPLIED".equals(outcome(waited)), "user delete did not wait for the session to close");
            check(find("shuishanshu", "水杉树") == null, "deleted user word still listed");

            return "MSIME_DICTIONARY_ENTRY_EDIT_PASSED: user word edited, bundled row refused and unchanged, busy edit queued and applied, delete applied after waiting for the session";
        } catch (Exception | LinkageError | AssertionError error) {
            Throwable cause = error instanceof java.lang.reflect.InvocationTargetException
                ? ((java.lang.reflect.InvocationTargetException) error).getTargetException() : error;
            String detail = cause instanceof AssertionError || cause instanceof org.json.JSONException
                ? ": " + cause.getMessage() : "";
            return "MSIME_DICTIONARY_ENTRY_EDIT_FAILED at " + stage + ": " + cause.getClass().getSimpleName() + detail;
        } finally {
            if (session != 0) {
                try { destroy(session); }
                catch (Exception ignored) { }
            }
            if (root != null) {
                try (var paths = Files.walk(root.toPath())) {
                    for (var path : paths.sorted(Comparator.reverseOrder()).toArray(java.nio.file.Path[]::new)) Files.deleteIfExists(path);
                } catch (Exception ignored) { }
            }
        }
    }

    private Object word(String kind, String key, String value, long weight, String source) throws Exception {
        return wordConstructor.newInstance(kind, key, value, weight, source);
    }

    private static Object field(Object record, String name) throws Exception {
        return record.getClass().getMethod(name).invoke(record);
    }

    private static boolean ok(Object result) throws Exception {
        return (boolean) result.getClass().getMethod("ok").invoke(result);
    }

    private static String outcome(Object result) throws Exception {
        if (!ok(result)) throw new AssertionError("edit failed: " + result.getClass().getMethod("failure").invoke(result));
        return ((Enum<?>) result.getClass().getMethod("value").invoke(result)).name();
    }

    private Object edit(Object previous, Object replacement) throws Exception {
        Method method = store.getMethod("editWord", Context.class, wordConstructor.getDeclaringClass(), wordConstructor.getDeclaringClass());
        return method.invoke(null, context, previous, replacement);
    }

    /** 按编码前缀列出拼音词条，找词是 `value` 的那一行。 */
    private Object find(String query, String value) throws Exception {
        Object page = store.getMethod("words", Context.class, String.class, String.class, int.class, int.class)
            .invoke(null, context, "pinyin", query, 0, 100);
        check(ok(page), "list failed");
        Object words = page.getClass().getMethod("value").invoke(page);
        for (Object row : (List<?>) words.getClass().getMethod("words").invoke(words)) {
            if (value.equals(field(row, "value"))) return row;
        }
        return null;
    }

    private void drain(String options) throws Exception {
        long deadline = SystemClock.uptimeMillis() + 30000;
        JSONObject sync;
        do {
            sync = value("personalDictionarySync", new Class<?>[] {String.class}, options);
            check(sync.getInt("failed_count") == 0, "queue sync failed");
            check(SystemClock.uptimeMillis() < deadline, "queue sync timed out");
        } while (sync.getInt("pending_count") > 0);
    }

    private JSONObject value(String name, Class<?>[] types, Object... args) throws Exception {
        JSONObject response = new JSONObject((String) nativeClient.getMethod(name, types).invoke(null, args));
        check(response.optBoolean("ok"), "native operation rejected: " + name);
        return response.getJSONObject("value");
    }

    private void destroy(long session) throws Exception {
        JSONObject response = new JSONObject((String) nativeClient.getMethod("destroy", long.class).invoke(null, session));
        check(response.optBoolean("ok"), "native operation rejected: destroy");
    }

    private static void check(boolean condition, String message) {
        if (!condition) throw new AssertionError(message);
    }
}
