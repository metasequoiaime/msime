# Agent Note: 桌面匿名账号注册入口迁到 Go

Status: implemented

## Problem

桌面宿主通过 `ensure_anonymous_account` 在账号目录里准备匿名会话。Go 账号域已经实现匿名身份发布、会话校验和注册流程，但桌面入口仍由 Rust 处理，已有匿名会话也无法由 Go 直接短路读取。

## Decision

桌面 `darwin`、`linux` 和 `windows` 默认由 Go 处理目录模式的 `ensure_anonymous_account`。处理器保留 4096 字节目录上限、绝对路径检查和已有匿名会话不联网的行为，网络和会话注册复用 `core/account.EnsureAnonymousAccountWith`。带 `session_store` 的移动入口由 Rust 处理。自定义 User-Agent 的桌面入口见 [桌面自定义 User-Agent 匿名注册迁到 Go](2026-11-18-anonymous-account-agent-go-route.md)。账号主入口的 `ensure_anonymous` 目录模式也使用同一 Go 注册流程。传入 `legacy_directory` 时，只在当前目录处理匿名身份和会话，旧目录里的登录会话保留原位。

## Alternatives considered

只切换路由并让 Go 调用 Rust 会保留匿名注册业务在 Rust，不能完成账号域迁移，因此不采用。把自定义 User-Agent 和宿主注入存储一并复制到桌面 Go handler 会扩大本切片范围并重复移动端 ABI，保留对应 Rust 入口。

## Consequences

桌面已有匿名会话时可以完全在 Go 内完成检查，缺失会话时仍由 Go 账号客户端负责注册和刷新。目录校验与网络调用仍在请求上下文中执行，调用方必须放在后台线程。移动端安全存储边界不变。

## Verification

svc 测试用合成匿名会话确认已有会话不触网，带旧目录时也不移动其中的登录会话。router 测试覆盖桌面默认 Go、相对目录错误和逐方法 Rust 回退。提交前运行 Go race、vet、Windows 交叉编译、路由生成、`git diff --check` 和 `pnpm run verify-notes`。
