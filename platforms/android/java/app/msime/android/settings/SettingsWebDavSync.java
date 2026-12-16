package app.msime.android;

import android.content.Context;
import android.os.Build;
import app.msime.android.policy.HostOptionsPolicy;
import java.io.File;
import java.util.ArrayList;
import java.util.List;
import org.json.JSONException;
import org.json.JSONObject;

/** 把 Android 的设置同步操作交给共享 Rust。调用方在工作线程使用。 */
public final class SettingsWebDavSync {
    public record Configuration(long revision, boolean configured, String url, String username,
            boolean passwordSaved) {}

    public record Connection(String url, String username, String password) {
        @Override public String toString() { return "WebDAV connection"; }

        boolean keepsPassword(Configuration saved) {
            return password.isEmpty() && saved.passwordSaved()
                && url.equals(saved.url()) && username.equals(saved.username());
        }
    }

    public record Status(boolean registered, boolean approved, String code) {}

    public record Schedule(boolean pendingChanges, Long lastSuccess, String lastError, Long waitUntil) {}

    public record Run(Schedule schedule, List<String> conflicts, String error) {}

    public static final class Failure extends Exception {
        private static final long serialVersionUID = 1L;
        public final String code;

        Failure(String code) {
            super(code);
            this.code = code;
        }
    }

    private final String preferencesDirectory;
    private final String stateRoot;

    private SettingsWebDavSync(String preferencesDirectory, String stateRoot) {
        this.preferencesDirectory = preferencesDirectory;
        this.stateRoot = stateRoot;
    }

    public static SettingsWebDavSync open(Context context) throws Failure {
        String preferences = HostOptionsPolicy.readOption(context.getFilesDir(), "preferences_directory");
        File noBackup = context.getNoBackupFilesDir();
        if (preferences.isEmpty() || noBackup == null) throw new Failure("host_not_prepared");
        return new SettingsWebDavSync(preferences, noBackup.getAbsolutePath());
    }

    private JSONObject paths() throws JSONException {
        return new JSONObject().put("preferences_directory", preferencesDirectory)
            .put("sync_state_root", stateRoot);
    }

    boolean startBackground() throws Failure {
        try {
            return JsonPolicy.strictTrue(new JSONObject(NativeClient.startSettingsSync(paths().toString())).opt("ok"));
        } catch (JSONException | RuntimeException | LinkageError error) {
            throw new Failure("invalid_response");
        }
    }

    public Configuration configuration() throws Failure {
        return configuration(call("configuration"));
    }

    public Configuration save(Configuration saved, Connection connection) throws Failure {
        try {
            JSONObject action = action("configure").put("expected_revision", saved.revision())
                .put("keep_password", connection.keepsPassword(saved));
            JSONObject draft = new JSONObject().put("url", connection.url())
                .put("username", connection.username()).put("password", connection.password());
            return configuration(call(action, draft, false));
        } catch (JSONException malformed) {
            throw new Failure("invalid_settings_sync");
        }
    }

    public Status status() throws Failure {
        JSONObject value = call("status");
        String id = JsonPolicy.strictString(value.opt("device_id"));
        return new Status(CloudClipboardE2e.validDeviceId(id), requiredBoolean(value, "approved"),
            JsonPolicy.strictStringOrEmpty(value.opt("code")));
    }

    public Schedule schedule() throws Failure {
        return schedule(call("schedule_status"));
    }

    public CloudClipboardApi.Devices devices(boolean register) throws Failure {
        try {
            return devices(call(action("devices"), null, register));
        } catch (JSONException malformed) {
            throw new Failure("invalid_settings_sync");
        }
    }

    public CloudClipboardApi.Devices decide(String deviceId, boolean approve) throws Failure {
        if (!CloudClipboardE2e.validDeviceId(deviceId)) throw new Failure("invalid_settings_sync");
        try {
            return devices(call(action(approve ? "approve" : "reject").put("device_id", deviceId), null, false));
        } catch (JSONException malformed) {
            throw new Failure("invalid_settings_sync");
        }
    }

    public Run syncNow() throws Failure {
        try {
            JSONObject value = call(action("scheduled").put("trigger", "manual"), null, false);
            JSONObject result = value.optJSONObject("report");
            JSONObject report = result == null ? null : result.optJSONObject("Ok");
            List<String> conflicts = new ArrayList<>();
            if (report != null) {
                var fields = report.getJSONArray("conflicts");
                for (int index = 0; index < fields.length(); index++) conflicts.add(fields.getString(index));
            }
            return new Run(schedule(value.getJSONObject("status")), List.copyOf(conflicts),
                result == null ? "" : JsonPolicy.strictStringOrEmpty(result.opt("Err")));
        } catch (JSONException malformed) {
            throw new Failure("invalid_response");
        }
    }

    private JSONObject call(String operation) throws Failure {
        try {
            return call(action(operation), null, false);
        } catch (JSONException malformed) {
            throw new Failure("invalid_settings_sync");
        }
    }

    private JSONObject call(JSONObject action, JSONObject draft, boolean register) throws Failure {
        try {
            JSONObject request = paths().put("action", action);
            if (draft != null) request.put("config", draft);
            if (register) request.put("create_identity", true)
                .put("device_name", CloudClipboardE2e.deviceName(Build.MANUFACTURER, Build.MODEL));
            JSONObject response = new JSONObject(NativeClient.settingsSync(request.toString()));
            if (!JsonPolicy.strictTrue(response.opt("ok"))) {
                String error = JsonPolicy.strictStringOrEmpty(response.opt("error"));
                throw new Failure(error.isEmpty() ? "invalid_response" : error);
            }
            return response.getJSONObject("value");
        } catch (JSONException | RuntimeException | LinkageError error) {
            throw new Failure("invalid_response");
        }
    }

    private static JSONObject action(String operation) throws JSONException {
        return new JSONObject().put("operation", operation);
    }

    private static Configuration configuration(JSONObject value) throws Failure {
        Long revision = JsonPolicy.nonNegativeLong(value.opt("revision"));
        if (revision == null) throw new Failure("invalid_response");
        return new Configuration(revision, requiredBoolean(value, "configured"),
            JsonPolicy.strictStringOrEmpty(value.opt("url")), JsonPolicy.strictStringOrEmpty(value.opt("username")),
            requiredBoolean(value, "password_saved"));
    }

    private static Schedule schedule(JSONObject value) throws Failure {
        return new Schedule(requiredBoolean(value, "pending_changes"),
            JsonPolicy.nonNegativeLong(value.opt("last_success_ms")),
            JsonPolicy.strictStringOrEmpty(value.opt("last_error")),
            JsonPolicy.nonNegativeLong(value.opt("budget_wait_until")));
    }

    private static boolean requiredBoolean(JSONObject value, String key) throws Failure {
        Boolean result = JsonPolicy.strictBoolean(value.opt(key));
        if (result == null) throw new Failure("invalid_response");
        return result;
    }

    private static CloudClipboardApi.Devices devices(JSONObject value) throws Failure {
        try {
            return CloudClipboardApi.parseDevices(value.toString());
        } catch (CloudApi.Failure error) {
            throw new Failure("invalid_response");
        }
    }
}
