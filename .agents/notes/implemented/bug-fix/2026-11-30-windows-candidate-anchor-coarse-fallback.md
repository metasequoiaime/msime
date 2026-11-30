# Agent Note: 文字被裁成空时用系统光标或编辑区矩形定位候选窗

Status: implemented

## Problem

#11787：Windows 11 + TSF，Iceweasel / Firefox 160 在 Nodeseek 评论框里输入，候选窗整段不出现；退格或双击输入框后会回来一次，单击不行。[组字范围量不到坐标时改用光标范围](2026-11-27-windows-caret-range-extent-fallback.md)（#11935）上线后，报告者用 11-28 nightly 复现，日志里：

- 14 次组字开始都是 `extent query failed hr=0x80040206 has_range=1 anchor_valid=0`，没有一行 `caret range anchor`，说明光标范围也答了 `TS_E_NOLAYOUT`；随后 `composition start anchor=0,-100000 usable=0`，Show 带着哨兵值。
- 之后每个按键的 2 到 4 次布局通知全部是 `per-key empty clipped extent, no usable anchor yet, hid rect=0,0,0,0`，共 145 次。按键测量这条路径没有任何退路，只会写哨兵值，候选窗整段不出现。

偶尔能显示的几段，都是某一次按键测量碰巧量到了真实矩形（`payload flag=8 anchor=632,494`）。

Firefox 源码（`widget/windows/TSFTextStore.cpp` 的 `GetTextExt` 与 `TSFTextStoreBase::GetScreenExtInternal`）说明了 `0,0,0,0` 是怎么来的：Firefox 把文字矩形与编辑区矩形（`eQueryEditorRect`，也就是 `GetScreenExt` 的返回值）求交，不相交就 `SetRectEmpty` 并报 `isClipped`。所以这是排好版之后的确定回答，意思是「文字不在编辑区矩形里」，等下去也不会变。隐藏 textarea 式的编辑器（真正接收输入的 textarea 很小，放在插入点上）正是这种形状。系统光标 Firefox 只在无障碍模块接管或 ATOK 需要时才建。

## Decision

候选锚点的取舍集中到 `platforms/windows/tsf/Global/CandidateAnchorPolicy.h` 里的纯函数，组字开始（`CTfTextLayoutSink::_GetTextExt`）和每次按键（`CGetTextExtentEditSession::DoEditSession`）用同一套：

- `ClassifyCandidateExtent` 把一次测量分成 `Usable`、`NoLayout`、`EmptyClipped`、`Failed`。
- `DecideCandidateExtentAction`：可用就用；这次组字已有位置时，`NoLayout` 和 `EmptyClipped` 留在原处（#11876），其他失败收起；还没有位置时，三种失败都去找退路（`TryFallback`）。
- `PickCandidateAnchorFallback`：先看光标范围（#11935）；只有这次回答是 `EmptyClipped` 时，才继续看宿主线程的系统光标（`GetGUIThreadInfo`，只认和文档视图同一个顶层窗口的光标），再看编辑区矩形（`ITfContextView::GetScreenExt`）。都没有才写 `Global::INVALID_Y`。
- 位置统一取矩形左下角，经 `GetPhysicalTextAnchor` 换成物理坐标。
- 只有光标范围会标记 `_hasValidAnchor`。系统光标和编辑区矩形是粗略位置，不标记：后面的空 extent 还会重新找退路，编辑区跟着插入点移动时候选窗能跟上，真实测量一出现就覆盖它。

按键测量的退路成功后，与一次正常测量一样写 `Global::Point` 并走 `_LayoutChangeNotification` 发 Move（`zen.exe` 的节流照旧）。按键测量本身失败、退路也没有时，和以前一样不动锚点。

新诊断：`[candidate-layout] <caret-range|system-caret|editor-bounds> anchor=X,Y after <原因> rect=…`，以及 `no fallback anchor after <原因> coarse=0|1 editor=…`。原有的 `per-key … hid`、`extent query failed`、`kept last anchor …` 几行保留。

## Alternatives considered

- **沿用同一个 ITfContext 上一段组字的锚点。** 报告者日志里上一段组字量到过 `623,493`，同一行再打字时位置大致对。但 x 会差几百像素，而且要在 `CMetasequoiaIME` 上持有 context 引用并处理焦点切换。#11876 否掉跨组字沿用的理由（位置可能来自另一个文档）在 Chromium 这类所有输入框共用一个 context 的宿主里仍然成立。所以这次不做；如果编辑区矩形在 Nodeseek 上也是空的，新诊断里的 `coarse=1 editor=0,0,0,0` 会把它指出来，到时再考虑。
- **`TS_E_NOLAYOUT` 时也用系统光标和编辑区矩形。** 组字开始就能显示，不用等第一次布局通知。但 Chromium 系宿主在组字开始时常答 `TS_E_NOLAYOUT`，下一次布局通知就会带来真实位置；先画到编辑区左下角（Chromium 的编辑区可能是整个内容区）再跳过去，就是一次肉眼可见的闪烁，也就是 #11876 注释里修过的那类问题。Nodeseek 上第一次按键的布局通知紧跟着组字开始（日志里相隔 5 到 10 ms），只在 `EmptyClipped` 时启用，代价很小。
- **退回到宿主顶层窗口（`GetWnd`）的矩形。** 对浏览器来说是整个窗口，位置离输入框太远，比不显示好不了多少。
- **把编辑区矩形放在系统光标前面。** 系统光标存在时就是插入点本身，比编辑区更准；Firefox 只在无障碍模块接管时才建它，建了就是最新的。

## Consequences

- Firefox 系宿主里文字被裁出编辑区（Nodeseek 这类隐藏 textarea 的编辑器）时，候选窗会出现在系统光标或编辑区左下角，而不是整段不显示。
- 代价：普通的大 textarea 里文字滚出可见区、而且这次组字还没量到过位置时，候选窗会落在输入框下沿，而不是隐藏。已有位置时仍按 #11876 留在原处。
- 测量一直正常的宿主不受影响：`Usable` 一支和以前一样；`TS_E_NOLAYOUT` 只多了光标范围这一条（#11935 已有），没有粗略位置。
- 每次按键量到空 extent、又还没有位置时，会多一到三次查询（光标范围、`GetGUIThreadInfo`、`GetScreenExt`），只发生在这条失败路径上。
- 组字开始仍会先发一次带哨兵值的 Show（`TS_E_NOLAYOUT` 不用粗略位置），候选窗在第一次布局通知时出现。

## Testing

- `platforms/windows/tsf/tests/input/candidate_anchor_policy.cpp`（CTest `msime-tsf-candidate-anchor-policy`）覆盖分类、保留与找退路、退路先后、`TS_E_NOLAYOUT` 不用粗略位置、只有光标范围标记锚点。这个头文件不依赖 Windows 头，本机用 clang++ 和 `x86_64-w64-mingw32-g++` 都编过并运行通过（mingw 只编译）。
- 改动的两个 TSF 翻译单元在本机用 MinGW `-fsyntax-only -Wall -Wextra` 编过，没有新增警告；MSVC 编译与 Windows 上的测试由 PR 的 Windows CI 负责。
- 行为没有在真机上验证（没有 Windows 桌面）。报告者复验时看 `[candidate-layout]`：出现 `editor-bounds anchor=…` 或 `system-caret anchor=…` 表示走了新退路；出现 `no fallback anchor … coarse=1 editor=0,0,0,0` 表示 Firefox 的编辑区矩形也不在窗口内，需要换别的位置来源。

## Related notes audit

- [组字范围量不到坐标时改用光标范围](2026-11-27-windows-caret-range-extent-fallback.md)：部分取代。光标范围仍是第一条退路，现在也用在按键测量上；那篇写的「两条都失败才收起」变成「光标范围之后还有系统光标和编辑区矩形」，已在那篇加了指向本篇的链接。
- [Windows 候选锚点不再因空 extent 收起候选](2026-11-25-windows-candidate-empty-extent-anchor.md)：已有位置时保留锚点的规则不变；那篇 Consequences 里「组字开始量不到坐标时仍按原规则收起」现在只对没有任何退路的情况成立，已加链接。
- [Windows 按键投递沿用同一租约里报过的候选窗位置](2026-10-13-windows-candidate-position-across-keys.md)：`INVALID_Y` 的语义和「有了有效 Show/Move 才回来」的时序没变，本篇只是让 Move 更早带上有效位置。
- 检索了 proposed、implemented、rejected 下的 `GetTextExt`、`GetScreenExt`、`GetGUIThreadInfo`、`INVALID_Y`，没有其他相关笔记。
