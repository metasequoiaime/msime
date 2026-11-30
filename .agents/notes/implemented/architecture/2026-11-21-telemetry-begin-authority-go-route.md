# Agent Note: 遥测会话开始的共享授权路径迁到 Go

Status: implemented

## Problem

`telemetry_begin` 的普通桌面会话已经由 Go 创建队列、会话标记和崩溃采集路径，但带 `authority_directory` 的持续授权请求仍回 Rust。路由表因此不能证明 Go 能独立完成共享授权会话启动，授权代次不匹配和暂停状态也无法在 Go 测试中覆盖。

## Decision

当请求带 `authority_directory` 时，Go 要求同时提供 `consent_epoch`，拒绝 `enabled` 与代次并用。Go 在 `authority.WithCurrent` 的共享读锁内核对当前授权。启用且代次大小写不敏感匹配时调用现有 `telemetry.Begin`，把请求的会话类型、平台、版本、组件和代次原样传入。禁用或代次不匹配返回 `{"enabled":false}`，暂停返回 `reporting authority is suspended`。待处理原生崩溃记录也在同一个 Go `Begin` 事务里归并，队列和状态成功持久化后才删除原件。

授权读锁先于遥测目录锁取得，网络不会进入这条路径。Go handler 不需要 Rust caller 才能处理没有待处理崩溃记录的共享授权请求，保留旧的 wire 包络和错误边界。

## Alternatives considered

- **继续让所有 `authority_directory` 请求回 Rust** — 可以复用原有代次核验，但普通会话仍依赖 Rust，无法完成这一组存储能力的迁移，因此没有采用。
- **只比较请求代次后直接开始会话** — 绕过共享授权文件的锁会让撤回与会话启动竞态，旧授权可能在撤回后写入新事件，因此没有采用。
- **把待处理崩溃归并也一并迁到 Go** — 当时需要先移植诊断身份、进程认领和 `session_crash` 事件规则，因此留给后续切片。待处理原生崩溃文件的归并现由[遥测待处理崩溃记录归并到 Go](2026-11-21-telemetry-crash-record-collection-go.md)接管，系统事后诊断另由 `telemetry_record_crash` 切片处理。

## Consequences

普通共享授权的 `telemetry_begin` 现在由 Go 完成，待处理原生崩溃文件也由 Go 归并，系统事后诊断由后续 Go 切片接管。测试覆盖匹配代次成功、代次不匹配不改写队列以及暂停拒绝。移动平台路由和其他遥测方法不因本切片改变。
