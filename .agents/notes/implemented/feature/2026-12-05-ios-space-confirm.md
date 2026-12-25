# Agent Note: iOS 增加「空格确认」本机开关，关闭后按空格切换候选且默认不高亮首项

Status: implemented

## Problem

在 iOS 触屏中文输入场景下，组字过程中轻点空格键固定将首选候选词直接上屏。部分用户（尤其从其他移动键盘或桌面习惯迁移而来）希望避免误触空格直接提交候选词，改用空格在候选栏中逐项切换高亮，再通过点选候选词或按回车确认上屏。同时，在关闭空格直接上屏后，候选栏首项仍以高亮底色和强调色显示会误导用户以为按空格就会直接确认或已经选中它。

## Decision

- **新增本机 App Group 偏好 `SpaceConfirmPreference`**（`platforms/ios/SharedUI/preferences/SpaceConfirmPreference.swift`，键 `keyboard.input.spaceConfirm`），默认开启（`true`），不写入共享偏好文档，也不参与跨设备云同步，避免影响既有 iOS 老用户手感或污染桌面端设置。「重置所有设置」（`DeveloperOptionsView`）一并清除该键以恢复默认开启。
- **在「设置 → 输入」页提供「空格确认」开关**（`OnboardingView.swift` 的 `InputSettingsView`），说明收进标题旁的「?」，设置搜索索引（`SettingsDesign.swift`）补充「空格确认」「Space Confirm」。
- **交互规则集中在 `SpaceConfirmPolicy`**：
  - 开关开启时，完全走既有空格上屏路径（`.commitOrSpace`）。
  - 开关关闭且存在活跃候选词时，候选栏首项不再默认高亮（`KeyboardViewController.updateCandidateButton` 与 `refreshDecorationWords` 仅在 `spaceConfirmEnabled` 为真或当前候选被空格/日语转换聚焦时画高亮样式）。
  - 首次轻点空格高亮第 1 个候选（或引擎已标记高亮的候选），继续轻点空格在当前页候选间依次后移并在末尾回卷（`nextCandidateIndex`），同时自动滚动候选条使高亮项可见，不向文档写入任何文本。
  - 空格已高亮某个候选词（包括组字候选与联想词）时：
    - 直接继续输入新的拼音/编码（26 键全拼/双拼、九键、14/18 键、笔画、注音）或标点符号时，先自动提交该空格高亮候选词，再继续处理新输入的编码或标点（`SpaceConfirmPolicy.autoCommitCandidateIndex` + `KeyboardViewController.commitSpaceSelectedCandidateIfNeeded`）；若选中的是长拼音中的前缀候选，引擎提交前缀后保留剩余拼音继续组字。
    - 按回车键直接提交该高亮候选词；未按空格高亮时回车保持既有行为（提交原始拼音或换行）。
    - 按退格键不自动上屏，清除高亮并继续退格编辑原拼音。
    - 直接点选任意候选词照常上屏并清零空格聚焦下标。
  - 英文模式、无候选时的普通空格、注音列表未展开时的一声/开表空格、以及日语转换模式（`japaneseConversionIndex`）不受影响。

## 测试隔离

`SpaceConfirmTests` 用设置页的 `InputSchemePreference.select` 同时写入共享文档和 App Group 镜像，等键盘重载后再核对方案并按键。`enableAllInputSchemes()` 在用例结束时恢复 `schemeMapping` 写过的五个字段，保留文档里其他设置的变化。

只恢复 `touch_keyboard_schemes` 会留下上次切换写入的引擎方案。例如先跑 `PreeditDisplayEntryPointsTests.testThePreviousSchemeSwipeSwitchesBackAndForth`，再跑 `testNineKeyLayoutRespectsSpaceConfirmSwitch`，前者最后切到小鹤双拼，后者只改镜像时仍画九键。键盘重读文档后，调频更新把双拼方案一并送回引擎，方案变化清掉了九键网格，按 `64` 就没有候选。等待重载只能让这次失败提前到第一段输入。

## Alternatives considered

- **把开关放进共享 `PreferencesStore` 跨平台同步**：桌面端和 Android 已有各自成熟的空格/选词交互，且未同步实现对应设置项；若写入共享文档并在 iOS 外暂不消费，会引入跨平台契约和默认值漂移风险。因此先作为 iOS 本机 App Group 偏好落地，与 `ImeModeMemoryPreference` 一致。
- **关闭后首次按空格直接跳到第 2 个候选并保留首项默认高亮**：若首项仍默认高亮，用户会预期按空格上屏首项而非跳过首项；去掉默认高亮后，首次按空格选中第 1 项、再按依次选第 2、3 项，视觉状态与按键语义一一对应，且与回车确认当前高亮项配合更自然。
- **关闭后连续按空格固定停留在第 1 项、不切换候选**：虽然防止了误上屏，但用户无法用空格浏览后续候选词，实机体验中很容易误以为按键失效；改为顺移切换后兼顾了防误触与单手选词。

## Consequences

- 默认开启，老用户升级后输入手感与视觉表现不变。
- 关闭后，用户可在 iOS 上用「空格逐项高亮 + 直接继续打新拼音/标点自动上屏（或回车/点选确认）」完成连续选词输入，且无候选时空格照常输入空格。
- 该开关仅存本机 App Group，不会同步到其他设备；若未来决定推广到其他平台，再迁入共享偏好文档。
- 验证：单元测试 `SpaceConfirmTests` 覆盖策略边界、偏好持久化、26 键全拼、小鹤双拼、九键、英文与普通空格以及日语转换；已在真机 iPhone Duo（iOS 27.2）上实测开关切换、首项无默认高亮、连续按空格切换候选与确认上屏。
