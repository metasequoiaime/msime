# Agent Note: 鸿蒙的常用标点按方案给键

Status: implemented

## Problem

鸿蒙长按逗号打开「常用标点」（大千注音、14 键一族，以及共用底行的键面）。列表由 `QuickPunctuationPolicy.entries` 给出，除英文和韩语外都用中文表：键面 `，` 发 `,`、`。` 发 `.`、`；` 发 `;`。

- 大千注音里 `,` `.` `;` 分别是 ㄝ、ㄡ、ㄤ。点 `，` 得到的是一个注音符号，不是逗号。逗号键的点按早就为此绕开了标点路由（`typeZhuyinMark`），长按列表没有。
- 越南语和藏文的标点是半角 ASCII。列表画的是 `，` `？`，上屏的却是 `,` `?`；最后一项 `、` 上屏的是 `\`。

Android 的 `QuickPunctuationPolicy` 已经分了这几种方案，鸿蒙的移植停在只认韩语的那一版。

## Decision

`entries` 与 Android 逐项相同：注音用自己的一组 `，。？！：「」`，发的是 Engine 注音编辑器认作标点的 Shift 键（`crates/engine/src/zhuyin/layout.rs` 的 `SHIFT_PUNCTUATION`）；越南语、藏文和韩语一样用 ASCII 表。方案编号改用 `SchemeTraits` 的常量。注音表不看「保留英文」，与 Android 相同：Engine 先按注音规则处理这些键。

## Alternatives considered

- **点选注音标点时走 `typeZhuyinMark`，直接插入字面**：键面表不用改，也能照顾引号样式。不采用：要在视图里为一个方案单开一条上屏路径，而 Engine 已经给了发这些标点的键，Android 用的就是它。

## Consequences

注音的列表里没有 `、` 和 `；`，它们仍从 123 层输入，与 Android 相同。

## Verification

`platforms/harmony/tests/keyboard-logic.test.ts` 检查注音每一项发的键都不被 `ZhuyinLayout.claimsSymbol` 认领，以及韩语、越南语、藏文的键面就是上屏的字。没有在真机上点过。
