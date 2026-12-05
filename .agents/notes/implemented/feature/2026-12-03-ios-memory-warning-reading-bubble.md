# Agent Note: iOS 内存警告时把读数气泡一起摆出来

Status: implemented

## Problem

键盘收到内存警告、把展开的候选网格收起来时，候选条上只留一行 4 秒的字：「内存紧张，已收起展开的候选」。用户由此知道「被收了」，但不知道占用到底是多少：是键盘常态就贴着上限跑，还是某次长句组字（截图里 26 个字母的编码）或刚展开的网格把占用顶上去的。这两种情况的处理办法完全不同，前者要减常驻缓存，后者要让展开网格和长组字更早回收。

进程内存的读数其实一直都有：`DiagnosticLog.MemorySample` 给出 `phys_footprint`、离上限的余量和启动以来的峰值，日志的 `memory_warning`、`memory_released` 两行都带着它。屏上也有一个气泡入口，但藏在双击品牌键里，是给开发排障用的；而且等用户看到提示再去双击，读数已经是清理之后的了，说明不了「警告那一刻有多高」。

## Decision

`didReceiveMemoryWarning` 一开始只取一次 `DiagnosticLog.MemorySample.current()`，写日志的 `memory_warning` 行和随后弹出的气泡用同一个数。这样屏上和日志上的占用不会差出几 MiB，对照日志时不必猜是哪一刻的读数。

收掉展开网格的那条分支（`closedPicker`）在原有那行提示之外，再在键盘上弹一份读数气泡：

- **只读式**：`KeyboardMemoryBubble` 新增 `interactive` 参数，false 时整棵子树 `isUserInteractionEnabled = false`，触摸直接穿到下面的按键上。警告多半发生在用户正连着打字的时候，这时抢走一次点击就是让人白敲一下。
- **4 秒**：`warningDismissDelay` 与候选条上那行提示的 4 秒对齐，两者一起出现、一起消失；交互式那份仍是 3 秒。
- **不播报**：交互式那份会 `UIAccessibility.post(.announcement)`，因为它是用户主动叫出来的；警告这份不播，用户正在输入，插一句数字会把按键反馈盖掉，而它本来就是给眼睛看的。
- **数字取警告那一刻**：传进去的是清理之前采的那一次，不是清理后的低值。用户要看的是「什么东西把占用顶到了警告线」，清理后的数字已经回落，反而看不出问题。
- **只在键盘真的在屏幕上时弹**：键盘不在窗口里（已经收起、宿主切走）时只写日志，不然气泡会挂在看不见的视图上，拖到下次出现时还在。

## Alternatives considered

- **直接复用双击品牌键那份气泡（也接触摸）**：代码最少，但会吃掉用户紧接着的那一下点击，还可能把功能菜单的收起手势接走。警告是键盘自己触发的，不该打断输入。
- **把读数写进那行提示的文字里**（「内存紧张，已收起到 41 MiB」）：候选条那一行宽度有限，正在组字时还要放读音和候选，塞不进三个数；而且那一行 4 秒就换回候选，读数一闪而过。
- **等清理完再取读数**：省一次采样，但数字已经落回去，用户会以为「才 30 MiB 就报警」，也分不清这次警告是不是长句组字造成的。
- **只弹系统 Alert**：键盘扩展里弹 alert 会抢第一响应者，输入焦点可能丢给宿主，比不提示更糟。
- **只靠诊断日志**：日志在 App Group 里，未签名的测试包和没有完全访问的键盘都读不到；这正是当初要双击气泡的原因。
- **把气泡做成交互式、但自动 4 秒关掉**：仍然会吞一次点击；「点外面关掉」对它也没意义——用户不是它叫出来的。

## Consequences

- 警告发生在哪、占了多少，用户在键盘上直接看得到：占用、余量、峰值一行三个数，配合候选条那行提示，能区分「常态贴着上限」和「某次长句或网格顶上去」。
- 打字不受影响：气泡不接触摸、不播报，按键、滑动手势照常；4 秒后自己释放，不占着键盘。
- 内存最紧的时候多建几个轻量视图（一个容器、一层遮罩、一个 pill、一个 label、一个 4 秒计时器），开销远小于它替换掉的展开网格。
- 只有「收起了展开网格」这条分支弹：组字中没收面板、或本来就没开面板的警告，仍在候选条上给那行提示、日志里留 `memory_warning`，不额外占屏幕。
- 双击品牌键那份行为完全不变：3 秒、点外面关掉、读屏播报；两份共用 `memoryBubble` 引用，后来的会先收掉前一份，屏幕上始终只有一个。
- 隐私模式不单独例外：三个数都是进程占用量，不含输入内容。

## Verification

- `KeyboardTests/settings/KeyboardMemoryTests.swift`：
  - `testTheWarningBubbleDoesNotTakeTouches`：只读式那份 `isUserInteractionEnabled` 为 false，点在气泡上命中的是下面的容器；文字仍是「占用 · 余量 · 峰值」。
  - `testAMemoryWarningShowsTheReadingWithoutTakingTouches`：窗口里的键盘打开候选网格后收到警告，网格收起、`memoryBubble` 出现且不接触摸，`hitTest` 不落在气泡子树里；同一次组字继续，再按一个字母组字照常变长。
  - `testAMemoryWarningOffscreenDoesNotShowTheBubble`：键盘不在窗口里时只收起网格，不弹气泡。
  - 既有的 `testMemoryBubbleDismissesOnTimeoutAndOutsideTap` 守住交互式那份的 3 秒超时与点外面关闭。
- 本机是 Windows，没有 Swift 工具链；上述用例与真机效果靠 fork CI 的 `iOS Simulator (fork)` 与 IPA 确认。
