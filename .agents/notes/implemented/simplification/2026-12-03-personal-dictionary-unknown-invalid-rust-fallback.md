# Agent Note: 收口个人词库未知动作的 Rust 回退

Status: implemented

## Problem

个人词库入口已经区分了若干仍由 Rust 负责的已知动作和已经迁到 Go 的动作，但默认分支会把完全未知的 `operation` 也转给 Rust。

## Decision

默认分支只对 Rust 契约中仍存在的已知个人词库动作保留回退。其他动作直接返回 `invalid dictionary buffer`，不调用 Rust。

## Alternatives considered

继续将未知动作转给 Rust 会保留旧版本可能新增动作的隐式兼容，但会绕过 Go 的动作边界。把所有尚未迁移的已知动作一起改掉会超出本片范围，因此只区分未知动作。

## Consequences

无效个人词库动作稳定停在 Go 边界，`browse`、`count`、快照和输入习惯等仍有明确 Rust owner 的动作继续保持回退。

## Verification

新增测试断言未知动作返回 `invalid dictionary buffer` 且 Rust 未调用。提交前运行定向 Go 测试、race、`go vet ./core/svc`、笔记门禁和差异检查。
