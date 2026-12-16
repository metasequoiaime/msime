package app.msime.android.home;

import android.content.Context;
import android.text.InputType;
import android.widget.LinearLayout;
import app.msime.android.CloudClipboardApi;
import app.msime.android.CloudClipboardTimePolicy;
import app.msime.android.DeviceNamePolicy;
import app.msime.android.LayoutPolicy;
import app.msime.android.SettingsWebDavSync;
import app.msime.android.ThemeColorPolicy;
import app.msime.android.ViewPolicy;
import java.time.DateTimeException;
import java.time.Instant;
import java.util.List;

/** 原生设置页只配置连接、管理设备和触发共享同步。 */
public final class SettingsWebDavPage extends ReloadingDetailPage {
    private record Snapshot(SettingsWebDavSync.Configuration config, SettingsWebDavSync.Status device,
            SettingsWebDavSync.Schedule schedule) {}

    private record ActionResult(CloudClipboardApi.Devices devices, SettingsWebDavSync.Run run) {}

    private record Result(Snapshot snapshot, ActionResult action) {}

    @FunctionalInterface private interface NetworkAction {
        ActionResult run(SettingsWebDavSync sync) throws SettingsWebDavSync.Failure;
    }

    private Snapshot snapshot;
    private CloudClipboardApi.Devices devices;
    private List<String> conflicts = List.of();
    private String error = "";
    private boolean busy;

    @Override protected List<String> sectionTitles() { return List.of("WebDAV 网盘", "设备", "同步"); }

    @Override protected boolean shouldReloadWhenVisible() { return !busy; }

    @Override protected void onContentDestroyed() {
        snapshot = null;
        devices = null;
        conflicts = List.of();
        error = "";
        busy = false;
    }

    @Override protected void reload() {
        Context application = requireContext().getApplicationContext();
        busy = true;
        render();
        NetworkTask.run(this, () -> read(SettingsWebDavSync.open(application)), outcome -> {
            busy = false;
            if (outcome.value() != null) apply(outcome.value());
            error = failure(outcome.error());
            render();
        });
    }

    private static Snapshot read(SettingsWebDavSync sync) throws SettingsWebDavSync.Failure {
        var config = sync.configuration();
        return config.configured() ? new Snapshot(config, sync.status(), sync.schedule())
            : new Snapshot(config, null, null);
    }

    private void apply(Snapshot next) {
        if (snapshot != null && (!snapshot.config().url().equals(next.config().url())
                || !snapshot.config().username().equals(next.config().username()))) {
            devices = null;
            conflicts = List.of();
        }
        snapshot = next;
    }

    private void act(NetworkAction action) {
        if (busy) return;
        Context application = requireContext().getApplicationContext();
        busy = true;
        error = "";
        render();
        NetworkTask.run(this, () -> {
            var sync = SettingsWebDavSync.open(application);
            var result = action.run(sync);
            return new Result(read(sync), result);
        }, outcome -> {
            busy = false;
            if (outcome.value() != null) {
                apply(outcome.value().snapshot());
                var result = outcome.value().action();
                if (result.devices() != null) devices = result.devices();
                if (result.run() != null) {
                    conflicts = result.run().conflicts();
                    error = message(result.run().error());
                }
            } else {
                error = failure(outcome.error());
            }
            render();
        });
    }

    private void render() {
        LinearLayout content = contentColumn();
        if (content == null) return;
        content.removeAllViews();
        GroupCard connection = GroupCard.add(sectionColumn(content, "WebDAV 网盘"), "WebDAV 网盘")
            .help("用自己的网盘加密同步设置和可移植主题。应用密码只保存在本机。");
        Snapshot state = snapshot;
        if (state == null) {
            if (busy) connection.note("正在读取…");
            else connection.nav("重新读取", null, null, this::reload);
        } else {
            var config = state.config();
            if (config.configured()) {
                connection.value("服务器地址", config.url(), null);
                connection.value("账号", config.username(), null);
            }
            connection.nav(config.configured() ? "编辑连接…" : "设置 WebDAV 网盘…",
                null, null, () -> edit(config)).setEnabled(!busy);
            if (config.configured()) {
                connection.nav("清除连接…", null, null, () -> clear(config)).setEnabled(!busy);
                renderDevice(content, state.device());
                renderSync(content, state.device(), state.schedule());
            }
        }
        if (!error.isEmpty()) connection.footer(error);
    }

    private void renderDevice(LinearLayout content, SettingsWebDavSync.Status status) {
        GroupCard group = GroupCard.add(sectionColumn(content, "设备"), "设备")
            .help("在已经获准的设备上核对新设备的核对码，再允许对应设备。");
        if (!status.code().isEmpty()) group.value("本机核对码", null, status.code());
        group.button(status.registered() ? "本机设备" : "登记设备", null,
            status.registered() ? "刷新设备" : "登记此设备",
            () -> act(sync -> new ActionResult(sync.devices(!status.registered()), null))).setEnabled(!busy);
        if (!status.approved() || devices == null || !"ready".equals(devices.status())) return;
        Context context = content.getContext();
        for (var device : devices.devices()) {
            if (device.current() || device.approved() || device.code().isEmpty()) continue;
            String name = DeviceNamePolicy.display(device.name());
            LinearLayout row = LayoutPolicy.row(context);
            ViewPolicy.setPaddingDp(context, row, 16, 8, 16, 8);
            LinearLayout summary = LayoutPolicy.column(context);
            summary.addView(ViewPolicy.styledLabel(context, name, 16, 500, ThemeColorPolicy.text(context)));
            summary.addView(ViewPolicy.styledLabel(context, device.code(), 14, 500, ThemeColorPolicy.subText(context)));
            row.addView(summary, LayoutPolicy.weightedWrapParams(1f));
            var reject = HomeButtonPolicy.tonalButton(context, "拒绝", "拒绝" + name, 500,
                () -> act(sync -> new ActionResult(sync.decide(device.deviceId(), false), null)));
            var approve = HomeButtonPolicy.tonalButton(context, "允许", "允许" + name, 500,
                () -> MessageDialog.confirm(context, "允许「" + name + "」？",
                    "请核对该设备显示的核对码 " + device.code() + "。允许后，它可以读取和修改同步设置。",
                    "允许", () -> act(sync -> new ActionResult(sync.decide(device.deviceId(), true), null))));
            reject.setEnabled(!busy);
            approve.setEnabled(!busy);
            row.addView(reject, LayoutPolicy.rowGapParams(context, 8));
            row.addView(approve, LayoutPolicy.rowGapParams(context, 8));
            group.addView(row);
        }
    }

    private void renderSync(LinearLayout content, SettingsWebDavSync.Status device, SettingsWebDavSync.Schedule schedule) {
        GroupCard group = GroupCard.add(sectionColumn(content, "同步"), "同步")
            .help("使用水杉键盘时会自动同步。两台设备修改同一设置时会保留双方改动。");
        group.button("同步状态", statusText(device, schedule), "立即同步",
            () -> act(sync -> new ActionResult(null, sync.syncNow()))).setEnabled(!busy && device.approved());
        if (!conflicts.isEmpty()) group.value("冲突字段", String.join("、", conflicts), null);
    }

    private String statusText(SettingsWebDavSync.Status device, SettingsWebDavSync.Schedule schedule) {
        if (busy) return "正在处理…";
        if (!device.registered()) return "尚未登记此设备";
        if (!device.approved()) return "等待其他设备批准";
        if (!schedule.lastError().isEmpty()) return message(schedule.lastError());
        if (schedule.waitUntil() != null && schedule.waitUntil() > System.currentTimeMillis())
            return "等待网盘请求额度恢复";
        if (schedule.pendingChanges()) return "有待同步的改动";
        if (schedule.lastSuccess() != null) {
            try {
                return "上次同步 " + CloudClipboardTimePolicy.relative(Instant.ofEpochMilli(schedule.lastSuccess()).toString());
            } catch (DateTimeException outOfRange) {
                return "上次同步成功";
            }
        }
        return "尚未同步";
    }

    private void edit(SettingsWebDavSync.Configuration saved) {
        if (busy) return;
        InputDialog dialog = new InputDialog(requireContext(), "WebDAV 网盘", null).preserveWhitespace();
        dialog.addField("服务器地址", saved.url(), InputType.TYPE_CLASS_TEXT | InputType.TYPE_TEXT_VARIATION_URI);
        dialog.addField("账号", saved.username(), InputType.TYPE_CLASS_TEXT | InputType.TYPE_TEXT_VARIATION_EMAIL_ADDRESS);
        dialog.addField(saved.passwordSaved() ? "应用密码（同一连接可留空）" : "应用密码", "",
            InputType.TYPE_CLASS_TEXT | InputType.TYPE_TEXT_VARIATION_PASSWORD);
        dialog.setValidator(values -> !values.get(0).isBlank() && !values.get(1).isEmpty()
            && (!values.get(2).isEmpty() || (saved.passwordSaved()
                && values.get(0).strip().equals(saved.url()) && values.get(1).equals(saved.username()))));
        dialog.keepOpenOnPrimary();
        dialog.setPrimary("保存", values -> save(saved,
            new SettingsWebDavSync.Connection(values.get(0).strip(), values.get(1), values.get(2)), dialog));
        dialog.show();
    }

    private void clear(SettingsWebDavSync.Configuration saved) {
        MessageDialog.confirm(requireContext(), "清除 WebDAV 连接？",
            "这台设备将停止通过该网盘同步设置。", "清除连接",
            () -> save(saved, new SettingsWebDavSync.Connection("", "", ""), null));
    }

    private void save(SettingsWebDavSync.Configuration saved, SettingsWebDavSync.Connection connection, InputDialog dialog) {
        if (busy) return;
        Context application = requireContext().getApplicationContext();
        busy = true;
        if (dialog != null) dialog.setBusy(true);
        NetworkTask.run(this, () -> SettingsWebDavSync.open(application).save(saved, connection), outcome -> {
            busy = false;
            if (outcome.value() != null) {
                if (dialog != null && dialog.isShowing()) dialog.dismiss();
                reload();
                return;
            }
            error = outcome.error() == null ? "保存失败，请稍后重试。" : failure(outcome.error());
            if (dialog != null && dialog.isShowing()) {
                dialog.setBusy(false);
                dialog.showStatus(error, true);
            }
            if (outcome.error() instanceof SettingsWebDavSync.Failure sync && "conflict".equals(sync.code)) {
                reload();
            } else {
                render();
            }
        });
    }

    private static String failure(Exception error) {
        if (error == null) return "";
        return error instanceof SettingsWebDavSync.Failure sync ? message(sync.code) : "设置同步未完成，请稍后重试。";
    }

    private static String message(String code) {
        return switch (code) {
            case "" -> "";
            case "host_not_prepared" -> "请先完成输入法设置。";
            case "conflict" -> "本机设置已更新，请重新打开连接编辑。";
            case "settings_conflict", "settings_sync_recovery_conflict" -> "设置发生冲突，双方改动已保留。";
            case "settings_sync_not_configured" -> "请先设置 WebDAV 连接。";
            case "clipboard_identity_missing" -> "请先登记此设备。";
            case "clipboard_device_pending" -> "等待其他设备批准。";
            case "invalid_settings_sync" -> "请检查地址、账号和应用密码。";
            case "relay_unauthorized" -> "网盘没有接受账号或应用密码。";
            case "webdav_rate_limited" -> "网盘请求次数已达到上限，请稍后重试。";
            default -> "设置同步未完成，请检查连接或稍后重试。";
        };
    }
}
