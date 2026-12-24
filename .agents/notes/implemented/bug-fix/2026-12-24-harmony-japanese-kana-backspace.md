# Agent Note: 鸿蒙日语九键一次删掉一整个假名

Status: implemented

## Problem

日语九键上的一个假名背后是一串罗马字：か 是 `ka`，ち 是 `chi`。引擎的退格一次删一个字母，鸿蒙的删除键只发一次退格，所以打错ち后按删除，留下的是 `ch`，要按三次才删干净。键面上只有假名，用户没有打过这些字母。

Android 早已改成接着删到读音末尾不再挂着罗马字（`deleteJapaneseKana`），鸿蒙移植的 `JapaneseNineKeyLayout` 没有带上。

## Decision

- `KeyboardSession.backspace` 和 `flickBackspace` 多一个 `kana` 参数，由视图在画假名键面时传真；组字中就走 `JapaneseNineKeyLayout.deleteKana`，点按和短滑删一个都按整个假名删。
- 删没删完看引擎快照的 `display_reading`，理由见[日文罗马字画出的读音保留末尾单个 n](2026-10-11-japanese-display-reading-trailing-n.md)：な 删掉 `a` 剩下的 `n` 在 `reading` 里已经是ん。
- 上限是 4 次，比 Android 多 1：小假名面板的っ是 `xtsu`。
- 光标不在组字末尾、在本地模式里或原生库没有 `display_reading` 时只删一次。

## Alternatives considered

- **改引擎的日文退格，按假名删**：各端一起生效。但 26 键罗马字、实体键盘也走它，那里用户打的就是字母，逐字母退格是对的；上面那篇笔记也把它留作另一项设计。
- **宿主自己把罗马字切成假名再算要删几个**：这是罗马字规则的第二份实现，违反输入算法归引擎的边界。

## Consequences

- **收益**：九键打错一个假名按一次删除就能重打，与 Android 一致。
- **代价**：一次点按最多向引擎发四次退格，每次都重新查候选。拗音经「小゛゜」合成一段罗马字（きょ 是 `kyo`）后，一次会删掉两个假名，与 Android 相同。
- **未覆盖**：光标移到组字中间后仍一次删一个字母。鸿蒙画的读音仍是 `reading`，不在这次改动里。iOS 的假名键盘有同样的问题，另行处理。
- **验证**：`platforms/harmony/tests/japanese-kana-backspace-adapter.test.cjs` 执行真实会话方法，覆盖键面和小假名面板的每个假名；没有在鸿蒙真机或模拟器上试过。
