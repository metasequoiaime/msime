# Agent Note: macOS 原生设置迁移：先在输入法 bundle 的独立进程里交付原生页，容器最后接管 app.msime.macos

Status: proposed

## Problem

[全原生界面](./2026-11-03-all-native-ui.md)决定所有界面都改为原生实现。macOS 一步原定的顺序是：先拆分 `MSIMEAppearancePreferences`，再把面板做成原生，再抽出与 iOS 共用的 SwiftUI 包并把最低版本提到 14，然后让原生容器接管 Tauri 设置应用的 bundle id `app.msime.macos`，最后逐页迁移。照这个顺序，第一个原生设置页要等容器接管整个 bundle id 之后才能见到用户，至少要几个月。

已合并的六个功能在 macOS 上一直没有设置入口，用户只能手改 `preferences.json`：

- #11804 `quanpin_helpcode.component_filter_backtick`
- #11846 `keybindings.shift_tap_uppercase_english`
- #11859 `keybindings.symbol_panel_left_option_hold`
- #11863 `wubi_phrase_placement`
- #11890 `preserve_english_punctuation`
- #11681 `update_auto_download`

这六个入口不能加进冻结的 AppKit 回退或 `packages/ui`。`docs/ARCHITECTURE.md` 的「macOS 的 AppKit 设置窗口冻结为回退」一段写明「不加新功能」，PR #11902 就是因此被关闭的（见 [#11863 迁移边界](../../implemented/feature/2026-11-26-issue-11863-macos-native-migration.md)）。

容器接管 `app.msime.macos` 是整个迁移里风险最大的一步，因为下面这些都绑在同一个 bundle id 上：

- 状态根 `~/Library/Application Support/<settings_bundle_id>/`：`runtime-options.json`、`preferences.json` 和账号会话都在这里，见 `platforms/macos/src/settings/RuntimeOptions.h:44-57`。
- IME 的 `URLForApplicationWithBundleIdentifier` 查找：7 个面板路由、10 个设置路由，以及 wordbooks 查找（`InputController.mm` 约 5313 行）。
- 首次启动时准备 `runtime-options.json`、`ensure_current` 和系统更新器。
- 设置应用的 Sparkle 源、EdDSA 公钥和 `CFBundleVersion` 连续性。
- pkg 标识、`must-close`、Homebrew cask 路径、TCC 授权和 Developer ID 团队。

此外，`publish-sparkle-feed.sh:134-146` 会在较宽频道的 build 更旧时，把 stable 的 appcast 复制进 beta 和 nightly。所以一旦原生容器上了 beta，之后任何一次 stable 的 Tauri 发布都会把 beta 用户退回 Tauri。这六个开关不该和这一步捆在一起。

## Proposal

调整 macOS 一步的顺序。终态不变：不用 WKWebView、删掉 Tauri、容器接管 `app.msime.macos`、最低版本 macOS 14、与 iOS 共用 SwiftUI 包。原则是每个发布只改一个连续性面。

1. 原生设置页放在新目录 `shared/settings-ui`（SwiftUI + Foundation），由输入法 bundle 自己以独立进程的方式承载：`水杉输入法.app --native-settings[=<page>]`，入口在输入菜单。这条路已经验证过：`--local-translation-settings`（`platforms/macos/src/input/input_method_main.mm:150-162`）就是独立进程，用常规激活策略，窗口关闭就退出，并且在 `IMKServer`、词库同步和设置同步之前返回。`MSIMEBackend.dylib` 的 dlopen 和 Rust 函数表的安装（`:134-142`）、`MSIMEInputModeEnabledProbe` 的初始化（`:145`）都发生在进入独立分支之前。`docs/ARCHITECTURE.md` 也已经把「输入菜单打开独立于旧设置容器的原生窗口」认可为迁移方向（见[桌面离线翻译](../../implemented/feature/2026-11-05-embedded-desktop-translation.md)）。设置界面崩溃不会影响打字，写入路径也和将来的容器完全一样：另一个进程写入，经 CAS 补丁落盘，IMK 靠每秒一次的修订号轮询（`InputController.mm:7287`，在 `startPreferencesMonitoring` 里）接收。
2. 规则先放进共享 Rust。可见性和可用性由 `client-core` 计算，返回 `{key, offered, enabled}`，edition 在 Rust 里经 `Edition::recorded_in(dir)` 解析，Swift 里不放 edition 表。21 个保留英文标点的键也由 Rust 按 `shared/contracts/punctuation/policy.json` 的顺序返回。写入用新的字段级补丁 ABI，它包装 `PreferencesStore::apply_patch`（`crates/client-core/src/preferences/patch.rs:10`）：在锁内检查 `expected_revision`，冲突时返回 `Conflict`，`null` 删除键，嵌套对象逐字段合并，数组整体替换，结果过一遍 `Preferences::validate`。
3. Swift 侧只能经 `msime_rust_client` 函数表调用 Rust。`scripts/build_backend_swift.sh` 构建的 dylib 不链接 Rust，Swift 只能通过 `shared/backend/rust/MSIMERustClient.h` 拿到函数指针。新入口追加在表的末尾。不需要提高 `MSIME_RUST_CLIENT_VERSION`，因为 `BackendRustClientInstall.swift:11-12` 会同时校验版本和 `size == MemoryLayout<msime_rust_client>.stride`，两个 `FakeRustTable.swift` 用的也是 `stride`。表在历次追加入口时一直停在版本 1，dylib 和 IME 也总是一起发布。缺的入口会报 `rust_client_unavailable`，这是已有的约定。

### 维护者决定（2026-11-29）

维护者批准了本篇的顺序：原生页先行、容器最后；原生页放在 `shared/settings-ui`，由输入法 bundle 以独立进程承载。同时定了下面几项：

1. 输入菜单项的文案是「更多设置…」，放在「设置…」后面。
2. M1 到 M5 期间两个设置界面并存，Dock 里显示「水杉输入法」也接受。
3. #11681 在 M1 交付。「?」的说明写明这个开关只在设置应用的窗口打开期间生效，Sparkle 一侧到 M6 之前仍归 Tauri。
4. M1 的共享 Rust 规则 PR 不另开跟踪 issue，正文用 `Refs` 引用这六个 issue，不写 `Fixes`。
5. M6 容器接管时两道保护都做：`publish-sparkle-feed.sh` 的防回退保护，以及 beta 期间冻结 stable 发布。
6. M5 提升到 macOS 14 的发布时机，以及最后一个支持 13 的版本怎么公告，到 M5 再定。

还没定的：Windows `InputSettingsModel.h` 的 `wubi_phrase_placement_offered` 改调 Rust 投影的 follow-up issue 什么时候开（见 Risks）。

### 里程碑

- M0（本 note）：修订全原生 note 中 macOS 的顺序。`docs/ARCHITECTURE.md` 的冻结段补一句：新的原生设置页放在 `shared/settings-ui`，容器出现之前由输入法 bundle 的 `--native-settings` 独立进程承载。AppKit 回退和 `packages/ui` 继续冻结。
- M1：六个开关交给真实用户，共 7 个 PR，细节在下文。随下一个常规 IME 发布出去，先打 beta 标签，再出 stable。内嵌的 IME 同时走 IME 自己的 Sparkle 源和 pkg，所以六个 edition 都能拿到，打包不用改。
- M2：拆分模型并解决双写竞态，然后与 iOS 共享代码。
  - (a) 把 `MSIMEAppearancePreferences` 拆成 `MSIMEPreferenceModel` 和冻结的旧界面，行为不变，先补测试再做机械迁移。迁移面包括 `InputController.mm` 里 409 处 `_appearance`、`ShortcutTest.mm` 的 227 处引用，以及 CandidateSkin*、SkinSettingsView、BackendSettingsView 的按名查找。
  - (b) `persistAppearancePreferences`（`InputController.mm:4730`）改为只发布本进程改过的键，不再无条件重发约 22 个键。
  - (c) iOS 改为编译 `shared/settings-ui` 中只依赖 Foundation 的部分：store、绑定、五笔位置枚举、标点键表、「?」组件。iOS 上的副本删掉。
  - (d) 在 (b) 合并之后，再逐页迁移会写那 22 个键的页面。
- M3：IMK 里的面板改为原生，keyboard、handwriting、emoji、voice、cloud-clipboard、cloud-dictionary、vocabulary 每个面板一个 PR。之后 `DesktopSettingsLauncher` 不再为面板路由拉起设置 bundle。这是容器接管的前提。
- M4：把 Tauri 的 macOS 启动职责移进库 crate，加 C ABI，行为不变。涉及 `macos_launch.rs`、`macos_input_source.rs`、`macos_data_directory.rs` 和 `update_check.rs` 里的选择逻辑。`test-macos-package-resources.py` 的 `SYSTEM_INSTALL_SCRIPT` 一致性检查要跟着改源路径。动这些代码之前，先在 ci-macos 加一条 macOS 上的 `cargo check -p msime-desktop`，因为现在只有打包流程会编译 cfg(macos) 代码。
- M5：最低版本 13 改 14，单独一个发布。需要一起改的有：`CMakeLists.txt:2`、`Info.plist.in` 的 `LSMinimumSystemVersion`、`package-release.sh` 的 `-mmacosx-version-min` 和 `--min-os-version`、`InstallerDistribution.xml.in`、`tauri.macos.conf.json`、cask 的 `:ventura` 改 `:sonoma`、swift 构建/类型检查/测试脚本、`verify-local.sh`、各 README、两个 `Package.swift`，以及 `test-macos-package-resources.py:188/530` 和 `test-macos-release-extras.py` 里的断言。发布说明要写明 macOS 13 用户会停在最后一个支持 13 的版本。
- M6：原生容器接管 `app.msime.macos` 和另外五个 edition 的 id，先 nightly，再 beta。接管前必须先完成：
  - `publish-sparkle-feed.sh` / `sparkle_feed.py` 加防回退保护：设置项带 shell 标记，当较宽频道的最新项是原生容器而来源是 Tauri 时不复制。
  - beta 期间冻结 stable 发布。维护者定了与防回退保护两者都做，任何一道漏了另一道还能挡住。
  - kill switch：`MSIME_SETTINGS_SHELL=tauri` 加一个 defaults 键。
  - Info.plist 声明 `MSIMENativeSettingsShell`。IME 只在已装的设置 bundle 声明了这个能力时，才把主「设置…」改指 `settings:<page>`，这样 IME 和容器版本不一致时也能工作。
  - 路由表是可单测的纯函数，未知路由打开原生首页，不能崩溃。
  - 第一个原生 build 的号码高于该频道最后一个 Tauri build。
  - `CODE_SIGNING_ALLOWED=NO`，并保持现有签名顺序。
  - 内容布局不变，同 bundle id，同团队。
- M7：stable 切到容器，清理 Tauri 的 macOS 路径、`--native-settings` 胶水代码、AppKit 回退和 macOS 上的 `packages/ui`。

### M1 文件级细节

PR1 只改共享规则，不改界面：

- `crates/client-core/src/preferences/controls.rs`（新）：`settings_controls(prefs, host) -> ControlsView`。`host` 是 `{platform, edition, enabled_input_modes}`，返回六个控件各自的 `{key, offered, enabled}`，外加 `preserve_english_keys`（按契约顺序，每项是 `{key, ascii, chinese}`，来源与 policy.h 相同）。规则如下：
  - `shift_tap_uppercase_english`：仅 macOS offered；`keybindings.switch_language_shift` 开启时才 enabled，关闭时显示为禁用，「?」仍可点（#10708），行不会忽隐忽现。
  - `symbol_panel_left_option_hold`：仅 macOS offered。
  - `component_filter_backtick`：edition 含全拼时 offered，与 `quanpin_helpcode.enabled` 无关（`preferences.rs:5364`）。
  - `wubi_phrase_placement`：edition 含五笔、五笔模式已启用、并且 `learning` 开启时 offered。
  - `preserve_english_punctuation`：edition 含中文标点时 offered。
  - `update_auto_download`：仅 macOS offered。
- `crates/host-api/src/ffi/host.rs` 和 `include/msime_client.h` 新增三个函数，在 ABI 3 下追加：
  - `msime_client_settings_controls(request_json)`：请求是 `{preferences_directory, platform, enabled_input_modes}`。
  - `msime_client_preferences_patch(request_json)`：请求是 `{preferences_directory, expected_revision, patch}`，返回 `{revision, preferences}`、`{error:"conflict"}` 或校验错误。
  - `msime_client_preferences_load_json(request_json)`：给函数表用，因为现有的 load 不是 JSON 入口。
- 测试：
  - 每条规则覆盖 `shared/contracts/editions.json` 中的每个 edition。
  - 键的顺序与 policy.json 一致。
  - 补丁覆盖这几种情况：冲突；`null` 删除键；嵌套合并后 `quanpin_helpcode.enabled` 和 `schema` 保留；数组整体替换；非法标点键被拒。

PR2 搭外壳，同时交付 #11890：

- `shared/backend/rust/MSIMERustClient.h`：表尾追加 `preferences_load`、`preferences_patch`、`settings_controls` 三个 `msime_rust_client_json_entry`，在 `msime_rust_client_linked` 里填上。
- `shared/settings-ui/`（新）：
  - `Package.swift`：`.macOS(.v13)` / `.iOS(.v17)`。
  - `store/PreferenceDocumentStore.swift`：注入状态根和 JSON 调用闭包，不用 App Group。冲突时 reload，再拿新修订号把同一个字段补丁重放一次；仍失败就显示存储值和失败提示，语义与 iOS `SharedPreferenceBinding` / `SettingsSaveFailure` 一致。只在窗口可见时，于成为 key window 时和每秒一次检查修订号并刷新。
  - `store/SettingsControls.swift`
  - `components/InfoTip.swift`：从 iOS `DesignInfoTip` / `DesignInfoBubble` 移植，按平台用 UIFont 或 NSFont 测量，无障碍标签保持「<subject>的说明：<text>」，identifier 为 `designInfoTip`。
  - `components/ToggleRow.swift`：禁用时「?」仍可点。
  - `components/SelectRow.swift`
  - `pages/NativeSettingsRoot.swift`：`NavigationSplitView`，分组为 输入 / 按键 / 标点 / 更新，没有 offered 控件的分组不显示。
  - `pages/PunctuationPage.swift`
  - `app/SingleInstance.swift`：对 `<state root>/native-settings.lock` 加 flock。第二次启动时发一个带 page 的分布式通知，然后退出。
- `platforms/macos/src/backend/core/BackendWindowBridge.swift`：新增 `@objc showNativeSettings(page:stateRoot:enabledInputModes:)`。
- `platforms/macos/src/input/input_method_main.mm`：照 `--local-translation-settings` 的写法加 `--native-settings[=<page>]` 分支，放在 `--preferences` 之前。经 `NSClassFromString(@"MSIMEBackendWindowBridge")` 打开窗口，五笔等模式是否启用用 `MSIMEInputModeEnabledProbe` 探测。同一个文件 `:111` 的 `inputMethodProcess` 也要排除 `--native-settings`：它决定是否装 `MSIMEInstallProcessExitGuard()` 和按被杀记退出，现在只排除了 `--local-translation-settings` 和 `--preferences`，漏掉的话设置进程会被当成输入法进程。
- `platforms/macos/src/core/NativeSettingsLauncher.h`（新）：`openApplicationAtURL` 打开自己的 bundle，`createsNewApplicationInstance=YES`，参数为 `--native-settings=<page>`。
- `InputMenu.h` 和 `InputController.mm`：在「设置…」后面加菜单项「更多设置…」。
- 构建与测试：
  - `scripts/build_backend_swift.sh` 和 `platforms/macos/scripts/typecheck_backend_swift.sh` 的 find 列表加上 `shared/settings-ui`，排除 `Package.swift`。
  - `CMakeLists.txt` 加 `native-settings-ui-test`（swiftc 加 FakeRustTable）和 ObjC 参数测试，后者断言该分支在 IMKServer 之前返回。
  - `tests/settings/NativeKeysPreservedTest.mm`：锁定 `sharedPreferencesByMerging` 不会重置这六个键。
  - 新增 `scripts/check-settings-ui-portability.py`：最低版本为 13 期间，禁止在 `#if` 外直接 import UIKit 或 AppKit，禁止两参数 `onChange` 和 `ContentUnavailableView`。
  - `preference_coverage.py` 和 `test-preferences-field-parity.py` 的注释改指 `shared/settings-ui`。

PR3 到 PR7 每个 PR 一个 issue：#11804、#11846、#11859、#11863、#11681。PR6 合并时，把 [#11863 迁移边界](../../implemented/feature/2026-11-26-issue-11863-macos-native-migration.md)移到 implemented。PR7 删掉 `preference_coverage.py:48` 的 NOT_APPLICABLE 项，「?」文案写明该设置只在设置应用窗口打开期间生效。

所有文案采用桌面用语，去掉 iOS 上关于触屏键盘的说明，例如 `HelpcodeSettingsView.swift:356-359` 的反引号提示。

### 已有 note 审计

- [全原生界面](./2026-11-03-all-native-ui.md)：部分重叠。本 note 修订其中 macOS 一步的顺序，两篇互链，那篇的决定不改。
- [#11863 迁移边界](../../implemented/feature/2026-11-26-issue-11863-macos-native-migration.md)：被 M1 PR6 吸收，PR6 合并时移到 implemented。
- [桌面离线翻译](../../implemented/feature/2026-11-05-embedded-desktop-translation.md)：先例，互链。
- [macOS 设置应用后台下载更新](../../implemented/feature/2026-11-27-macos-settings-background-update-download.md)：部分重叠。那篇只做了 Sparkle 一侧，开关的界面留给原生设置迁移。本 note 把开关提前到 M1 PR7，Sparkle 一侧仍归 Tauri 负责，直到 M6。

## Alternatives considered

- **混合容器先行。** 先做 SwiftUI 外壳接管 `app.msime.macos`，Tauri 作为 execv 辅助进程保留。最强的理由是直奔终态，真实的容器提前经受考验。否决的原因：
  - 第一个面向用户的发布就同时改了六个 edition 的 `CFBundleExecutable`。
  - 要移动 3347 行的 `macos_input_source.rs`。
  - 要加第二个 Rust staticlib 和防回退的源保护。
  - 没人验证过 execv 交接后 TCC、LaunchServices 登记、单实例 socket 和 `GlobalVoiceCoordinator` 的前台 bundle 检查是否还成立。
  - 用户至少要等 6 周外加一个 beta 周期。

  这个方案的源保护、kill switch、`MSIMENativeSettingsShell` 能力声明和路由纯函数表都并入了本方案的 M6 前置条件。
- **在 IMK 进程内用 `BackendWindowBridge` 托管窗口。** 代码最少，大约 2 周可交付。否决的原因：设置界面崩溃或泄漏会让所有应用都打不了字；同进程写入也暴露不了容器将来会遇到的跨进程问题；托管位置还要搬两次。这个方案的 `{offered, enabled}` 投影、只在窗口可见时轮询刷新、「?」写明生效条件，都已并入本方案。它要求提高 `MSIME_RUST_CLIENT_VERSION`，核对代码后发现不需要，原因见 Proposal 第 3 条。
- **把入口加进冻结的 AppKit 回退或 `packages/ui`。** 违反 ARCHITECTURE 的冻结段，PR #11902 已经因此被关闭。
- **用新 bundle id 做一个独立的辅助 app。** 状态根会跟着变，签名、公证、TCC 和钥匙串身份都要重来，等容器接管时又全部作废。
- **在 M1 就把最低版本提到 14。** 会在交付功能的同一个发布里切断 macOS 13 用户的更新，两种回归混在一起，出了问题分不清原因。
- **在 Swift 里硬编码可见性规则和 21 个键。** 这些规则属于 `client-core`，Windows 的 `InputSettingsModel.h` 已经出现了一份重复。
- **为热重载另开推送通道（分布式通知或 NSUserDefaults）。** IMK 的 NSUserDefaults 在别的进程里看不到，现有的每秒修订号轮询已经能接到文件写入。

## Acceptance criteria

- 六个控件在 full 和 wubi 两个 edition 的打包构建中都能从输入菜单打开。japanese 和 vietnamese 上隐藏全拼与五笔相关的行。每个控件只按 Rust 返回的 `offered` / `enabled` 显示和启用。
- 每次修改都经 `msime_client_preferences_patch` 写入 `preferences.json`，运行中的 IMK 在约 1 秒内生效。在真实编辑器里逐项验证，PR 附改前和改后的截图。
- 设置窗口进程崩溃不影响打字。该进程不启动 IMKServer、词库同步或设置同步，有测试断言。
- M1 期间 bundle id、文件名、团队、Sparkle 源和公钥、pkg 标识、最低系统版本、状态根和 `runtime-options.json` 的归属都不变，没有人写 `language_dictionaries`。
- `preference_coverage.py`、`test-preferences-field-parity.py` 的注释、`check-settings-ui-portability.py`、`native-settings-ui-test` 和 `NativeKeysPreservedTest` 在 CI 中通过。
- M6 之前：源保护、kill switch 和能力声明已经合并并测试过；第一个原生 build 的号码高于该频道最后一个 Tauri build；六个 edition 都能从最后一个 Tauri stable 原地升级，状态目录、TCC、钥匙串、`msime-mcp` 和 cask 路径完好。

## Risks

- 用户能看到的副作用：
  - 独立进程在 Dock 里显示为「水杉输入法」。
  - 入口只在输入菜单里。`packages/ui` 冻结，Tauri 页里加不了链接。
  - M1 到 M5 期间有两个设置界面并存。
- 双写竞态：IMK 会从滞后的缓存里重发约 22 个键。这六个键不在其中：keybindings 按快照逐子键合并，见 `AppearancePreferences.mm:1432-1495` 和 `:2310-2330`；另外两个键根本不发布。M1 用 `NativeKeysPreservedTest` 锁定这一点。涉及那 22 个键的页面必须等 M2(b) 合并。
- macOS 上「五笔已启用」的来源还没在实机上验证。`MSIMEInputModeEnabledProbe` 的模式标识要在 PR1/PR6 里核对；如果来源选错，#11863 的控件就会被隐藏。
- `update_auto_download` 只在 Tauri 设置窗口打开期间生效，用户可能以为窗口关了也有效，要在「?」里写明。
- 可见性规则在 Windows 和 iOS 上还各有一份本地实现，需要另开 follow-up issue，等 M2(c) 一起收敛。Windows `InputSettingsModel.h` 的 `wubi_phrase_placement_offered` 改调 Rust 投影的 issue 什么时候开，维护者还没定。
- M3 和 M6 依赖 M4 把代码搬出 `apps/desktop`。在 macOS CI 加上 `cargo check -p msime-desktop` 之前，那部分代码只有打包流程会编译。
- M5 的版本提升会静默切断 macOS 13 用户的更新，需要提前公告，并保留最后一个支持 13 的版本。
- 估时按一个人的速度算。行号在 2c9b697fc0 上核对过，每个 PR 动手前要重新核对。
