# Agent Note: 遥测发送的共享授权路径迁到 Go

Status: implemented

## Problem

`telemetry_flush` 的普通偏好路径已经由 Go 记录 active 并发送队列，但 `authority_directory` 请求仍回 Rust。共享授权要求初次绑定和每条网络事件发送前都核对代次，不能只在发送前读一次文件，否则撤回期间可能继续发送旧队列。

## Decision

Go 在发送开始前读取共享授权文档并要求请求的 `consent_epoch` 与当前启用代次大小写不敏感匹配。禁用或代次不匹配返回 `{"enabled":false}`，暂停或授权文件读取失败返回对应错误。匹配后调用现有 `telemetry.Flush`，并通过 `BeforeSend` 回调在每条事件发送前重新读取 `authority.WithCurrent`。重新核对失败时停止发送并保留未完成队列，网络请求不会持有授权读锁。

`BeforeSend` 属于遥测发送的本地存储契约，不读取请求上下文之外的凭据，也不把网络操作放进授权锁。没有 `authority_directory` 的现有 `enabled` 和偏好目录路径继续使用同一 `telemetry.Flush` 实现。

## Alternatives considered

- **发送开始时只核对一次授权** — 可以少一次文件锁，但撤回发生在队列快照和后续网络请求之间时仍可能发送旧代次，因此没有采用。
- **在整个 Flush 期间持有共享授权锁** — 能阻止授权发布，却会让网络超时阻塞设置进程的授权更新，违反锁只保护本地核对的约束，因此没有采用。
- **为 authority flush 保留 Rust fallback** — 能复用 Rust 的 `EpochSender`，但 Go 核心仍不能独立完成共享授权发送，且普通路径和授权路径会分裂，因此没有采用。

## Consequences

`telemetry_flush` 的共享授权请求不再依赖 Rust caller。Go 测试覆盖代次字段必需、启用授权路径不调用 Rust，以及授权变化时发送检查停止并保留队列。网络服务不可用时仍返回现有遥测存储错误，未改变实际发送接口和退避格式。
