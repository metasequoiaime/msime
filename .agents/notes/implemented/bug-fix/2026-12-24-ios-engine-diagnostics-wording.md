# Agent Note: iOS 键盘不再把引擎的英文诊断画在候选条上

Status: implemented

## Problem

引擎的按键诊断是英文原文（`crates/engine/src/diagnostics.rs`），iOS 键盘原样放上候选条，盖住候选四秒。

最容易碰到的是回车上屏：打开回车学英文词时，原文里有字母以外的字符就进不了英文词库，例如 `U` 模式的 `U4e2d`。文字已经正常上屏，候选条却显示「English word could not be learned.」。Android 已经静默这类诊断，并把本地模式数据不可用译成中文，iOS 没有。

## Decision

- `InputDiagnosticPolicy.swift` 带上与 Android 相同的静默表和中文表，只在 `render` 显示诊断时用。快照里的 `diagnosticText` 不变，别处仍靠它判断操作有没有成功。
- 长按候选的置顶、固定、删除是用户自己点的，没存进去时显示「未能保存这次修改」，不静默。
- `scripts/test-mobile-engine-diagnostics.py` 比较两端的表，并核对引擎的每条英文按键诊断都有归属。

## Alternatives considered

- **在桥接层清掉诊断**：改动点更少，但 `diagnosticText == nil` 是「操作成功」的判断依据，清掉后菜单会在失败时播报「已置顶」。
- **引擎不报这类诊断**：各端都不用过滤，但引擎测试写明学不进时照样报，其他宿主和 C ABI 也读得到。

## Consequences

- **收益**：上屏已经完成的操作不再弹出用户处理不了的英文；数据不可用时看到的是中文。
- **代价**：打字时顺带的学习、调频真的写不进去，键盘上也看不到提示。引擎新增英文诊断时要在两端的表里登记，否则契约检查失败。
- **验证**：契约检查在本机通过。本机没有 Swift 工具链，编译和 XCTest 靠 CI；没有在 iPhone 或模拟器上看过。
