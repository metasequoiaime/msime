# Agent Note: Android AI 接口校验移除 JNI Rust 回退

Status: implemented

## Problem

Android 带 `Context` 的 AI 接口地址校验已经调用 Go Core 的 `ai_endpoint_check`，但 Core 返回非信封或连接失败时仍回退到 JNI Rust 校验。

## Decision

带 `Context` 的校验只接受 Go Core 的完整信封。Core 不可用时返回无效地址，阻止保存或发送凭据。无 `Context` 的兼容入口和 JVM 冒烟替身保持不变。

## Alternatives considered

保留回退会让安全边界由两套实现决定，Core 失联时还可能放行不同结果。把地址规则再复制到 Java 会重新产生第三份规则，因此不采用。

## Consequences

带上下文的 Android AI 请求只有 Go Core 能决定地址是否可用，Core 不可用时安全拒绝。

## Verification

通过 `GOTOOLCHAIN=go1.27.4 go test ./core/svc ./core/router ./apps/settings-nsgo/internal/rust -count=1`、`GOTOOLCHAIN=go1.27.4 go vet ./core/svc ./core/router ./apps/settings-nsgo/internal/rust`、`python3 scripts/test-go-no-sqlite.py`、`pnpm run verify-notes` 和 `git diff --check`。Android 全量编译仍受主线既有 Java 编译错误阻断，未据此宣称设备验收完成。
