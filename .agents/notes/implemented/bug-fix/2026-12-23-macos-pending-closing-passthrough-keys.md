# Agent Note: macOS 待补的后半个标点在透传按键前收尾

Status: implemented

## Problem

#12545：在 Word 里输入「，输入法补出」，不打内容直接回车，再按退格，正文里不断出现豆腐块，切换输入法才停。《》和“”等其他成对标点一样。

补出的后半个是标记文字（`_pendingPairedClosing`），光标停在它前面，等到下一次上屏、失焦或 Esc 才写进文档。没有组字时，退格、回车和方向键输入法都不接，`handleEvent:` 返回 NO，应用于是在标记文字还没结束时收到这些键。怎样处理由应用自己定。截图里的豆腐块与 U+007F（退格键的字符）相符，据此推断 Word 把它当成字符写进了正文；没有在 Word 上抓到这一步。

## Decision

`handleKeyEvent:` 没有接下按键、又没有组字时，`settlePendingPairedClosingForKey:` 先让后半个收尾，再决定键归谁。规则是纯函数 `pending_closing_key_action`（`platforms/macos/src/core/PairedPunctuation.h`）：

- 退格：去掉后半个，键仍交给应用删掉前半个，空的一对一起消失。
- 向前删除：删的就是后半个，去掉后键到此为止。
- 右方向键：后半个上屏，光标正好落在它后面，键到此为止。
- 回车、Tab、其余方向键、Home/End、翻页、F 键和 Control 组合：后半个上屏，键交给应用。
- 带修饰键的退格、向前删除和右方向键按词或按行走，同样先上屏再交给应用。
- 普通字符不动，照旧写在这一对中间。

收尾后清掉跨过记录：光标要离开这一对，之后再按同一个标点不能当成跨过它。

## Alternatives considered

- **只处理退格**：回车以后标记文字仍然留着，下一个方向键或换行还是会在标记文字里到达应用。
- **后半个直接写进文档，再把光标移回去**：标记文字从此不存在，但移动选区要应用支持，很多客户端不支持，正是当初用标记文字的原因。
- **只对 Word 生效**：别的应用在标记文字里收到编辑键的行为同样没有约定，按应用区分只会留下下一个。

## Consequences

- 空的一对按一次退格就整对消失，以前要看应用怎么处理。
- 在「|」里直接回车，换行写在」后面。
- 左方向键按下时后半个先上屏，光标从」后面往左一格，看起来停在这一对中间，再按一次才越过前半个。

## Verification

`platforms/macos/tests/input/PairedPunctuationTest.cpp` 覆盖各键的规则，`ShortcutTest.mm` 的 `TestPendingClosingSettlesBeforePassthroughKeys` 走真实的 `handleEvent:` 核对标记文字、上屏内容和返回值。没有在 Word 上验收，合并后请报告者复验。
