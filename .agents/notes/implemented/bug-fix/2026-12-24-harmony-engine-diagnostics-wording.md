# Agent Note: 鸿蒙键盘不再把引擎的英文诊断画在候选条上

Status: implemented

## Problem

引擎的按键诊断是英文原文（`crates/engine/src/diagnostics.rs`）。鸿蒙的 `InputDiagnosticPolicy` 移植自 Android，只裁长度，Android 后来加的两张表没有跟过来：一张静默「未能保存学习、调频或排位」，一张把本地模式数据不可用译成中文。

最容易碰到的是回车上屏。出厂打开回车学英文词，原文里有字母以外的字符时进不了英文词库，例如 `U` 模式的 `U4e2d`，或者手打隔音符又没拼完的 `xi'a`。文字已经正常上屏，候选条却被「English word could not be learned.」占住四秒。

## Decision

`InputDiagnosticPolicy.ts` 带上与 Android `InputDiagnosticPolicy.java` 逐条相同的两张表：静默的不显示，数据不可用的显示中文，其余照旧。`keyboard-logic.test.ts` 读 Android 的源码逐条比较，两边再走散时测试失败。

引擎的诊断原文和「学不进时照样报」的约定不变，`host/tests.rs` 钉着它。

## Alternatives considered

- **引擎对学不进的原文不报诊断**：各端都不用过滤。但这是从 C++ 桥沿用、有测试写明的约定，其他宿主和 C ABI 也读得到，不为一端的显示改它。
- **按诊断码分支，不比对文字**：引擎有 `DiagnosticCode`，但宿主收到的 JSON 只有文字，要先扩协议；Android 也是比对文字，先保持一致。

## Consequences

- **收益**：上屏已经完成的操作不再弹出用户看不懂、也处理不了的英文；数据不可用时看到的是中文。
- **代价**：同一组文字在 Android 和鸿蒙各写一份，靠测试对齐；学习或调频真的写不进去时，键盘上也看不到提示。
- **验证**：`platforms/harmony/tests/run.sh` 在 node 下通过；没有在鸿蒙真机或模拟器上看过。iOS 直接显示诊断原文，不在这次改动里。
