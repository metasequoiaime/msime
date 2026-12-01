# Agent Note: 工具栏选「隐藏」时，长空格的「符」入口跟着收起

Status: implemented

## Problem

26 键选「长空格」样式后，底行没有「符」键，它被挪到工具栏、排在品牌键后面（见[按键布局样式](../feature/2026-10-27-touch-key-layout-styles.md)）。但工具栏的显示方式选「隐藏」时，这个「符」仍然画在工具栏上：键盘上是它，设置页「键盘工具栏」的预览里也是它。用户的理解很直接——选「隐藏」就是键盘空闲时不显示工具栏内容，只留品牌键和收起键；长空格的「符」没有理由例外。

之前刻意让它留下，是因为长空格样式的这一行要跨中/英保持高度，怕整行收起会让键盘高度跳一下，见[键盘预览跟随按键布局](./2026-10-29-keyboard-previews-follow-layout.md)。

## Decision

- 键盘上：`symbolsShortcut.isHidden = !toolbarSymbolsEntryShown || toolbarHidden`，显示方式为「隐藏」时不画。`updateToolbarSymbolsEntry` 的提前返回条件补上 `toolbarHidden != toolbarEntryHidden`，让「隐藏」开关本身的变化也触发一次重排，而不是只在「符」键开关键的变化时才重排。
- 设置页预览：`KeyboardToolbarPreviewRow.items` 在长空格且「隐藏」时返回空数组（只画品牌键和收起键，保留这一行的高度），其余样式仍返回 `nil`（整行不画）。预览与键盘的 `toolbarRowHidden`、`longSpaceToolbarRowKept` 继续同一条规则。
- 这一行的存在与高度不变，只是内容从「品牌 + 符 + 收起」变成「品牌 + 收起」。

## Alternatives considered

- **「隐藏」时把整行也收掉，回到其他样式的做法**：语义上最一致。不采用：长空格样式在这行有无内容之间切换（中/英来回切）会让键盘高度跳一下，之前就是为了避免这个跳动才保留整行，本次不改这个前提。
- **只在键盘上隐藏，设置页预览照旧画「符」**：改动最小。不采用：设置页是用户判断「隐藏后长什么样」的唯一地方，预览与键盘不一致比不隐藏更误导。
- **把「符」留在底行、不挪去工具栏**：回到标准样式的做法。不采用：长空格的底行排布是样式本身的定义（空格占两份、逗号靠边），挪「符」是为宽度让位，改回去等于改样式。

## Consequences

- 选「隐藏」的长空格用户，键盘空闲时看不到「符」入口，与其它样式一致；需要它就把显示方式改回「输入时显示」或「一直显示」。
- 这一行的高度保持，跨中/英切换仍不跳。
- 预览规则多一个分支（长空格 + 隐藏 → 空数组而不是 `nil`），`TouchToolbarPreferenceTests` 用两条断言钉住：「隐藏时长空格仍保留这一行并去掉符」「隐藏时其它样式整行不画」。

## Verification

- `TouchToolbarPreferenceTests` 新增/修改上述两条断言，`KeyLayoutStyleTests` 的跨语言高度用例改名后仍通过。
- `scripts/test-ios-key-layout-settings.py`（34 项）、`scripts/test-ios-disabled-row-info-tip.py`（3 项）通过。
- fork CI 的 `iOS Simulator (fork)` 与 `iOS unsigned IPA (fork)` 均通过（run 46547160904）。
- 界面截图（键盘工具栏与设置页预览在「隐藏」下的样子）待补进 PR。
