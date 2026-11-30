# Agent Note: 事件目录监视迁到 Go 路由

Status: implemented

## Problem

`events.watch` 和 `events.unwatch` 原先由 Rust dispatcher 管理。它们只记录偏好目录与可选剪贴板目录的文件状态，每秒读取变化并向事件环发布 `preferences.changed` 与 `clipboard_history.changed`，但仍会让两个宿主方法留在 Rust 路由。

## Decision

Go 为每个 `wire.Core` 创建独立的 watcher manager，并在 `events.watch` 注册时记录 `preferences.json`、`clipboard_history.json` 的修改时间与大小，以及偏好修订号。后台每秒复制 watch 快照，在锁外读取文件和偏好，只有 watch 仍存在时才写回结果。偏好文件变化且修订号变化时发布 `{directory, revision}`，剪贴板文件状态变化时发布 `{directory}`。`events.unwatch` 删除未知 ID 也返回空值，和 Rust 契约一致。Core 关闭时通过 `OnClose` 停止 ticker 并清空 manager。

路由表在六个平台切到 Go，`events.poll` 继续使用 Go Core 事件环，Rust fallback 仍可通过运行时路由开关接管两个方法。方法描述保持 Rust 的 `multi` 参数形状和 `text/opt_text/u64` 编码。

## Alternatives considered

- **继续让 events.watch/unwatch 走 Rust。** 这样无需维护 Go watcher，但会让 Go 事件环依赖 Rust 的方法注册，设置宿主仍保留一组可以独立迁移的宿主逻辑。
- **把 watcher 做成进程级共享 manager。** 这样可以减少 ticker 数量，但会把不同 Core 的事件环和关闭边界混在一起，关闭一个宿主时难以保证另一个 Core 不丢事件。

## Consequences

Go router 现在能完整承载事件监视，并保留 Rust 事件转发、回滚和既有 wire 事件格式。测试覆盖六平台路由、方法描述、非法路径、首次无事件、偏好修订变化、剪贴板文件变化和 unwatch。监视间隔仍是一秒，文件状态变化的检测语义与 Rust 相同。
