# Agent Note: 账号状态查询移除网络 Rust 回退

Status: implemented

## Problem

目录会话的 `account` `status` 操作只读取本地会话文件，Go 已经具备完整实现，但入口在统一创建 `BackendClient` 前检查 `Network`。网络服务未注入时，这个无网络依赖的状态查询会被隐式转给 Rust，掩盖了本地 Go 路径的可用性。

## Decision

当请求使用目录会话、没有旧目录或移动 `session_store`，且操作为合法的 `status` 时，Go 直接创建本地文件会话并返回状态，即使 `Network` 未注入也不调用 Rust。登录、资料、偏好上传、认证、头像和其他网络操作仍要求 `Network`，旧目录、移动会话、`purpose` 扩展和未知操作继续保留 Rust 边界。显式 `MSIME_CORE_ROUTE=account=rust` 仍可整方法回退。

## Alternatives considered

- **继续要求 `Network` 后再读取状态。** 可以复用统一的账号客户端创建流程，但会让纯本地状态查询依赖网络接线，并保留不必要的 Rust 过渡路径，因此没有采用。
- **为所有账号操作允许无网络 Go 会话。** 网络操作的 `BackendClient` 仍是账号令牌、刷新和认证协议的唯一 owner，放宽入口会让空指针路径和错误边界失去清晰区分，因此没有采用。
- **在 `Session` 外复制会话文件解析。** 会绕过共享会话存储、代次和校验逻辑，因此复用 `account.Session`，只允许它执行本地 `Status`。

## Consequences

账号页在网络服务暂不可用时仍能读取本地登录状态，Go 路由也能明确覆盖这一无网络能力。所有需要后端访问或移动安全存储的账号操作继续由各自 owner 处理，后续迁移这些操作时仍需单独验证网络和会话边界。
