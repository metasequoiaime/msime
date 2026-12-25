# Agent Note: 鸿蒙九键组字时切到英文，上屏转换结果

Status: implemented

## Problem

鸿蒙用九键打到一半按「中/英」，输入框里出现的是按过的数字：打「你好」按 64426，再切英文，得到 `64426`。切换模式走 `CompositionBoundaryPolicy.action(MODE_SWITCH)`，它只把日语和 `commitsOnBlur` 的方案换成「上屏转换结果」，其余一律按原文上屏；Engine 的九键原文就是数字。

26 键切英文时按原文上屏，是为了让已经打下的 `iphone` 这类字母留下来；数字没有这个用处。14 键、18 键不受影响，Engine 对它们的原文上屏已经改成取首选。

## Decision

策略多收一个 `composesDigits`：九键或九键双拼的网格开着，并且原文只有数字和分词的 `'`。为真时切换模式也结束组字、上屏转换结果，与 iOS `CompositionBoundaryPolicy`（`isMandarinNineKey`）相同。

看原文而不只看网格：九键键面开着时，外接键盘打的字母也走 26 键组字，那时照旧按原文上屏。

## Alternatives considered

- **在 Engine 里让九键的 `CommitRaw` 也结束组字**：一处改完，各端都不用判断。不采用：回车在九键上按原样上屏数字是各端现有的行为，有测试钉住，用户会用它打数字。

## Consequences

想用九键打数字的人不能再靠切英文把数字留下来，回车仍按原样上屏数字。

## Verification

`platforms/harmony/tests/keyboard-logic.test.ts` 覆盖九键数字、带分词的数字、网格开着时的字母和 26 键。没有在真机上切换过。
