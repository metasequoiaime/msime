# Agent Note: Go 标点策略 owner

Status: implemented

## Problem

输入引擎的中文标点策略只包含固定映射、交替引号、书名号嵌套和宿主自动补全后的计数调整。它目前和完整 Rust 输入会话放在一起，Go 输入路径无法复用这段纯状态逻辑。

## Decision

新增 `core/input/punctuation`，按共享 `shared/contracts/punctuation/policy.json` 提供 `Policy`。Go 实现保留标点样式、顿号开关、引号撤销窗口、书名号嵌套和 `BalanceAfterAutoClose` 的状态语义。它不访问词库或文件，也不改变现有 Rust 输入会话。后续 Go 输入会话接入该策略后，才能删除对应 Rust owner。

## Alternatives considered

继续从 Go 调 Rust 的标点入口实现成本最低，但 Go 输入路径仍会为一次纯状态操作跨语言调用，因此不采用。

一次性翻译整个 Rust `InputSession` 可以同时接管标点，但会把数据库、候选排序和脚本状态带入未完成的 Go 实现，无法用当前切片验证，因此不采用。

## Consequences

Go 现在有一份可独立测试的标点状态机，测试逐项核对共享契约和关键回归行为。Rust 输入会话仍是生产 owner，Go 策略尚未接入按键派发，后续必须做 golden 对照后再切换默认路径。
