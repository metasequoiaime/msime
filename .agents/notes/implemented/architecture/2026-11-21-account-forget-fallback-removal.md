# Agent Note: 账号本地退出移除网络 Rust 回退

Status: implemented

## Problem

目录会话的 `account` `forget` 操作只清理本地会话存储、刷新锁和登录代次，但入口仍要求创建网络客户端。网络服务未注入时，这个本地退出动作会隐式转给 Rust，导致 Go 已有的会话清理逻辑无法独立运行。

## Decision

目录会话且没有旧目录或移动 `session_store` 时，合法的 `forget` 请求允许在 `Network` 未注入时直接使用 Go `account.Session` 清理本地状态。`logout` 仍需要后端注销，登录、资料、偏好、头像和其他网络操作保持网络前置条件，移动会话、旧目录、未知操作和显式 `MSIME_CORE_ROUTE=account=rust` 继续保留 Rust 边界。

## Alternatives considered

- **继续把无网络 `forget` 交给 Rust。** 可以复用统一账号客户端流程，但会让本地清理依赖网络接线并隐藏 Go 会话 owner，因此没有采用。
- **把 `logout` 一起改成无网络 Go 操作。** `logout` 需要向后端撤销当前令牌，跳过该请求会改变账号语义，因此保留网络边界。
- **复制一份文件删除和代次更新逻辑。** 会绕过 `account.Session` 的刷新锁和跨进程存储校验，因此复用现有会话方法。

## Consequences

网络服务暂不可用时，设置页仍能完成本地账号退出和凭据清理。需要服务端确认的注销及其他账号操作继续由网络会话 owner 处理，后续迁移仍需分别验证本地与后端语义。
