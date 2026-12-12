# Agent Note: Android 翻译服务测试移除 JNI Rust 回退

Status: implemented

## Problem

Android 翻译服务设置页的接口校验和自定义服务测试已经有 Go Core 路由，但 Core 返回无效结果或连接失败时仍调用 JNI Rust。

## Decision

带 `Context` 的 `translation_endpoint_issue` 和 `custom_translation_http_request` 只接受 Go Core 的完整信封。Core 不可用时沿用设置页的空提示和不可测试状态。

## Alternatives considered

保留回退会让设置页判断与键盘真实翻译路径出现两个 owner。把测试网络逻辑复制到 Java 会扩大迁移范围，因此不采用。

## Consequences

Android 翻译服务页面的校验和测试统一由 Go Core 决定，Core 失联时不会使用旧 Rust 结果误导用户。

## Verification

通过 `GOTOOLCHAIN=go1.27.4 go test ./core/svc ./core/router ./apps/settings-nsgo/internal/rust -count=1`、`GOTOOLCHAIN=go1.27.4 go vet ./core/svc ./core/router ./apps/settings-nsgo/internal/rust`、`python3 scripts/test-go-no-sqlite.py`、`pnpm run verify-notes` 和 `git diff --check`。Android 全量编译仍受主线既有 Java 编译错误阻断，未据此宣称设备验收完成。
