# Agent Note: iOS 账号释义经 Go 接通原生边界

Status: implemented

## Problem

iOS 的 `account_gloss` 已经在宿主库中提供 `msime_client_account_gloss`，但 Go 路由仍在所有平台执行自己的请求构造和响应解析。iOS 键盘扩展与 Go 设置进程因此使用两套入口，原生库里的账号释义校验无法成为设置进程的统一边界。

## Decision

Go 服务新增 `AccountGlossEngine` 窄接口。注入该接口时，`account_gloss` 保留请求长度校验后把完整请求交给宿主 ABI，并返回原生 envelope。iOS transport 提供 `msime_client_account_gloss` 适配器，没有该适配器的平台继续使用现有 Go 的无 I/O 请求和响应逻辑。

## Alternatives considered

把 iOS 的账号释义请求继续留在 Go 可以避免增加依赖字段，但会让 iOS 设置进程和键盘扩展各自维护一份 Rust 对照逻辑。把完整账号 HTTP 会话搬进 Go 会重复宿主的会话、令牌和失败码边界，因此没有采用。

## Consequences

iOS 设置进程与键盘扩展共享同一个账号释义 ABI，语言校验、请求体和响应解析继续由 Rust 维护。桌面和测试 transport 的既有 Go 行为保持不变，并保留 `MSIME_CORE_ROUTE=account_gloss=rust` 的整方法回退。

## Verification

新增测试确认注入原生边界后请求原样转发并返回原生 envelope。提交前运行 `go test ./core/svc ./core/router ./apps/settings-nsgo/internal/rust`、`npm run verify-notes` 和 `git diff --check`。未运行 iOS 真机或静态库链接验证。
