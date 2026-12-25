# Agent Note: 双拼末尾辅助码选走一个字后不留给剩余输入

Status: implemented

## Problem

[#12684](https://github.com/metasequoiaime/msime/issues/12684)：自然码双拼打 `fhck`，按末尾辅助码的触发键再打 `hf`，选中「房」，剩下的输入是 `ck|hf`。`hf` 接着去筛第二个字，候选里没有「草」，只剩不相干的表情；用户要先删掉这两码才能打第二个字的辅码。

`advance_composition_after_selection` 按 `helpcode_source_index` 把去段串的剩余范围映回带标记的原串。去段串里没有末尾段，映射表最后一项是原串长度，剩余范围因此把整个末尾段一起带走。同一个函数里，末尾直接辅助码和全拼辅助码选走一部分时已经不保留辅助码，只有触发键开的末尾段漏了。

## Decision

- 映回原串之前先用 `mid_sentence::without_trailing_end_block` 去掉位于末尾的末尾段。`|` 开头的段（分号、反引号、Tab）和大写触发时由大写字母开头的段都算。
- 还没打码、只有触发标记的末尾段同样去掉：它属于刚结束的那次选词，要给下一个字打辅码时再按一次触发键。
- 句中段不动。它约束的是自己前面那个音节，剩余音节上的段仍然有效，`shuangpin_mid_sentence_backtick_constrains_its_syllable` 钉着这一点。

## Alternatives considered

- **让映射表最后一项指向末尾段之前**：一处改完，但光标换算也用这张表，最后一项等于原串长度是它的约定，改了会让光标停不到末尾段后面。
- **只在已经打了辅码时去掉，光杆标记留着**：能少按一次触发键，但标记留在下一个字后面，用户直接接着打拼音时字母会被当成辅码。
- **保留末尾段，等用户输入新辅码时替换**：选词后候选仍被旧码筛着，报告里看到的不相干候选不会消失。

## Consequences

- 选走第一个字之后，剩下的拼音按正常顺序出候选，可以直接打第二个字的辅码。整词选中和回车原样上屏不变。
- 改在共享引擎里，所有平台的双拼都受益。`choosing_a_part_by_its_end_helpcode_drops_the_helpcode` 覆盖分号、反引号、大写和 Tab 四种触发方式。没有在 Windows 上实际操作过。
