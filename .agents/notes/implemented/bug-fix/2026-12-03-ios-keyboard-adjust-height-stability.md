# Agent Note: iOS 键盘调整窗口分段撑高，键区在窗口内跟手升降

Status: implemented

## Problem

「键盘调整」遮罩里按住上沿柄上下拖动调整高度时，键盘上下来回跳动、不是线性跟手。根因是 iOS 的「高度调整」直接改键盘窗口高度：`changeKeyboardAdjust` 在拖动每一帧都调 `updatePreferredKeyboardHeight()`，把 `keyboardHeight` 约束和 `UIInputView` 的 `preferredHeight` 一起改掉（后者经 `invalidateIntrinsicContentSize` 通知系统），键盘窗口高度实时伸缩，宿主应用按新的键盘 insets 反复重排布局，表现为整块键盘上下跳。这与 Android 端 #10025「『键盘调整』期间输入法窗口不跟着改高」是同源问题，Android 已修。

第一版修法是拖动期间冻结窗口高度，只让遮罩的柄和括号跟手。这样不跳了，但用户看不到键区在动：往上拖时屏幕上除了一个小数字，键盘纹丝不动。真机验收时被指「看不到移动了多少距离」。

## Decision

把键区高度和窗口高度拆成两件事，窗口分段撑高。

- **键区独立定高**：给 `keyboardRoot` 加一条 `keyAreaHeightConstraint`（999），并把顶边那条 padding 约束降到 998。键区因此贴着窗口底部、高度只跟预览值走，窗口自己多高都撑不坏它。
- **窗口分段撑高**：`adjustWindowBase` 记下打开时的窗口高度，`adjustWindowPad` 是额外撑出来的量。打开时先垫出 `adjustWindowLead`（24 pt）余量，拖动时键区就在这段余量里升降；余量用尽（`adjustWindowRoom <= 0`）才往上撑一截，撑到「键区 + 24 pt」，直到 `KeyboardHeightPercent.adjustmentRange` 的上限（+80）。一次调整最多撑两三次，每次宿主重排一次。
  - 判据必须是「余量用尽」，不能是「装不下键区 + 余量」：后者每往上拖一点就重新要求留满 24 pt，窗口变成逐帧长高，跟逐帧改高度没区别。CI 上 `testKeyboardAdjustCoversTheKeyboardAndSavesOnConfirm` 正是这么红的（273 变 283）。
- **拖动只改键区**：`changeKeyboardAdjust` 改完值后调 `growAdjustWindowIfNeeded()`（可能撑窗口）再调 `updatePreferredKeyboardHeight()`（应用键区和窗口），键区真的跟着手指长高，窗口大多数帧不动。
- **退出收回**：`closeKeyboardAdjust` 把 `adjustWindowPad` 归零，窗口收回实际高度，与抬高、宽度一起落定。
- **遮罩铺满视图**：`dim.frame = bounds`（原来是 `dim.frame = keyboardFrame`）。撑出来的那段不属于键盘外框，但也会露出键盘底板，所以一并盖住。
- **预览外框就是真实位置**：`adjustPreviewFrame` 不再用打开时的基线推示意位置，直接算「贴底、高度 = 预览高度、底边上移预览抬高」的那个矩形。抬高取 `keyboardFrame.bottomLift`（已按能力过滤）而不是会话里存的值：iPhone 横屏不抬起，用存下的 40 pt 会把外框推出视图顶端。
- **底部抬高也实时生效**：`applyKeyboardPlacement(appliesLift: false)` 改回默认的 `true`，键区跟着抬起、下方露出遮罩，否则外框和键盘会脱开。
- **预览值以会话为准**：新增 `previewHeightAdjustment`，调整期间取 `adjustSession.state.heightAdjustment`，不吃 `sharedKeyboardHeightAdjustment`。`viewWillAppear` 之后才到的共享文档重读会把后者换掉，用它算会把正在预览的键区顶掉。
- **上沿把手基准换成键区上沿**：`toolbarIconInset` 原来相对 `keyboardFrameGuide.layoutFrame.minY`（= 视图顶），窗口撑高后这个值会大出一整段、把手画到遮罩外，改成相对键区上沿。

## Alternatives considered

- **拖动期间冻结窗口（第一版）**：不抖，但键区不动，用户只能读一个小数字，真机验收不通过。
- **打开时一次性撑到高度上限（+80）**：拖动全程窗口不动，最省次数。代价是进入调整的瞬间 App 内容被顶上去 80 pt，而多数用户根本不会调到上限，这一跳白挨。
- **逐帧改窗口高度**：宿主每帧重排，就是本篇要修的那个抖动（#10025）。
- **照搬 Android「铺满透明全高窗口」**：Android 的输入法窗口铺满屏幕且透明，宿主避让边界固定在键盘此刻的上沿，键区在窗口里自由伸缩，所以能做到零重排又全程跟手。iOS 的 `UIInputView` 高度就是宿主 insets 的来源，没有「窗口铺满但避让边界不动」这种分离，也做不到透明穿透（键盘窗口上方那块属于键盘，会吃掉触摸）。只能用分段撑高近似。
- **用 `transform` 缩放键区**：窗口不动也能视觉伸缩，但键帽文字会被纵向拉伸变形。

## Consequences

- **收益**：拖动时键区真的跟着手指长高、变矮、抬离底边，与 Android 和用户预期一致；窗口高度在一次调整里只变两三次，宿主不会逐帧重排。
- **代价**：每撑高一截，宿主重排一次，App 内容会往上跳 24 pt（不响应 `keyboardWillChangeFrame` 动画的宿主里是硬跳）。这是 iOS 上省不掉的，Android 靠全屏透明窗口避开了。调整结束后窗口收回，再来一次。
- **代价**：遮罩从「只盖键盘外框」改成「盖满整个视图」，收窄键盘时两侧也会变暗。调整界面本来就是遮罩语义，蓝框和把手仍然标出外框边界。

## Verification

- `KeyboardTests/settings/MorePanelFoldTests.swift`：
  - `testKeyboardAdjustCoversTheKeyboardAndSavesOnConfirm` 断言打开调整后窗口先撑出一段（`afterOpen > start`）、键区贴窗口底部且上沿在视图内；拖动 5% 后窗口不变（还在余量里）、`keyboardFrame.height == start + preview`（键区真的长高）、确认后窗口回到 `start + preview`。
  - `testBottomHandleLiftsTheKeyboardWithTheTopEdgeFixedAndSavesWhenTheKeyboardGoesAway` 断言拖动期间键区跟着抬高（`keyArea.maxY == height - 4 - padding.bottom`）、外框 `maxY == height - 4`，收起键盘后仍保存抬高。
  - 其余键盘调整用例（单手、收窄、按钮避让、柄按下即开始、晚到文档不覆盖、换输入框保存、确认写文档失败回退）不受影响。
  - `testPhoneLandscapeOnlyAdjustsTheHeight` 改成按「整宽、贴窗口底部」断言，不再拿外框跟整个视图比：调整期间窗口本来就比键区高一截（那段余量），横屏里键区也不填满它。
- 本机是 Windows、无 Xcode，iOS 编译与模拟器单测由 fork CI（`iOS Simulator (fork)` job）跑；纯逻辑的 `KeyboardAdjustLayoutTests` 不改、仍覆盖各边换算。

## Related notes

- [Android 键盘调整期间窗口高度固定（#10025）](../feature/2026-11-01-android-keyboard-adjust-overlay.md) 及 `KeyboardHeightDeviceSmoke` 里「调整期间输入法窗口不跟着改高」的说明是同源先例，也是「铺满透明全高窗口」做法的出处。
- [iOS 键盘调整遮罩取代内联高度条](../feature/2026-11-01-ios-keyboard-adjust-overlay.md)：功能实现，本篇取代其中「拖动坐标」和「键盘外框」里「窗口底边不动」相关的实时改高度部分。
- [iOS 隐藏工具栏时保持键盘高度稳定](2026-10-17-ios-keyboard-height-stability.md)：同类型问题（改 `keyboardHeight` 约束触发 UIKit 重排、表现为键盘抖动），解法同样是避免在键盘显示期间反复改高度。
