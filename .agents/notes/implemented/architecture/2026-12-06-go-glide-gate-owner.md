# Agent Note: Go 混合滑行提交门禁

Status: implemented

## Problem

混合滑行候选在明确选词前不能被普通编辑隐式确认。Rust runtime 目前用一个无状态动作谓词拦住结束组字、失焦结束、标点和三个原始提交命令。Go 输入派发需要复用同一规则，不能按宿主分别复制。

## Decision

新增 `core/input/glide.IsImplicitCommit`，只接收动作种类和正式 `engine-go` 命令编号。它接受 `Finish`、`FinishOnFocusLoss`、两种标点和 `CommitRaw`、`CommitRawWithoutLearning`、`CommitReading`，其余动作返回 false。候选查询、滑行解码、明确选词和提交文本仍由输入会话负责。

## Alternatives considered

让每个宿主继续把动作编号解释一遍可以少一个 Go 包，但不同宿主会出现门禁差异，因此不采用。

把滑行解码和候选排序一起迁移会触及键盘轨迹、词库查询和重排模型，当前切片无法独立证明，因此不采用。

## Consequences

Go 输入派发有了与 runtime 对齐的无状态门禁，单测覆盖所有接受和拒绝动作。生产接线仍未切换，后续必须将该谓词放进 Go 会话 dispatch 并用滑行 golden 对照。
