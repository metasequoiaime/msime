# Agent Note: 待合并学习状态由 Go 编排

Status: implemented

## Problem

`merge_pending_learning` 的待合并快照认领、失败次数、放弃策略和 Engine 合并调用仍整体位于 Rust。设置页排队的学习记录因此不能复用 Go 的快照文件状态管理。

## Decision

ABI 1.25 追加 `msime_engine_dictionary_state_merge`。Engine 只在维护窗口内消费 Go 回调的学习记录并返回合并统计。Go 负责 pending/claimed/attempts 文件认领、三次失败放弃和快照格式校验。当前切片只接管没有待合并输入习惯文件的状态记录路径，输入习惯待合并文件仍保留原 Rust 完整路径，避免半套合并改变现有行为。

## Alternatives considered

- 继续调用 Rust 完整动作可以少加 ABI，但会保留文件认领和重试编排。
- Go 直接修改个人词库 SQLite 会绕过 Engine 的维护租约、日志规则和合并统计，因此不采用。

## Consequences

学习状态文件的认领和失败重试开始由 Go 持有，Engine 只执行受维护租约保护的合并。ABI 次版本增至 1.25。输入习惯合并仍需后续 ABI 和 Go 原语，`updates` 与同步网络动作也仍未迁移。

## Verification

- `cargo check -p msime-engine-capi` 通过。
- Go binding、daemon、bridge、NSGo 宿主和服务包测试通过。
- cbindgen 头文件已重新生成。
- 真实动态库、设备验收和完整 quick 门禁未运行。
