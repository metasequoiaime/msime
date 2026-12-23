# Agent Note: 空格转换在分句和句末标点后补空格

Status: implemented

## Problem

「中文标点后按空格转换」（`smart_punctuation_space_convert`）把刚上屏的中文标点改回 ASCII，并吞掉这次空格。吞空格照搬参考实现，理由是「纠正标点后不留一个意外的空格」。可这个手势的用途就是在中文模式下写英文：`，` 改成 `,` 之后，英文里紧接着总要一个空格，用户得再按一次。用户实际用下来觉得「中文标点后按空格转换也有点鸡肋，英文转换成英语标点后还要再按次空格」。

## Decision

空格转换写回的文字由标点决定：`, . ! ? ; :` 这六个分句、句末标点写回「ASCII 标点 + 空格」，比如 `，` 加空格得到 `, `；括号、引号、`\` `/` 只写回 ASCII 标点，因为 `( `、`" ` 这样的空格是错的。按下的空格本身仍不另插入，所以文档里只多出这一个空格。

规则的唯一来源是 `crates/client-core/src/punctuation.rs` 的 `space_convert_trails_space` / `space_convert_text`。走 host-api 的宿主读 `msime_client_smart_punctuation_decide` 新增的 `space_text` 字段（iOS、Android）；`space_ascii` 不变，旧宿主照旧能用。macOS、Linux、HarmonyOS、Windows 本来就各有一张手抄的空格反查表，这次在旁边各加一个同名判断，并在注释里指回共享层：

| 宿主 | 位置 |
| --- | --- |
| macOS | `InputController.mm` 的 `MSIMESpaceConvertTrailsSpace`，读不到前文的终端经 `SmartPunctuationRewrite.h` 的多字 `deliver` 发事件 |
| Linux IBus / Fcitx5 | `SmartPunctuationSpace.h` 的 `space_conversion_trails_space`，`space_conversion_ascii_text` 直接带上空格 |
| HarmonyOS | `SmartPunctuationSpacePolicy.trailsSpace` / `text` |
| Windows TSF | `Global/SmartPunctuationFingerprint.h` 的 `SmartPunctuationSpaceTrailsSpace` |

### 反悔手势

macOS、Windows 和 HarmonyOS 在转换后挂着「再按同一个键换回中文」的反悔手势，它原来要求光标前一个字就是那个 ASCII 标点。补了空格之后，光标前是「标点 + 空格」两个字，反悔连空格一起删：

- macOS：读得到前文时核对光标前是空格、再前一个是那个标点，用 `insertText:replacementRange:` 换掉两个字；终端这类读不到前文的宿主靠影子（最后一个字记成空格）发两次 Delete。
- Windows：`SmartPunctuationTrailingSpaceMatches` 核对读回的三个字（指纹字、标点、空格），原地改写往前选两个字，SendInput 路径发两次退格。
- HarmonyOS：反悔复用「重复标点转中文」的快照，快照加 `trailingSpace`，`shouldReplace` 多看一个字，删两个字。

iOS、Android 和 Linux 转换后本来就不挂反悔手势，只补空格。

## Alternatives considered

- **保持吞空格，用户自己再按一次。** 最强的理由是与参考实现一致，括号、引号后面也不会多出空格。没有采用：这个手势在中文标点后多数情况下就是为了接着写英文，每次都多按一下正是用户抱怨的地方；括号和引号已经单独排除，不补空格。
- **吞掉空格改成「不吞」：转换后照常插入这次按下的空格。** 实现最简单，各宿主只要不返回「已处理」。没有采用：括号、引号后面也会多一个空格，而且宿主要把替换和插入拆成两次编辑，终端那条发事件的路径更难保证原子。
- **新增一个偏好开关，在两种行为之间选。** 没有采用：界面正在迁到原生，`packages/ui` 不再加新设置（AGENTS.md），六个原生设置页都要另做一遍；而且这个功能本身默认关，打开它的人要的就是写英文时省事。

## Consequences

- 收益：中文模式下写英文句子时，`，` 加空格一步得到 `, `，不用再补空格；反悔手势照旧一键换回中文标点。
- 代价：反悔的核对多读一个字；macOS 的事件改写从「一删一打」变成可以删、打多个字；Windows TSF 的待发改写多了 `_pendingSmartPunctuationTrailing` 和 `_pendingSmartPunctuationDeletes` 两个字段。六张手抄表旁各多一个判断，加字或改字时要一起改（`shared/contracts/punctuation/README.md` 列了位置）。
- 这个开关默认关的理由不受影响，见 [智能标点默认开](./2026-10-16-smart-punctuation-default-on.md)；顿号的反查规则见 [六宿主本地标点表](./2026-10-22-punctuation-host-tables-enum-comma-space.md)，顿号转回的 `\` `/` 不补空格。

## Testing

- `msime-client-core`：`space_conversion_text_trails_a_space_only_after_clause_marks`；`msime-host-api`：`smart_punctuation_gestures_follow_their_own_switches`、`space_convert_turns_corner_quotes_and_hollow_brackets_back_to_ascii` 断言 `space_text`。
- macOS：`smart-punctuation-space` 覆盖全部标点的转换结果、补空格后的反悔、空格被删或标点被换时不改写；`smart-punctuation-shadow` 覆盖终端路径的「, 」与两次 Delete，以及多字 `deliver` 的事件序列。
- HarmonyOS：`keyboard-logic.test.ts` 覆盖 `text`、往回数的前文读取和带空格的反悔判断。
- Linux：`linux-smart-punctuation-space` 断言 `space_conversion_ascii_text` 的带空格结果。
- Windows：`smart_punctuation_fingerprint.cpp` 覆盖 `SmartPunctuationSpaceTrailsSpace` 与 `SmartPunctuationTrailingSpaceMatches`；`scripts/test-windows-smart-punctuation-revert.py` 编译真实的反悔函数，覆盖补空格后的反悔与空格已删时的退路。
