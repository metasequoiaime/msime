# Agent Note: 带客户端标识的桌面匿名账号注册迁到 Go

Status: implemented

## Problem

桌面设置宿主有时通过 `ensure_anonymous_account_with_agent` 注册匿名账号，并把客户端标识交给服务端显示。目录模式的匿名注册已经迁到 Go，但带标识的入口仍在 Rust，造成同一账号流程分裂。

## Decision

桌面 `darwin`、`linux` 和 `windows` 默认由 Go 处理带目录和可选 `client_agent` 的请求。Go 复用 `account.ValidClientAgent`、`NewClientWithUserAgent` 和匿名会话注册，保留 32 KiB 请求上限、绝对目录、可选标识和账号错误码。移动端及其宿主存储继续使用 Rust dispatcher。

## Alternatives considered

只迁移无标识入口、让带标识请求继续 Rust 会保留桌面注册行为的一半，且两个入口的匿名会话边界容易漂移，因此一并接到同一 Go 账号域。把 User-Agent 拼接和校验放进 svc 会复制 `core/account` 合同，不采用。

## Consequences

桌面两个匿名注册入口共享同一会话与网络实现，服务端仍能收到调用方提供的合法 User-Agent。非法标识在创建网络客户端前拒绝，凭据和标识不会进入日志。移动端安全存储边界没有扩大。

## Verification

svc 测试覆盖非法标识的先验拒绝，router 测试覆盖桌面默认 Go 和逐方法 Rust 回退。提交前运行 Go race、vet、Windows 交叉编译、路由生成、`git diff --check` 和 `pnpm run verify-notes`。
