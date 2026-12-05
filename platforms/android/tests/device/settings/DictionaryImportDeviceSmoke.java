package app.msime.android.test;

import android.app.Activity;
import android.app.Instrumentation;
import android.content.Context;
import android.content.ContextWrapper;
import android.content.SharedPreferences;
import android.database.sqlite.SQLiteDatabase;
import android.os.Bundle;
import java.io.File;
import java.lang.reflect.Method;
import java.nio.charset.StandardCharsets;
import java.nio.file.Files;
import java.util.Comparator;
import org.json.JSONArray;
import org.json.JSONObject;

/** 从安装产品的导入入口写合成词库，再经过 JNI 验证九键候选、繁忙重试和大集合落盘。 */
public final class DictionaryImportDeviceSmoke extends Instrumentation {
    private Class<?> nativeClient;
    private String stage = "prepare synthetic import";
    private boolean measureCapacity;
    /** `-e entry_edit true` 改跑词库页修改、删除词条的检查（{@link DictionaryEntryEditDeviceCheck}），借这一项 instrumentation。 */
    private boolean entryEdit;

    @Override public void onCreate(Bundle arguments) {
        super.onCreate(arguments);
        measureCapacity = arguments != null && "true".equals(arguments.getString("measure_capacity"));
        entryEdit = arguments != null && "true".equals(arguments.getString("entry_edit"));
        start();
    }

    @Override public void onStart() {
        Bundle result = new Bundle();
        if (entryEdit) {
            String line = new DictionaryEntryEditDeviceCheck().run(getTargetContext());
            result.putString("result", line);
            finish(line.startsWith("MSIME_DICTIONARY_ENTRY_EDIT_PASSED") ? Activity.RESULT_OK : Activity.RESULT_CANCELED, result);
            return;
        }
        File root = null;
        long session = 0;
        try {
            ClassLoader loader = getTargetContext().getClassLoader();
            nativeClient = loader.loadClass("app.msime.android.NativeClient");
            Class<?> store = loader.loadClass("app.msime.android.DictionaryCollectionsStore");
            root = Files.createTempDirectory(getTargetContext().getCacheDir().toPath(), "synthetic-import-").toFile();
            for (String name : new String[] {"resources", "user", "cache", "dictionaries", "preferences"}) {
                check(new File(root, name).mkdir(), "synthetic directory");
            }
            for (String name : new String[] {"resources", "dictionaries"}) {
                try (SQLiteDatabase db = SQLiteDatabase.openOrCreateDatabase(new File(root, name + "/msime-pinyin.db"), null)) {
                    db.execSQL("CREATE TABLE tbl_2_n(key TEXT,jp TEXT,value TEXT,weight INTEGER)");
                    db.execSQL("CREATE TABLE quick_parases(key TEXT,value TEXT,weight INTEGER)");
                    for (String[] group : rankingGroups()) {
                        String table = "tbl_1_" + group[0].charAt(0);
                        db.execSQL("CREATE TABLE " + table + "(key TEXT,jp TEXT,value TEXT,weight INTEGER)");
                        db.execSQL("CREATE INDEX fixture_" + table + "_key ON " + table + "(key)");
                        db.execSQL("INSERT INTO " + table + " VALUES(?,?,?,?)", new Object[] {group[0], group[0].substring(0, 1), group[1], 1000});
                        db.execSQL("INSERT INTO " + table + " VALUES(?,?,?,?)", new Object[] {group[0], group[0].substring(0, 1), group[2], 500});
                    }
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
            Context context = new ContextWrapper(getTargetContext()) {
                @Override public File getFilesDir() { return files; }
                @Override public Context getApplicationContext() { return this; }
                @Override public SharedPreferences getSharedPreferences(String name, int mode) {
                    return super.getSharedPreferences("synthetic-dictionary-import-" + name, mode);
                }
            };
            Method importFile = store.getMethod("importFile", Context.class, String.class, String.class, byte[].class);
            stage = "import seventy-four synthetic words through installed store";
            Object report = importReport(importFile, context, "合成导入", rows(0, 74));
            check((int) report.getClass().getMethod("imported").invoke(report) == 74, "import count");
            String notice = (String) report.getClass().getMethod("applicationNotice").invoke(report);
            if (!notice.isEmpty()) {
                // 产品只同步两秒；慢设备允许明确提示等待，再验证队列最终完整应用，不能把预算当吞词。
                check(notice.contains("等待"), "small import failed instead of queued");
                long deadline = android.os.SystemClock.uptimeMillis() + 30000;
                JSONObject sync;
                do {
                    sync = value("personalDictionarySync", new Class<?>[] {String.class}, optionsText);
                    check(sync.getInt("failed_count") == 0, "small import retry failed");
                    check(android.os.SystemClock.uptimeMillis() < deadline, "small import retry timed out");
                } while (sync.getInt("pending_count") > 0);
            }
            String target = word(5);
            try (SQLiteDatabase db = SQLiteDatabase.openDatabase(new File(root, "dictionaries/msime-pinyin.db").getPath(), null, SQLiteDatabase.OPEN_READONLY);
                    android.database.Cursor cursor = db.rawQuery("SELECT count(*) FROM tbl_2_n", null)) {
                check(cursor.moveToFirst() && cursor.getInt(0) == 74, "import not fully applied");
            }
            stage = "read ninth-key candidates from installed native host";
            session = value("create", new Class<?>[] {String.class}, optionsText).getLong("session");
            value("focus", new Class<?>[] {long.class, boolean.class}, session, true);
            value("setNineKeyMode", new Class<?>[] {long.class, boolean.class}, session, true);
            JSONObject typed = null;
            for (char key : "64426".toCharArray()) {
                typed = value("character", new Class<?>[] {long.class, int.class, boolean.class}, session, (int) key, false);
            }
            JSONArray candidates = typed.getJSONObject("view").getJSONArray("candidates");
            boolean found = false;
            for (int index = 0; index < candidates.length(); index++) {
                found |= target.equals(candidates.getJSONObject(index).getString("text"));
            }
            check(found, "sixth imported word absent from nine-key candidates");
            stage = "busy import remains queued instead of failed";
            report = importReport(importFile, context, "繁忙合成导入", rows(100, 9));
            check(((String) report.getClass().getMethod("applicationNotice").invoke(report)).contains("等待"), "busy notice missing");
            stage = "read synthetic pending queue";
            JSONArray queued = new JSONObject(new String(Files.readAllBytes(new File(root, "preferences/PersonalDictionary/sync.json").toPath()), StandardCharsets.UTF_8)).getJSONArray("requests");
            int pending = 0;
            for (int index = 0; index < queued.length(); index++) {
                String status = queued.getJSONObject(index).getString("status");
                check(!"failed".equals(status), "busy import permanently failed");
                if ("pending".equals(status)) pending++;
            }
            check(pending == 9, "busy import queue changed");
            destroy(session);
            session = 0;
            stage = "retry busy import after session closes";
            JSONObject synchronizedWords;
            do {
                synchronizedWords = value("personalDictionarySync", new Class<?>[] {String.class}, optionsText);
                check(synchronizedWords.getInt("failed_count") == 0, "retry failed");
            } while (synchronizedWords.getInt("pending_count") > 0);
            stage = "verify Rime ranking and collection ownership";
            StringBuilder rankingRows = new StringBuilder();
            for (String[] group : rankingGroups()) {
                checkRanking(optionsText, group[0], group[1], group[2]);
                rankingRows.append(group[1]).append('\t').append(group[0]).append("\t0\n")
                    .append(group[2]).append('\t').append(group[0]).append("\t7622\n")
                    .append(group[3]).append('\t').append(group[0]).append("\t400\n");
            }
            report = importReport(importFile, context, "合成排序回归", "rime", rankingRows.toString());
            check((int) report.getClass().getMethod("imported").invoke(report) == 9, "ranking import count");
            synchronize(optionsText);
            for (String[] group : rankingGroups()) checkRanking(optionsText, group[0], group[1], group[2], group[3]);
            JSONObject rankingView = value("dictionaryCollections", new Class<?>[] {String.class}, new JSONObject()
                .put("options", options).put("action", new JSONObject().put("operation", "load")).toString());
            String rankingId = null;
            for (int index = 0; index < rankingView.getJSONArray("collections").length(); index++) {
                JSONObject collection = rankingView.getJSONArray("collections").getJSONObject(index);
                if ("合成排序回归".equals(collection.getString("name"))) rankingId = collection.getString("id");
            }
            check(rankingId != null, "ranking collection missing");
            Object disabled = store.getMethod("setEnabled", Context.class, String.class, boolean.class)
                .invoke(null, context, rankingId, false);
            check((boolean) disabled.getClass().getMethod("ok").invoke(disabled), "ranking collection disable failed");
            synchronize(optionsText);
            for (String[] group : rankingGroups()) {
                checkRanking(optionsText, group[0], group[1], group[2]);
                try (SQLiteDatabase db = SQLiteDatabase.openDatabase(new File(root, "dictionaries/msime-pinyin.db").getPath(), null, SQLiteDatabase.OPEN_READONLY);
                        android.database.Cursor cursor = db.rawQuery("SELECT value,weight FROM tbl_1_" + group[0].charAt(0) + " WHERE key=? ORDER BY weight DESC", new String[] {group[0]})) {
                    check(cursor.moveToFirst() && group[1].equals(cursor.getString(0)) && cursor.getLong(1) == 1000, "shipped first weight changed");
                    check(cursor.moveToNext() && group[2].equals(cursor.getString(0)) && cursor.getLong(1) == 500, "shipped second weight changed");
                    check(!cursor.moveToNext(), "collection-owned ranking word not removed");
                }
            }
            stage = "import Gboard archive through installed store and native dictionary";
            byte[] archive;
            try (java.io.ByteArrayOutputStream bytes = new java.io.ByteArrayOutputStream()) {
                try (java.util.zip.ZipOutputStream zip = new java.util.zip.ZipOutputStream(bytes)) {
                    zip.putNextEntry(new java.util.zip.ZipEntry("dictionary.txt"));
                    zip.write("# Gboard Dictionary version:1\na\t嗄\tzh-CN\n".getBytes(StandardCharsets.UTF_8));
                    zip.closeEntry();
                }
                archive = bytes.toByteArray();
            }
            report = importReport(importFile, context, "合成 Gboard 归档", "standard", archive);
            check((int) report.getClass().getMethod("imported").invoke(report) == 1, "archive import count");
            check((int) report.getClass().getMethod("failed").invoke(report) == 0, "archive parse failed");
            JSONObject archiveSync = value("dictionaryCollections", new Class<?>[] {String.class}, new JSONObject()
                .put("options", options).put("action", new JSONObject().put("operation", "synchronize")).toString());
            if (archiveSync.getInt("failed_count") != 0 || archiveSync.getInt("pending_count") != 0) {
                JSONArray requests = new JSONObject(new String(Files.readAllBytes(new File(root,
                    "preferences/PersonalDictionary/sync.json").toPath()), StandardCharsets.UTF_8)).getJSONArray("requests");
                for (int index = 0; index < requests.length(); index++) {
                    JSONObject request = requests.getJSONObject(index);
                    check(!"failed".equals(request.getString("status")), "archive application: " + request.optString("error"));
                }
                throw new AssertionError("archive synchronization pending=" + archiveSync.getInt("pending_count"));
            }
            try (SQLiteDatabase db = SQLiteDatabase.openDatabase(new File(root, "dictionaries/msime-pinyin.db").getPath(), null, SQLiteDatabase.OPEN_READONLY);
                    android.database.Cursor cursor = db.rawQuery("SELECT count(*) FROM tbl_1_a WHERE value=?", new String[] {"嗄"})) {
                check(cursor.moveToFirst() && cursor.getInt(0) == 1, "archive word not applied to native dictionary");
            }
            stage = "manage selected groups and import into an existing group";
            checkGroupManagement(store, context, options, optionsText);
            stage = "import 33555 synthetic Rime words through installed store";
            long capacityStart = android.os.SystemClock.uptimeMillis();
            report = importReport(importFile, context, "合成容量回归", "rime", capacityRows());
            check((int) report.getClass().getMethod("imported").invoke(report) == 33555, "capacity import truncated");
            check(!(boolean) report.getClass().getMethod("truncated").invoke(report), "capacity truncation flag");
            check((int) report.getClass().getMethod("failed").invoke(report) == 0, "capacity import rejected rows");
            stage = "reload capacity collection and verify durable final row";
            JSONObject loaded = value("dictionaryCollections", new Class<?>[] {String.class}, new JSONObject()
                .put("options", options).put("action", new JSONObject().put("operation", "load")).toString());
            JSONArray collections = loaded.getJSONArray("collections");
            String id = null;
            for (int index = 0; index < collections.length(); index++) {
                JSONObject collection = collections.getJSONObject(index);
                if ("合成容量回归".equals(collection.getString("name"))) {
                    check(collection.getInt("entry_count") == 33555, "capacity reload count");
                    id = collection.getString("id");
                }
            }
            check(id != null, "capacity collection missing on reload");
            JSONArray entries = new JSONObject(new String(Files.readAllBytes(new File(root,
                "preferences/DictionaryCollections/" + id + ".json").toPath()), StandardCharsets.UTF_8))
                .getJSONArray("entries");
            check(entries.length() == 33555, "capacity durable row count");
            JSONObject tail = entries.getJSONObject(33554);
            check(capacityWord(33554).equals(tail.getString("value")), "capacity final row missing");
            check("ni hao".equals(tail.getString("key")), "capacity reading changed");
            check(tail.getLong("weight") == 33554 % 7623, "capacity weight changed");
            if (measureCapacity) {
                // 显式测量才把三万词全部写入引擎，不给日常装包冒烟添加设备速度门槛。
                stage = "measure complete capacity import application";
                int rounds = 0;
                long longest = 0;
                while (true) {
                    long batchStart = android.os.SystemClock.uptimeMillis();
                    Object idleResult = store.getMethod("synchronizeIdle", String.class).invoke(null, optionsText);
                    check((boolean) idleResult.getClass().getMethod("ok").invoke(idleResult), "capacity idle synchronization rejected");
                    Object synced = idleResult.getClass().getMethod("value").invoke(idleResult);
                    longest = Math.max(longest, android.os.SystemClock.uptimeMillis() - batchStart);
                    check((int) synced.getClass().getMethod("failed").invoke(synced) == 0, "capacity application failed");
                    rounds++;
                    if ((int) synced.getClass().getMethod("pending").invoke(synced) == 0) break;
                    check(android.os.SystemClock.uptimeMillis() - capacityStart < 300000, "capacity application timed out");
                }
                try (SQLiteDatabase db = SQLiteDatabase.openDatabase(new File(root, "dictionaries/msime-pinyin.db").getPath(), null, SQLiteDatabase.OPEN_READONLY);
                        android.database.Cursor cursor = db.rawQuery("SELECT count(*) FROM tbl_2_n", null)) {
                    check(cursor.moveToFirst() && cursor.getInt(0) == 33555 + 74 + 9, "capacity not fully applied");
                }
                result.putString("measurement", "MSIME_CAPACITY_THROUGHPUT words=33555 elapsed_ms="
                    + (android.os.SystemClock.uptimeMillis() - capacityStart) + " rounds=" + rounds + " longest_sync_ms=" + longest);
            }
            result.putString("result", "MSIME_DICTIONARY_IMPORT_PASSED: 74 words applied, sixth word in nine-key candidates, busy queue retried, Rime ranking retained; 33555 Rime words imported and reloaded without truncation; Gboard zip applied to native dictionary");
            finish(Activity.RESULT_OK, result);
        } catch (Exception | LinkageError | AssertionError error) {
            Throwable cause = error instanceof java.lang.reflect.InvocationTargetException
                ? ((java.lang.reflect.InvocationTargetException) error).getTargetException() : error;
            String detail = cause instanceof AssertionError || cause instanceof org.json.JSONException
                ? ": " + cause.getMessage() : "";
            result.putString("result", "MSIME_DICTIONARY_IMPORT_FAILED at " + stage + ": "
                + cause.getClass().getSimpleName() + detail);
            finish(Activity.RESULT_CANCELED, result);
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

    private JSONObject value(String name, Class<?>[] types, Object... args) throws Exception {
        JSONObject response = new JSONObject((String) nativeClient.getMethod(name, types).invoke(null, args));
        check(response.optBoolean("ok"), "native operation rejected: " + name);
        return response.getJSONObject("value");
    }

    private void destroy(long session) throws Exception {
        JSONObject response = new JSONObject((String) nativeClient.getMethod("destroy", long.class).invoke(null, session));
        check(response.optBoolean("ok"), "native operation rejected: destroy");
    }

    private static Object importReport(Method method, Context context, String name, String text) throws Exception {
        return importReport(method, context, name, "standard", text);
    }

    private static Object importReport(Method method, Context context, String name, String format, String text) throws Exception {
        return importReport(method, context, name, format, text.getBytes(StandardCharsets.UTF_8));
    }

    private static Object importReport(Method method, Context context, String name, String format, byte[] bytes) throws Exception {
        Object imported = method.invoke(null, context, format, name, bytes);
        check((boolean) imported.getClass().getMethod("ok").invoke(imported), "installed import rejected");
        Object view = imported.getClass().getMethod("value").invoke(imported);
        return view.getClass().getMethod("importReport").invoke(view);
    }

    private static String[][] rankingGroups() {
        return new String[][] {{"a", "啊", "阿", "锕"}, {"mei", "没", "美", "镁"}, {"ke", "可", "科", "氪"}};
    }

    private void checkRanking(String options, String key, String... expected) throws Exception {
        long handle = value("create", new Class<?>[] {String.class}, options).getLong("session");
        try {
            value("focus", new Class<?>[] {long.class, boolean.class}, handle, true);
            JSONObject typed = null;
            for (char letter : key.toCharArray()) typed = value("character", new Class<?>[] {long.class, int.class, boolean.class}, handle, (int) letter, false);
            check(typed != null, "empty ranking key");
            JSONArray candidates = typed.getJSONObject("view").getJSONArray("candidates");
            check(candidates.length() == expected.length, "ranking candidate count");
            for (int index = 0; index < expected.length; index++) check(expected[index].equals(candidates.getJSONObject(index).getString("text")), "ranking order changed");
        } finally {
            destroy(handle);
        }
    }

    private void checkGroupManagement(Class<?> store, Context context, JSONObject options, String optionsText) throws Exception {
        JSONObject loaded = value("dictionaryCollections", new Class<?>[] {String.class}, new JSONObject()
            .put("options", options).put("action", new JSONObject().put("operation", "load")).toString());
        String first = null;
        for (int i = 0; i < loaded.getJSONArray("collections").length(); i++) {
            JSONObject group = loaded.getJSONArray("collections").getJSONObject(i);
            if ("合成导入".equals(group.getString("name"))) first = group.getString("id");
        }
        check(first != null, "original group missing");
        Method selected = store.getMethod("changeSelected", Context.class, java.util.List.class, Boolean.class);
        Object disabled = selected.invoke(null, context, java.util.List.of(first), Boolean.FALSE);
        check((boolean) disabled.getClass().getMethod("ok").invoke(disabled), "batch disable failed");
        synchronize(optionsText);
        Method into = store.getMethod("importFile", Context.class, String.class, String.class, String.class, byte[].class);
        Object imported = into.invoke(null, context, "standard", first, "不应替换原名", rows(0, 2).getBytes(StandardCharsets.UTF_8));
        check((boolean) imported.getClass().getMethod("ok").invoke(imported), "existing target import failed");
        Object view = imported.getClass().getMethod("value").invoke(imported);
        Object report = view.getClass().getMethod("importReport").invoke(view);
        check((int) report.getClass().getMethod("imported").invoke(report) == 0, "existing target duplicated entries");
        check((int) report.getClass().getMethod("duplicates").invoke(report) == 2, "existing target duplicate report");
        Method original = store.getMethod("importFile", Context.class, String.class, String.class, byte[].class);
        importReport(original, context, "合成重叠分组", rows(0, 2));
        loaded = value("dictionaryCollections", new Class<?>[] {String.class}, new JSONObject()
            .put("options", options).put("action", new JSONObject().put("operation", "load")).toString());
        String second = null;
        for (int i = 0; i < loaded.getJSONArray("collections").length(); i++) {
            JSONObject group = loaded.getJSONArray("collections").getJSONObject(i);
            if (first.equals(group.getString("id"))) {
                check(!group.getBoolean("enabled"), "target import enabled disabled group");
                check("合成导入".equals(group.getString("name")), "target import renamed group");
                check(group.getInt("entry_count") == 74, "target import changed unique entries");
            }
            if ("合成重叠分组".equals(group.getString("name"))) second = group.getString("id");
        }
        check(second != null, "overlapping group missing");
        Object enabled = selected.invoke(null, context, java.util.List.of(first, second, first), Boolean.TRUE);
        check((boolean) enabled.getClass().getMethod("ok").invoke(enabled), "batch enable failed");
        synchronize(optionsText);
        Object deleted = selected.invoke(null, context, java.util.List.of(second), null);
        check((boolean) deleted.getClass().getMethod("ok").invoke(deleted), "batch delete failed");
        synchronize(optionsText);
        try (SQLiteDatabase db = SQLiteDatabase.openDatabase(new File(context.getFilesDir(), "dictionaries/msime-pinyin.db").getPath(), null, SQLiteDatabase.OPEN_READONLY);
                android.database.Cursor cursor = db.rawQuery("SELECT count(*) FROM tbl_2_n", null)) {
            check(cursor.moveToFirst() && cursor.getInt(0) == 83, "deleting overlap removed surviving group entries");
        }
    }

    private void synchronize(String options) throws Exception {
        JSONObject synced = value("dictionaryCollections", new Class<?>[] {String.class}, new JSONObject()
            .put("options", new JSONObject(options)).put("action", new JSONObject().put("operation", "synchronize")).toString());
        check(synced.getInt("failed_count") == 0 && synced.getInt("pending_count") == 0, "ranking synchronization failed");
    }

    private static String word(int index) { return "" + (char) (0x4e00 + index) + "蒿"; }

    private static String capacityWord(int index) {
        return "" + (char) (0x4e00 + index / 200) + (char) (0x4e00 + index % 200);
    }

    private static String capacityRows() {
        StringBuilder text = new StringBuilder();
        for (int index = 0; index < 33555; index++) {
            text.append(capacityWord(index)).append("\tni hao\t").append(index % 7623).append('\n');
        }
        return text.toString();
    }

    private static String rows(int start, int count) {
        StringBuilder text = new StringBuilder();
        for (int index = start; index < start + count; index++) {
            text.append(word(index)).append("\tni'hao\t").append(index == 5 ? 20_000 : 10_000).append('\n');
        }
        return text.toString();
    }

    private static void check(boolean condition, String message) {
        if (!condition) throw new AssertionError(message);
    }
}
