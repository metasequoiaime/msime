# Agent Note: 十八键辅助码支持分词键单击进入

Status: implemented

## Problem

Android 十八键已有网格辅助码入口，但用户必须在分词键上滑。输入两码后，分词键的单击仍然把 `'` 送给引擎，不能直接开始辅助码筛选。上滑入口继续保留，十四键的分词动作也不能被这项需求误改。

## Decision

Android 宿主在视图报告 `grid_helpcode_available`、当前组码不含分词符至少已有两码且尚未放下辅助码分隔符时，在分词键的既有点击回调 `ImeLetterRows.fourteenKeySeparator` 中先调用 `ImeGridHelpcodeEntry.tryTap`，经 `GridHelpcodePolicy.tapBeginsHelpcode` 判定后调用已有的 `NativeClient.gridHelpcode(... BEGIN ...)`。把单击入口放在按钮点击回调而非触摸监听的 `ACTION_UP` 里，可以复用按钮的按压态释放、滑出取消、计键反馈与无障碍点击；引擎拒绝时也能自然回退到原分词／符号动作。上滑路径继续由 `ImeGridHelpcodeEntry.bind` 处理。引擎的 `Begin` 已经检查方案、辅助码开关、码表、光标和组字状态，因此宿主不复制这些条件。

无障碍说明按十四／十八键区分：十八键在辅助码可用时说明“输入两码后点按或上滑输入辅助码”，十四键保持“上滑输入辅助码”。

## Alternatives considered

- **所有 14/18 键都把单击改成辅助码入口**：改动更简单，但会改变十四键已有的单击分词行为，超出 issue 的十八键范围。
- **把判断放到引擎，宿主所有单击都调用 `Begin`**：可以减少宿主判断，但会让普通分词点击先经过无效的辅助码调用，也无法表达十四键保留旧动作的范围。

## Consequences

十八键输入两码后可直接点按分词键进入辅助码，已有上滑入口和引擎状态机不变。十四键、空闲状态和只有一码时保留原行为。新增的 JVM 冒烟覆盖点按条件和无障碍文案。需要在 Android 模拟器或真实设备上补一次触控验收。

## Verification

`GridHelpcodePolicySmoke` 覆盖输入两码后点按进入、只有一码、辅助码不可用和已经进入辅助码的条件，以及无障碍说明。
