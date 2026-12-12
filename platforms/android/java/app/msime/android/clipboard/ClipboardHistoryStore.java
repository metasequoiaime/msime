package app.msime.android;

import android.content.Context;
import android.util.Log;
import app.msime.android.core.CoreClientCalls;
import app.msime.android.policy.HostOptionsPolicy;
import java.io.File;
import java.util.ArrayList;
import java.util.List;
import java.util.HashSet;
import java.util.Set;
import org.json.JSONArray;
import org.json.JSONException;
import org.json.JSONObject;

/**
 * Android 本机剪贴板历史的共享存储适配。主模式和访客模式分别存文件，设置页与键盘在各自模式下读同一份历史。
 * 排序、容量、淘汰、固定项和磁盘格式由 Go Core 的 `mobile_clipboard_history` 存储决定；此类转换键盘绘制所需的模型。
 */
public final class ClipboardHistoryStore {
    private static final String TAG = "MSIMEClipboard";
    private final String directory;
    private final String preferencesDirectory;
    private final Context context;
    private int limit = ClipboardHistoryPolicy.DEFAULT_LIMIT;

    /**
     * @param directory 历史根目录；共享存储把文件放在其下的 `MSIME` 目录
     */
    public ClipboardHistoryStore(File directory) {
        this(directory, null, null);
    }

    public ClipboardHistoryStore(File directory, String preferencesDirectory) {
        this(directory, preferencesDirectory, null);
    }

    private ClipboardHistoryStore(File directory, String preferencesDirectory, Context context) {
        this.directory = directory == null ? null : directory.getAbsolutePath();
        this.preferencesDirectory = preferencesDirectory;
        this.context = context;
    }

    /** 历史按访客模式隔离；容量始终从键盘共用的偏好目录读取。 */
    public static ClipboardHistoryStore forMode(Context context, ClipboardModePolicy.Mode mode) {
        File files = context.getFilesDir();
        return new ClipboardHistoryStore(ClipboardModePolicy.directory(files, mode),
            HostOptionsPolicy.readOption(files, "preferences_directory"), context);
    }

    public static ClipboardHistoryStore forContext(Context context) {
        return forMode(context, ClipboardModeStore.load(context));
    }

    public record Category(String id, String name) {}
    public record Catalog(List<Category> categories, int maxCategories, int maxNameCharacters) {}
    private List<Category> categories = List.of();

    public List<Category> categories() { return categories; }

    public Catalog catalog() {
        JSONObject value = request("categories", null, false);
        if (value == null) throw new IllegalStateException("Clipboard categories unavailable");
        return new Catalog(parseCategories(value), value.optInt("maxCategories"), value.optInt("maxNameCharacters"));
    }

    public boolean addCategory(String name) { return categoryAction("add_category", null, name, null); }
    public boolean renameCategory(String id, String name) { return categoryAction("rename_category", id, name, null); }
    public boolean removeCategory(String id) { return categoryAction("remove_category", id, null, null); }
    public boolean setCategory(String text, String id) { return categoryAction("set_category", id, null, text); }

    private boolean categoryAction(String operation, String id, String name, String text) {
        try {
            JSONObject action = new JSONObject().put("operation", operation);
            if (id != null) action.put("id", id);
            if (name != null) action.put("name", name);
            if (text != null) action.put("text", text);
            JSONObject value = send(action);
            return value != null && JsonPolicy.strictTrue(value.opt("updated"));
        } catch (JSONException | LinkageError error) {
            throw new IllegalStateException("Clipboard category operation unavailable", error);
        }
    }

    private List<Category> parseCategories(JSONObject value) {
        JSONArray values = value.optJSONArray("categories");
        if (values == null) throw new IllegalStateException("Clipboard categories unavailable");
        List<Category> result = new ArrayList<>();
        for (int index = 0; index < values.length(); index++) {
            JSONObject category = values.optJSONObject(index);
            if (category == null || !(category.opt("id") instanceof String)
                || !(category.opt("name") instanceof String)) throw new IllegalStateException("Invalid clipboard category");
            result.add(new Category(category.optString("id"), category.optString("name")));
        }
        return List.copyOf(result);
    }

    public List<ClipboardHistory.Item> load() {
        return entries(request("load", null, false));
    }

    public int limit() {
        return limit;
    }

    /**
     * Add one entry.
     *
     * <p>Returns null when it was stored, and the shared store's own reason when it was not.
     * Deliberately not annotated: this file is compiled by the JVM smoke stage, which skips any
     * source that imports androidx, and being excluded from that compile is worse than a
     * contract stated in prose. The
     * reason used to be discarded, so a refusal for a control character or an over-long text
     * 结果曾被显示成所选容量的记录全部固定。
     */
    public String add(String text) {
        if (!ClipboardHistoryPolicy.hasText(text)) {
            throw new IllegalArgumentException("Clipboard has no usable text");
        }
        JSONObject response = request("capture", text, false);
        updateLimit(response);
        if (response != null && JsonPolicy.strictTrue(response.opt("captured"))) return null;
        String reason = response == null ? "" : JsonPolicy.strictStringOrEmpty(response.opt("reason"));
        return reason;
    }

    /** Entries are identified by their text, which is how the shared store names them. */
    public void remove(String text) {
        request("remove", text, false);
    }

    /** 原子删除多条记录，并交回删除前的完整快照供撤销。 */
    public List<ClipboardHistory.Item> removeMany(List<String> texts) {
        if (texts == null || texts.isEmpty()) return List.of();
        JSONObject response = request("remove_many", texts);
        return entriesArray(response == null ? null : response.optJSONArray("removed"));
    }

    /** 原子恢复删除前的快照，保留时间戳和固定状态。 */
    public void restoreMany(List<ClipboardHistory.Item> items) {
        if (items == null || items.isEmpty()) return;
        try {
            JSONArray entries = new JSONArray();
            for (ClipboardHistory.Item item : items) entries.put(new JSONObject()
                .put("text", item.text()).put("timestampMs", item.timestamp())
                .put("pinned", item.pinned()).put("categoryId", item.categoryId()));
            request("restore_many", entries);
        } catch (JSONException error) {
            throw new IllegalArgumentException("Clipboard history restore entries are invalid", error);
        }
    }

    public void setPinned(String text, boolean pinned) {
        request("set_pinned", text, pinned);
    }

    /**
     * 把一条历史的文字改成 `replacement`（#5971）。条目按原文找，改完留在原位，时间戳和固定状态都不变；新文字和另一条已有的历史相同时两条合并。规则都在共享存储里（`crates/client-core/src/clipboard.rs` 的 `replace`），这里只把它的答复换成 {@link ClipboardHistoryPolicy.EditResult}。
     *
     * <p>存储写不进去或文件已坏时和其他操作一样抛 {@link IllegalStateException}。
     */
    public ClipboardHistoryPolicy.EditResult replace(String text, String replacement) {
        if (text == null || text.isEmpty() || replacement == null) {
            throw new IllegalArgumentException("Clipboard edit needs the original and the new text");
        }
        JSONObject response = request("replace", text, false, replacement);
        if (response == null) throw new IllegalStateException("Clipboard history replace had no answer");
        if (JsonPolicy.strictTrue(response.opt("replaced"))) {
            return JsonPolicy.strictTrue(response.opt("merged"))
                ? ClipboardHistoryPolicy.EditResult.MERGED : ClipboardHistoryPolicy.EditResult.SAVED;
        }
        return ClipboardHistoryPolicy.editRejection(JsonPolicy.strictStringOrEmpty(response.opt("reason")));
    }

    /** 全文格式由共享 Rust 生成，Android 只负责把快照写到用户选定的位置。 */
    public record Export(String text, int count) {}

    public Export exportText() {
        JSONObject value = request("export_text", null, false);
        if (value == null || !(value.opt("text") instanceof String))
            throw new IllegalStateException("Clipboard export had no answer");
        return new Export(value.optString("text"), value.optInt("count", 0));
    }

    /** 按用户选中的文字生成同一格式的有限快照；顺序、置顶状态和原文沿用共享历史。 */
    public Export exportSelectedText(List<String> selectedTexts) {
        if (selectedTexts == null || selectedTexts.isEmpty()) return new Export("", 0);
        Set<String> selected = new HashSet<>(selectedTexts);
        List<ClipboardHistory.Item> entries = new ArrayList<>();
        for (ClipboardHistory.Item item : load()) {
            if (selected.contains(item.text())) entries.add(item);
        }
        StringBuilder text = new StringBuilder("水杉剪贴板历史，共 ").append(entries.size()).append(" 条\n");
        for (int index = 0; index < entries.size(); index++) {
            ClipboardHistory.Item item = entries.get(index);
            text.append("\n========== ").append(index + 1);
            if (item.pinned()) text.append(" · 已置顶");
            text.append(" ==========\n").append(item.text()).append('\n');
        }
        return new Export(text.toString(), entries.size());
    }

    public void clear() {
        request("clear", null, false);
    }

    /**
     * 按当前共享偏好清理关闭的历史；旧的关闭回调不能删除重新开启后的记录。
     * 偏好核对与清空由 Rust 持同一把偏好锁完成，读写失败不阻止键盘显示。
     * 用户主动清空仍走 {@link #clear()}，不受开关限制并向调用者报告失败。
     */
    public void clearQuietly() {
        try {
            request("clear_if_disabled", null, false);
        } catch (IllegalStateException error) {
            Log.w(TAG, "Clipboard history could not be cleared", error);
        }
    }

    private JSONObject request(String operation, String text, boolean pinned) {
        return request(operation, text, pinned, null);
    }

    private JSONObject request(String operation, List<String> texts) {
        if (directory == null) return null;
        try {
            JSONObject action = new JSONObject().put("operation", operation).put("texts", new JSONArray(texts));
            return send(action);
        } catch (JSONException | LinkageError error) {
            throw new IllegalStateException("Clipboard history " + operation + " could not reach the shared store", error);
        }
    }

    private JSONObject request(String operation, JSONArray entries) {
        if (directory == null) return null;
        try {
            JSONObject action = new JSONObject().put("operation", operation).put("entries", entries);
            return send(action);
        } catch (JSONException | LinkageError error) {
            throw new IllegalStateException("Clipboard history " + operation + " could not reach the shared store", error);
        }
    }

    /** 共享入口要的请求文档：以 `operation` 区分操作的一个对象；`replacement` 只用于 `replace`，其他操作传 null。 */
    private JSONObject request(String operation, String text, boolean pinned, String replacement) {
        if (directory == null) return null;
        try {
            JSONObject action = new JSONObject().put("operation", operation);
            if (text != null) action.put("text", text);
            if ("set_pinned".equals(operation)) action.put("pinned", pinned);
            if (replacement != null) action.put("replacement", replacement);
            return send(action);
        } catch (JSONException | LinkageError error) {
            throw new IllegalStateException(
                "Clipboard history " + operation + " could not reach the shared store", error);
        }
    }

    private JSONObject send(JSONObject action) throws JSONException {
        JSONObject payload = new JSONObject().put("directory", directory).put("action", action);
        if (preferencesDirectory != null && !preferencesDirectory.isEmpty())
            payload.put("preferences_directory", preferencesDirectory);
        String raw;
        if (context == null) {
            raw = NativeClient.mobileClipboardHistory(payload.toString());
        } else {
            try {
                raw = CoreClientCalls.call(context, "mobile_clipboard_history", payload.toString());
                if (!CoreClientCalls.isEnvelope(raw)) raw = null;
            } catch (Exception | LinkageError unavailable) {
                raw = null;
            }
            if (raw == null) throw new JSONException("clipboard history core unavailable");
        }
        JSONObject response = new JSONObject(raw);
        String operation = action.optString("operation", "unknown");
        if (!JsonPolicy.strictTrue(response.opt("ok"))) {
                // Name the operation and carry the shared entry's own reason. Without them a
                // refusal reaches the log as one indistinguishable sentence, which is how an
                // Android-only file-locking failure read as "the clipboard is broken somehow"
                // for as long as it did.
                String reason = JsonPolicy.strictString(response.opt("error"));
            throw new IllegalStateException("Clipboard history " + operation
                + " refused: " + (reason == null ? "no reason given" : reason));
        }
        return JsonPolicy.objectValue(response);
    }

    private List<ClipboardHistory.Item> entriesArray(JSONArray values) {
        List<ClipboardHistory.Item> items = new ArrayList<>();
        if (values == null) return items;
        for (int index = 0; index < values.length(); index++) {
            JSONObject entry = values.optJSONObject(index);
            if (entry == null) continue;
            String text = JsonPolicy.strictString(entry.opt("text"));
            Boolean pinned = JsonPolicy.strictBoolean(entry.opt("pinned"));
            if (text != null && pinned != null)
                items.add(new ClipboardHistory.Item(text,
                    ClipboardHistoryPolicy.timestampValue(entry.opt("timestampMs")), pinned,
                    JsonPolicy.strictString(entry.opt("categoryId"))));
        }
        return items;
    }

    private List<ClipboardHistory.Item> entries(JSONObject value) {
        updateLimit(value);
        if (value == null) throw new IllegalStateException("Clipboard history unavailable");
        categories = parseCategories(value);
        List<ClipboardHistory.Item> items = new ArrayList<>(limit);
        JSONArray entries = value == null ? null : value.optJSONArray("entries");
        if (entries == null) return items;
        for (int index = 0; index < entries.length(); index++) {
            JSONObject entry = entries.optJSONObject(index);
            if (entry == null) continue;
            String text = JsonPolicy.strictString(entry.opt("text"));
            if (text == null || text.isEmpty()) continue;
            Object rawPinned = entry.opt("pinned");
            Boolean pinned = rawPinned == null || rawPinned == JSONObject.NULL
                ? Boolean.FALSE : JsonPolicy.strictBoolean(rawPinned);
            if (pinned == null) continue;
            items.add(new ClipboardHistory.Item(text,
                ClipboardHistoryPolicy.timestampValue(entry.opt("timestampMs")), pinned,
                    JsonPolicy.strictString(entry.opt("categoryId"))));
        }
        return items;
    }

    private void updateLimit(JSONObject value) {
        if (value == null) return;
        int reported = NumberPolicy.strictInt(value.opt("limit"), ClipboardHistoryPolicy.DEFAULT_LIMIT);
        if (ClipboardHistoryPolicy.isSupportedLimit(reported)) limit = reported;
    }

}
