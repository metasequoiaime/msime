# Agent Note: Android 候选栏高度可以单独调高

Status: implemented

## Problem

Android 的候选字那一行太窄，不好点中。「候选栏大小」把字号、候选栏和工具栏一起放大，没有只加高这一行的设置。

## Decision

本机设置 `platform.android.candidate_bar_height_percent`：100–200，步长 5，缺省 100，缺失或无效按 100。设置页在「键盘 → 工具栏」的「候选栏大小」下面给「候选栏高度」滑块。不随账号同步，随本机备份一起备份和恢复。

英文键盘没有读音行，顶栏借进入它的那副中文键盘的读音行高度；借来的这一截不参与加高，两副键盘在每一档都等高。

加高时行内的展开键和关闭联想键与行同高，图标和分隔线大小不变。

加高量按屏幕上实际画出的候选行计算：先按「候选栏大小」、字形高度和顶栏最低高度 42 dp 算出候选行，再乘这个百分比（`PanelGeometry.LineRaise`）。26 键无释义时 100% 画出来是 42 dp，200% 是 84 dp。读音行、按键、字号不变。

跟随候选栏的工具栏那一行一起变高，按钮和图标按未加高的行高缩放，所以图标大小不变；单独设定过「工具栏尺寸」时仍是较矮一侧在上方留白。

加高量不超过窗口可用高度的 17%，与键盘高度调整用同一个比例（`KeyboardHeightPolicy.WINDOW_HEIGHT_ADJUSTMENT_PERCENT`）。360 dp 高的横屏窗口最多加 61 dp。

已知限制：上限只限制加高量，不保证整副键盘放得下。360 dp 高的横屏上只把候选栏高度拉到 200%，键盘仍可能超出约 8 dp；「候选栏大小」也拉到 200% 时超出更多（约 69 dp）。这两个数按四行键加默认行距、状态栏和导航区各 24 dp 推算，没有实机测过。

候选词按钮仍只有一行字高并纵向居中，整行可点由 `CandidateTouchRow` 把上下空白的触摸平移给按钮。加高时英文建议和邮箱后缀按钮同样处理；缺省高度下它们的触摸范围不变。

## Alternatives considered

把百分比乘在设计行高 32 dp 上，再取顶栏最低高度：26 键在 130% 以内看不出任何变化。

把候选按钮撑满整行：首选底色、按下和悬停的底都画在按钮边界上，会跟着变成高条，外观变化超出这次要做的范围。

不设上限：横屏手机上超出窗口的量更大。

## Verification

`CandidateBarHeightSmoke` 覆盖加高后的行高、图标行高、空闲与组字等高、中英键盘等高、行内按钮高度、预览加高量和窗口上限；`AndroidLocalSettingsSmoke` 覆盖取值和备份。视图接线的设备断言写在 `ToolbarEdgesDeviceSmoke` 和 `CandidateTouchRowDeviceChecks`（由 `StaleCandidateDeviceSmoke` 调用），在 API 35 与 28 的模拟器上通过；把加高量改成恒 0、或不扩大触摸区，分别会让其中一条失败。设置页滑块和工具栏预览在模拟器上看过，没有设备断言；键盘缩略图没有设备验证。

既有的设备检查 `CompactCandidateHeightDeviceChecks` 跟着改过：展开键和关闭联想键的定高从量字高的 `CandidateStripSizing` 移到了写视图的 `ImePanelLayout.applyTopBand`，只调量高方法不再改这两个按钮。检查因此按正在测的释义行数走一次 `applyTopBand`，再与原来一样比较按钮高度和量出的行高，结束时经 `updateCandidateViewportHeight` 恢复视图。

## Consequences

缺省值下键盘布局与改动前相同。调高后键盘整体变高，应用可见区域相应变小。缺省高度下展开键和关闭联想键仍按行高定高，不超过 40 dp。
