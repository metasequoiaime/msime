# Agent Note: Android 粤语按中英键先上屏汉字

Status: implemented

## Problem

[#11629](https://github.com/metasequoiaime/msime/issues/11629) 报告粤语双拼已有整句候选时按底行「粵」键，编辑器里写进的是键码。iOS 已经改为先完成转换再切英文，见 [iOS 独立选择粤语双拼](../feature/2026-10-27-ios-cantonese-shuangpin-selection.md)。Android 的中英键在切换前固定发共享命令 2（`CommitRaw`），粤拼、粤拼九键和粤语双拼同样把按键原样写进正文。

## Decision

- 新增 `LanguageKeyCommitPolicy`，决定切换语言之前发哪条命令。粤语方案正在组字、不在本地模式且有候选时，屏幕中英键发命令 9（`Action::Finish`），上屏高亮的候选；没有候选时仍原样上屏。
- 只有 `languageKeyTapped()` 用这条规则。Shift 进英文、实体键盘的中英快捷键、英文 O 键长按和换方案仍用不分方案的 `toggle`，与改动前的命令 2、3 相同。
- 结束组字和切换语言仍在 `toggleInputLanguage` 的同一次重画里，键盘高度不会中途变化。

## Alternatives considered

- **在 `languageKeyTapped()` 里先发命令 9，再照常切换**：不用给 `toggleInputLanguage` 加参数，但上屏会先触发一次重画，候选栏按中文状态量一次、再按英文状态量一次，正是那里的合并重画要避免的。
- **用 `composesKeyLetters` 判断，全拼、双拼、五笔一起改**：[停下会话时](2026-11-23-android-key-letter-composition-stop.md)就是这样分的。按中英键保留字母在这些方案里是既有约定，#11629 只确认了粤语，iOS 也只改粤语。
- **粤语的所有切换入口都改**：iOS 的笔记写明只改语言键，Shift 临时进英文时用户可能正想留下字母。

## Consequences

- 粤语用户打完一句直接按中英键，得到高亮的汉字并进入英文；想留下字母时按回车。
- `LanguageKeyCommitPolicySmoke` 覆盖有无候选、只有上屏后联想、本地模式、切回中文和其余方案，并核对服务里两个入口各用哪条命令。没有在模拟器或真机上按过。
