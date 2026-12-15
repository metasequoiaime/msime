# Agent Note: macOS 原生设置外壳：输入法 bundle 的 `--native-settings` 独立进程

Status: implemented

## Problem

六个已合并的开关（#11804、#11846、#11859、#11863、#11890、#11681）在 macOS 上没有设置入口，用户只能手改 `preferences.json`。冻结的 AppKit 回退窗口和 `packages/ui` 都不能再加设置（`docs/ARCHITECTURE.md` 的「macOS 的 AppKit 设置窗口冻结为回退」，PR #11902 因此被关）。迁移计划（`docs/macos-native-settings-plan` 分支的 `.agents/notes/proposed/architecture/2026-11-29-macos-native-settings-migration.md`，M1 的 PR2）决定先在输入法 bundle 自己的独立进程里交付原生页，原生容器最后再接管 `app.msime.macos`。本篇记外壳怎么搭，以及第一个用上它的 #11890「保留英文的标点」。

## Decision

### 进程与入口

- 输入菜单在「<版本名>设置…」后面加「更多设置…」（`InputController.mm` 的 `showNativeSettings:`，`InputMenu.h` 的参照菜单同样加）。点下去由 `src/core/NativeSettingsLauncher.h` 的 `MSIMEOpenNativeSettings` 用 `openApplicationAtURL` 打开输入法 bundle 自己，`createsNewApplicationInstance = YES`，参数是 `--native-settings[=<page>]`。不让 LaunchServices 激活已在运行的实例：那正是正在打字的输入法进程。
- `input_method_main.mm` 认出 `--native-settings` 时不装 `ProcessExitGuard`（只有 imklaunchagent 拉起的输入法进程的死亡会被系统计数），在后端 dylib 收下 Rust 函数表之后、IMKServer、脚本插件、词库同步和设置同步之前返回，用常规激活策略，最后一个窗口关闭且词库操作结束时退出。窗口由 `MSIMEBackendWindowBridge` 的 `showNativeSettingsWithPage:stateRoot:enabledInputModes:openDictionaryCollections:` 打开（`src/backend/settings/NativeSettingsWindow.swift`）。分组窗口的生命周期见[原生词库入口](./2026-12-14-macos-native-dictionary-groups-entry.md)。状态根取 `runtime-options.json` 的 `preferences_directory`，没有时进程以 1 退出。
- 单实例：先到的进程对 `<状态根>/native-settings.lock` 加 `flock` 并持有到退出；后来的进程拿不到锁，就把页名经分布式通知（object 是状态根，`deliverImmediately`）交给持锁的进程后退出（`shared/settings-ui/app/SingleInstance.swift`）。锁由内核随进程释放，崩溃不会留下死锁；锁文件打不开时照样开窗口，只是不去重。
- 已加进系统输入法列表的方案由 `MSIMENativeSettingsEnabledSchemes` 按每个方案在菜单栏里的入口（`MSIMEInputModeIDForSchemeIn`，与 AppKit 窗口「菜单栏入口」提示同一口径）经 `MSIMEInputSourceIsEnabled` 探测，进程启动时算一次，交给 Rust 算规则。

### 规则与读写都在 Rust

- `shared/backend/rust/MSIMERustClient.h` 的函数表在末尾追加 `preferences_load`、`preferences_patch`、`settings_controls`，`msime_rust_client_linked` 填上 `msime_client_preferences_load_json`、`msime_client_preferences_patch`、`msime_client_settings_controls`。`MSIME_RUST_CLIENT_VERSION` 不变：表的大小校验用 `MemoryLayout<msime_rust_client>.stride`，dylib 和输入法总是一起发布，缺的入口照旧报 `rust_client_unavailable`。
- Swift 不放可见性规则和标点键表：哪组出现、哪行能改、21 个键的顺序和中文字都来自 `settings_controls`。偏好分组（`NativeSettingsPage`）有 `offered` 的行才列出；「词库」分组跟随宿主提供的打开操作。一组都没有时窗口显示这个版本没有可以调整的设置。
- 写入是字段级补丁（`PreferenceDocumentStore`）：改动先叠在控件上，补丁按顺序一个一个写，后一个用前一个写完的修订号；修订号不符时重读一次、用新修订号把同一个补丁重放一次，仍失败就重读、控件回到存着的值并显示「设置没有保存……」，语义与 iOS 的 `SharedPreferenceBinding` / `SettingsSaveFailure` 相同。
- 外部改动只在窗口可见时检查：成为 key window 时查一次，窗口在屏幕上（`occlusionState` 含 `.visible`）时每秒查一次修订号；有补丁在排队时不查。修订号变了才换文档、重算规则。
- 正在打字的输入法进程靠已有的每秒一次 `reloadPreferences` 接到改动，没有另开推送通道。输入法保存外观时只发布它自己拥有的键，`NativeKeysPreservedTest` 钉住这六个键不在它的覆盖里、嵌套的 `keybindings` 和 `quanpin_helpcode` 逐字段合并后保留设置窗口写下的值。

### `shared/settings-ui` 的边界

- SwiftUI 加 Foundation，`Package.swift` 是 `.macOS(.v13)` / `.iOS(.v17)`；macOS 把源码和 `shared/backend` 一起编进 `MSIMEBackend.dylib`（`build_backend_swift.sh`、`typecheck_backend_swift.sh`、`test_backend_account_swift.sh` 的源码清单都加上这个目录，排除 `Package.swift`）。iOS 要到迁移的 M2(c) 才接进来。
- 存储不认识函数表，只收一个 `NativeSettingsCall` 闭包；macOS 后端在 `NativeSettingsRustCall.swift` 里把它接到 `BackendRustClient`。这样存储的测试不需要 Rust，iOS 以后也能用自己的方式接。
- 只在 macOS 用的代码（单实例）放在 `#if os(macOS)` 里。`scripts/check-settings-ui-portability.py` 在 macOS CI 里拦住 `#if` 之外的 `import UIKit` / `import AppKit`、两参数和带 `initial:` 的 `onChange`、`ContentUnavailableView` 和 `@Observable`：最低版本还是 13，而 CI 用最新 SDK，这些写法编得过、到 macOS 13 上才出问题。
- 「?」组件 `InfoTip` 从 iOS 的 `DesignInfoTip` / `DesignInfoBubble` 移植，按平台用 `NSFont` 或 `UIFont` 量气泡宽度；桌面上悬停或键盘聚焦弹出、点一下固定，读屏名称是「<subject>的说明：<正文>」，identifier 是 `designInfoTip`。`ToggleRow`、`SelectRow` 不可用时只禁用控件本身，「?」照样能点。

### #11890「保留英文的标点」

「标点」组列出契约 `preserveEnglish` 段的 21 个键，每行是键和它在中文标点下原本出的字加一个开关；组标题旁的「?」说明作用。开关改动写回整个集合，按契约顺序排、丢掉不认识的键，全部取消时补丁里是 `null`，文档里删掉这个键。

## Alternatives considered

- **在 IMK 进程里用 `BackendWindowBridge` 直接开窗口** — 代码最少，和别的 SwiftUI 窗口一样打开。不用：设置界面崩溃或卡住会让所有应用都打不了字；同进程写入也暴露不出将来原生容器要面对的跨进程写入问题。
- **单实例用 `NSRunningApplication` 找已有进程再发 Apple Event** — 不需要锁文件。不用：同一个 bundle id 下同时跑着输入法进程和设置进程，按 bundle id 分不出谁是设置窗口；锁文件按状态根区分，不同版本的设置窗口也互不干扰。
- **Swift 里照 iOS 那样手抄 21 个键和可见性规则** — 不依赖 Rust 就能画。不用：规则属于 `client-core`，Windows 的 `InputSettingsModel.h` 已经出现过一份重复；键表和规则从 `settings_controls` 来，Swift 只照着画。
- **为热重载另开推送通道（分布式通知或 NSUserDefaults）** — 输入法能更快收到。不用：输入法已经每秒按修订号重读偏好，文件写入就能接到；IMK 的 NSUserDefaults 在别的进程里也看不到。

## Consequences

- **收益**：六个开关有了不经 Tauri、不碰冻结窗口的入口，后面五个 PR 只加页面；设置进程崩溃不影响打字；写入路径和将来的原生容器相同。
- **代价与已知上限**：
  - 独立进程在程序坞里显示为「水杉输入法」；迁移期两个设置界面并存。
  - 已加进输入法列表的方案只在进程启动时探测一次，窗口开着时用户在系统设置里加减模式，要重开窗口才反映到规则上。
  - 截至本篇，`MSIMEInputModeEnabledProbe` 一类探测在真机上只由 AppKit 窗口的提示用过；#11863 的五笔行依赖它，那个 PR 要在实机上核对模式标识。
  - 最低版本提到 macOS 14（迁移的 M5）时，`check-settings-ui-portability.py` 随之删掉或放宽。

## Verification

- `native-settings-ui`（`tests/settings/NativeSettingsUITest.swift`）：存储的读、写、冲突重放一次、被拒后回到存着的值、外部改动、排队写入；分组和页名；补丁的形状与本地合并；「?」的读屏名称和气泡宽度；单实例的持锁、按状态根区分和转交页名；三个入口经替身函数表各自到达自己的表项，失败码不变。
- `native-settings-launcher`：`--native-settings[=<page>]` 的解析和生成、启动参数与新进程、启动失败回到主线程、已加进列表的方案（full 与只声明 `.Hans` 的五笔版）。
- `native-keys-preserved`、`input-menu`、`shortcut`（菜单项顺序）、`preference-coverage`。
- `scripts/test-macos-native-settings-process.py`：按 `input_method_main.mm` 的源码顺序钉住 `--native-settings` 分支在 Rust 函数表和模式探针之后、AppKit 回退窗口、IMKServer、词库同步和设置同步之前，并且 `ProcessExitGuard` 的判断排除了这个进程。
- `python3 scripts/check-settings-ui-portability.py`，macOS CI 的「Check settings-ui portability」一步。
