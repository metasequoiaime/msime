package app.msime.android.test;

import android.content.Context;
import android.content.ContextWrapper;
import android.system.Os;
import app.msime.android.SettingsWebDavSync;
import java.io.File;
import java.net.InetAddress;
import java.net.ServerSocket;
import java.nio.charset.StandardCharsets;
import java.nio.file.Files;
import java.util.Comparator;
import org.json.JSONObject;

/** 用临时状态验证设置同步的 JNI 路径、修订校验和不备份目录。 */
final class SettingsWebDavDeviceChecks {
    private SettingsWebDavDeviceChecks() {}

    static void run(Context target) throws Exception {
        File files = Files.createTempDirectory(target.getCacheDir().toPath(), "settings-webdav-").toFile();
        File privateRoot = Files.createTempDirectory(target.getNoBackupFilesDir().toPath(), "settings-webdav-").toFile();
        File preferences = new File(files, "preferences");
        File syncState = new File(privateRoot, "settings-sync");
        try {
            byte[] options = new JSONObject().put("preferences_directory", preferences.getAbsolutePath())
                .toString().getBytes(StandardCharsets.UTF_8);
            Files.write(new File(files, "runtime-options.json").toPath(), options);
            var sync = SettingsWebDavSync.open(new ContextWrapper(target) {
                @Override public File getFilesDir() { return files; }
                @Override public File getNoBackupFilesDir() { return privateRoot; }
            });
            var empty = sync.configuration();
            check(!empty.configured() && empty.revision() == 0, "首次读取没有配置");
            check(!preferences.exists() && !syncState.exists(), "查看配置不创建状态");
            final int closedPort;
            try (ServerSocket port = new ServerSocket(0, 1, InetAddress.getByName("127.0.0.1"))) {
                closedPort = port.getLocalPort();
            }
            var connection = new SettingsWebDavSync.Connection("http://127.0.0.1:" + closedPort + "/dav",
                "synthetic-account", " synthetic-app-password ");
            var saved = sync.save(empty, connection);
            check(saved.configured() && saved.passwordSaved() && saved.revision() > empty.revision(),
                "配置用 Rust 的修订比较原子写入");
            check(saved.equals(sync.configuration()), "配置摘要可重读");
            check(!saved.toString().contains(connection.password()), "配置摘要不含应用密码");
            expect("conflict", () -> sync.save(empty, connection));
            check(!sync.status().registered() && !sync.status().approved(), "未登记时离线读取设备状态");
            check(!sync.schedule().pendingChanges() && !syncState.exists(), "只读状态不登记设备");
            expect("clipboard_identity_missing", () -> sync.devices(false));
            check(!syncState.exists(), "只有显式登记允许创建状态目录");
            expect("relay_unavailable", () -> sync.devices(true));
            check(new File(syncState, "settings-sync.lock").isFile(), "同步锁位于不备份目录");
            check((Os.stat(syncState.getAbsolutePath()).st_mode & 0077) == 0, "原生同步目录只有本应用可访问");
            check(!new File(preferences, "settings-sync").exists(), "同步资料与共享偏好目录分开");
            var cleared = sync.save(saved, new SettingsWebDavSync.Connection("", "", ""));
            check(!cleared.configured() && !cleared.passwordSaved(), "清除连接后不再读取到网盘凭据");
        } finally {
            delete(files);
            delete(privateRoot);
        }
    }

    private static void expect(String code, CheckedOperation action) throws Exception {
        try {
            action.run();
        } catch (SettingsWebDavSync.Failure error) {
            check(code.equals(error.code), "预期错误码 " + code + "，实际 " + error.code);
            return;
        }
        throw new AssertionError("本次调用应返回 " + code);
    }

    @FunctionalInterface private interface CheckedOperation { void run() throws Exception; }

    private static void check(boolean condition, String message) {
        if (!condition) throw new AssertionError(message);
    }

    private static void delete(File root) throws Exception {
        try (var paths = Files.walk(root.toPath())) {
            var ordered = paths.sorted(Comparator.reverseOrder()).iterator();
            while (ordered.hasNext()) Files.delete(ordered.next());
        }
    }
}
