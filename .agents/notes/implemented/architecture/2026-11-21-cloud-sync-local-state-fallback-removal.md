# Agent Note: 云同步目录状态移除网络 Rust 回退

Status: implemented

## Problem

目录会话的云同步 `status`、`set_enabled` 和 `sign_out` 已经由 Go 负责状态文件、身份代次和快照队列清理，但入口把 `Network` 未注入视为 Rust 边界。三个操作读取本地会话身份即可完成，网络缺失仍回退会掩盖 Go 状态路径的接线情况。

## Decision

请求使用绝对目录会话且没有 `legacy_directory` 或 `session_store` 时，`cloud_sync` 的 `status`、`set_enabled` 和 `sign_out` 直接使用 Go `account.Session` 与状态实现。`account.Session` 在这三个操作中允许没有 `BackendClient`，只读取本地会话文件和执行本地状态事务。无目录请求、移动会话、旧目录、`run`、`commit`、快照队列及其他未迁移动作继续保留 Rust 边界，显式 `MSIME_CORE_ROUTE=cloud_sync=rust` 仍可整方法回退。

## Alternatives considered

- **继续把无网络目录状态交给 Rust。** 可以兼容旧宿主，但这三个操作没有网络读写需求，会让本地状态能力依赖额外接线并隐藏 Go 实现，因此没有采用。
- **让所有云同步请求在无网络时进入 Go。** 同步运行、提交和快照队列仍需要网络或宿主协调，扩大范围会混合不同状态机，因此只收窄三个本地状态操作。
- **在 `cloudsync` 中复制会话文件解析。** 会绕过账号会话的共享校验和代次逻辑，因此复用 `account.Session`，只让它执行不访问后端的身份读取。

## Consequences

设置进程在网络服务暂不可用时仍能读取和更新目录会话的本地同步状态，并能完成退出清理。Go 这三个本地操作不创建账号 HTTP 客户端，因此网络服务已关闭或未注入时也不会因客户端初始化失败回退 Rust。完整同步和移动平台路径的 Rust owner 保持不变，后续迁移网络操作时仍需沿用当前请求分类。
