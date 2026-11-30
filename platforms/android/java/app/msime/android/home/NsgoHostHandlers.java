package app.msime.android.home;

import android.Manifest;
import android.app.Activity;
import android.app.KeyguardManager;
import android.content.Context;
import android.content.Intent;
import android.content.pm.PackageManager;
import android.database.Cursor;
import android.net.Uri;
import android.provider.ContactsContract;
import android.provider.DocumentsContract;
import android.util.Log;
import androidx.activity.result.ActivityResult;
import androidx.biometric.BiometricManager;
import androidx.biometric.BiometricPrompt;
import androidx.core.content.ContextCompat;
import app.msime.android.AccountStore;
import app.msime.android.AndroidLocalSettings;
import app.msime.android.CommonPhrasesStore;
import app.msime.android.ExportDirectory;
import app.msime.android.KeyLayoutStyleMigration;
import app.msime.android.NativeClient;
import app.msime.android.SyncSignals;
import app.msime.android.SyncSwitch;
import app.msime.android.SystemAuthenticators;
import app.msime.android.ThreadPolicy;
import dev.oneo.nsgo.NsgoView;
import java.io.IOException;
import java.nio.file.Path;
import java.util.ArrayList;
import java.util.HashMap;
import java.util.LinkedHashMap;
import java.util.LinkedHashSet;
import java.util.List;
import java.util.Locale;
import java.util.Map;
import java.util.Set;
import java.util.UUID;
import java.util.concurrent.ExecutorService;
import java.util.concurrent.Executors;
import java.util.concurrent.RejectedExecutionException;
import org.json.JSONArray;
import org.json.JSONException;
import org.json.JSONObject;

/**
 * The host side of the NSGo settings' channel (design section 2.6, "移动端 native host channel"; the names are apps/settings-nsgo/internal/platform/native.go's): msime.call, which carries every Rust call of the Go app to {@code msime_client_call} in this process, and the native.* calls for what only the Android app can do.
 *
 * <p>NsgoView calls every handler on the UI thread. msime.call goes at once to a pool of {@link #CALL_THREADS} workers, since a call may block for as long as its method does (events.poll waits up to 25 s); each call answers exactly once through {@link NsgoCalls}, so a Java exception, a failed JNI load or a refused submission still sends the Go side a rejection rather than leaving its call to wait out its deadline. A post (the Go client's host.unserve and events.unwatch while it closes, which NSGo sends without waiting) runs the same way and its answer goes nowhere.
 *
 * <p>The Rust core lives as long as this process and keeps what a client declared: the host ops it serves (host.serve) and the preference watches it started (events.watch). The Go process does not outlive its activity and may be killed before its own withdrawal leaves, so this class follows both through the calls it forwards in a {@link NsgoHostLedger} and {@link #detach} withdraws whatever is left; the ledgers of every attached instance count the ops together, so only the last instance holding one withdraws it.
 *
 * <p>The native.* handlers port what the Java pages did themselves: LocalBackup and ExportDirectory for the backup page, ContactsContract for the contacts page, CommonPhrasesStore's seeding and starter adoption, KeyLayoutStyleMigration, SignIn's local sign-out, the session store of AccountStore, ImeSetup and BiometricPrompt with SystemAuthenticators. A successful preference write through msime.call marks settings dirty for cloud sync, as HostStore.savePreferences does after every write of a Java page.
 */
final class NsgoHostHandlers {
    private static final String TAG = "MSIMENsgo";
    static final int CALL_THREADS = 8;
    /** The page keeps the first number of each name and stops at this many names (ContactsPage.readContacts); reading stops once the rows hold that many. */
    private static final int CONTACT_NAMES = 1000;
    /** Document types a backup may be listed under: some file managers label a zip application/octet-stream (BackupPage.startRestore). */
    private static final String[] BACKUP_TYPES = {"application/zip", "application/x-zip-compressed", "application/octet-stream"};
    /** Methods that write the shared preferences on the user's behalf. account's preferences_apply is a cloud download and is not one. */
    private static final Set<String> PREFERENCE_WRITES = Set.of(
        "save_preferences", "settings.save_preferences", "restore_default_preferences", "import_settings");

    private final NsgoSettingsActivity activity;
    private final Context context;
    private final NsgoView view;
    private final ExecutorService calls = Executors.newFixedThreadPool(CALL_THREADS,
        ThreadPolicy.namedDaemonFactory("msime-nsgo-call"));
    /** The native.* work that reads files or the network, apart from the calls so a long backup never holds back a Rust call. */
    private final ExecutorService work = Executors.newFixedThreadPool(2,
        ThreadPolicy.namedDaemonFactory("msime-nsgo-host"));
    /** What the Go client declared to the core, and whether this instance has closed. */
    private final NsgoHostLedger ledger = new NsgoHostLedger(NsgoHostLedger.PROCESS);
    /** Backups native.backup_import prepared, by token, until a restore or discard takes them. */
    private final Map<String, Path> prepared = new HashMap<>();
    @androidx.annotation.Nullable private BiometricPrompt authentication;

    NsgoHostHandlers(NsgoSettingsActivity activity, NsgoView view) {
        this.activity = activity;
        this.context = activity.getApplicationContext();
        this.view = view;
    }

    /** Registers every handler; before the view starts the Go process, which reads them as it starts. */
    void attach() {
        view.handle("msime.call", this::msimeCall);
        view.handle("native.session_store", (data, reply) -> work(reply, () -> {
            try {
                return Map.of("session_store", AccountStore.sessionStore(context));
            } catch (AccountStore.Failure failure) {
                throw new HostFailure("session store: " + failure.code);
            }
        }));
        view.handle("native.open_ime_settings", (data, reply) -> {
            if (ImeSetup.tryOpenSettings(activity)) reply.resolve(null);
            else reply.reject("the system's keyboard settings cannot be opened");
        });
        view.handle("native.show_ime_picker", (data, reply) -> {
            try {
                ImeSetup.makeDefault(activity);
                reply.resolve(null);
            } catch (RuntimeException unavailable) {
                reply.reject("the input method picker is unavailable: " + unavailable);
            }
        });
        view.handle("native.ime_status", (data, reply) -> {
            Map<String, Object> status = new HashMap<>();
            Boolean enabled = ImeSetup.enabledState(activity);
            Boolean current = ImeSetup.currentState(activity);
            if (enabled != null) status.put("enabled", enabled);
            if (current != null) status.put("current", current);
            reply.resolve(status);
        });
        view.handle("native.authenticate", this::authenticate);
        view.handle("native.open_legacy", (data, reply) -> {
            Intent intent = NsgoSettings.legacyIntent(activity, text(data, "route"));
            if (intent == null) {
                reply.reject("native.open_legacy needs a route");
                return;
            }
            activity.startActivity(intent);
            reply.resolve(null);
        });
        view.handle("native.close", (data, reply) -> {
            reply.resolve(null);
            activity.finish();
        });
        view.handle("native.backup_export", this::backupExport);
        view.handle("native.backup_import", this::backupImport);
        view.handle("native.pick_contacts", this::pickContacts);
        view.handle("native.common_phrases_seed", (data, reply) -> work(reply, () -> {
            CommonPhrasesStore.Result result = CommonPhrasesStore.load(context);
            if (!result.ok()) throw new HostFailure(result.failure());
            return Map.of();
        }));
        view.handle("native.common_phrases_changed", (data, reply) -> {
            List<String> adopt = texts(data, "adopt");
            work(reply, () -> {
                SyncSignals.markDirty(context, SyncSwitch.PHRASES);
                try {
                    CommonPhrasesStore.adoptStarters(context, adopt);
                } catch (IOException failed) {
                    throw new HostFailure("the starter phrases record cannot be written: " + failed.getMessage());
                }
                return Map.of();
            });
        });
        view.handle("native.signed_out", (data, reply) -> work(reply, () -> {
            SignIn.signOut(context);
            return Map.of();
        }));
        view.handle("native.migrate_key_layout", (data, reply) -> work(reply,
            () -> Map.of("migrated", KeyLayoutStyleMigration.migrate(context, HostStore.directory(context)))));
    }

    /** Runs task on the native worker, for the activity's own file reads. */
    void background(Runnable task) {
        try {
            work.execute(task);
        } catch (RejectedExecutionException closing) {
            Log.i(TAG, "host work after the settings closed was dropped");
        }
    }

    /**
     * Ends this instance as its activity is destroyed, after the view stopped the Go process: no further call runs, the host ops only this instance still held are withdrawn with host.unserve and its watches with events.unwatch, the prepared backups are deleted, and the workers stop once what they already took finishes. A prompt still showing is cancelled.
     */
    void detach() {
        NsgoHostLedger.Teardown left = ledger.close();
        if (left == null) return;
        if (authentication != null) authentication.cancelAuthentication();
        authentication = null;
        List<Path> backups;
        synchronized (prepared) {
            backups = new ArrayList<>(prepared.values());
            prepared.clear();
        }
        Runnable teardown = () -> {
            if (!left.unserve().isEmpty()) forward("host.unserve", opsParams(left.unserve()));
            for (long watch : left.unwatch()) forward("events.unwatch", "{\"watch\":" + watch + "}");
            for (Path backup : backups) LocalBackup.discard(backup);
        };
        try {
            calls.execute(teardown);
        } catch (RejectedExecutionException impossible) {
            new Thread(teardown, "msime-nsgo-teardown").start();
        }
        calls.shutdown();
        work.shutdown();
    }

    // ---- msime.call ----

    private void msimeCall(Object data, NsgoView.HostReply reply) {
        String method = text(data, "method");
        Object params = data instanceof Map<?, ?> map ? map.get("params") : null;
        if (method == null || method.isEmpty() || (params != null && !(params instanceof String))) {
            reply.reject("msime.call needs {method, params: string}");
            return;
        }
        String body = (String) params;
        NsgoCalls.Answer answer = answer(reply);
        NsgoCalls.submit(calls, () -> call(method, body, answer), answer);
    }

    /** One forwarded call, answered exactly once by NsgoCalls; a preference write the core accepted then marks settings dirty for cloud sync. */
    private void call(String method, String params, NsgoCalls.Answer answer) {
        String envelope = NsgoCalls.answer(method, () -> forwarded(method, params), answer);
        if (envelope != null && PREFERENCE_WRITES.contains(method)) {
            JSONObject written = parse(envelope);
            if (written != null && written.optBoolean("ok", false)) SyncSignals.markDirty(context, SyncSwitch.SETTINGS);
        }
    }

    /** NsgoView's reply as NsgoCalls' answer, logging a failed call. */
    private static NsgoCalls.Answer answer(NsgoView.HostReply reply) {
        return new NsgoCalls.Answer() {
            @Override public void resolve(String envelope) { reply.resolve(envelope); }

            @Override public void reject(String message) { reply.reject(message); }

            @Override public void failed(String method, Throwable error) { Log.w(TAG, "msime.call " + method + " failed", error); }
        };
    }

    /** The Go client's call through to the core, with what it declares or withdraws followed in the ledger. After detach a new host.serve or events.watch is refused rather than declared. */
    private String forwarded(String method, String params) {
        if (method.equals("host.unserve")) return unserve(params);
        if (ledger.closed() && (method.equals("host.serve") || method.equals("events.watch"))) {
            throw new NsgoCalls.Refusal(NsgoCalls.CLOSED);
        }
        String envelope = NativeClient.call(method, params);
        if (observed(method)) {
            JSONObject answer = parse(envelope);
            if (answer != null) observe(method, params, answer);
        }
        return envelope;
    }

    private static boolean observed(String method) {
        return method.equals("host.serve") || method.equals("events.watch") || method.equals("events.unwatch");
    }

    /** Follows what a forwarded call declared to the core or withdrew from it. A declaration that lands after detach is withdrawn at once, so a call already running as the activity ends leaves nothing behind. */
    private void observe(String method, String params, JSONObject answer) {
        boolean ok = answer.optBoolean("ok", false);
        switch (method) {
            case "host.serve" -> {
                if (!ok) return;
                List<String> late = ledger.served(opsOf(params));
                if (!late.isEmpty()) forward("host.unserve", opsParams(late));
            }
            case "events.watch" -> {
                JSONObject value = ok ? answer.optJSONObject("value") : null;
                long watch = value == null ? 0 : value.optLong("watch", 0);
                if (ledger.watched(watch)) forward("events.unwatch", "{\"watch\":" + watch + "}");
            }
            case "events.unwatch" -> {
                try {
                    ledger.unwatched(new JSONObject(params).optLong("watch", 0));
                } catch (JSONException | NullPointerException malformed) {
                    // The core answered the malformed request itself; there is nothing to forget.
                }
            }
            default -> { }
        }
    }

    /** The Go client's own host.unserve: only the ops the ledger lets go reach the core (NsgoHostLedger#unserve). */
    private String unserve(String params) {
        List<String> withdraw = ledger.unserve(opsOf(params));
        if (withdraw.isEmpty()) return "{\"ok\":true,\"value\":null}";
        return NativeClient.call("host.unserve", opsParams(withdraw));
    }

    /** A call of this class's own, not the Go app's: its answer only goes to the log. */
    private static void forward(String method, String params) {
        try {
            JSONObject answer = parse(NativeClient.call(method, params));
            if (answer == null || !answer.optBoolean("ok", false)) Log.w(TAG, method + " was refused: " + answer);
        } catch (RuntimeException | LinkageError error) {
            Log.w(TAG, method + " failed", error);
        }
    }

    private static List<String> opsOf(String params) {
        List<String> out = new ArrayList<>();
        try {
            JSONArray list = new JSONObject(params).optJSONArray("ops");
            if (list == null) return out;
            for (int i = 0; i < list.length(); i++) {
                Object op = list.opt(i);
                if (op instanceof String name) out.add(name);
            }
        } catch (JSONException | NullPointerException malformed) {
            // The core refuses malformed params itself; nothing was declared.
        }
        return out;
    }

    private static String opsParams(List<String> ops) {
        return new JSONObject(Map.of("ops", new JSONArray(ops))).toString();
    }

    @androidx.annotation.Nullable private static JSONObject parse(String envelope) {
        try {
            return new JSONObject(envelope);
        } catch (JSONException malformed) {
            return null;
        }
    }

    // ---- native.authenticate ----

    /** BiometricPrompt over SystemAuthenticators.allowed(), as the backup and statistics pages ask: a device without a screen lock answers unavailable, which the statistics gate lets through and the backup page refuses; a secure device that still cannot authenticate rejects, which both treat as no authentication; a dismissed or failed prompt answers authenticated false. */
    private void authenticate(Object data, NsgoView.HostReply reply) {
        KeyguardManager keyguard = activity.getSystemService(KeyguardManager.class);
        if (keyguard == null || !keyguard.isDeviceSecure()) {
            reply.resolve(Map.of("authenticated", false, "unavailable", true));
            return;
        }
        int authenticators = SystemAuthenticators.allowed();
        if (BiometricManager.from(activity).canAuthenticate(authenticators) != BiometricManager.BIOMETRIC_SUCCESS) {
            reply.reject("这台设备没有可用的系统认证");
            return;
        }
        if (authentication != null || activity.isFinishing()) {
            reply.reject("another authentication is showing");
            return;
        }
        String title = text(data, "title");
        String reason = text(data, "reason");
        authentication = new BiometricPrompt(activity, ContextCompat.getMainExecutor(activity),
            new BiometricPrompt.AuthenticationCallback() {
                @Override public void onAuthenticationSucceeded(BiometricPrompt.AuthenticationResult result) {
                    authentication = null;
                    reply.resolve(Map.of("authenticated", true));
                }

                @Override public void onAuthenticationError(int errorCode, CharSequence errorString) {
                    authentication = null;
                    reply.resolve(Map.of("authenticated", false));
                }
            });
        BiometricPrompt.PromptInfo.Builder prompt = new BiometricPrompt.PromptInfo.Builder()
            .setTitle(title == null || title.isBlank() ? "验证身份" : title)
            .setAllowedAuthenticators(authenticators);
        if (reason != null && !reason.isBlank()) prompt.setSubtitle(reason);
        authentication.authenticate(prompt.build());
    }

    // ---- native.backup_export / native.backup_import (BackupPage) ----

    private void backupExport(Object data, NsgoView.HostReply reply) {
        String operation = text(data, "operation");
        if (operation == null) operation = "";
        switch (operation) {
            case "directory" -> work(reply, () -> {
                String saved = ExportDirectory.saved(context, AndroidLocalSettings.BACKUP_EXPORT_TREE);
                if (saved.isEmpty()) return Map.of("saved", false, "name", "", "available", false);
                try {
                    return Map.of("saved", true, "name", ExportDirectory.inspect(context, saved).name(), "available", true);
                } catch (IOException | RuntimeException unavailable) {
                    return Map.of("saved", true, "name", "", "available", false);
                }
            });
            case "choose_directory" -> work(reply, () -> {
                String previous = ExportDirectory.saved(context, AndroidLocalSettings.BACKUP_EXPORT_TREE);
                activity.runOnUiThread(() -> chooseDirectory(previous, reply));
                return Deferred.ANSWER;
            });
            case "clear_directory" -> work(reply, () -> {
                try {
                    String previous = ExportDirectory.saved(context, AndroidLocalSettings.BACKUP_EXPORT_TREE);
                    AndroidLocalSettings.put(context, AndroidLocalSettings.BACKUP_EXPORT_TREE, "");
                    if (!previous.isEmpty()) ExportDirectory.releaseIfUnused(context, previous);
                    return Map.of();
                } catch (IOException failed) {
                    throw new HostFailure("the backup folder cannot be forgotten: " + failed.getMessage());
                }
            });
            case "export" -> work(reply, () -> {
                String tree = ExportDirectory.saved(context, AndroidLocalSettings.BACKUP_EXPORT_TREE);
                if (!tree.isEmpty()) return exported(true, LocalBackup.exportToDirectory(context, tree));
                String name = LocalBackup.defaultName(context);
                activity.runOnUiThread(() -> {
                    boolean started = activity.createDocument(name, uri -> {
                        if (uri == null) {
                            reply.resolve(Map.of("cancelled", true));
                            return;
                        }
                        work(reply, () -> exported(false, LocalBackup.export(context, uri)));
                    });
                    if (!started) reply.reject("the system's document picker is unavailable");
                });
                return Deferred.ANSWER;
            });
            default -> reply.reject("native.backup_export has no operation " + operation);
        }
    }

    private static Map<String, Object> exported(boolean toDirectory, @androidx.annotation.Nullable String message) {
        Map<String, Object> out = new HashMap<>();
        out.put("to_directory", toDirectory);
        if (message != null) out.put("message", message);
        return out;
    }

    /** The folder picker BackupPage.launchDirectoryPicker opens, starting at the remembered folder; the choice is remembered with a persistable grant. */
    private void chooseDirectory(String previous, NsgoView.HostReply reply) {
        Intent intent = new Intent(Intent.ACTION_OPEN_DOCUMENT_TREE).addFlags(
            Intent.FLAG_GRANT_READ_URI_PERMISSION | Intent.FLAG_GRANT_WRITE_URI_PERMISSION
                | Intent.FLAG_GRANT_PERSISTABLE_URI_PERMISSION | Intent.FLAG_GRANT_PREFIX_URI_PERMISSION);
        if (!previous.isEmpty()) intent.putExtra(DocumentsContract.EXTRA_INITIAL_URI, Uri.parse(previous));
        boolean started = activity.pickTree(intent, (ActivityResult result) -> {
            Intent picked = result == null ? null : result.getData();
            if (result == null || result.getResultCode() != Activity.RESULT_OK || picked == null || picked.getData() == null) {
                reply.resolve(Map.of("chosen", false, "name", ""));
                return;
            }
            Uri selected = picked.getData();
            int flags = picked.getFlags();
            work(reply, () -> {
                try {
                    return Map.of("chosen", true, "name",
                        ExportDirectory.remember(context, AndroidLocalSettings.BACKUP_EXPORT_TREE, selected, flags).name());
                } catch (IOException | RuntimeException failed) {
                    throw new HostFailure("无法保存文件夹，请选择可读写的文件夹并允许长期访问");
                }
            });
        });
        if (!started) reply.resolve(Map.of("picker_unavailable", true));
    }

    private void backupImport(Object data, NsgoView.HostReply reply) {
        String operation = text(data, "operation");
        if (operation == null) operation = "";
        switch (operation) {
            case "prepare" -> {
                boolean started = activity.openDocument(BACKUP_TYPES, uri -> {
                    if (uri == null) {
                        reply.resolve(Map.of("cancelled", true));
                        return;
                    }
                    work(reply, () -> prepare(uri));
                });
                if (!started) reply.reject("the system's document picker is unavailable");
            }
            case "restore" -> {
                Path archive = takePrepared(text(data, "token"));
                if (archive == null) {
                    reply.reject("native.backup_import restore needs a prepared token");
                    return;
                }
                work(reply, () -> {
                    String message = LocalBackup.restore(context, archive);
                    return message == null ? Map.of() : Map.of("message", message);
                });
            }
            case "discard" -> {
                Path archive = takePrepared(text(data, "token"));
                work(reply, () -> {
                    LocalBackup.discard(archive);
                    return Map.of();
                });
            }
            default -> reply.reject("native.backup_import has no operation " + operation);
        }
    }

    /** LocalBackup.prepare's copy and check; a backup that cannot be restored is deleted at once and gets no token. */
    private Map<String, Object> prepare(Uri uri) {
        LocalBackup.Prepared copy = LocalBackup.prepare(context, uri);
        if (copy == null) return Map.of("prepared", false);
        LocalBackup.Preview preview = copy.preview();
        String token = "";
        if (preview.compatibility() == app.msime.android.LocalBackupPolicy.Compatibility.OK) {
            token = UUID.randomUUID().toString();
            boolean kept;
            synchronized (prepared) {
                kept = !ledger.closed();
                if (kept) prepared.put(token, copy.archive());
            }
            if (!kept) {
                LocalBackup.discard(copy.archive());
                throw new HostFailure(NsgoCalls.CLOSED);
            }
        } else {
            LocalBackup.discard(copy.archive());
        }
        Map<String, Object> out = new LinkedHashMap<>();
        out.put("prepared", true);
        out.put("token", token);
        out.put("compatibility", preview.compatibility().name().toLowerCase(Locale.ROOT));
        out.put("app", preview.app());
        out.put("app_version", preview.appVersion());
        out.put("created_at", preview.createdAt());
        out.put("phrases", preview.phrases());
        out.put("words", preview.words());
        out.put("learning", preview.learning());
        return out;
    }

    @androidx.annotation.Nullable private Path takePrepared(@androidx.annotation.Nullable String token) {
        if (token == null) return null;
        synchronized (prepared) {
            return prepared.remove(token);
        }
    }

    // ---- native.pick_contacts (ContactsPage) ----

    private void pickContacts(Object data, NsgoView.HostReply reply) {
        if (activity.checkSelfPermission(Manifest.permission.READ_CONTACTS) == PackageManager.PERMISSION_GRANTED) {
            work(reply, this::contacts);
            return;
        }
        boolean asked = activity.requestPermission(Manifest.permission.READ_CONTACTS, granted -> {
            if (Boolean.TRUE.equals(granted)) work(reply, this::contacts);
            else reply.resolve(Map.of("granted", false));
        });
        if (!asked) reply.reject("another permission request is showing");
    }

    /** The phone rows ContactsPage.readContacts reads, in the order of their display names, as the system holds them; reading stops once they name as many people as the page keeps. */
    private Map<String, Object> contacts() {
        String[] projection = {ContactsContract.CommonDataKinds.Phone.DISPLAY_NAME,
            ContactsContract.CommonDataKinds.Phone.NUMBER};
        List<Map<String, Object>> rows = new ArrayList<>();
        Set<String> names = new LinkedHashSet<>();
        try (Cursor cursor = context.getContentResolver().query(
                ContactsContract.CommonDataKinds.Phone.CONTENT_URI, projection, null, null,
                ContactsContract.CommonDataKinds.Phone.DISPLAY_NAME + " COLLATE LOCALIZED")) {
            while (cursor != null && cursor.moveToNext()) {
                String name = cursor.getString(0);
                String number = cursor.getString(1);
                if (name != null && !name.isBlank() && !names.contains(name.trim())) {
                    if (names.size() >= CONTACT_NAMES) break;
                    names.add(name.trim());
                }
                Map<String, Object> row = new HashMap<>();
                row.put("name", name == null ? "" : name);
                row.put("phone", number == null ? "" : number);
                rows.add(row);
            }
        } catch (RuntimeException failed) {
            throw new HostFailure("the contacts cannot be read: " + failed);
        }
        return Map.of("granted", true, "contacts", rows);
    }

    // ---- helpers ----

    /** A host answer that is a refusal with a message. */
    private static final class HostFailure extends RuntimeException {
        private static final long serialVersionUID = 1L;

        HostFailure(String message) { super(message); }
    }

    /** A task that answers through a callback of its own instead of with its return value. */
    private enum Deferred { ANSWER }

    private interface Task {
        Object run();
    }

    /** Runs task on the native worker and answers with its value, or rejects with its failure. Whatever goes wrong, the call is answered unless the task deferred its answer. */
    private void work(NsgoView.HostReply reply, Task task) {
        try {
            work.execute(() -> {
                Object value = null;
                String failure = "the host's handler ended without an answer";
                try {
                    value = task.run();
                } catch (HostFailure refused) {
                    failure = refused.getMessage();
                } catch (RuntimeException | LinkageError error) {
                    failure = "the host's handler failed: " + error;
                    Log.w(TAG, "native handler failed", error);
                } finally {
                    if (value == Deferred.ANSWER) {
                        // The task hands the answer to a picker's callback.
                    } else if (value != null) {
                        reply.resolve(value);
                    } else {
                        reply.reject(failure);
                    }
                }
            });
        } catch (RejectedExecutionException closing) {
            reply.reject(NsgoCalls.CLOSED);
        }
    }

    @androidx.annotation.Nullable private static String text(Object data, String key) {
        if (!(data instanceof Map<?, ?> map)) return null;
        Object value = map.get(key);
        return value instanceof String text ? text : null;
    }

    private static List<String> texts(Object data, String key) {
        List<String> out = new ArrayList<>();
        if (data instanceof Map<?, ?> map && map.get(key) instanceof List<?> list) {
            for (Object item : list) {
                if (item instanceof String text) out.add(text);
            }
        }
        return out;
    }
}
