# Agent Note: macOS 收联想和释义上屏时不让后一个键越过

Status: implemented

## Problem

#11517 的「先打 a 再打 b，结果是 ba」。[上屏前做完停顿重解](2026-11-28-macos-pause-rerank-finish-key-order.md)关掉了空格和标点那一处，同一篇的 Consequences 还列着两处同类窗口：IMK 在对客户端的同步调用里会处理下一个已经排着的键，而这两处都在这个键交给会话之前调用了客户端。

- 上屏后联想（`dismissPredictionForKey:client:`）。联想出现后的第一个键先读一次选区（`selectedRange`），看光标有没有被挪走，再决定送 Cancel 还是重新聚焦。排着的下一个键在这次读取里先到：它自己收掉联想、进了组字；外层的键随后照常送 Cancel，把那段组字连同那个字母一起丢掉，再开始自己的组字，结果是丢字加乱序。空格选联想时，下一个字母先进了组字，空格上屏的变成那个字母的组字；方向键这种交给应用的键，后一个键在它答复之前就写进了文档。
- 释义上屏（`commitCandidateGlossColumn:candidate:client:`，预选的释义列、Option/Control+数字；以及 `commitGlossSenseAtIndex:client:`，Ctrl+Enter 的释义页）。宿主先 `insertText:` 写释义，再发 `MSIME_CANCEL_AFTER_HOST_COMMIT` 丢掉组字。写释义时会话还留着组字，下一个字母接进了它，随后的取消把它一起丢掉，`apply:` 又把那个字母的标记文字清掉；下一个键是空格时，旧组字的首选也跟着上屏。

## Decision

- 收联想时不读客户端。`dismissPredictionForKey:client:` 只按键码决定：空格和候选窗上这一页的数字照常走选词路径，会挪动光标或改动文档的键（`PredictionKeyMovesCaret`）重新聚焦，其余键送 Cancel。收掉联想的那次 `apply:` 落在空闲视图上，没有标记文字要写，候选窗只是收起，不调用客户端。
- 光标被挪走改在按键之外发现，两处比较：全局鼠标监视器看到点击之后（`predictionClientWasClicked`，原有），以及松开 Command 时（`predictionCommandReleased`，新增）。后者针对菜单接走的快捷键：粘贴、剪切、撤销、全选在应用里由菜单处理，按键到不了输入法，输入法只看得到 Command 的修饰键变化。比较放在这次修饰键变化自己的处理之后，排着的键就算在读选区时先到，也本来就在它之后。应用不报告选区时，松开 Command 不重新聚焦（与以前按键时比较的结果一样），点击照旧按挪走处理。
- 按键之外的比较（`refocusIfPredictionCaretMovedTreatingUnknownAsMoved:`）读完选区后再看一次：读取期间有键先到、`apply:` 序号变了或联想已经不在，就不再重新聚焦，免得把那个键刚开始的组字丢掉。
- 释义上屏改走 `insertHostCommit:discardingCompositionForClient:`：先发取消，把取消后的视图记进 `_view` 并收起候选窗，再 `insertText:`。回调里有键先到时它的 `apply:` 比这次取消新，取消的视图不再写回；没有的话照旧 `apply:` 取消的回复。`_clientHasMarkedText` 在写文档前不清：有的客户端在 `insertText:` 返回后仍留着原来的标记文字（测试用的 `ShortcutClient` 也是这样），随后 `apply:` 取消的视图要凭它再写一次空的标记文字把旧组字擦掉，和以前先写文档、再取消时一样；`MSIMEApplyTransition` 的上屏同样在 `insertText:` 之后总再写一次标记文字。回调里的新组字写标记文字之前自己记下这个标志。释义列和释义页共用这一处。

## Alternatives considered

- **保留按键时读选区，但改成先把键交给会话、写文档之前再读，发现挪走了再补救。** 能保住「程序挪动光标后下一个键也能发现」：读选区时文档还没写，比较仍然有效，排着的键也已经排在后面。但补救做不干净：字母已经按 Cancel 进了带旧词序的组字，要重新聚焦再重打一遍；空格已经让会话选中联想、记了学习，只能丢掉还没写的上屏、再重新聚焦；排着的键在读取时先到的话，这个键的上屏还没写，它的 `apply:` 得先替外层把上屏补写进去。每条按键路径都要改成延后写入，`handleKeyEvent:` 里几十处 `apply:` 都受影响。
- **读选区期间到的键先替外层的键处理掉，再处理自己。** 外层的键要交给应用时（回车、退格、方向键），它的答复只能在外层返回时给，那时后一个键已经写进了文档，顺序照样是反的；把后一个键吞下、事后用 `CGEventPost` 重投，又会排到之后已经到达的键后面。与[上屏前做完停顿重解](2026-11-28-macos-pause-rerank-finish-key-order.md)里否掉排队的理由相同。
- **释义改成合成一个带 `commit` 的转换交给 `apply:`。** `MSIMEApplyTransition` 本来就先发布标记状态、写完再核对代次，但 `apply:` 还会对上屏做中英文间距（`formatCrossCommitText:`）、成对标点、智能标点影子这些处理，释义上屏以前都不经过它们，换过去会改掉释义上屏的结果。

## Verification

`ShortcutTest --nested-commit`（ctest `shortcut-nested-commit`）新增三项，都用 `KeyOrderClient` 在第一个同步调用里送进下一个键 `w`：

- `TestPredictionDismissKeepsKeyOrder`：联想出现后按 `n`，会话依次收到 Cancel、`n`、`w`，只送一次 Cancel，最后的标记文字是较新的 `nw`；按空格，`MSIME_COMMIT_CANDIDATE` 先于 `w`，文档是「我想吃饭」；按左方向键，重新聚焦、交给应用，答复之前一次都没调用客户端。
- `TestPredictionCaretCheckOutsideKeys`：松开 Command 时光标没动，联想留着；光标被挪走，重新聚焦；点击之后和松开 Command 之后读选区时 `w` 先到，不再重新聚焦，`w` 的组字留着。
- `TestGlossCommitKeepsKeyOrder`：预选释义列后按回车、释义页按空格，取消先于 `w`，文档是释义，`w` 的标记文字和视图留着；没有排着的键时，客户端在 `insertText:` 之后留着的旧标记文字被擦成空。

`TestNextWordPredictionKeysTypeNormally` 里两条「光标被挪走」的用例改了前置条件：挪动选区之后先送一次松开 Command，再按键。按键时不再读客户端，只挪选区、不给任何信号的情形已经不在这个宿主的检测范围里（见 Consequences），两条用例守的「光标挪走后空格不选旧联想、字母重新聚焦且不送 Cancel」照样断言。

## Consequences

- 收益：联想出现后快速连打、选联想后接着打字，以及释义上屏后接着打字，后一个键都排在前一个键之后，不再丢字。
- 代价：应用自己用程序挪动光标（不经点击、不经菜单快捷键），比如协同编辑的远端改动、自动补全，联想留在屏幕上，下一个空格或数字会把它选进新位置。以前按键时那次比较能发现这种情形；IMK 在没有预编辑时不报告光标移动，不调用客户端就无从知道。
- 松开 Command 时多一次读选区，只在联想显示着的时候。
- 联想的选法与收法见[上屏后联想](../feature/2026-10-24-post-commit-prediction.md)，这里只改了光标挪动在什么时候比较。
- 没有在报告者的机器和应用里验证；IMK 在同步调用里处理下一键的时机靠代码里已有的结论和合成客户端模拟，没有真实 IMK 的复现。
