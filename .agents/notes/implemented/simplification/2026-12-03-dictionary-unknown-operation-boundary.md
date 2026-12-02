# Agent Note: 词库未知操作在 Go 入口结束

Status: implemented

## Problem

词库入口已经由 Go 处理读写、快照校验和排队，但所有未被这些处理器识别的操作都会直接回退 Rust。未知操作因此与仍有真实 Rust owner 的移动队列、更新和学习数据操作混在同一条路径上。

## Decision

词库入口在进入 Rust 前校验操作名。`updates`、移动队列操作、学习计数、快照导出、待合并学习数据和输入习惯导出继续回退 Rust，其他操作直接返回 `invalid dictionary request`。

## Alternatives considered

- **继续让所有未识别操作回退 Rust。** 可以兼容未来新增动作，但会隐藏拼写错误和 Go 分流遗漏，因此没有采用。
- **把所有未迁移操作都改为 Go 错误。** 这会越过移动队列和学习数据等真实 Rust owner，改变现有能力，因此没有采用。

## Consequences

未知词库操作不会再进入 Rust，已知的 Rust 操作仍保持原有行为。新增词库操作时必须明确登记 Go owner 或 Rust owner，不能依赖默认回退。
