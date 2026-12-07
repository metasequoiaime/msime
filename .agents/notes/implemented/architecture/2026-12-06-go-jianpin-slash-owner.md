# Agent Note: Go 后置超级简拼状态 owner

Status: implemented

## Problem

双拼组字末尾的 `/` 转超级简拼只需要读取会话条件、保存原始组字文本、检查 `J` 前缀和光标位置。当前这段状态判断与完整 Rust 输入会话耦合，Go 输入路径无法复用，也容易让设置页和输入宿主各自复制触发条件。

## Decision

新增 `core/input/jianpin`，提供 `Conditions.Ready`、`Enter`、`LocalState.EscapeReady` 和 `Revert`。实现保留双拼、模式开关、最少三个小写 ASCII 字符、中文标点、辅助码冲突、候选滑行、光标和编辑状态等门槛。候选查询、学习、提交链和 runtime 高亮仍由上层负责。

## Alternatives considered

继续从 Go 调 Rust 的超级简拼入口可以避免复制条件，但 Go 无法在切换前保存自己的状态，也不能在不进入完整 Rust 会话的情况下处理撤回，因此不采用。

把候选查询和提交链一并重写成 Go 会扩大到数据库、排序和学习状态，当前没有完整 golden 证据，因此不采用。

## Consequences

Go 有了可独立测试的后置简拼状态边界，未来接入 Go 会话时可复用同一组门槛。当前生产宿主仍由 Rust 输入会话调用，候选高亮恢复和真实动态库 golden 接线尚未完成。
