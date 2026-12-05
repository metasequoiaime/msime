# Agent Note: iOS 删除键下滑默认撤销与按住期手势提示

Status: implemented

## Problem

iOS 的删除键此前只有上滑清空、横滑逐格删除/不松手恢复，下滑没有动作；撤销虽是 `LetterSwipeAction` 的可配动作，却只能绑在字母键和底行其他键上，用户没有「删除键下滑撤销」的入口。Android 与 HarmonyOS 的删除键下滑都能撤回最近一次删除，iOS 在这一项上缺能力（[issue #12141](https://github.com/metasequoiaime/msime/issues/12141)）。

三个手势做的时候也没有可见反馈：用户看不出横滑删了几格、上滑是不是清空、下滑有没有撤销，只能盯着正文变化猜。

另外，上滑清空与全选在长文本上会「删掉一段就卡住」：它们都靠逐字 `deleteBackward`（`UITextDocumentProxy` 没有范围删除接口），却是一次读长度、在同一个调用栈里连删到底。宿主（微信这类自绘输入框）处理删除是异步的，连发期间 `documentContextBeforeInput` 仍返回旧内容，循环便按旧长度反复删，最坏跑满 64 轮 × 4096 次、把主线程占死几十秒。手动点按和按住连删（75ms 一个）都正常，因为它们天然带间隔。

## Decision

- 把删除键纳入底行滑动配置：新增 `BottomKeySwipeKey.backspace`，`BottomKeySwipePreference.defaultBinding(.backspace, .down)` 出厂返回 `.undo`。上滑清空与横滑删/恢复仍是键上原有手势，不改绑定。设置页「底行按键滑动」加删除键一行，只开放下滑编辑；上滑在摘要里显示键上自带的「清空」。
- 手势在 `handleBackspaceSwipe` 的 `.began` 按初速度定方向：竖直向下时取消按压、置 `backspaceDownSwipeArmed`，松手才经 `performConfiguredBackspaceDownSwipe` 走底行动作派发；系统取消不动正文。`gestureRecognizerShouldBegin` 对竖直向下按配置动作判定，绑到「无」就不接，与 `.began` 的 guard 对齐。
- 三条提示统一用 `KeyboardGestureHintBubble`：抄内存读数气泡的深色胶囊，但不带遮罩、`isUserInteractionEnabled = false`，盖在键盘上不拦手势。起手判出方向就显示——上滑「清空」、下滑配置动作短名（出厂「撤销」）、横滑「按住左滑删除、右滑撤销删除」——松手或系统取消的 `default` 分支全部 `dismissGestureHint()`，键盘收起也收。不设定时器，跟字母键上滑角标预览一样靠触摸状态收；连做手势时前一条先收，屏幕上只留一条。
- 两种气泡共用一个上沿：`KeyboardViewController.bubbleTopBelowBrandKey`（品牌键下沿 + 10pt）同时给 `KeyboardMemoryBubble` 和 `KeyboardGestureHintBubble` 的 `pillTop`，工具栏隐藏时返回 nil、两者都退到键盘上方三分之一处，高度保持一致。
- 清空与全选改成分批推进（`BackspaceClear.batch = 16`）：每批删完回读一次长度并让出一次主线程（`RunLoop.current.run(until: Date())`），连续 `maxStalls = 3` 批都没变短就收手。判据从「读到的长度」改成「这一批有没有真的删短」，最坏情况从二十六万次调用降到几十次。
- 撤销动作沿用既有的 `restoreOwnDeletionIfPossible()` → 宿主 `undoManager`：键盘自己的批量删除记录（清空、横滑、剪切）对得上就整段写回，再退回宿主撤销栈。本次只加入口和提示，不新造撤销状态。
- 出厂默认翻转只发生在 iOS 的删除键下滑：此前方向是「无」，升级后是「撤销」。来自用户明确要求（issue #12141），用户在底行滑动设置里选「无」即可压住默认，与空格上滑译文、回车上滑换行的既有做法一致。

## Alternatives considered

- **下滑撤销只在有键盘自己的删除备份时才可用（Android 的做法）**：Android 的「快速删除」在内存里留备份、限时可撤回，iOS 没有这套备份态；iOS 的撤销走既有的引擎/宿主撤销栈，条件触发会另造一套状态，还会在「刚删但没有备份」时把下滑变成空动作。
- **提示用读屏 announcement**：复制/粘贴成功就是这么报的，但普通用户看不到 VoiceOver 播报，等于没有提示。
- **键面底部常驻短名**（字母键「显示下滑动作提示」那套）：删除键底部没有这一行，塞进去会和角标/动作提示语义混在一起，横滑那句长文案也放不下。
- **提示设 2 秒定时器**：初版设过，用户反馈偏长；短提示赖着不走，且和手势按住时长脱钩。改成靠触摸状态收，取消定时器。
- **不改默认值、只让用户去设置页绑**：issue 要的是开箱可用的下滑撤销，另外两个手机端也已经默认可撤回；只加开关不给默认等于没交付。

## Consequences

- 升级后删除键下滑从「无」变成「撤销」，老用户在这个键上向下滑会触发撤销；到「键盘 → 手势 → 底行按键滑动 → 删除键」选「无」即可恢复。这是本次明确要求的出厂默认变更。
- 提示层不拦触摸，手势照常送到按键；连续手势时有一条淡出动画，屏幕上不会叠两条。
- 整段撤销仍受 `documentContextBeforeInput` 完整性和输入框 id 限制，上下文被截断、换了输入框或用户又编辑过时放弃恢复；这是既有撤销路径的边界，本次没有改变。
- 提示只在手势按住期间可见、松手即收：快速下滑撤销的人可能只看到一闪，这是与角标预览一致的取舍。
- 清空遇到宿主真的删不动的段落（例如自绘输入框里的附件）会提前停下，只清掉能清的那部分，不再把键盘卡死；全选失败时同样退回缓存方案，行为与改前一致。

## Testing

- `LetterCornerHintTests` 补 `⌫.down` 出厂默认「撤销」、显式「无」压住默认与 `clear` 后回默认、手势代理放行竖直向下与取消不执行。
- `BackspaceSwipeDeletionTests` 补三条提示文案与 `LetterSwipeAction.undo.shortTitle()` 一致；清空改为分批后补「删不动时在 `maxStalls` 批内退出，不跑满轮数」与「100 字分成 7 批、每批让出一次」两条。
- 本地契约脚本 `test-ios-project-config.py`(2)、`test-ios-key-layout-settings.py`(34)、设置页三脚本(8/1/3)，`git diff --check` 与括号粗检全绿。
- 本机 Windows 无 Xcode：Swift 编译与 XCTest 未跑，需 CI 的 iOS Simulator job；真机手感（提示位置不挡键、下滑松手执行时机）由报告者复验。

## Related notes

- [iOS 底行按键上下滑与上屏候选译文](2026-11-27-ios-bottom-key-swipe-actions.md)：承接 `BottomKeySwipeKey` / `BottomKeySwipePreference`；该篇原写「⌫ 不在表里」，本次把删除键加进表里。
- [iOS 滑动动作补上换行、本地输入与整段撤销](2026-12-01-ios-swipe-actions-newline-local-input.md)：撤销动作与整段恢复路径来自这一篇，本次只加删除键下滑入口。
