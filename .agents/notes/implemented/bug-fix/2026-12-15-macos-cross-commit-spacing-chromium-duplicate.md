# Agent Note: macOS 跨次上屏在 Chromium 系客户端重复英文

Status: implemented

## Problem

开启「跨次上屏自动加空格」后，在 ChatGPT 桌面版和 Brave 的网页输入框里，中文后上屏 `PR` 得到 `两个 PRPR`；同一台机器上 Brave 地址栏、Zed、终端都正常。[#11181](2026-11-09-macos-cross-commit-spacing-duplicate.md) 的 `markedRange` 检查拦不住。

ChatGPT 桌面版和 Brave 的网页内容都跑在 Chromium 渲染进程里，地址栏、Zed、终端是原生文本视图。Chromium 的 `RenderWidgetHostViewCocoa` 在 `insertText:replacementRange:` 里分两条路：按键处理中不带替换范围的文字只记进 `_textToBeInserted`，`interpretKeyEvents:` 返回后才 `ImeCommitText` 给渲染进程；带范围的立即 `ImeCommitText`。两条路都立即把 `_hasMarkedText` 清掉，并在本地 `_availableText` 里先插入原文，所以宿主同步读回能看到 `PR` 落在原处、前一个字符是汉字，`markedRange` 也已经是空的。宿主随即发出的 `insertText:@" PR" replacementRange:` 先到渲染进程：Blink 的 `ReplaceTextAndKeepSelection` 把组字范围换成 ` PR` 并结束组字，按键结束后到达的原文 `PR` 没有组字可替换，插在光标处，于是重复。

英文模式直接上屏的字母走同一条延迟路径；同步替换的范围在渲染进程里还越界，替换作废，这种情况只是加不上空格。

## Decision

`formatCrossCommitText:` 把读文档和替换推到主队列，按键返回、客户端发出原文之后再做。CFRunLoop 在睡眠等事件前先看主队列端口，正常打字时这一块在下一键之前运行；原有的 `isCurrent` / `_spacingInputSequence` / `_applySequence` 守卫照旧，期间来了新键、新派发、换了客户端或改了开关，就放弃这次可选格式化，原文已经落地。

带 `commit_cursor_suffix`（或补出成对标点）的上屏仍同步格式化：随后的光标定位按改写后的文档算位置，推迟会让 `MSIMETextClientCommittedRange` 读到光标前不是整段上屏文字而放弃。Chromium 里这条路径本来就丢掉了同步的 `setMarkedText` 定位，这次不动。

回归测试 `CrossCommitSpacingTest` 加了一个按上面次序建模的 Chromium 客户端（查询读本地缓存，不带范围的上屏按键结束才提交，带范围的立即提交并结束组字），改动前它得到 `甲 PRPR` 和 `甲P`，改动后得到 `甲 PR` 和 `甲 P`。`ShortcutTest` 里跨次空格的三组测试在每次按键和派发后排空主队列，等同真实应用在两键之间转一次 run loop。

## Scope

「中英文之间加空格」在共享核心（`crates/host-api/src/lib.rs`）里改写上屏文本本身，宿主插入前就带着空格，不做事后替换，不受影响。Linux（fcitx5）的跨次空格在上屏前读前文、一次提交带空格的文本，也不受影响。macOS 其他按范围改写（智能标点、成对标点跨过右半）改的是前一次按键已经落地的字符，同一键里没有排在它前面的延迟上屏。

## Alternatives considered

- 只插入一个空格（零长度范围）而不是整段替换：Chromium 里空格同样会抢在原文前落地，且 `insertText:replacementRange:` 会把光标留在空格后、英文前。
- 改成上屏前读前文、一次提交带空格的文本（Linux 的做法）：[提交后校验方案](../feature/2026-10-24-cross-commit-spacing-post-commit.md)为避开同步查询期间下一键越过上屏文字而放弃了它。
- 按 bundle identifier 识别 Chromium 系应用：名单无穷尽，Electron 应用各有自己的标识。

## Consequences

同一次派发里上屏后紧接新组字（例如顶字上屏）时，推迟后客户端已有新的标记文字，这次不加空格，不会重复上屏。快速连打时下一键若先于主队列到达，这一处也不加空格。
