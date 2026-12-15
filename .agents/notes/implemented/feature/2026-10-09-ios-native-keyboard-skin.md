# Agent Note: iOS 新增「原生」键盘皮肤，只画系统键盘的样子

Status: implemented

## Problem

#6116 的用户觉得 iOS 键盘的皮肤都不像 iOS 自带键盘，希望有一套极简、接近原生、能配 iOS 26 Liquid Glass 的皮肤。当时没有任何一个选项能画出这个样子：

- 「跟随系统」`system` 在触屏端按应用主题当前季节取色（见 [触屏键盘默认跟随系统](2026-10-08-touch-keyboard-default-follows-app-theme.md)），秋天是米色加赭红。应用主题总能解析出来（默认 `siji`），所以 `NativeKeyboardTokens` 和透明背景只在应用主题解析失败时才用得上，实际走不到。
- 其余内置主题都是品牌配色；自定义设计带渐变和圆角。
- 按键圆角固定 5pt，带 1pt 底边阴影，是 iOS 26 之前的样子。

## Decision

新增独立的全局主题 `native`，标题「原生」，排在「跟随系统」之后。「跟随系统」= 季节色的决定不变，新装默认值仍是 `system`。

- **契约**：`GlobalTheme::Native` 进 `ALL`（8 项）。它和 `system` 一样不带调色板，`resolve` 返回 `source: system`、两个调色板都是 `null`，但 `id` 原样是 `native`，宿主据此区分。`is_base()` 对它为假：自定义主题的底和皮肤包清单的 `base` 要在每个宿主上都画得出来，所以不能写 `native`。`CustomTheme::validate` 因此改成拒绝所有非底主题；从 `native` 开始自定义（Rust 的键盘试用、`packages/ui` 的 `customThemeBase`、iOS 的 `GlobalThemePreference.customizing`）时，底退回 `system`。
- **只在 iOS 提供**：`GlobalTheme::platforms()` 对 `native` 返回 `[ios]`，目录项多了 `platforms` 字段。`theme::catalog()` 仍列全部主题（`packages/ui` 的 `theme-catalog.json` 是它的副本）；`theme::catalog_for(platform)` 只列该平台提供的。C 接口 `msime_client_theme_catalog` 不带参数，按库编译到的目标平台调用 `catalog_for`，所以 Android、鸿蒙、macOS 的原生选择器不用改就看不到它。共享设置页用 `offeredThemeCatalog(host.platform)` 过滤轮播和鸿蒙网格；不知道宿主时不列它。iOS 轮播里「原生」卡有自己的说明（与 iOS 设置页同一句）和自己的键盘预览（系统键盘的底板、扁平同色按键、柔和水杉绿、圆角 6），不和「跟随系统」卡画成一样。
- **其他宿主收到 `native` 时**，各条入口的实际行为不一样，分开写：
  - 本地偏好文档：照常接受（serde 认识它），`resolve` 给出与 `system` 相同的空调色板。共享设置页的 `settingsThemePreferences` 把宿主不提供的主题读成 `system`，选择器标「跟随系统」为选中。Android、鸿蒙的原生选择器没有这层换算：Android `SkinsPage` 用 id 相等标选中，目录里没有 `native`，就没有一张卡被选中，`KeyboardSkin` 按「命名皮肤」画工具栏激活色。所以不能让 `native` 进到这两个宿主的本地偏好里，下面两条同步入口都把它挡在外面。
  - Android 云同步（`settings_sync`）：`platform.android.global_theme` 先按 `GlobalTheme::is_offered_on(Android)` 过滤，`native` 和不认识的 id 一样只跳过这一个键、记进 `skipped`，本机主题不变；`custom_theme_base` 本来就按 `is_base()` 过滤，`native` 同样被跳过。加 `Native` 之前 `from_id("native")` 是 `None`，过滤后的行为与那时一致。
  - 鸿蒙云同步（`AccountPreferencePlan.ts`，#8201 以后是 client-services 的 `account::harmony_settings`）：`GLOBAL_THEMES` 不含 `native`，收到它会以 `account_invalid` 拒收整份文档，这是鸿蒙对所有不认识主题 id 的既有处理，本次没有改 ArkTS。
  - 这些情况正常使用时都碰不到：同步键按平台分开，`platform.ios.global_theme` 只有 iOS 读写，iOS 也不写 Android、鸿蒙的键。只有别的客户端写错，或有人直接改云端文档时才会出现。
- **iOS 渲染**（`KeyboardTheme`、`SystemKeyboardTokens`）：`native` 不填季节配色，`drawsNativeBackground` 为真，背景几乎透明（根视图、面板、格子和候选栏等收触摸的视图各自只铺一层 1% 的键盘底色，让触摸有落点，见 [原生皮肤触摸填充](../bug-fix/2026-10-29-ios-native-skin-touch-fill.md)），露出系统在扩展窗口外面画的键盘底板（扩展里的 `UIInputView` 不画它，键盘根视图因此改成了普通视图，见 [键盘根视图改用普通 UIView](../bug-fix/2026-11-05-ios-keyboard-plain-root-view.md)）——iOS 26 起这块底板就是系统的 Liquid Glass，更早的系统是系统模糊材质。按键：
  - iOS 26 起照系统键盘画：字母键和功能键同色（浅色 `#FFFFFF`、深色 `#464646`），没有底边阴影，iPhone 圆角 6pt。这些值是在 iOS 27 模拟器上对系统键盘截图量出来的；同一张图上浅色底板 `#E2E3E8`、深色 `#222223`，只给没有系统底板的预览用。iPad 没有量，圆角按经典取值的比例取 8pt。
  - iOS 17–25 沿用 `NativeKeyboardTokens` 的经典 UIKit 取值，底边阴影换成中性黑色（透明度不变），不用品牌绿。
  - 回车、选中候选和激活状态使用低饱和水杉绿：浅色 `#32664B`，深色 `#8AC4A2`。回车浅色用白字，深色用黑字，保留操作键辨识度。
  - 工具栏的水杉标志也不跟季节。其他皮肤的标志取应用主题的季节色，原生皮肤的圆底是 mix(水杉绿 14% / 22%, `#FFFFFF` / `#1C1C1E`)，标志是 mix(水杉绿 82% / 38%, 黑)。深色模式的混合比例更低，使白色折线描边对比度仍达到 4.5:1。
  - 符号面板整块盖住键盘（连工具栏一起），以前一律铺皮肤的不透明背景。对原生皮肤来说，这块底是在模拟器上对着单一背景量出来的颜色，和周围的 Liquid Glass 底板会有色差。现在凡是把背景交给系统底板的皮肤（原生皮肤、经典兜底），面板和选中分类都改成透明，打开面板时把下面的键盘根视图藏起来（alpha 0），关面板时再放出来，这样透出来的是同一块系统底板。其他在键盘里打开的面板（更多、方案、表情、剪贴板、皮肤、候选网格）都走 `installPanel` 或 `showsHeader: false`，本来就是透明的，键也已经藏好。九键长按的选项气泡浮在按键上，必须是实底，所以没改。
- **云同步**：`platform.ios.global_theme` 是 `native` 时两条上传路径（原生 `IOSCloudSettings` 和 Tauri 的 `local_account_preferences`）都不上传这个键，云端保留原值。理由与「触感强度跟随系统」先不上传相同：旧版 iOS 的 `IOSPreferencePlan` 和 Rust 的 `from_cloud` 都按主题 id 白名单校验，收到不认识的 id 会拒收整份设置文档。新版下载时认识 `native`，但 `custom_theme_base` 不接受它：原生 `IOSPreferencePlan` 在校验阶段就拒掉 `native` 底，和 Tauri 的 `from_cloud`（按 `is_base()`）一致。以前它只排除 `custom`，`native` 底能通过校验，等 apply 写到共享文档时才被 Rust 的 `CustomTheme::validate` 拒绝，而这时学习开关已经写进去了，设置只应用了一半。Android、鸿蒙用各自命名空间的键（`platform.android.global_theme` 经 `GlobalTheme::from_id`，`platform.harmony.global_theme` 经 `GLOBAL_THEMES`），iOS 不写这两个键。服务端字段表不在本仓库，有没有枚举约束这里查不到；上面的客户端校验是本仓库内唯一的约束。
- **旧的皮肤文件夹名**：`native` 现在是保留 id，新导入的皮肤包不能叫这个名字，叫这个名字的已有文件夹也不再被扫描。`is_selectable_id` 仍接受它，与 msime-windows 内置外观名的处理一样：偏好里存着 `custom_theme.candidate_skin = "native"` 的旧文档仍能读，只是找不到这个包，自定义主题照常画它的底。

iOS 自定义设计的背景页可单独选择「原生底板」。可选字段 `iosNativeBackground` 随设计存入共享文档和命名皮肤库。键帽继续按当前设计绘制，背景沿用原生皮肤的透明铺底，保留触摸视图所需的 1% 填充。选中原生底板期间保留原有渐变、壁纸与纹理，切回后恢复绘制。没有系统键盘底板的应用预览用 iOS 系统底色展示按键。面板文字与强调色按系统底色检查对比度，需要时使用系统颜色，按键文字仍使用设计配色。

### 键盘间距随设计保存

自定义皮肤的可选 `iosLayout` 只保存用户改过的键距、行距、左右边距和上下边距。未覆盖的键距、行距沿用设备全局设置，未覆盖的页面边距沿用设备形态。当前布局已调好时，导入旧设计或切换回系统主题仍保留原有全局值；编辑器的「恢复全局间距」只清掉这套设计的覆盖。共享 Rust 格式校验区间并省略空覆盖，原生预览与键盘扩展都从同一份设计解析；边距计入键盘总高，行距与键距同步进入触摸分配。

## Alternatives considered

- **把 iOS 的「跟随系统」改回 Rust 契约原本的含义（纯系统 token，不跟季节）**：不用加 id，跨平台契约不动，`theme.rs` 的文档注释也重新成立。但它推翻 #6029 刚定下的「键盘与应用同色」，而且只在 iOS 上翻转，同一个 `system` 在 Android、鸿蒙和 iOS 上会是两种意思。用户已拍板保留季节色。
- **每个按键放一个 `UIGlassEffect` 的 `UIVisualEffectView`**：最字面地「用 Liquid Glass」。但模拟器上量出来的 iOS 26 系统键盘按键是扁平的不透明色块，玻璃只在底板上；给每个键叠玻璃画出来反而不像系统键盘。键盘扩展有内存上限，三四十个效果视图也偏重，按下态、重新着色和回车键的状态切换都要为它另写一套。
- **目录在所有平台都列 `native`，由各原生宿主自己过滤**：C 接口不用知道平台。但 Android（Java）、鸿蒙（ArkTS）、macOS（Objective-C++）的选择器都要各改一处，漏改一个就在那个平台上多出一个画不出来的选项。按编译目标在 Rust 里过滤，只改一处。
- **上传 `native`**：同一账号的 iPhone 和 iPad 之间能同步这个选择。但同账号下还没升级的 iOS 设备会因此拒收整份设置（方案、简繁、按键音一起同步失败）。等旧版本淘汰后再放开。
- **沿用系统蓝**：接近系统操作按钮的颜色。增强对比度蓝曾用于回车、候选和标志，但用户反馈整套原生皮肤因此过于突兀；常规蓝又会降低候选文字对比度。按用户选定的柔和水杉绿调整，保留回车强调色。纯灰阶虽最克制，但用户明确拒绝失去彩色强调。

- **允许 `native` 作为自定义主题的底**：可以借已有主题 id 传播背景选择，也会把只在 iOS 有效的值放进每个宿主都要读取的底主题。背景选项记录在设计中，其他宿主可以继续绘制设计内配置好的颜色。

## Consequences

- **收益**：iOS 用户多了一个照系统键盘画的皮肤，iOS 26 起透出系统的 Liquid Glass 底板；「跟随系统」和默认值都不变；其他平台的选择器不用改代码。
- **代价**：契约里多了一个只在一个平台提供的主题，宿主要么用 `catalog_for`，要么读 `platforms`；`CustomTheme.base` 的取值范围比主题 id 窄了一项。`native` 在 iOS 设备之间暂不同步。回车键保留绿色强调，深色下用黑字以保证对比度。
- **验证**：Studio 上 `cargo test -p msime-client-core`（1150 项）、`msime-host-api` 的主题用例、`msime-tauri-mobile-platform`、`msime-desktop` 的 iOS 账号与主题解析用例通过，fmt 与 clippy 零警告；`swift test --package-path shared/backend` 通过；本机 vitest 跑皮肤页、鸿蒙网格、主题偏好、主题选择更新和自定义主题对拍，`tsc --noEmit` 通过。iOS 单测在 Studio 上 `build-for-testing`、拉回本机在 iOS 27 模拟器上跑完整个 `MSIMEKeyboardTests`（625 项，0 失败），新增用例覆盖原生皮肤的配色、圆角、阴影、透明背景、标志颜色、符号面板透明且藏起下面的按键、底和上传；用例附带的真实键盘渲染图与同一模拟器的系统键盘截图并排对过。没有在真机上看过：键盘扩展里透明背景露出的底板以 c69ac2734 的真机观察为依据，iOS 17–25 上的经典按键和 iPad 圆角都没有对照系统键盘。

2026-10-18 配色调整：用户选定柔和水杉绿，回车、候选与工具栏标识统一使用上述配色。iOS 18.4 模拟器 `KeyboardSkinTests` 31 项通过，浅深色实际键盘渲染图已人工核对，回车文字、候选与标志白色描边的对比度均达到 4.5:1。共享预览相关 22 项测试、类型检查和生产构建通过。原生 App 与扩展的 Release 构建及整包签名校验通过，已覆盖安装到 iPhone 17；自动启动被设备锁屏拒绝，尚无本轮真机配色的用户确认。
