# Agent Note: Android 顶栏最低高度与英文键盘的顶栏

Status: implemented

## Problem

#12124。Android 触屏键盘的顶栏（读音行、候选行和工具栏那一行）有三处不一致：

- 英文键盘打字时，读音行（「英文输入」和「清除」）在每个词的第一个字母出现，面板升高约 21 dp，上屏后落回。
- 14/18 键的读音行常驻（拼音条长在这一行），英文键盘不留，14/18 键切到英文时面板矮约 21 dp。
- 26 键、九键的顶栏只有 32 dp 的无释义候选行（[无释义候选行与小工具栏](2026-11-14-android-compact-candidate-toolbar.md)），44 dp 的工具栏按钮比这一行还高，28 dp 的图标显得过大。iOS 的顶栏不低于 42 pt × 候选栏大小（`KeyboardViewController.topRowMinimumHeight`）。

## Decision

- **英文键盘不留读音行**（`SpellingEditorPolicy.reserveEnglishHeader`）。英文单词直接写在输入框里，与中文 26 键「拼音显示位置 = 输入框」一样，读音行只留给常驻的模式标签（准备中、仅直接输入）。读音行里的「清除」（#9174）随之去掉：读音行的「×」只在本地模式出现，`exitLocalMode` 只送 Cancel。删错词用退格及其左滑、上滑。`render` 里「整行空闲」仍看光标前的英文当前词（`typedEnglishWord`），开始打字照常收起「最近复制」和自动填充（#10479）。
- **顶栏最低 42 dp × 候选栏大小**（`PanelGeometry.BAND_MINIMUM_DP`）。读音行加候选行不到最低高度时，候选行补足；工具栏那一行跟随候选行，空闲和组字同高。读音行常驻的 14/18 键已经高过它，不变。「候选栏大小」为 100% 时的设计行同样补足，按钮和图标按补足后的行缩放，所以 100% 时图标不缩小，调小候选栏大小时一起缩小。
- **英文键盘取进入它的那副中文键盘的顶栏**。进入它的键盘（`touchLayoutHint`，中文键面只在中文时记下）从空闲起留读音行（14/18 键，或拼音显示在键盘上）时，英文键盘的候选行再加上读音行的高度，中/英切换时面板不动。日、韩、越等其他语言键盘不变。
- **工具栏 Material 图标从 28 dp 缩到 24 dp**（`KeyboardShortcutButton.MATERIAL_ICON_DP`），与品牌标志、收起 chevron 同大；按钮点击区、选中底块和「工具栏尺寸」的缩放不变。

## 接口

下限是 `PanelGeometry.topBand(TopBandInputs, BandFloor)` 的第二个参数，不加进 `TopBandInputs`：`TopBandInputs` 只放调用方量出来的东西，下限是这之上的规则。键盘用 `BandFloor.of(候选栏大小, 密度, 进入英文时的读音行)`。`topBand(TopBandInputs)` 等于不设下限（`BandFloor.NONE`），给不需要下限的调用方；要和键盘同高的调用方（设置页的键盘预览）must 传同一个 `BandFloor.of`。

## Alternatives considered

- **调高「工具栏尺寸」的默认值，不加最低高度。** 已有设置，不用新规则。不用：默认值改动要迁移「跟随候选栏」这个缺省编码；多出来的高度在空闲时变成候选行上方的空白；只管 Android，与 iOS 的下限不同；14/18 键与英文之间的落差也只消一半。
- **44 dp 的最低高度（按钮高）。** 按钮正好不伸出这一行。不用：与 iOS 的 42 pt 不同，100% 时多高 2 dp；按钮比行略高在读音行显示时本来就有（`ToolbarSizePolicy.followedButtonHeight`），不是要消掉的问题。
- **不随「候选栏大小」缩放的固定下限。** 规则更简单。不用：调小候选栏大小就调不矮顶栏了，那正是想要更矮顶栏的用户的退路。
- **英文键盘保留「清除」，挪到候选行右端或工具栏里**（只在有当前词时出现）。保住 #9174 要的入口，也不加高。不用：其他输入法都没有这样的按钮，拉丁键盘删词靠退格手势；顶栏里多一个时有时无的按钮；中文的组字已有退格长按、上滑可整段放弃。
- **英文只在有当前词时留读音行**（即改前的做法）。保住「清除」。不用：正是每个词都跳一次高的原因。
- **下限放进 `TopBandInputs`**。只有一种 `topBand` 签名。不用：设置页的键盘预览也要调 `topBand`，记录加字段会让两个改动谁后合都编不过；下限是规则，不是测量值。

## Consequences

- 收益：英文打字时面板不再跳高；中/英切换时面板高度不变；26 键、九键的顶栏和按钮、图标的比例与 iOS 一致；按钮不再高过这一行太多。
- 代价：默认设置下 26 键、九键的面板高约 10 dp，部分取代 [无释义候选行与小工具栏](2026-11-14-android-compact-candidate-toolbar.md) 在 100% 时的紧凑行（#11424、#11006 都要过更小的顶栏）；想要更矮可以调小「候选栏大小」，下限随它缩放。英文键盘不再有「清除」，部分取代 [英文当前词的一键清除](2026-10-22-android-english-word-clear.md)；英文的 Shift、Caps Lock 状态不再写在读音行里，只看键帽。
- 验证：`PanelGeometrySmoke.bandMinimum` 钉住 26 键补到 42、14/18 键不变、释义行已够高时不补、80% 时下限缩到 34 而设计行仍是 42、单独工具栏尺寸下的补齐空白、英文从 14/18 键和 26 键进入、英文显示模式标签时不重复计读音行，以及像素换算；`SpellingEditorPolicySmoke` 钉住英文读音行只给模式标签。`NineKeyEnglishDeviceSmoke`、`EnglishCorrectionDeviceSmoke` 改为英文打字时没有「清除」、无补全的词点原文后仍换回工具栏，前者收尾切回中文九键。模拟器 API 35、28 上 `NineKeyEnglishDeviceSmoke`、`EnglishCorrectionDeviceSmoke`、`KeyboardHeightDeviceSmoke`、`BottomPaddingHeightDeviceSmoke`、`CandidateGlossDeviceSmoke`、`FourteenKeyDeviceSmoke`、紧凑候选行（`CandidateCanvasDeviceSmoke -e compact after`）和拼写编辑开关通过；`ToolbarEdgesDeviceSmoke` 在 API 28 通过，在 API 35 上长空格逗号下滑一项改前改后同样失败，与本改动无关。模拟器 API 28（1080×2400，默认设置）改前改后量面板高度（dp，屏幕底边以上）：26 键 316.2 → 326.1、九键 315.8 → 325.7、14 键 337.5 不变；英文从 14 键进入 空闲 316.2／打字 337.9 → 都是 337.9，从 26 键进入 316.2／337.9 → 都是 326.1。

## 历史笔记审计

- [无释义候选行与小工具栏](2026-11-14-android-compact-candidate-toolbar.md)：部分取代。32 dp 的无释义候选行仍是候选行的设计高度，顶栏另有下限；那篇已加链接。
- [英文当前词的一键清除](2026-10-22-android-english-word-clear.md)：部分取代。「清除」入口去掉；`candidateIdle` 与 `idle` 的两层空闲和当前词的识别规则仍有效。那篇已加链接。
- [面板几何](../architecture/2026-11-24-android-panel-geometry.md)：部分重叠，顶栏算法多了下限一项；那篇已加链接。
- [三端候选缩放](2026-10-29-touch-candidate-bar-size.md)、[独立工具栏尺寸](2026-10-26-android-toolbar-size.md)：部分重叠，下限随候选缩放，「工具栏尺寸」的语义不变。
- [读音字号](../bug-fix/2026-10-09-android-reading-font-size.md)：无关，读音行的量法不变。
