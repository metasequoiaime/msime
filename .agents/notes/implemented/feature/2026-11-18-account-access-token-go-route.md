# Agent Note: 桌面账号访问令牌入口迁到 Go

Status: implemented

## Problem

桌面输入法通过 `account_access_token` 读取登录会话，登录会话无效时刷新并回退到匿名会话。Go core 已经实现了共享刷新锁、会话代次和匿名回退，但路由仍让 Rust 处理这个入口，桌面网络业务因此还依赖 Rust dispatcher。移动端的 `session_store` 是平台注入的安全存储，不能由桌面文件会话替代。

## Decision

桌面 `darwin`、`linux` 和 `windows` 路由由 Go 处理 `account_access_token`。处理器只接受绝对 `directory`，拒绝 `session_store`，复用 `core/account` 的文件会话、匿名会话、共享访问令牌和错误码，并沿用请求上限。`Deps.Network` 是唯一网络拥有者，令牌读取和必要的刷新使用请求上下文；没有网络依赖时返回 `account_unavailable`。移动端继续由 Rust 处理带 `session_store` 的请求。

## Alternatives considered

直接把桌面路由切到 Go、但仍从 `Deps.Rust` 调 Rust 的入口改动最小，却不会迁移业务逻辑，也无法减少 Rust dispatcher 的依赖，因此不采用。把 `session_store` 的平台回调复制进 Go 会让桌面核心承担 Android 与 iOS 的宿主 ABI，且当前 Go 运行时没有这类注册表，因此保留移动端 Rust 路径。

## Consequences

桌面取令牌、刷新和匿名回退现在由 Go 的账号域处理，错误码和现有文件布局保持一致。移动端继续使用 Rust 的安全存储入口，桌面处理器对移动请求显式失败，避免把不完整的存储实现当成迁移完成。网络刷新仍是阻塞操作，调用方必须像原入口一样放在工作线程。

## Verification

`core/svc` 单测覆盖保存登录会话的无网络令牌读取、移动存储字段和相对目录拒绝，路由测试覆盖桌面默认 Go 及单方法 Rust 回退。提交前还运行 Go race、vet、Windows 编译、`pnpm run verify-notes` 和路由生成检查。
