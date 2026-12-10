package app.msime.android.policy;

import app.msime.android.HttpBodyPolicy;
import app.msime.android.JsonPolicy;
import app.msime.android.SafePaths;
import java.io.File;
import java.io.IOException;
import java.io.InputStream;
import java.nio.charset.StandardCharsets;
import java.nio.file.Files;
import java.nio.file.LinkOption;
import org.json.JSONException;
import org.json.JSONObject;

/** Bounded access to the small runtime-options document shared by the Android processes. */
public final class HostOptionsPolicy {
    /** The bootstrap document contains metadata and preferences, never dictionary payloads. */
    public static final int MAX_BYTES = 16 * 1024;

    private HostOptionsPolicy() {}

    /** Returns UTF-8 contents, or an empty string when the file is missing, unreadable or too large. */
    public static String read(File file) throws IOException {
        if (file == null || !Files.isRegularFile(file.toPath(), LinkOption.NOFOLLOW_LINKS)
                || !SafePaths.isSingleLink(file.toPath())) return "";
        if (Files.size(file.toPath()) > MAX_BYTES) return "";
        try (InputStream input = Files.newInputStream(file.toPath(), LinkOption.NOFOLLOW_LINKS)) {
            return new String(HttpBodyPolicy.readRequired(input, MAX_BYTES), StandardCharsets.UTF_8);
        }
    }

    /** Read the standard runtime-options document below a host files directory. */
    public static String readRuntimeOptions(File files) {
        if (files == null) return "";
        try {
            return read(new File(files, "runtime-options.json"));
        } catch (IOException error) {
            return "";
        }
    }

    /** Return the bootstrap state directory below a host files directory, or empty when absent. */
    public static String bootstrapStateDirectory(File files) {
        return files == null ? "" : new File(files, "bootstrap/state").getAbsolutePath();
    }

    /** Return the installed sound-pack directory below a host files directory, or null when absent. */
    public static File soundPacksDirectory(File files) {
        return files == null ? null : new File(files, "sound-packs");
    }

    /** Read one string field from the host options document, or empty when unavailable. */
    public static String readOption(File files, String key) {
        String raw = readRuntimeOptions(files);
        if (raw.isEmpty()) return "";
        try {
            return JsonPolicy.strictStringOrEmpty(new JSONObject(raw).opt(key));
        } catch (JSONException error) {
            return "";
        }
    }

    /**
     * 将 Android 的旧 HostOptions 文档转换成 Go Core 独立输入会话所需的 host_json。
     *
     * <p>两份文档的 api_version 虽然相同，结构却不同。Core 会话要求把四个引擎路径放在
     * paths 下，并用 preferences.dir 指向共享偏好目录，不能把 HostOptions 直接透传。
     */
    public static String coreInputHostJson(String options) throws JSONException {
        JSONObject source = new JSONObject(options == null ? "" : options);
        String resources = requiredAbsolute(source, "resources");
        String userData = requiredAbsolute(source, "user_data");
        String cache = requiredAbsolute(source, "cache");
        String dictionaries = requiredAbsolute(source, "dictionaries");
        String state = requiredAbsolute(source, "preferences_directory");

        JSONObject paths = new JSONObject()
            .put("resources", resources)
            .put("user_data", userData)
            .put("cache", cache)
            .put("dictionaries", dictionaries)
            .put("state", state);
        JSONObject host = new JSONObject()
            .put("phrase_preedit", true)
            .put("selection_statistics", false)
            .put("keyboard_reranker", false)
            .put("pause_rerank", true);
        JSONObject preferences = source.optJSONObject("preferences");
        if (preferences == null) throw new JSONException("Core host option preferences must be an object");
        JSONObject preferenceDocument = new JSONObject()
            .put("format_version", 1)
            .put("revision", 0)
            .put("preferences", preferences);
        JSONObject result = new JSONObject()
            .put("api_version", 1)
            .put("paths", paths)
            .put("preferences", new JSONObject().put("doc", preferenceDocument))
            .put("surface", "touch")
            .put("host", host)
            .put("statistics", true);
        String edition = JsonPolicy.strictStringOrEmpty(source.opt("edition"));
        if (!edition.isEmpty()) result.put("edition", edition);
        return result.toString();
    }

    private static String requiredAbsolute(JSONObject source, String key) throws JSONException {
        String value = JsonPolicy.strictStringOrEmpty(source.opt(key));
        if (value.isEmpty() || !new File(value).isAbsolute())
            throw new JSONException("Core host option " + key + " must be absolute");
        return value;
    }
}
