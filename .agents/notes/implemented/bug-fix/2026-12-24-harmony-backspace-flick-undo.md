# Agent Note: 鸿蒙删除键滑动撤回按编辑器实际少掉的文本补回

Status: implemented

## Problem

[删除键四向 flick](../feature/2026-11-12-harmony-backspace-flick.md) 合入时没有在设备上验收。对照 OpenHarmony 5.1 的 ArkUI 源码，撤回有三处和编辑器的行为对不上：

- `getForwardSync(1)` 按 UTF-16 单元截取（`ContentController::GetSelectedValue`）。光标前是表情时，读到的只有半个代理对，左滑删掉整个表情，右滑补回的是乱码。
- `deleteForwardSync` 按整个表情计数（`TextEmojiProcessor::Delete`），家庭、肤色、旗帜这类由几个码点组成的表情一次删光，记下的却只是最后一段。
- 删除排队到下一次布局才生效（`TextFieldPattern::DeleteBackward` 只放进 `inputOperations_`）。上滑清空边删边读，会在生效前反复读到同一段，下滑补回好几份；左滑删完立刻记下的光标和前文是删除前的，右滑时核对不上，不补。

## Decision

- 动作前先读好光标前后的文本和光标位置，只发删除，不再立即回读。
- 撤回时才读编辑器，和原文比，少了什么就补回什么（`BackspaceFlickTextPolicy.restorable`）。这样不依赖删除何时生效，也不依赖编辑器按码点还是按整个表情删除。
- 补回一个时，少掉的必须是用户看到的一个字。之后又按了退格、移了光标或改了文本，照旧不补。
- 清空先把光标前的文本读全再删一次；读取长度从 4096 起逐次放大，到原来的 1 MiB 上限为止。有选区时先去掉选区。

## Alternatives considered

- **删除后等 `textChange` 回声再记快照**：回声可能合并或缺失，还要处理等待期间的下一次滑动。
- **自己切出最后一个字再记下**：编辑器版本和网页输入框的切法可能不同，记下的未必是删掉的。

## Consequences

- 编辑器一次给不了那么长的文本时，只清读到的一段，并且不能撤回。
- 行为依据是公开源码和按它写的编辑器替身，仍需设备验收。
