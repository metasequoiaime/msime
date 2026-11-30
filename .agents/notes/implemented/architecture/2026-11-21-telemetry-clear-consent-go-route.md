# Agent Note: 遥测条件清理迁到 Go

Status: implemented

## Problem

`telemetry_clear` 的无授权参数路径已经由 Go 清理本地队列，但带 `preferences_directory` 或 `authority_directory` 的请求仍回 Rust。这样桌面授权撤回时，路由表虽然标成 Go，真正的条件清理和暂停语义仍依赖 Rust，完整迁移无法成立。本篇承接并收窄 [NSGo 桌面更新检查切到 Go](2026-11-20-nsgo-update-check-go-route.md) 中 `telemetry_clear` 的事实记录，取代其中“持续授权请求仍直接交给 Rust”的当前实现描述。

## Decision

Go 直接执行三种 `telemetry_clear` 路径。没有授权目录时沿用 `telemetry.Clear`。带 `preferences_directory` 时必须是绝对路径，并在 `PreferencesStore.WithUsageReportingConsent` 持有偏好锁期间读取开关，只有明确关闭才清理遥测目录，开启时返回 `false`。带 `authority_directory` 时必须是绝对路径，并在 `authority.WithCurrent` 的共享授权读锁期间读取状态，启用返回 `false`，禁用才清理，暂停返回 `reporting authority is suspended`。两个来源同时出现时返回 `exactly one consent source is required`。

条件判断和 `telemetry.Clear` 调用保持授权源锁先于遥测锁的顺序。处理器不再读取 `Deps.Rust`，所以这些请求在没有 Rust caller 时仍能完成。请求体、绝对路径约束、错误文本和 `ok/value` 包络继续与 Rust Host API 保持一致。

## Alternatives considered

- **继续把带授权目录的请求回退 Rust** — 迁移风险较低，也能立即复用共享授权实现，但 Go 路由仍无法独立完成授权撤回，Rust fallback 会长期保留，因此没有采用。
- **先在 Go 中读取授权，再释放来源锁后清理** — 实现简单，但旧回调可能在用户重新开启后删除新队列，违反 Rust 条件清理的锁内原子性，因此没有采用。
- **把授权状态复制到遥测包内部** — 可以隐藏服务层分支，但会复制偏好和共享授权的持久化规则，造成两个授权读取实现，因此没有采用。

## Consequences

桌面 `telemetry_clear` 的授权来源和本地清理现在都由 Go 持有，Rust 只保留显式路由回退之外的旧 Host API。测试覆盖偏好关闭后清理、共享授权开启后保留队列、共享授权暂停报错以及双来源拒绝，并使用合成目录和内容验证不会调用 Rust。移动宿主和其他遥测操作仍按各自迁移边界处理，本切片不改变它们的路由。
