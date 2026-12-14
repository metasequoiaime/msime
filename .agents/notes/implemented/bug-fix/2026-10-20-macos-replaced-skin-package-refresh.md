# Agent Note: macOS 与 HarmonyOS 输入法发现正在使用的皮肤包被同名替换

Status: implemented

## Problem

用户选着 `shuishan-fireflies`，00:26 经 MCP 的 `create_candidate_skin`（`replace=true`）换掉了这个包：新清单的装饰带是 `top_inset_dip = 73`、`width_dip = 132`，图是 264x152，旧包是 26 dip 的装饰带和 192x80 的图。00:03 启动的输入法到 08:18 还在画旧的小装饰，重启进程才好。MCP 服务的说明承诺改动「几秒内」在输入法里生效。

原因在 `platforms/macos/src/settings/AppearancePreferences.mm`：皮肤包只在 `-reloadSkins` 里重读（初始化、打开设置窗口、导入云快照、`SkinSettingsView`），其余路径走 `-resolveSelectedSkinIfChanged`，它比较的 `-themeResolutionKey` 只含选择、取色器、布局和皮肤根目录，注释明说不含「包文件本身」。同名替换不改选择，偏好文档的 `revision` 也不变，`InputController.mm` 的 `-completePreferenceLoad:` 每秒轮询读到同一 revision 就直接返回，于是 `-resolvedSkinForDark:`、`-decorationImageForDark:`、`-canvasAssetsForDark:` 和工具栏调色板一直是进程启动时解析的那份。

社区图库有同一类问题：`packages/ui/src/community/use-community-candidate-skin-gallery.ts` 的预览 LRU 只按发布 id 取，作者用 PUT 原地替换作品后 id 不变，已经显示过它的设置应用一直给出旧预览，直到重启。

## Decision

`MSIMEAppearancePreferences` 记两份文件身份，每个路径一次 `stat`，取设备号、inode、纳秒修改时间和大小：

- 解析前取浅色、深色槽位里选中的包（`custom_theme.candidate_skin` 与 `candidate_skin_dark`，去重）的目录和 `skin.toml`。安装、皮肤编辑器、MCP 和图库都经 `candidate_community::install`：整包写进 `.staging`，再 rename 换掉旧目录（`folder_import::replace_directory`），所以目录 inode 一定变；手工改 `skin.toml` 时它的修改时间变。在读包之前取，读的过程中包又被换掉时下一次检查会看到不同的身份，不会把新身份记在旧内容上。
- 解析后取两种明暗实际画的装饰图和背景图，覆盖原地改写图片、目录 inode 不变的情形。

新方法 `-reloadReplacedSkinPackages` 比较这两份身份，变了就 `-resolveSelectedSkin` 并返回 YES。它不发 `MSIMEAppearanceDidChangeNotification`：设置没有变，发了会让每个控制器取消云候选、重置释义状态、再把整份偏好写回文档。

`MSIMEInputController` 在两处调用它（`-applyReplacedSkinPackages`，换过时同时把新调色板交给悬浮工具栏）：

- `-renderCandidates` 里候选窗从隐藏到出现时，在读皮肤和装饰图之前。同一次输入里的后续按键不再检查。
- 每秒一次的偏好轮询（`_preferencesTimer`）里，紧跟 `-reloadPreferences`；候选窗正显示着时重画一次。显示期间发生的替换在一秒内画出来。

社区图库的预览加载器改成 `(id, revision)`，`revision` 是作品的 `updated_at`。服务端（msime-cloud `docs/skin-community.md`）在 PUT 替换时更新 `updated_at`，客户端的列表和详情请求都带 `fields=sync`，所以这个字段总在。缓存每个发布 id 只留一份，记着读它时的 `updated_at`，对不上就重新读并顶掉旧的一份；卡片和详情的 `CandidateSkinPreviewImage` 把 `skin.updated_at` 传进去，它变了也会重新发起读取。

## 检查的开销

一次检查在常见情形下（一个包给两种明暗用、带装饰图、没有背景图）是 3 次 `stat` 加拼一个短字符串。本机 Apple Silicon 上对 `shuishan-fireflies` 的实测是每次约 4 µs（20000 次取平均，`-O2`）；两个槽位各一个包、都带背景图时最多 8 次 `stat`，同一量级。它每秒跑一次，加上每次组字开始时一次，不列目录、不读文件、不解码图片；只有身份变了才重新解析和解码。

## 其他平台

逐个宿主读过加载与重载的触发点，共享层（`msime_client_resolve_theme`、`msime_client_skin_catalog`）每次调用都读盘、没有缓存，问题都在各宿主自己的缓存上：

- Windows 已经做了：服务器循环每 500 ms 用 `platforms/windows/src/candidate/SkinResourceRevision.h` 对两个槽位的包算文件指纹，变了就清掉主题和资源缓存。
- Android 每秒轮询时 `CandidateSkinResolver.read()` 都重新解析，约 1 秒内生效。
- iOS 的解析缓存键含 `skin.toml` 的修改时间和大小，但只在键盘下一次出现（`viewWillAppear`）时重算；键盘显示期间替换不生效。
- HarmonyOS 与 macOS 同样过时：`KeyboardSession.applyAppearance` 只在会话启动、自身保存之后和偏好 revision 变化时运行，`syncSharedState` 把新的 `skins` 目录镜像过来后也不重画。已按同一做法修复，见下一节。
- Linux 两个前端读发布在运行时选项文件里的皮肤目录。MCP 服务原先从不重新发布它，替换后 IBus 的配色和 Fcitx5 非 canvas 包的配色、尺寸都过时；现在 MCP 写皮肤后也重新发布，见 [Linux 上 MCP 写入皮肤后重新发布皮肤目录](2026-10-20-linux-mcp-skin-catalog-republish.md)。Fcitx5 的装饰图和 canvas 包按文件戳刷新。

这些都不是同一处共享代码，先修了 macOS 和共享的图库预览，HarmonyOS 随后按同一做法修复（下一节），Linux 的 MCP 路径另见上面链接的笔记，iOS 列为后续。

## HarmonyOS

键盘（`InputMethodExtensionAbility`）和设置应用各有一份 `files/state`，键盘这边的 `state/skins` 由 `SharedStateMirror` 把设置应用发布的目录复制到旁边，再用 `StagedResources.replaceDirectory` 换入（见[鸿蒙共享沙箱](../architecture/2026-10-09-harmony-ime-shared-sandbox.md)）。键盘自己不安装或改写皮肤包，图库、皮肤编辑器和文件夹导入都在设置应用一侧。

[#11639](https://github.com/metasequoiaime/msime/issues/11639) 的皮肤同步另有两处前置缺口：发布端按文件路径、大小与秒级时间判断目录变化，同一秒替换成相同大小时不会发布。只有 `skins` 指纹变化时，已显示的键盘也不会触发原先的偏好轮询。

- 发布端给 `skins` 的文件身份加上 inode，并优先取纳秒修改时间。缺少纳秒字段时仍以 inode 识别原子替换。该目录由设置应用单向发布，导入方复制出的新 inode 不会回发。清单指明有目录但共享副本暂时读不到时先保留本机皮肤，待下次导入。清单标明删除时正常清除本机镜像。
- 除扩展启动和获得焦点外，2in1 在现有的 500 毫秒清单轮询中同时检查 `skins` 指纹。组字或本地输入模式先等空闲。没有新清单时不遍历目录，导入完成后再检查选中皮肤的身份。

鸿蒙设置页的「导入皮肤」在原生选择器打开时还没有安装文件。设置桥在选择器和安装完成后回报本地目录是否变化，只有实际安装的结果才触发强制扫描。若前台切换已经触发扫描，则把导入结果合并为一次随后进行的强制扫描。清单字段一样也更新预览图片代次，取消或已处理的失败保留当前卡片。共享沙箱不可用时仍可看新导入的设置页预览，原生提示继续明确键盘尚未同步。

- `applyAppearance` 开头取两个槽位（`custom_theme.candidate_skin` 与 `candidate_skin_dark`）选中的包目录和 `skin.toml` 的身份；读任何图片之前，再一次性取这次要画的图的身份：装饰图、背景图、canvas 包在当前明暗下的面板与挂件（`CandidateCanvasPolicy.resourcePaths`，加载和检查共用这一份清单，暂时缺失的路径也记），以及工具栏包 `[toolbar_image]` 的各张状态图（`ToolbarImagePolicy.paths`，路径取自同一份包目录清单）。只在 2in1 上取，触屏键盘不画它们。读取之后不再重取，读的过程中图片被改写时，记下的仍是读之前的身份，下一次检查会发现。路径规则和拼身份的逻辑在 `keyboard/candidate/CandidateSkinPackageIdentity.ts`，键盘侧用 `fs.statSync` 取 `ino`、`mtimeNs`（没有时用秒级 `mtime`）和 `size`；鸿蒙的 `fs.Stat` 没有设备号。
- `KeyboardSession.reloadReplacedSkinPackages()` 重新取这两份身份，变了就用当前的 `preparedPreferences` 再跑一次 `applyAppearance` 并 `refreshToolbar()`，返回 true 时通知视图重画。该检查在 `attach` 及电脑键盘正在显示时成功导入皮肤后运行，不重建引擎会话。修订号变了的情况由 `restartIdleSession` 里的 `start` 重新应用并记下新身份，这一步随后比较相同，不会重复读包。

镜像每次导入 `skins` 都换掉整棵目录。选中包的新目录 inode 会触发一次外观重载，触屏键盘仍在获得焦点时检查选中包。

## Alternatives considered

- **把包文件的身份并进 `-themeResolutionKey`**：一处改动，所有已有的 `-resolveSelectedSkinIfChanged` 调用点自动获得检查。但 `-canvasAssetsForDark:` 在每次绘制里被调用不止一次，`-preferencesChanged` 在每次设置改动时也调用它，检查会从「每次组字开始一次」变成「每次绘制若干次」；而且仍然要另找一个不依赖偏好变化的调用点，单靠它解决不了同名替换。
- **照 Windows 对包里每个文件算 `mtime` 和大小**：能发现任何文件的原地改写，包括 canvas 素材和工具栏样式表。代价是每次检查要列目录、`stat` 包里所有文件；macOS 上所有正规写入都经暂存加 rename，目录 inode 已经能发现它们，没必要每秒遍历目录。
- **对皮肤目录挂 FSEvents 或 dispatch source**：零轮询、即时。但要处理目录本身被 rename 换掉之后监视的描述符指向旧目录、重新挂载、去抖和跨线程投递，复杂度远高于几次 `stat`，而输入法本来就有每秒一次的轮询可以搭车。
- **HarmonyOS 成功导入 `skins` 就直接重载外观**：能省掉一次本地文件身份检查，但会把外观重载绑在共享镜像上，也无法区分其他皮肤更新和当前包变化。导入结果负责唤起检查，选中包的文件身份决定是否真的重载；焦点恢复沿用同一个身份检查。
- **让 MCP 的替换顺带改一下偏好文档的 revision**：输入法现有的轮询就会重新应用。但这只修 MCP 一条路径（皮肤编辑器、文件夹导入、手工改包仍然过时），还让一个只写皮肤目录的工具去写偏好文档，跨了它的写入边界。
- **图库重新打开或刷新时清空预览缓存**：不依赖服务端字段。但列表里的 `updated_at` 已经能精确说明哪一款换过，清空会让没换过的预览也重新下载。

## Consequences

- **收益**：经 MCP、皮肤编辑器、图库重装或文件夹导入替换正在用的皮肤后，下一次出现的候选窗就画新包，候选窗正显示时一秒内重画，不必重启输入法；悬浮工具栏同时换上新调色板。图库里作者替换过的作品在下一次列表或详情读取后显示新预览。
- **代价与已知上限**：macOS 只看目录、`skin.toml` 和装饰图、背景图，手工原地改写 canvas 素材或工具栏样式表而不动这几个文件时要等下一次 `-reloadSkins`。HarmonyOS 发布端按文件身份检查皮肤目录，文件的 inode、可获得的修改时间及大小都相同的原地改写仍可能延迟。设置端将发布合并在 300 毫秒内，电脑键盘发布后在下一次空闲轮询开始导入，光标和当前引擎会话继续使用。触屏键盘与 iOS 的导入时机维持原有生命周期。

## Verification

- `platforms/macos/tests/candidate/SkinPackageReplaceTest.mm`（ctest `skin-package-replace`）：按安装的暂存加 rename 方式整包替换，断言替换前解析结果仍是旧包（复现原问题），`-reloadReplacedSkinPackages` 之后装饰带高度、宽度和装饰图像素尺寸都是新包的；再分别原地改写装饰图、原地改写 `skin.toml`、删掉再装回，每次都读到新内容，什么都没变时返回 NO。
- `platforms/harmony/tests/candidate-skin-package-identity.test.ts`（`platforms/harmony/tests/run.sh` 里随其他测试一起跑）：在临时目录里按安装的暂存加 rename 替换包、按镜像的方式换掉整棵 `skins`、原地改写装饰图、原地改写 `skin.toml`、删掉再装回，每次身份都要变，什么都没变时不变；两个槽位同一款只 stat 一次，不像包名的 id 不拼路径；并检查 `KeyboardSession.ets` 在读包之前记身份、`attach` 在修订号检查之后调用 `reloadReplacedSkinPackages`。`platforms/harmony/tests/candidate-canvas-reload-adapter.test.cjs` 用合成文件和模拟的资源接口执行会话里实际的 `applyAppearance` 资源加载段（含末尾的工具栏图片读取）、`readCandidateCanvas`、`readToolbarImage` 和 `reloadReplacedSkinPackages`：canvas 面板与挂件的同名更新、缺失与恢复、浅深色切换、触屏模式和清除选中皮肤；读取期间改写面板图或工具栏状态图（包带 `[toolbar_image]` 时），下一次检查都要返回 true 并读到新内容。这些都没有在 ArkUI 设备上做视觉验收。改过 `.ets` 后本机 `hvigorw assembleHap` 通过（ArkTS 编译无新告警）。没有在鸿蒙设备或模拟器上跑过：本机没有连着的 `hdc` 目标，键盘重画新装饰这一步只由接线检查和编译覆盖。
- `apps/desktop/tests/community/use-community-candidate-skin-gallery.test.tsx`：同一发布 id 换了 `updated_at` 后重新读取预览，给出新图，再取同一 revision 时复用。
- `live-skin-mirror-adapter.test.cjs` 在合成目录上执行真实镜像和会话方法，覆盖同秒同大小改写、同时间戳改名替换、组字后刷新、临时读不到目录后重试、清单删除与单次重画。此次变更仍需签名 HAP 和鸿蒙电脑的原生候选窗、工具栏及皮肤来源验收。
- 设置桥的导入适配器测试在文件复制完成前暂停工作线程，核对页面结果只在目录安装和清理完成后返回；取消、失败与仅本地安装各自回报实际结果。共享设置回归覆盖同名导入撞上前台扫描以及取消后的图片代次。

## Existing notes audit

按皮肤包重载、`reloadSkins`、`resolveSelectedSkin`、预览缓存、同名替换检索：

- [候选窗口皮肤图库状态独立复用](../simplification/2026-10-17-community-candidate-skin-gallery.md) 持有预览 LRU 的归属，就地同步了缓存键的事实。
- [候选皮肤详情](../simplification/2026-10-17-candidate-skin-detail.md)、[预览缓存搜索等待](../testing/2026-10-16-candidate-preview-cache-search-wait.md) 管展示边界和测试等待，与缓存键无关，不动。
- [鸿蒙共享沙箱](../architecture/2026-10-09-harmony-ime-shared-sandbox.md) 持有镜像的发布与导入时机，就地改了「皮肤在获得焦点时生效」那条事实，指向本篇。
- [候选皮肤 v2 原生宿主生命周期](../architecture/2026-10-13-candidate-skin-v2-native-host-lifecycle.md)、[浅色深色槽位](../feature/2026-10-09-candidate-skin-light-dark-slots.md) 管动效生命周期和槽位规则，本篇只补「包被替换时何时重新解析」，没有同机制的旧提案需要吸收或拒绝。
