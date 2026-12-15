# Agent Note: 候选窗皮肤按明暗分浅色、深色两个槽位

Status: implemented

## Problem

自定义主题只有一个皮肤槽位 `custom_theme.candidate_skin`。社区里绝大多数候选窗皮肤的清单 `base` 是固定明暗的内置主题（`light`、`paper` 为浅色，`shuishan`、`night`、`ink` 为深色），而 `theme::resolve` 原来的规则是「固定明暗的底决定模式、忽略宿主的 `dark`」，所以选了一款深色皮肤，系统处在浅色模式时候选窗仍是深色，反过来也一样，配色与系统主题不搭。用户的要求是：亮色模式只能用亮色皮肤，暗色模式只能用暗色皮肤。

2026-10-09 统计社区公开的 88 款候选窗皮肤，85 款的 `base` 固定了明暗，只有 3 款是 `system`。清单里给固定底皮肤另一种模式写的配色从来不会被画出来。

## Decision

`custom_theme` 有两个皮肤槽位：`candidate_skin` 是浅色槽位，`candidate_skin_dark` 是深色槽位。`candidate_skin_dark` 未设时深色模式也取 `candidate_skin`（`CustomTheme::candidate_skin_for`），只设过一款皮肤的旧文档不需要迁移。

皮肤包属于哪个槽位由它清单 `base` 对应内置主题的明暗决定（`theme::skin_appearance`）：浅色底进浅色槽位，深色底进深色槽位，`system` 底两个槽位都可以放。`resolve` 只在皮肤包所属的明暗下画它（`ThemePackage::draws_in`）；不符时不画，主题落回底。设过皮肤、当前模式却没有可画的包时，`custom.base` 也只在属于当前明暗时作底，否则按 `system`：应用皮肤时包的 `base` 会被写进 `custom.base`，不这样做，浅色模式会落回深色皮肤留下的 `night`。完全没设皮肤的自定义主题照旧用 `custom.base`。

槽位选择在 client-core 里完成：`msime_client_resolve_theme` 带 `skins_directory` 时按 `dark` 加载对应槽位的包，所以扫描皮肤根目录的宿主只需把 `custom_theme` 原样带上；Linux 宿主带 `package`，由宿主按同一规则挑当前模式槽位的那一项，设置应用和 MCP 服务经共享的 `skin::linux_runtime_options` 发布 `candidate_skin_catalog` 时两个槽位的皮肤都保留在上限之内。

应用皮肤的规则在设置页（`applyCandidateSkin` / `removeCandidateSkin`，packages/ui/src/theme/global-theme.ts）和各原生设置界面保持一致：深色皮肤写深色槽位，并清掉旧文档放在 `candidate_skin` 里的深色皮肤；浅色皮肤写浅色槽位，深色槽位空着而原来的 `candidate_skin` 不是浅色皮肤时，先把它挪进深色槽位；`system` 底的皮肤写两个槽位；`base` 照旧写成包的 base。取消使用只清放着它的槽位，清空皮肤的路径两个槽位一起清。取消使用的是最后一款皮肤时，`base` 改回 `system`（TS `removeCandidateSkin`、macOS `RemoveCandidateSkin`、iOS `removingPackage`）：两个槽位都空以后 `resolve` 回到「没设皮肤」的分支，在两种明暗下都用 `custom.base`，留着深色皮肤写进来的 `night` 会让浅色模式变成深色，这是单槽位时不会出现的。「自定义」卡片和 Linux 的「自定义」菜单项不改底：它们按原样选中自定义主题，卡片预览画的就是那个底。

「主题是否固定明暗」各宿主都按同一条规则判断：浅色、深色两次解析给出同一个固定明暗才算（macOS `FixedThemeMode`、鸿蒙 `GlobalTheme.fixedAppearance`、iOS `KeyboardTheme.resolve`）。两个槽位的皮肤明暗不同、或只有一种明暗有固定的底时两次不同，候选窗、工具栏、键盘和菜单都跟随宿主自己的明暗；只看浅色那次解析会让浅色皮肤把整个键盘钉成浅色，深色槽位永远画不出来。iOS 键盘这时保存两套键盘配色，每个颜色按 trait 的明暗取。

鸿蒙键盘视图用 ArkUI 的明暗查询报告初始值和后续变化，在视图退出时解绑。常驻输入法原先只有扩展启动时读到的系统颜色，切换后仍选旧背景。会话在有效的键盘或候选窗明暗变化时复用外观解析、工具栏刷新和视图通知，保留引擎会话与组字。用户固定的明暗继续优先于系统明暗。

设置页的镜像 `customCandidatePalette` 与 `resolve` 由 `apps/desktop/tests/candidate/custom-theme-parity.json` 对齐，TS 侧用 `candidateSkinFor`、`skinDrawsIn`、`customDrawnBase` 复现同一套选择。

共享设置的目录选择投影由公共纯函数 `candidateSkinSelection` 提供：桌面主题轮播与手机 `SkinGrid` 共用已选槽位 id、目录中的选中索引和供 `applyCandidateSkin` 使用的槽位解析。轮播优先显示当前预览明暗的槽位，目录找不到时退到另一已安装槽位；双槽位说明按实际绘制明暗显示包名，未在目录中的包按 id 显示。目录解析保留系统底的 `null` 与未知包的 `undefined`，避免旧文档迁移时把未知包误当成能画两种明暗的皮肤。投影不读文件、不改输入，只依赖包的 `id`、`name`、`base`；调用方继续拥有目录刷新、状态和保存。

目录选择抽取前检索 proposed、implemented、rejected：本篇拥有双槽位、旧文档与目录未知值的完整归属，就地补充投影边界；[本地皮肤统一选择](../simplification/2026-10-18-local-skins-unified.md)部分重叠，继续拥有轮播卡片和预览状态；[手机皮肤顶部标签](2026-10-16-mobile-skin-page-top-tabs.md)部分重叠，继续拥有网格分类与键盘设计选择；其余宿主的实际解析与同步边界不变。

网页引擎（`packages/web-engine`，npm 包 `@msime/web-engine`）不跟随槽位规则：它的 `resolveSkin` 一次只画调用方给的一款皮肤，固定明暗的皮肤照旧画在它 base 的明暗下，这是已发布的接口语义，网站把一款深色皮肤嵌进浅色页面就是要看到它。它的一致性测试跳过「固定明暗的皮肤落在另一种明暗」的用例，其余用例仍与 `resolve` 逐项对照。

## 同步与兼容

- 按键同步的平台各加一个键：`platform.android.custom_candidate_skin_dark`、`platform.harmony.custom_candidate_skin_dark`、`platform.macos.custom_candidate_skin_dark`，空串表示未设，与浅色槽位的键同样校验。客户端只上传账号服务 `/v1/users/me/preferences/schema` 声明过的字段，服务端的字段表在 msime-cloud 的 `internal/account/preferences_fields.json`：Android 的新键随 metasequoiaime/msime-cloud#95 声明；鸿蒙和 macOS 的候选窗皮肤键（包括浅色槽位的）在这次改动之前就不在字段表里，所以这两个平台的皮肤选择目前不跨设备同步，要同步得先在服务端声明。
- `CustomTheme` 带 `deny_unknown_fields`，早于这个字段的构建会拒读写过 `candidate_skin_dark` 的偏好文档和解析请求。正式发布里输入法和设置应用同包、版本一致；开发机单独换输入法时要一起换设置应用。处理方式与 [`show_app_logo`](2026-10-08-macos-app-logo-toggle.md) 相同。
- 键盘皮肤试用的持久记录 `TrialRecord` 多一个 `previous_candidate_skin_dark`，带 serde 缺省值，旧记录照常读取。

## Alternatives considered

- **只改皮肤包数据，把深色意象的皮肤改成只声明 `dark`** — 不用改任何客户端代码，2026-10-09 已对 12 款深色意象的社区皮肤这样做过（版本 1.1.0）。但 `base` 固定明暗时 `resolve` 本来就只画那一种配色，删掉另一种配色对候选窗没有可见变化，深色皮肤在浅色系统下仍是深色，问题没解决。
- **在当前模式下只列出同明暗的皮肤、仍只有一个槽位** — 选择界面最简单。但多数人开着系统自动切换明暗，白天选的浅色皮肤到了夜里只能落回默认主题，看起来像皮肤自己消失了；两个槽位让每种明暗各有一款。
- **用 `Option<Option<String>>` 区分「旧文档未设」和「明确不要深色皮肤」** — 能精确表达三种状态。但各宿主（Swift、ArkTS、Objective-C++、TS）都要区分缺省和 `null`，而按明暗绘制的规则已经让「浅色槽位里的皮肤到了深色模式不画」自然成立，第三种状态没有可见差别，不值得这层复杂度。
- **只共享已选 id 和目录槽位查询两个小函数** — 两个调用方都能消除直接重复，网格不用计算轮播说明；但其他入口仍要重组当前预览的目录定位、缺失回退和实际绘制说明，容易重新分叉。采用完整的只读目录选择投影，保留现有底层应用和移除算法，目录规模下的额外查询不引入缓存或生命周期。

## Consequences

- **收益**：浅色模式只会画浅色皮肤，深色模式只会画深色皮肤；跟随系统切换明暗的用户可以白天、夜里各用一款。旧文档不迁移：原来那款皮肤在它自己的明暗下照常生效。
- 共享设置的轮播和手机网格复用同一份目录选择投影，独立入口可以复用最小包摘要；新增公开输入与输出类型，调用方仍负责目录加载与操作回调，不替代共享 Rust 的运行时解析。
- **代价与已知上限**：
  - 只设过一款固定明暗皮肤的老用户，在另一种明暗下会看到候选窗变成跟随系统的默认样式，这是有意的行为变化。
  - 固定底皮肤清单里另一种模式的配色仍然不会被画；皮肤作者想两种模式都画，要把 `base` 设成 `system`。
  - 新字段让旧构建拒读偏好文档，见「同步与兼容」。

## Verification

- `crates/client-services/src/skin/theme/tests.rs`：`a_package_is_drawn_only_in_the_mode_of_its_base`、`the_dark_slot_is_used_in_dark_mode`、`a_skin_base_left_from_another_mode_follows_the_host`，以及 `web_custom_theme_mirror_cases_match_resolve` 写出的两条新用例（深色包在浅色模式不画、浅色包在深色模式不画）。
- `apps/desktop/tests/candidate/candidate-skin-slots.test.ts` 覆盖槽位归属、按模式取槽位、应用与取消的规则和旧深色皮肤的保留；`custom-theme-parity.test.ts` 让设置页镜像跑同一份用例。
- 固定明暗的判断：`platforms/harmony/tests/keyboard-logic.test.ts` 的「两种明暗的解析一致时主题才固定明暗」，iOS `CandidatePaletteTests.testTheKeyboardFollowsTheModeWhenTheSlotsHoldSkinsOfDifferentModes`，macOS `ExternalSkinTest` 的 `FixedThemeMode` 用例。
- `platforms/harmony/tests/candidate-canvas-reload-adapter.test.cjs` 用实际明暗监听与会话方法模拟浅转深、深转浅、重复通知、固定明暗和解绑后的回调，核对读取的贴图与保持不变的会话句柄。
- 取下最后一款皮肤时底回到 `system`：`candidate-skin-slots.test.ts`、iOS `testRemovingTheLastSkinDoesNotLeaveItsBaseFixingBothModes`、macOS `ExternalSkinTest`。
- 各平台的宿主测试见对应 PR 说明。

公共目录选择投影迁移前 4 个相关文件共 47 项通过；新增公共函数用例先因函数尚未公开而出现 15 项预期失败。修正测试对既有应用函数的导入路径后，迁移后的 7 个文件共 75 项通过，覆盖明暗定位、缺失目录回退、单槽位兼容、绘制说明、系统与未知槽位、只读输入以及网格和轮播行为。独立只读审查无阻断问题，另行复跑目录模型与手机网格两个文件共 36 项通过。桌面生产构建、HarmonyOS 类型检查、全仓 lint、变更代码格式、笔记和 diff 校验通过；lint 仅保留未改动文件的两条既有警告，构建保留既有大包提示。提交前 `scripts/verify-local.sh --quick` 通过，包含 Linux 桌面外壳检查；按改动范围或环境跳过的阶段以脚本输出为准。本片只验证共享 React 与纯模型，没有进行原生宿主装机或真实输入法验收。
