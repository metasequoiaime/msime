# Agent Note: 鸿蒙粤语按语言键先上屏汉字

Status: implemented

## Problem

[#11629](https://github.com/metasequoiaime/msime/issues/11629) 报告粤语双拼已有整句候选时按底行「粵」键，编辑器里写进的是键码。iOS 已经改为先完成转换再切英文，见 [iOS 独立选择粤语双拼](../feature/2026-10-27-ios-cantonese-shuangpin-selection.md)。鸿蒙后来补上了粤拼和粤语双拼的触屏入口，语言键却仍走通用的中英切换边界，`COMMIT_RAW_WITHOUT_LEARNING` 把字母原样上屏。

## Decision

- `CompositionBoundaryPolicy.languageKey` 决定语言键用哪个边界：粤拼和粤语双拼有候选时是 `CONVERTING_LANGUAGE_KEY`，按 `FINISH_COMPOSITION` 结束组字；没有候选时和其余方案仍是 `MODE_SWITCH`，原样上屏。
- 只有 `KeyboardView.toggleTouchLanguage()` 向 `toggleLanguage()` 传 `languageKey`，它是键盘上各布局语言键的共同入口。默认值仍走 `MODE_SWITCH`，实体键盘的 Shift、工具栏的中英按钮、选方案和选英文布局不变。
- 是否粤语看 `rulesScheme()`，英文模式和本地模式下它不返回粤语，那时的组字不受影响。

## Alternatives considered

- **让粤语的所有模式切换都完成转换**：少一个边界，但实体键盘 Shift 也会跟着变。iOS 的笔记已写明只改语言键这个入口，两端保持一致。
- **把粤语加进 `commitsOnBlur`**：这个特征还表示组字区里是用户写下的文字，粤语组字区里是字母；没有候选时也会被改成完成转换。
- **全拼、双拼、五笔一起改**：#11629 只确认了粤语，其余方案按语言键保留字母是既有约定，测试也钉住了它。

## Consequences

- 鸿蒙粤语用户打完一句直接按语言键，得到首选汉字并进入英文；想留下字母时可以用回车。
- `cantonese-language-key-adapter.test.cjs` 执行实际的 `toggleTouchLanguage`、`toggleLanguage` 和 `runToolbarButton`，核对命令顺序。没有鸿蒙 SDK，未编译 HAP，也未在真机上按过。
- Android 的语言键走 `toggleInputLanguage`，同样发原样上屏命令，这次没有改。
