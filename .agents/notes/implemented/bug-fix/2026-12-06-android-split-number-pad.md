# Agent Note: Android 分离式键盘数字九宫格布局

Status: implemented

## Problem

Android 大屏打开「分离式键盘」后，中文 26 键进入 123 数字九宫格时，`splitKeyboardDrawn()` 会主动关闭分离，数字网格继续居中。分离状态下左侧符号栏和右侧数字区没有沿用用户设置的中缝，双手输入时数字键仍集中在屏幕中间。

此外，直接把中缝插入未调整权重的九键外框并沿用 26 键底行拆空格逻辑会导致三项几何缺陷：
1. 未分离九键外框为 3 : 14 : 3（左侧仅占 15%），插中缝后左栏退化到 11.25%、右侧横跨屏幕中线（63.75%）。
2. 底行复用 `splitSpaceRow()` 时，空格在右列会退回 `splitRow()` 把 `0` 切到左侧且中缝右偏逾 40%；空格在底行时中缝居中，同样与前三行错位并拆开 `0` 与 `1–9`。
3. `tallReturn` 路径未按 `tallSide` / `tallReturnGridWeight` 计算份额，且宽度未复用 `imeLetterRows.splitWidthDp()`。

## Decision

中文数字九宫格沿用标准 26 键的分离判定，浮动键盘及其他九键、笔画、注音和手写网格保持原布局：

- 在 `SplitKeyboardPolicy` 中统一定义数字九宫格分离几何（`NUMBER_PAD_LEFT_SHARE = 0.35f`、`numberPadSplit`、`numberPadActionRowCutIndex`、`numberPadActionRowSplit`）：
  - 前三行（及 `tallReturn` 四行外框）按 35% : 65% 分配左右键区，右侧保留 `grid : actions` 原有内部比例，中缝份额复用 `gapFraction(availableWidthDp, gapPercent, explicit)`，默认 25% 中缝下左侧占 26.25%、中缝跨过屏幕中线、右侧 1–9 与功能列完整落在右半屏内（48.75%）。
  - 底行改走 `ImeLetterRows.splitNumberPadActionRow`，中缝落在首个 `ZERO` 或 `SPACE` 槽位之前，左侧控制键（返回 / 地球 / 符及靠左的中/英）与右侧（`0`、底行空格与功能键）分别按 35% : 65% 缩放，保证前三行与底行中缝经 `KeyCellEdges` 逐像素垂直对齐，且无论空格在右列、`0` 后或 `0` 前，`0` 均完整落在右侧 `1–9` 网格下方。
  - `ImeLayoutRows.splitNumberPad` 按实际外框权重（标准 `NineKeyLayout` 或 `tallReturn` 的 `tallSide` / `tallReturnGridWeight`）与 `imeLetterRows.splitWidthDp()` 计算；底行签名同步纳入中缝百分比和显式标志。

## Alternatives considered

- 继续让数字九宫格居中。实现最小，也保留既有数字页的几何，但无法满足分离式键盘的双手数字输入需求。
- 把数字网格本身左右拆开。它会把九宫格的三列语义拆成两块，破坏数字键连续网格和触摸命中关系，因此保留完整数字网格作为右侧区域。
- 维持未分离外框的 3 : 17 比例直接插中缝。左侧退化为极窄单列（11.25%），底行容纳 2–4 个控制键时过于拥挤，右侧数字区则跨过屏幕中线影响右手拇指输入，因此改为 35% : 65% 对齐排布。

## Consequences

大屏横屏、开启竖屏分离或手机横屏分离的数字九宫格会在前三行与底行共享同一垂直中缝：左侧为常用符号栏与返回/符控制键，右侧为完整 `1–9` 网格、`0` 与功能列，用户设置的「分离中间空隙」和宽屏规则同步生效。未分离、停靠、浮动及九键/笔画/手写等非分离布局保持原样。因本次改动改变可见布局，仍需补齐真机/模拟器改前改后对比截图与 API 28/真机几何与触摸验收后再转 Ready。

## Verification

- `ANDROID_SDK_ROOT="$HOME/Library/Android/sdk" bash platforms/android/check-host.sh`（含 `SplitKeyboardPolicySmoke` 新增的 35% : 65% 比例、前三行与底行 `KeyCellEdges` 逐像素中缝对齐、`0` 留在右侧 `1–9` 下方、`RIGHT_COLUMN` / `AFTER_ZERO` / `BEFORE_ZERO` 与 `tallReturn` 回归）。
- `pnpm run verify-notes` 与 `git diff --check`。
- 尚待完成：Android API 28 及真机几何/触摸命中验收，以及上传至 `sugi.moe` 的改前/改后对比截图。
