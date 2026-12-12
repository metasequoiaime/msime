# Agent Note: Android 剪贴板导出偏好读取移除 JNI Rust 回退

Status: implemented

## Problem

Android 剪贴板导出在生成快照前已经优先调用 Go Core 的 `load_preferences`，但 Core 连接失败或返回非信封时仍调用 `NativeClient.loadPreferences`。导出隐私开关因此可能由旧 Rust 入口提供，掩盖 Go Core 接线问题。

## Decision

剪贴板导出的带 `Context` 偏好读取只接受 Go Core 的完整信封；业务失败、连接异常或协议异常返回原有 `null`，导出流程随后沿用既有失败提示。不再调用 JNI Rust，文件选择、快照生成和二次隐私检查保持不变。

## Alternatives considered

保留 JNI 回退可以在 Core 暂时不可用时继续导出，但会让隐私开关读取在两个 owner 间切换。把整个导出文件流程迁入 Go 会跨越 Android MediaStore 和用户授权边界，超出本片。

## Consequences

导出前的隐私设置读取只有 Go Core 一个业务 owner；Core 不可用时导出被拒绝并显示原有失败提示，用户可以稍后重试。导出格式和目标目录协议不变。

## Verification

通过 `GOTOOLCHAIN=go1.27.4 go test ./core/svc ./core/router ./apps/settings-nsgo/internal/rust -count=1`、`GOTOOLCHAIN=go1.27.4 go vet ./core/svc ./core/router ./apps/settings-nsgo/internal/rust`、`python3 scripts/test-go-no-sqlite.py`、`pnpm run verify-notes` 和 `git diff --check`。Android 全量编译仍受主线其他 Java 错误阻断，未据此宣称设备验收完成。
