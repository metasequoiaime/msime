# Agent Note: 快照队列未知操作在 Go 入口结束

Status: implemented

## Problem

快照队列入口已经由 Go 处理取消、入队、状态读取、处理和 Android 旧队列导入。操作名不匹配时仍会落到 Rust，导致未知动作与缺少版本读取器这一项真实 Rust owner 共用默认回退。

## Decision

快照队列先校验操作名，只允许当前五个公开操作进入后续分流。状态读取缺少版本读取器时的 Rust 回退继续保留，其他已知操作的 Go 行为不变。

## Alternatives considered

- **继续让所有未匹配动作回退 Rust。** 能覆盖未来新增操作，但会掩盖请求拼写错误和 Go 分流遗漏，因此没有采用。
- **删除状态读取的 Rust 回退。** 这会越过仍由 Rust 提供的版本读取能力，导致真实宿主在缺少 Go reader 时行为改变，因此没有采用。

## Consequences

未知快照队列操作稳定返回 `snapshot_invalid`，不会调用 Rust。新增操作时必须登记操作名并实现对应 owner，状态读取的既有 Rust fallback 仍有效。
