# Agent Note: iOS 空格弧滑两层五格扇形菜单

Status: implemented

## Problem

iOS 键盘的空格键目前只有点按上屏/空格、左右横滑移光标、长按语音，以及一条纵向单动作滑动（`BottomKeySwipePreference`，出厂上滑为「上屏候选译文」）。单手高频操作（剪贴板、复制粘贴、全选、表情、切换中英文、功能面板等）仍需点按工具栏或切层；用户希望按住空格向上弧滑即可一次性展开多格扇形快捷菜单，松手即执行，同时不影响空格现有的横滑光标、下滑动作与长按语音，也不破坏未开启用户的既有空格上滑手感。

## Decision

- **手势与几何**：在 `KeyboardViewController+SpaceArcFan.swift` 为空格键安装独立的 `spaceArcFanPan`（`UIPanGestureRecognizer`），几何、命中与绘制放在 `SpaceArcFanMenu.swift`，`KeyboardViewController.swift` 只保留极简接线与 `viewWillDisappear` / `viewWillTransition` 生命周期收口。
  - 上滑分量占优（`velocity.y < -120 && abs(velocity.y) > abs(velocity.x) * 0.35`）、菜单开关开启且键盘尺寸满足 `h > 2 * ringWidth && w >= h` 时才接管，避免横滑移光标、下滑和窄幅键盘误触。
  - 判向等待起手位移达到键盘高度的 20% 后，按「按下起点 → 当前点」的弦横向偏离比连续 3 帧同号再确定左右盘，方向确定前不显示菜单、不命中格子。
  - 两层同心扇环（每圈 60pt、每圈 5 格，左右镜像），竖屏圆心贴底角，横屏（`w >= 2 * h`）圆心随起点偏移并 clamp 在键盘内；底行 16% 高度线只收口命中（滑到底排松手不触发），绘制不裁断内弧。
  - 15% 黑色遮罩放在独立的透明 `dimView` 上交给 layer 合成，不直接在 `draw` 中铺半透明黑；`SpaceArcFanMenuView.configure` 每次弹出都调用 `setNeedsDisplay()`，确保十格动作或皮肤/明暗变更后立即反映。
- **动作同源与深链接**：复用 `LetterSwipeAction` 与 `performSwipeAction`，新增 5 个工具栏快捷动作（`functionPanel`、`appSettings`、`skin`、`schemePicker`、`dismissKeyboard`）；`appSettings` 经 `<scheme>://home`（`KeyboardAppLauncher.homeURL`）在 `MetasequoiaImeApp.onOpenURL` 落回首页设置根页。扇形可选清单取 `LetterSwipeAction.allCases` 去掉依赖单键角标或逐格文本的 `symbol` / `text`。
- **出厂默认与本机偏好**：新增 `SpaceArcFanPreference`（App Group 键 `keyboard.spaceArcFan.enabled` / `.actions` / `.backgroundAlpha`，不随账号同步），并纳入 `DeveloperOptionsView.resetLocalPreferences()`。**`defaultEnabled` 保持 `false`（出厂关闭）**，开启后空格上滑让给扇形菜单，关闭时空格上滑按 `BottomKeySwipePreference` 的既有设置执行；动作表整份校验（长度 + 白名单），非法值整体回退出厂十格。
- **设置页规范**：「键盘设置 → 手势」在「长按空格语音输入」下方提供开关与「扇形菜单」入口；`SpaceArcFanSettingsView` 的使用说明放进「外观」组标题旁的「?」（`DesignGroup(title: "外观", info: ...)`），不作为常驻 `footer` 展示。

## Alternatives considered

- **出厂默认开启（`defaultEnabled = true`）**：优点是新功能开箱即可体验、发现成本低。但空格上滑的出厂行为刚在「底行按键滑动」里定为上屏候选译文，且部分用户已在「底行按键滑动」里自配了空格上滑动作；未经单独授权就把新开关默认打开会静默覆盖所有老用户的既有手感，并使既有回归测试 `testSpaceKeyCarriesTheTranslationSwipe` 的出厂前置条件失效。因此保持 `defaultEnabled = false`，由用户按需开启。
- **用轨迹曲率而非弦偏离比判左右**：曲率理论上更贴合画弧直觉，但在 20% 键盘高度（约 58pt）处前后两段弦的转角仅约 2°，噪声下难以分辨，而同一位置弦的横向偏离比已达约 0.24，因此采用弦偏离比加连续 3 帧防抖。
- **为扇形菜单另建独立动作枚举与执行分支**：能完全隔离改动，但会与字母/底行滑动动作产生第二份维护清单与行为分叉；复用 `LetterSwipeAction` 与 `performSwipeAction` 可让两处动作定义与落地路径保持唯一来源。
- **允许扇形格子选择 `symbol` / `text`**：列表与字母键一致，但扇形不依附单个字符键（无角标符号），也不提供逐格自由文本输入框，保留它们会产生无效或半成品配置，因此过滤掉。

## Consequences

- **收益**：老用户升级后空格上滑行为完全不变；需要多格快捷手势的用户在「键盘设置 → 手势」打开开关即可单手弧滑触发十项常用动作，并可逐格自定义动作与背景不透明度。
- **代价**：首次使用需手动在设置里打开开关；开启扇形菜单后，空格在「底行按键滑动」里的上滑配置被扇形菜单接管（下滑仍照常生效），关闭开关即恢复。

## Testing

- `platforms/ios/KeyboardTests/input/LetterCornerHintTests.swift`：保留按出厂默认验证空格上滑译文的 `testSpaceKeyCarriesTheTranslationSwipe`，新增显式开启扇形菜单的 `testSpaceKeyHandsUpSwipeToArcFanWhenEnabled`，并在 `testLetterSwipeShortTitleAbbreviatesForBadges` 补齐 5 个新 `LetterSwipeAction` 名称断言。
- `scripts/test-ios-space-arc-fan.py`：本地契约检查（几何、命中、判向、动作同源、默认关闭、设置页 `?` 说明、重置清理与生命周期收口）。
- Swift 编译与 XCTest 由 iOS CI（`iOS Simulator`）执行验证。

## Related notes

- [iOS 底行按键上滑、下滑与「上屏候选译文」](2026-11-27-ios-bottom-key-swipe-actions.md)
- [设置项说明收进标题旁的「?」，全平台设计语言](2026-11-01-settings-descriptions-behind-info-tip.md)
