# Agent Note: Windows 组字时由 Server 上屏的标点也丢掉宿主会话的组字

Status: implemented

## Problem

#12006：Windows 0.6.1，关掉「逗号句号翻页」、行内预编辑用「原始按键」时，组字中按 `,` 或 `.`，候选和标点一起上屏，之后每次输入的行内预编辑前面都带着上一次的拼写（截图里是「github。」之后打双拼 `ciui`，组字显示 `githubciui`）。首选是英文词、是汉字都一样；候选窗里的拼音行和「拼音分词」样式的行内预编辑都正常。

TIP 进程里有自己的宿主会话，生产环境里由它拥有组字，「原始按键」样式的行内预编辑画的就是它（`_HandleCompositionInputWorker` 里的 `HostRawStyleText`）；「拼音分词」样式画的是 Server 回的预编辑，候选窗也由 Server 画。逗号句号翻页关掉后，组字时的 `,` `.` 仍归 Server 决定（`CompositionProcessorEngine::IsVirtualKeyNeed` 在有候选时把它们分成 `FUNCTION_SERVER_CANDIDATE_KEY`）：Server 结束自己的组字，回 `CommitExactText`，TIP 在 `WM_AsyncServerCandidateKey` 里把这段文字作为预取文本交给 `_HandleCompositionPunctuation`。有预取文本时这个函数跳过宿主会话（`host->punctuation` 只在没有预取文本时调用），直接写文档、结束 TSF 组字，宿主会话一直留着刚刚上屏的整段组字，下一个字母接着它组字。逗号句号翻页默认开着，这时组字中的 `,` `.` 是翻页、不上屏，所以默认设置下碰不到。

这和 [空格上屏不让宿主会话前进](2026-10-16-windows-space-selects-in-host-session.md) 是同一类问题：写进文档的文字来自 Server，宿主会话没有跟上。`_CommitServerExactText` 早就为此丢掉宿主会话的组字，标点这条路漏了。共享层没有问题：host-api 的标点入口在英文首选、没有候选、全拼和双拼下都整段上屏并清空组字，其他平台只有一个会话，不受影响。

## Decision

- `_HandleCompositionPunctuation` 在宿主会话没接手（走到写文档那一步）且文字写进文档成功之后，宿主会话的视图还在组字（`HostViewComposes`）就调 `_CancelHostComposition` 丢掉它，再结束 TSF 组字。覆盖 Server 回的 `CommitExactText` 和 `Normal`、按键线程预取的标点、宿主会话没接手时读到的 Server 回复。
- 写文档失败时函数照旧提前返回，宿主会话的组字留着等重放。
- 宿主会话空闲时（没有组字时单独打的标点）不发取消：取消会清掉引擎的退格撤销窗口和联想。
- `scripts/test-windows-punctuation-host-session.py` 编译执行真实的 `_HandleCompositionPunctuation`：英文首选加句号、双拼中文首选加逗号上屏 Server 的文字后宿主会话的组字被丢掉，写入失败时留着，空闲时不发取消。测试替身与生产函数的摘取和 `scripts/test-windows-smart-punctuation-revert.py` 共用。

## Alternatives considered

- **让宿主会话自己也处理这颗标点（`host->punctuation`），对上 Server 的文字再写** — 宿主会话会像空格、数字键那样真正前进，上屏后联想也能从它接着出来。否决：逗号、句号交给 Server 决定，是因为 TIP 本地的翻页设置快照在连接或改设置时可能落后（`IsVirtualKeyNeed` 那段注释），宿主会话可能给出不同的结果（甚至当成翻页），对不上时仍然要丢掉它；标点结束组字之后也没有剩下的拼写需要宿主会话保留，丢掉和跟着前进的结果一样。
- **在 `WM_AsyncServerCandidateKey` 收到 `CommitExactText` 时丢掉宿主会话** — 改动点离 Server 回复最近。否决：那里还没写文档，写失败要重放时宿主会话已经空了；而且按键线程预取的标点不经过那里，同样的问题会留在别的入口。

## Consequences

- **收益**：组字时 `,` `.`（以及其他交给 Server 决定的标点键）上屏后，「原始按键」样式的行内预编辑、Shift 和回车都不再带出上一段拼写。
- **代价**：这条路上宿主会话不经过这次选择，也不从它出上屏后联想，与 Server 回的释义文字（`_CommitServerExactText`）一样。
- **验证上限**：只有编译执行生产函数的替身测试和 Windows CI 的编译，没有在 Windows 上实际打字复现过；合并后请报告者在新版本上复验。
