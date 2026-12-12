# Agent Note: Android 云剪贴板中继移除无上下文 JNI 入口

Status: implemented

## Problem

Android 云剪贴板中继的设置页和键盘已经通过带 `Context` 的路径进入 Go Core，但设备冒烟仍使用 `CloudClipboardRelay.open(String, ...)` 和 `forPanel(String, ...)`。这些只服务测试的入口让中继打开、选路和当前绑定查询继续通过 Rust JNI，Java 业务层的测试路径与真实路径不一致。

此前的操作与偏好收口决定见[Android 云剪贴板操作移除 JNI Rust 回退](2026-12-12-android-cloud-clipboard-operations-go.md)和[Android 云剪贴板偏好读取移除 JNI Rust 回退](2026-12-12-android-cloud-clipboard-preferences-go.md)。本篇继续收窄它们留下的无上下文兼容边界。

## Decision

`CloudClipboardRelay` 只保留带 `Context` 的打开和选路入口。设备冒烟仍使用临时偏好目录、密钥串目录、设备名和合成密钥封装器，但经带 `Context` 的测试入口读取 Go Core 的偏好并执行 `relay_cloud_clipboard` 与 `relay_cloud_clipboard_exchange`。中继当前绑定也通过 Go Core 读取。类内删除无上下文的中继选路、绑定和偏好读取辅助，不再从这些业务路径调用 `NativeClient`。

设备冒烟中直接构造 `NativeClient` 请求的部分继续保留，用于验证底层 JNI 合同。中继 Java 业务层的打开、选路和操作检查通过 Go Core 完成。

## Alternatives considered

保留无上下文重载可以让设备冒烟少改参数，但会让测试路径继续绕过 Go Core，也会使 Core 不可用时的行为无法由 Java 层验证，因此不采用。把临时配置写入正式应用偏好后调用无参数入口会污染设备状态并失去测试隔离，因此不采用。

## Consequences

Android 云剪贴板中继的 Java 业务层只有 Go Core 的打开、选路和操作路径。Core 连接失败或返回无效信封时按现有错误处理失败，不会静默切回 JNI Rust。底层 `NativeClient` 中继导出仍有直接设备合同检查，后续删除 JNI 导出需要再核对这些底层检查和其他宿主调用者。

## Verification

通过 `git diff --check`、`pnpm run verify-notes`、`GOTOOLCHAIN=go1.27.4 go test ./core/svc ./core/router ./apps/settings-nsgo/internal/rust -count=1`、`GOTOOLCHAIN=go1.27.4 go vet ./core/svc ./core/router ./apps/settings-nsgo/internal/rust`、`python3 scripts/test-go-no-sqlite.py` 和 `python3 scripts/test-android-cloud-clipboard-e2e-bounds.py`。Android 全量编译和设备模拟器验收仍受当前环境缺少 `ANDROID_SDK_ROOT` 限制，未据此宣称设备验证完成。
