# Agent Note: Android 社区业务移除 JNI Rust 回退

Status: implemented

## Problem

Android 社区目录、插件和举报入口已经通过 `community` 调用 Go Core，但 `RustAccount.community` 在 Core 连接失败或返回非信封时仍调用 `NativeClient.community`。社区请求因此可能在 Go 与 Rust 两个业务 owner 之间切换，Go 的能力缺失和错误边界也会被旧入口隐藏。

## Decision

带 `Context` 的 Android 社区请求只接受 Go Core 的完整信封。Core 不可用、协议无效或连接异常时抛出既有 `community_unavailable`，匿名账号注册和 `community_unauthorized` 的重试逻辑保持在 Android 宿主。Go 社区服务内部仍可通过注入的窄宿主能力处理脚本、皮肤和资源的原生边界。其他未迁移的账号操作不在本切片内。

## Alternatives considered

保留 JNI 回退可以在 Core 暂时不可用时继续访问社区，但会让认证、错误和本地能力在两个 owner 间切换，并掩盖 Go 路由或宿主注入缺失。把账号会话、匿名注册和网络生命周期整体迁入 Java 或 Go 会扩大本切片，超出社区请求边界。

## Consequences

Android 社区目录、插件下载和举报的业务入口固定由 Go Core 提供，Core 失联时页面显示既有不可用错误并可由用户重试。匿名注册、账号代次检查和本地状态目录仍由 Android 持有。无设备验收结论，Android 全量编译仍受主线既有 Java 编译错误阻断。

## Verification

通过 `GOTOOLCHAIN=go1.27.4 go test ./core/svc ./core/router ./apps/settings-nsgo/internal/rust -count=1`、`GOTOOLCHAIN=go1.27.4 go vet ./core/svc ./core/router ./apps/settings-nsgo/internal/rust`、`python3 scripts/test-go-no-sqlite.py`、`pnpm run verify-notes` 和 `git diff --check`。未宣称 Android 全量编译或设备验收完成。
