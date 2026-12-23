# Agent Note: Android 本地备份带全部共享偏好

Status: implemented

## Problem

#12584：导出设置、清除应用数据、再导入，文本编辑按键顺序、「输入」分类里的设置和「表达」里的智能设置都回到默认值，导入结果却说设置已经恢复。

备份里的 `settings.json` 复用账号设置文档（`msime_client_account_settings_export`），那份文档只有账号服务端字段表收的键。`Preferences` 有两百多个字段，后来新增的大多没有对应的同步键，于是既不进备份，也没有任何提示。

## Decision

- 备份包新增 `preferences.json`：client-core 的设置文件（`settings_document`，桌面「导出设置」用的同一格式），由 `Preferences` 整份序列化后去掉只属于本机的部分。以后新增的偏好自动进备份，不用逐项登记。
- 不新增 C ABI：`msime_client_account_settings_export` 收 `include_document`，结果多一个 `document`；`msime_client_account_settings_apply` 收 `document`，应用完账号文档后按「导入设置」的规则套上它，两者在同一次保存里写回，键盘进程不会读到只恢复了一半的设置。
- 设置文件出自更新的版本或读不懂时只跳过它，账号文档照常应用，`document_error` 带回错误码，恢复结果里点名「部分键盘与输入设置」没有恢复。
- 撤销用的快照（`LocalBackup.Undo`）同样带上设置文件，恢复失败时这些偏好也换得回来。
- `LocalBackupPolicy.VERSION` 不变：旧版本忽略不认识的条目，旧备份没有 `preferences.json` 时按原样恢复。

语音、AI 和翻译服务的配置、剪贴板历史开关、使用统计、网络代理和更新通道仍不进备份，理由见 `settings_document::LOCAL_SECTIONS`。

## Alternatives considered

- **给账号文档逐项补同步键**：要等服务端字段表加键，下一个新增的偏好还会漏。
- **直接复制 `preferences.json` 文件**：里面有各项服务的凭据，恢复时也绕过取值校验和修订号。
- **用 WebDAV 设置同步的 `SettingsSyncDocument`**：它是逐项审核的白名单，没有审核的字段一律留在本机，备份仍会漏。
- **另走 `msime_client_import_settings`**：要新增 JNI，账号文档和设置文件分两次保存，中间失败时只恢复了一半。

## Consequences

- 从这一版起导出的备份才完整；以前导出的包里没有这些值，恢复不出来。
- 恢复旧版本导出的 `preferences.json` 时，那一版还没有的偏好回到默认值。

## Verification

`crates/host-api/src/ffi/android_backup_tests.rs`：导出再恢复后两边的设置文件全文相同、修订号只加一、本机凭据不变；没有 `document` 的旧包照旧；更新版本的设置文件被跳过并报告。`LocalBackupPolicySmoke` 核对新条目的上限和校验和，并确认每一项进备份的本地设置（包括符号分类顺序）都能按自己的规则读回。`KeyLayoutBackupDeviceChecks` 补了经 JNI 的恢复，需要设备，本机没有运行。
