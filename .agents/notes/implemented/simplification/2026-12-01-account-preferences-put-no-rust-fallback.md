# Agent Note: 移除偏好文档替换的 Rust 回退

Status: implemented

## Problem

目录账号的 `preferences_put` 已有 Go 处理器，负责请求校验、账号绑定、修订号比较和云端替换。目录请求在网络服务未注入时仍从总账号入口落到 Rust，导致同一操作在网络配置错误时使用两套实现，也让 Go 处理器无法完整拥有这个动作的错误边界。

## Decision

当请求使用目录会话、没有 `legacy_directory` 和 `session_store`，且操作为 `preferences_put` 时，账号入口先复用 Go 的动作解析与偏好文档校验。有效请求在网络缺失时直接返回 `account_unavailable`，无效动作返回 `account_invalid`，两种情况都不调用 Rust。旧目录、注入会话和有网络的请求继续沿用各自已有边界。

## Alternatives considered

- 继续把网络缺失交给 Rust。改动最小，但已经由 Go 接管的目录动作会在相同错误条件下切换实现，保留了不必要的回退路径。
- 在网络缺失时直接返回 `account_unavailable`，不解析动作。可以减少代码，但会把格式错误误报成服务不可用，破坏现有请求校验顺序，因此不采用。

## Consequences

目录 `preferences_put` 的网络缺失行为不再依赖 Rust，且格式错误在联网前保持 `account_invalid`。旧目录、移动宿主注入存储和实际网络请求仍需要原有账号实现，Rust 代码暂时不能整体删除；后续迁移这些宿主边界后再单独清理对应实现。
