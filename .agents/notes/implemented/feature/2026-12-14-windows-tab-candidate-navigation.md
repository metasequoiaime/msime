# Agent Note: Windows 用 Tab 移动候选

Status: implemented

## Problem

[#12089](https://github.com/metasequoiaime/msime/issues/12089) 希望在 Windows 双拼里用 Tab 移动候选、空格上屏高亮行。普通候选的 Tab 翻页，有释义时则按[候选释义列](2026-10-10-windows-gloss-columns-and-account-glosses.md)的约定预选释义，随后空格上屏的是释义。

## Decision

Windows 的「输入 › 选词与翻页」提供「Tab 移动候选」。`navigation.tab_moves_candidate` 默认关闭，旧文档缺字段时读作关闭。开启后，普通候选页的 Tab 和 Shift+Tab 分别移动到后一项和前一项，空格照原有选词路径确认高亮行。直接上屏释义的 Alt/Ctrl+数字仍然可用。若 Ctrl+Enter 打开的译文候选页仍在，Tab 收起这页并移动原候选的高亮，免得下一次空格上屏旧译文。

Server 根据同一份偏好快照决定跳过释义列和发出候选移动回执，TIP 沿用方向键已有的回执处理，排在等候的空格之前同步高亮。专用方案的本地组字路由仍自行处理已接管的键。

## Alternatives considered

- 用现有 `navigation.tab` 改义可以少一个字段。旧文档中该值控制的是翻页，重用会把已有偏好解释成新行为。
- 给所有候选动作提供任意按键绑定能覆盖更多习惯。Windows 的候选、释义、以词定字与应用快捷键需要独立的冲突和回退契约。这次只提供报告中的 Tab 行为。

## Consequences

开启后，原先由 Tab 触发的同页释义列预选和翻页分别通过现有直接选释义键和 Page Up / Page Down 到达。设置页速查随开关显示 Tab 的作用。原生测试覆盖双拼的高亮、反向移动和空格提交，以及带释义的候选。
