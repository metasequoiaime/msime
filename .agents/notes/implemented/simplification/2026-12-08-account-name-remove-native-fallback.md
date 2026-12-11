# Agent Note: 删除昵称计算的移动端 Rust 原生回退

Status: implemented

## Problem

昵称规范化和展示名计算已经由 Go 的 `account.PresentName` 统一实现，iOS 设置应用仍把 `account_name` 注入到 `msime_client_account_name`，Android 的 `AccountNamePolicy.present(Context, ...)` 也在 Go Core 不可用时回退 JNI，导致移动端默认路径继续绕过 Go。

## Decision

`account_name` 默认始终由 Go 处理。移除 `AccountNameEngine` 依赖、iOS cgo 适配和设置 transport 注入字段；Android 带 `Context` 的昵称校验在 Core 连接或信封异常时直接返回不可用，不再调用 JNI 的 Rust 入口。保留显式方法级 Rust 回退机制和 Android 无 `Context` 的测试 ABI。

## Alternatives considered

继续使用 iOS 原生纯计算可以复用键盘扩展的实现，但会让设置应用的昵称规则继续存在第二个宿主边界。把键盘扩展的独立 ABI 一起迁移会扩大到 Swift 扩展和宿主链接范围，因此不在本切片处理。

## Consequences

iOS、桌面和 Android 设置调用同一份 Go 昵称校验和规范化。Go Core 不可用时 Android 拒绝保存并等待上层重试，键盘扩展直接使用的 Swift/Rust ABI 保持不变。

## Verification

通过 `GOTOOLCHAIN=go1.27.4 go test ./core/svc ./core/router ./apps/settings-nsgo/internal/rust -count=1`、`GOTOOLCHAIN=go1.27.4 go vet ./core/svc ./core/router ./apps/settings-nsgo/internal/rust`、`python3 scripts/test-go-no-sqlite.py`、`pnpm run verify-notes` 和 `git diff --check`。Android Gradle 全量编译受主线已有 Java 错误阻断，未据此宣称设备验收完成。
