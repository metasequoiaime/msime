# Agent Note: msime 全平台 Go 化：只留 libmsime_engine 为 Rust 的最终设计（内部实验）

Status: proposed

## Problem

用户的目标是「nsgo 直接全平台」：msime 在每个平台上都成为 NSGo app，仓库里唯一留下的 Rust 是 libmsime_engine，也就是 `crates/engine-capi`（MPL-2.0，头文件 `crates/engine-capi/include/msime_engine.h`）包着的 `crates/engine`。现在其余的 Rust 都要换成 Go：host-api（111k 行，其中约 55.9k 非测试）、client-services（117k）、client-core（52k）、client-providers（24.0k）、input-runtime（36.6k：src 27.3k，其中非测试 8.3k、测试 19.0k；另有 `examples/` 9.3k，latency-3 的测量工具 `convert_eval`、`rerank_latency` 就在这里）、dict-builder（30k）、mcp-server（14k）、settings-host、host-bridge、script-runtime、clipboard-relay、pack-tool、local-translation、onnx-rerank、host-macos、host-windows、client-base、path-trust、engine-wasm、backend-engine，以及 `apps/desktop/src-tauri`（27.5k）。`platforms/` 和 `apps/harmony` 下没有 `.rs` 文件（`find platforms apps/harmony -name '*.rs'` 结果为 0）。`crates/` 和 `apps/desktop` 之外还有三处 Rust：`fuzz/`、`docs/script-plugin-template`（给插件作者的模板 crate）、`docs/measurements/2026-10-23-*` 下的测量代码片段，归属见第 9 节。如果设计能证明某块必须放进 libmsime_engine，可以例外；engine-capi 加新的 C 函数，仍然算 libmsime_engine。

已有的基础：

- 设置界面已经移植到 NSGo：`apps/settings-nsgo`，设计见同目录的 `2026-11-15-nsgo-settings-migration.md`。它经 JSON dispatcher `msime_client_call` 调 Rust。
- engine-capi 的 Go 绑定在 `nsgo/engine-go` 分支，路径 `crates/engine-capi/go`，module 是 `msime/engine-go`，用 purego 绑了全部 38 个函数，带 20 个测试。这个分支还**没有并进** `nsgo/go-core`。

工作树是 `/Users/e-hu/worktrees/msime-nsgo-gocore`，分支 `nsgo/go-core`，HEAD `0d42ec7`。这是一个 WIP 提交，正文写着「Unverified edits left by an interrupted run」。NSGo 模块缓存记作 `$N`，即 `/Users/e-hu/go/pkg/mod/github.com/nsgo-dev/nsgo@v0.0.0-20261114081444-3f45b10448ad`。

本篇的设计阶段来自一次私有内部实验：六份只读清单、三份候选设计和三位评审，当时只读，没有构建、提交、push，没有提 issue 或 PR，也没有上传。实施阶段本机盘持续低于 50 GB，Rust 和 Go 的编译、测试及生成器都放在远端：平台无关与 Linux 用 `ubuild` 的真实 Ubuntu，Apple 工具链、macOS 录制与 ORT 用 `rbuild` 的 Studio；两机均使用精确 Go 1.27.4，原先 Studio 没有 Go 的限制已经解除。Windows 运行仍需 Windows 机器，`GOOS=windows` 与 Windows GNU 交叉构建不算 Windows 运行验证。经远端生成的文件（头文件、向量、golden expected）只有明确 `--pull` 后才进入本机工作树；各工作包使用独立镜像，同一镜像不并发同步或运行。

## 方案（0. 决策摘要）

### 0.1 结论

1. **app 进程全部用 NSGo + Go。** 范围是设置、引导、资源和账号界面，平台覆盖 macOS、Windows x64/arm64、Linux（GTK ≥ 4.14）、iOS app 和 Android app。HarmonyOS 和 Win7 做不到，见第 5 节。
2. **输入法本体不改成 NSGo，也不改成 Go。** IMK（ObjC++）、TSF TIP 和 Server（C++）、IBus 和 Fcitx5（C++）、iOS 键盘扩展（Swift）、Android `:ime`（Java）、HarmonyOS（ArkTS）这些宿主壳，以及各平台的候选窗和浮层绘制，都继续用原生语言。它们今天本来就不是 Rust，所以这个决定不违背目标。理由见 0.2 的第 1 到第 3 条。
3. **libmsime_engine 要长出一层 runtime tier。** 做法是把 input-runtime、host-api 的逐键那一半、重排器（chinese-ime-lm 和 ONNX）、wasmi 脚本沙箱、OpenCC 表、打字偏好读取器和在线编解码器**整体搬进去**，不重写。新增 C ABI 1.2 共 66 个函数（2.4 节代码块里的 `int32_t msime_engine_*` 声明数，另有 2 个不透明类型），清单在第 2.4 节。所有宿主都在进程内调这一层处理每个按键。
4. **按键路径以外的事全部交给 Go core**（仓库根的 module `msime`，代码在 `core/`）。Go core 只出现在以下三种进程里，**不会以 cgo 的形式进入任何 IME 进程**：
   - 桌面上，每个用户跑一个 `msime-core` 守护进程，CGO_ENABLED=0，经 purego 加载 libmsime_engine。
   - 设置 app 进程内。
   - 移动端，iOS app 内是 c-archive，Android 是 `:core` 绑定服务里的 c-shared。
   
   IME 宿主通过 C++ 写的 `CoreClient`，经本机 IPC 调守护进程。iOS 键盘扩展、TIP 和 HarmonyOS 进程里没有 Go，它们从 libmsime_engine 拿到全部按键能力：直接读写偏好文件、调用在线编解码器、把事件写进 spool 由 Go 收取。
5. **迁移顺序沿用绞杀路线，每个宿主只改一次。**
   1. 先把 runtime tier 在 Rust 内部搬进 libmsime_engine。host-api 改为建在它上面，对宿主不可见。
   2. 设置 app 在现有 `rust.Transport` 这条缝上加按方法路由，逐个方法从 Rust 切到 Go。这一步最早删掉 `crates/settings-host`。
   3. 每个 IME 宿主一次性把按键调用和服务调用都切掉：按键改调 `msime_engine_input_*`，服务改走 CoreClient。
   4. 最后删除 Rust。
6. 新增依赖、许可证和例外平台由用户拍板，问题列在第 10 节。

### 0.2 硬约束（核实过的证据）

1. **NSGo 没有 IME 或扩展宿主目标。** 嵌入目标只有 NSView、GtkWidget、子 HWND、UIView 和 Android FrameLayout（`$N/docs/architecture/embedding.md:9-15`）。WidgetKit 扩展是 SwiftUI 写的，里面不跑 Go（`$N/cmd/nsgo/widgets.go:398-507`，`tool.md:100`）。
2. **NSGo 没有「不抢焦点、能按坐标定位」的窗口。**
   - `PanelOptions` 只有 Width、Height、HideOnBlur 和 Material 四项（`$N/core/window.go:58-66`）；`Window` 没有设置位置的方法（`:215-287`）。
   - macOS 的 NsgoPanel 里 `canBecomeKeyWindow` 返回 YES（`$N/internal/platform/macos/app.go:143-148`）。
   - Windows 的嵌入视图一按下鼠标就 `SetFocus`，后端也不处理 `WM_MOUSEACTIVATE`（`$N/internal/platform/windows/windows.go:1857-1862`）。
   - Linux 忽略窗口位置（`$N/internal/platform/linux/system.go:559-560`）。
   - Windows 和 Linux 上没有面板、托盘，也没有多窗口（`application.md:39`，`roadmap.md:62-73`）。
3. **NSGo 在 darwin、windows、linux 和 android/arm64 上强制 `CGO_ENABLED=0`**（`$N/cmd/nsgo/build.go:581,628,643`，`android.go:40-41`）。purego 在 Android 上只能经 cgo 做 dlopen（`purego@v0.11.3/dlfcn_android.go:20-22`，`$N/docs/roadmap.md:81`），所以 nsgo 构建的 Android Go 进程**加载不了 libmsime_engine**。iOS 走 cgo c-archive（`ios.go:108`，`embed.go:237`）；静态 archive 会删掉 cgo 头文件（`embed.go:250`）。
4. **Go 工具链没有 OHOS 目标**：本机 go1.25.5 的 `go tool dist list` 里没有。NSGo 平台表里也没有 HarmonyOS（`$N/ARCHITECTURE.md:64-74`）。
5. **Win7 跑不了 Go，也跑不了 NSGo。** Go runtime 依赖 `ProcessPrng`（`$GOROOT/src/runtime/os_windows.go:130-131,266-268`），NSGo 依赖 dcomp 和 d2d（`compose.go:46`，`d2d.go:13-15`）。
6. **engine-go 只支持 64 位桌面。** `abi.go` 头注释写的是 struct 镜像只在「the 64-bit desktop targets」上成立；`load_unix.go` 的构建约束是 `//go:build darwin || linux`。x86 Windows 和移动端都需要另做绑定。
7. **逐键工作量远超 engine-capi 的覆盖。**
   - engine-capi 包的是核心 `msime_engine::Session`（`crates/engine-capi/src/session.rs:8-11`），而各宿主走的是 `host-api → input-runtime → msime_engine::host::Session`。
   - engine-capi README 的「不在这个 ABI 里」一节，列的正好是宿主每个键都在用的东西。
   - `dispatch_value`（`crates/host-api/src/lib.rs:4021-4110`）在每个键上依次做：大写锁定改道、候选快捷键、只读守卫、lifecycle、脚本、统计、货币修正、`complete_transition`、`before_commit`，最后把整个 View 序列化成 JSON。
   - 现有实测：引擎 p50 6.55 ms、p95 36.2 ms；重排另加 p95 43.9 ms（`docs/measurements/2026-10-19-runtime-embedding-direct-write/latency-3-new.txt:3-7`）。按键路径上不能再多加一跳 IPC。
8. **这几个进程装不了 Go：**
   - TSF TIP 被注入每个应用，有 x86、x64 和 ARM64EC 构建（`tsf/README.md:25`，`Arm64XDelayLoad.cmake:1`）。它链接并 delay-load host 库（`platforms/windows/tsf/CMakeLists.txt:437-442`）。`platforms/windows/README.md:196` 说「共享库只进入独立 Server」，这句已经过时。
   - Fcitx5 addon 运行在 fcitx5 进程里。
   - iOS 键盘扩展打字时只剩 19–24 MB 余量（`.agents/notes/implemented/bug-fix/2026-11-02-ios-keyboard-reranker-memory.md:7,10`）。
   - HarmonyOS 没有 Go。
9. **iOS 键盘扩展今天会自己改写偏好。** `platforms/ios/SharedUI/core/MetasequoiaInputSessionBridge.swift:76,80` 绑定了 `msime_client_update_preferences` 和 `msime_client_save_preferences`。所以不能让 app 里的 Go 预先生成一份配置交给扩展，否则用户在键盘上切换开关后，配置就过期了。
10. **许可证。** 工作区是 `GPL-3.0-only`（`Cargo.toml:30`）。engine-capi 和 path-trust 是 MPL-2.0（`crates/engine-capi/Cargo.toml:7-8`，`crates/path-trust/Cargo.toml:7-8`）。input-runtime、host-api、script-runtime 和 onnx-rerank 都继承 GPL。
11. **Windows 已有原生面板宿主。** `panels/win7` 用 `MSIME_PANELS_MODERN_WINDOWS` 编出 `msime-client-panels.exe`，切换开关是 `MSIME_WINDOWS_PANEL_HOST=native`（`platforms/windows/README.md:86,594`，`Build-Client.ps1:131`）。Linux 上没有对应的东西：`platforms/linux/src` 里只有 `providers/emoji_request.cpp`、`handwriting_request.cpp` 这类请求辅助代码，以及 `system/PanelInputChannel.h`，面板都在 Tauri 里。这个原生面板宿主今天链接的是 host-api 的导入库（`README.md:594` 的 `-DMSIME_HOST_LIBRARY=...msime_host_api.dll.lib`），手写识别走 Rust 的 `msime_client_windows_handwriting`（调用方 `panels/win7/HandwritingWindow.cpp`，实现在 `crates/host-windows/src/ink.rs` 343 行和 `ink/windows7.rs` 330 行，用 `Windows.UI.Input.Inking` 和 TabletPC COM，见 `crates/host-windows/Cargo.toml`）。
12. **host-api 的调用方不只是 C/C++/ObjC 宿主。** 以下调用方在 Rust 删除时同样要改，原设计没有算进去：
    - **Linux 的 Python 服务**：`platforms/linux/scripts/` 下 `msime-linux-online-provider`（1,465 行）、`msime-linux-voice-provider`（1,455 行）、`msime-linux-setup`（1,725 行）、`msime-linux-clipboard-monitor`（276 行）和 `msime_voice_local.py` 用 ctypes 直接 `CDLL` host 库，调 `msime_client_account`、`msime_client_ensure_anonymous_account_with_agent`、`msime_client_voice_hotword_correct` 等（`msime-linux-online-provider:40-42,114`，`msime_voice_local.py:124-125`）。systemd 单元 `msime-linux-online.service`、`msime-linux-voice.service` 起的就是 Python 的 `msime-linux-provider-session`（`data/*.service.in:6`）。
    - **macOS IMK 里的 Swift 后端**：`platforms/macos/src/backend/*`（约 5.7k 行，含表情 2.4k、云剪贴板、云词库、账号、手写、语音）加 `shared/backend`、`shared/backend-ui`（约 4.3k 行非测试）编进 `MSIMEClientInputMethod`（`platforms/macos/CMakeLists.txt:190-212`），经 `shared/backend/rust/MSIMERustClient.h` 的函数表在 IMK 进程内调 `msime_client_*` 服务导出：函数表共 22 项，macOS IMK 的 Swift 代码实际调到其中 11 个（WP0-C，`shared/contracts/host-api-inventory/exports.json` 的 `swift_function_table`）。这也意味着 macOS 已经有一套原生的面板实现（`2026-11-03-all-native-ui.md` 说 IMK 里有约 1.36 万行 AppKit/SwiftUI 回退）。
    - **iOS 键盘扩展里的服务调用**：扩展 target 编进了整个 `SharedUI` 和 `shared/backend` 的账号、聊天、剪贴板客户端（`platforms/ios/project.yml:299-308`）；扩展自己的源码里有云剪贴板（`KeyboardExtension/Sources/clipboard/KeyboardCloudClipboard.swift`）和走账号的候选释义（`candidate/CandidateTranslationStore.swift` 调 `msime_client_account_gloss`）。`SharedUI` 里还有 `msime_client_cloud_clipboard_e2e`、`relay_cloud_clipboard_exchange`、`mobile_clipboard_history`、`vocabulary_review`、`dictionary_sync`。这些在扩展进程里运行时是否真的被走到 not checked，但都编进去了。
    - **iOS app 与 Android 主进程的原生代码**：`platforms/ios` 有 85 个 Swift 文件、`platforms/android` 有 83 个 Java 文件提到 `msime_client_*`；Android 主进程里的 `HomeActivity`、`OnboardingActivity`、`ResourcePackService`、`UpdateJobService`、`RerankModelJobService` 等经 `NativeClient` 走 `native/client_jni.cpp`（188 个 JNI 入口），72 个 Java 文件调用 `NativeClient.`。设置页以外的这些代码不归 NSGo 设置迁移管。
13. **桌面的音频今天在 Rust 里。** host-api 在桌面目标上依赖 cpal、rubato、kira、symphonia（`crates/host-api/Cargo.toml:42-49`）：麦克风采集（`voice_capture.rs`，Tauri 的语音面板经 `apps/desktop/src-tauri/src/lib.rs` 调用）、按键音、打字旋律、上屏与成就音效和背景音乐（`key_sound/`，macOS `src/input/InputControllerPhysicalKeys.h`、`TypingEffectPanel.h` 和 Linux `src/system/KeySound.h` 在 IME 进程里调 `msime_client_key_sound` 等；Windows 的 `src/` 和 `tsf/` 非测试代码里没有调用，Windows 怎么出声 not checked）。HarmonyOS 的 `native/key_sound_render.cpp`（157 行）只把音效包解码成 PCM，背景音乐由 ArkTS 播放。

### 0.3 关键假设

- **A1：** 维护者有权把 input-runtime、host-api 的逐键代码、script-runtime 和 onnx-rerank 改授权为 MPL-2.0。外部贡献者情况 not checked，由 P0 的 WP0-L 用 `git shortlog` 查证。
- **A2：** 「只剩 libmsime_engine」指的是**装到用户设备上的二进制**。dict-builder 是构建期工具；script-sdk 和 `plugins/script/*` 编译成 wasm，在沙箱里运行。这两类作为例外，由用户确认。
- **A3：** 允许经 purego 或动态链接加载**非 Rust** 的 C/C++ 库，包括 ONNX Runtime、llama.cpp、sherpa-onnx 和 miniaudio。
- **A4：** 每个新增的 Go 依赖都要先经用户确认（第 3.4 节）。

---

## 1. 各平台目标架构

图例：**E** = libmsime_engine（Rust，engine + runtime tier），**core** = Go core，**CC** = C++ `platforms/common/core_client/`。

| 平台 / 进程 | 语言（保留） | 按键路径 | 服务路径 | 候选窗与面板 | 目标链接 |
|---|---|---|---|---|---|
| macOS IMK `MSIMEClientInputMethod.app` | ObjC++，加 IMK 内的 Swift 后端（0.2 第 12 条） | `shared/apple/MSIMEClientSession.mm` 改调 `msime_engine_input_*` | Swift 后端的 `MSIMERustClient.h` 函数表要改为指向一个转发到 CC 的 C shim（方法名与 wire v1 对应关系由 WP0-C 给出），否则 P7 后这些调用没有实现；CC 经 Unix socket 连 `Contents/Helpers/msime-core`，按需 `posix_spawn`，靠 flock 保证单实例 | `CandidatePanel.mm`；菜单栏状态项留在 IMK（`src/input/InputModeStatusItem.mm`） | `libmsime_engine.a` + CC；去掉 `libmsime_host_api.a`（`platforms/macos/CMakeLists.txt:97`） |
| macOS 设置 | NSGo，CGO=0 | 不涉及 | core 在进程内；engine-go 经 purego 加载 `Contents/Frameworks/libmsime_engine.dylib`；重签复用 `packaging/macos/bundle.sh:33-38` | 不涉及 | dylib |
| macOS 面板（表情、手写、屏幕键盘、语音、云剪贴板、云词库、背单词） | Go 宿主 `msime-panels`，CGO=0 | 不涉及 | core 在进程内，或经 IPC 连守护进程（P0 spike 决定） | purego 自建 non-activating NSPanel（`canBecomeKeyWindow` = NO），里面放 `nsgo.NewView`，照 `$N/examples/embed-desktop/host_darwin.go:49-90`；**不用** `desktop.OpenPanel` | dylib |
| Windows TIP `MetasequoiaImeTsf.dll` | C++，x86/x64/ARM64EC | 本地镜像会话改调 `msime_engine_input_*`（今天它用的 27 个导出全都有对应） | **没有 Go，也没有 core IPC**。偏好：今天 TIP 自己读偏好目录（`tsf/HostConfiguration.cpp:21-22` 调 `msime_client_load_preferences`/`try_load_preferences`，`EngineSessionAdapter.cpp:139` 重读后整份交给 `update_preferences`），`runtime-options.json` 只在 Server 首次准备状态目录时写一次（`tsf/HostSessionStart.h:8`）。迁移后改为 `msime_engine_preferences_read` + `msime_engine_input_reload`，与 iOS 扩展同一条路（2.5 节）。遥测和崩溃记录写 spool；`telemetry_begin/clear/consent` 三个导出在 ABI 1.2 里没有对应，consent 由谁判定要在 G6 里补（第 10 节问题 12） | Server 绘制 | delay-load 的目标从 host DLL 换成 `msime_engine.dll`（三种架构各一份） |
| Windows Server `msime-client-server.exe` | C++ | `msime_engine_input_*`；TIP 到 Server 的每键管道不变（`shared/contracts/windows_ipc.h:21-25`） | CC 经 named pipe `\\.\pipe\MsimeCorePipe<后缀>`（DACL 只放当前用户 SID）连 `msime-core.exe`（amd64、arm64），由 Server 拉起 | msimeui D2D；托盘留在 Server | `msime_engine.dll` + CC |
| Windows 面板 | C++ `msime-client-panels.exe`（`panels/win7`） | 不涉及 | CC | `MSIME_WINDOWS_PANEL_HOST=native` 改为默认；手写识别（`msime_client_windows_handwriting`，Rust `host-windows/src/ink*.rs`）用 C++ 在面板宿主里重写，COM/WinRT 调用本来就是 C++ 的长项，不进 Go | `msime_engine.dll` + CC，替换今天链接的宿主导入库 |
| Windows 设置 | NSGo（x64、arm64） | 不涉及 | core 在进程内 + engine-go | 不涉及 | dll |
| Linux IBus `msime-linux-ibus` / Fcitx5 addon | C++ | `msime_engine_input_*` | CC 经 `$XDG_RUNTIME_DIR/msime-client/core.sock` 连 `msime-core`，用 systemd user socket activation 拉起（照 `platforms/linux/data/msime-linux-online.socket`）；没有 systemd 时宿主自己拉起 | `NativeCanvasX11`、`FcitxCanvasPanel`、layer-shell 浮层 | `libmsime_engine.so` + CC |
| Linux 辅助进程（`CMakeLists.txt:240-308` 里共 12 个：dictionary、prepare、cloud-dictionary、cloud-clipboard、online、translation、clipboard、clipboard-capture、handwriting、voice、voice-local、emoji；其中 10 个链接 `msime-ibus-host`；`msime-linux-clipboard`、`msime-voice-local`（dlopen sherpa-onnx 的本地 ASR）和可选的 `msime-linux-clipboard-watch-x11` 也经 `msime-linux-auxiliary-telemetry` 链接 host 库做崩溃和遥测上报（`CMakeLists.txt:225-226,311-319`，WP0-O）） | 链接 `msime-ibus-host` 的 10 个删除；`msime-voice-local`、`msime-linux-clipboard` 和 X11 剪贴板监视器保留为 C++，遥测改为写 spool，去掉对 host 库的链接 | 不涉及 | 合并成 msime-core 的方法；凭据不出 socket 边界（`input-runtime/src/providers.rs:478`） | 不涉及 | 不涉及 |
| Linux Python 服务（`scripts/msime-linux-*`，约 5k 行，0.2 第 12 条） | Python，经 ctypes 调 host 库 | 不涉及 | 由 msime-core 接管：systemd 单元改为起 msime-core（socket activation），Python 的 online/voice provider 删除或改为 CC 的客户端；setup 与 clipboard-monitor 的去留由 P4 决定 | 不涉及 | 不再 `CDLL` host 库 |
| Linux 设置 | NSGo（GTK ≥ 4.14） | 不涉及 | core 在进程内 | 需要定位的面板没有方案（第 10 节问题 5） | so |
| iOS app | SwiftUI 宿主 + NSGo c-archive | 不涉及 | core 和 settings-nsgo 编进**同一个** c-archive（一个进程只能有一个 Go runtime）；engine-go 新增 cgo 静态变体；Swift 经手写的 `//export msime_core_call` 调用。设置页以外直接调 `msime_client_*` 的 Swift 代码（0.2 第 12 条）要逐个改成 `msime_core_call`，工作量算进 P5 | 不涉及 | `libmsime_engine.a` + NSGo archive |
| iOS 键盘扩展 | Swift | `msime_engine_input_*`；偏好用 `msime_engine_preferences_read`/`_patch` 直接读写 App Group 里的 `preferences.json` | **默认没有 Go**。在线、AI、翻译用 E 的 codec，传输用 URLSession；统计、遥测和生词本写 spool；皮肤和插件表读 app 里的 Go 写进 App Group 的 resolved 产物，app 还没运行过时用出厂值。**未解决**：扩展里的云剪贴板（含 E2E v1 与 relay）、走账号的候选释义、AI 聊天客户端（0.2 第 12 条）既不在 E 里也没有 Go，三条路各有代价，见第 10 节问题 10 | Swift/UIKit | 只有 `libmsime_engine.a`（今天是 `-lmsime_host_api`，`project.yml:221-223`） |
| Android `:ime`（`AndroidManifest.xml:64`） | Java | 新的 C JNI shim `crates/engine-capi/jni/msime_engine_jni.c`（属于 E）→ `msime_engine_input_*` | `LocalSocket` 连 `:core`（abstract socket，靠 SO_PEERCRED 校验 uid）；断开期间事件写 `files/core-spool/`，上限 1 MiB | Java | `libmsime_engine.so` |
| Android `:core`（新增，`CoreService`，`android:process=":core"`） | Java 外壳 + Go | 不涉及 | `libmsime_core.so`：`GOOS=android CGO_ENABLED=1 -buildmode=c-shared`，NDK clang，不经 nsgo；经 cgo dlopen 加载 E；持有 `core-owner.lock` | 不涉及 | `libmsime_core.so` + `libmsime_engine.so` |
| Android 设置（NSGo 进程，arm64 CGO=0） | Go | 不涉及 | 新增 `transport_socket.go`，连 `:core`，不碰引擎 | 不涉及 | 不涉及 |
| Android 主进程（`HomeActivity`、`OnboardingActivity`、`ResourcePackService`、两个 JobService 等） | Java | 不涉及 | 今天经 `NativeClient` → `client_jni.cpp` 进 host-api；改为一个 Java 的 `CoreClient`（`LocalSocket` 连 `:core`，与 `:ime` 共用同一份 Java 代码）。`client_jni.cpp` 的 188 个入口按 WP0-C 的分组拆成 E 的 JNI shim 和 `:core` 方法 | 不涉及 | `:ime` 外不再加载 host 库 |
| HarmonyOS | ArkTS + NAPI | `client_napi.cpp` 收窄成只包 E 的函数 | ArkTS 重写服务层（第 5 节）；完成前冻结在 host-api 的发布分支 | ArkTS | `libmsime_engine.so`（`aarch64-unknown-linux-ohos`，`build-native.sh:7-9`） |
| Web（TapTapGo） | wasm | `crates/engine-wasm` 改为依赖 engine-runtime（关掉 `onnx` 和 `scripts`） | 不涉及 | 不涉及 | wasm |
| msime-cloud | Go | 不涉及 | `cmd/msime-backend-engine`：每个请求起一个进程，调 `msime_engine_backend_execute` | 不涉及 | so |
| 开发者 CLI | Go | 不涉及 | `msime-mcp`（官方 go-sdk）、`msime-pack`、`msime-clipboard-relay` | 不涉及 | 按需 |

### 1.1 为什么桌面用守护进程，而不是把 Go 嵌进 IME 进程

- **隔离。** 服务代码里一次没 recover 住的 panic 不会带崩打字进程。守护进程挂了，宿主照常打字：配置来自文件，按键在进程内。在线行暂时不出现，事件先写进 spool。
- **单一所有者。** WebDAV 调度器（今天在 IMK 和 Fcitx5 进程里，`client-services/src/dictionary_webdav_scheduler.rs:1`）、遥测上传、更新检查和 llama.cpp 本地翻译都搬出 IME 进程。本地大模型的内存不再算在输入法头上。
- **工具链。** 不需要用 llvm-mingw 或 zig 编 Go c-shared 再让 MSVC 编的 Server 去加载，也不用往 fcitx5 里塞一个 Go runtime。
- **Linux 简化。** 七个 provider 辅助进程合成一个。

代价是多了生命周期管理：按需拉起、单实例、重连、超时降级，第 3.5 节有规则，第 7 节有混沌测试。iOS 扩展和 HarmonyOS 没有守护进程可连，按 0.1 第 4 条处理。

### 1.2 Android 为什么用 `:core`

NSGo 设置进程加载不了 E（0.2 第 3 条）。由一个用 cgo 构建的 `:core` 统一持有 E 和全部服务，设置进程和 `:ime` 都经 socket 连它，就能在不改 NSGo 的前提下绕开这个阻断。今天 `:ime` 和设置之间靠文件锁协调的多进程写入，也因此收拢成一个所有者。

`:ime` 在 `onCreate` 时用 `BIND_AUTO_CREATE` 绑定 `:core`，让 `:core` 继承输入法的优先级。周期同步沿用现有的 JobScheduler 服务（`AndroidManifest.xml:59-61`），在 job 里绑定 `:core`。`:core` 的内存（估计 20–40 MB，没有实测）和被系统回收的频率由 P0 在低端机上实测；实测不过的退路见备选方案。

---

## 2. libmsime_engine：留下什么、并入什么、新增哪些 C 函数

### 2.1 最终的 Rust crate

| crate | 许可证 | 内容 |
|---|---|---|
| `crates/engine` | MPL（不变） | 核心引擎，不改；golden 测试原样保留 |
| `crates/path-trust` | MPL（不变） | 引擎依赖它（`crates/engine/Cargo.toml:21`）；Go 另写一份约 280 行的移植 |
| `crates/engine-runtime`（新） | MPL（前提是 A1） | 来源分四部分，见下 |
| `crates/engine-capi` | MPL | 新增 `src/input.rs`、`src/codec.rs`、`src/host_ops.rs`、`src/support.rs`，以及 `jni/msime_engine_jni.c`；用 cbindgen 重新生成 `include/msime_engine.h`；ABI 升到 1.2，**只增不改**，原有 38 个函数和 SONAME 主版本不变；crate-type 仍是 cdylib + staticlib + rlib（`Cargo.toml:21`） |
| `crates/engine-wasm` | 例外（问题 4） | 依赖 engine-runtime；删掉 `src/host.rs` 里重复实现的 1.6k 行排序胶水 |

`crates/engine-runtime` 的四部分来源：

- **从 input-runtime 搬入**：`runtime.rs`、`multilingual.rs`、`glide_selection.rs`、`runtime/jianpin_slash.rs`、`transform.rs`、`types.rs`。`providers.rs` 不搬，交给 Go。
- **从 host-api 搬入**：
  - `dispatch_value` 的每键顺序（`lib.rs:4021-4110`）、`lifecycle.rs`、`complete_transition`、caps-lock 标点改道、`candidate_shortcut`、只读守卫、货币修正、`before_commit`。
  - `HostSession::update`、`apply_pending` 和 `into_engine_options`（`lib.rs:844-1534,2467`）中「偏好字段 → EngineOptions」这一半。
  - 重排挂载（`ffi.rs:610-1048`，`lib.rs:2646-2719`），`SENTENCE_MODELS` 和 `RERANKERS` 进程缓存，以及低内存门控（`ffi.rs:483,765`）。
  - settled 重排（`ffi/settled.rs`）。
  - sans-IO 的在线编解码器：Google、自定义和 OpenAI 兼容的候选请求；自定义、腾讯 TC3、牛译 md5、阿里云 ACS3、AI 和 learned 翻译；Doubao 鉴权与帧。来自 `ffi/translation.rs`、`ffi/providers.rs` 和 client-core/translation。
- **从 client-core 和 client-base 拆出、按键路径要用的小块**：`punctuation`、`is_bounded_text`、`MAX_CANDIDATE_PAGE_SIZE`、`TouchKeyboardLayout`、`character_width`、`chinese_conversion`（OpenCC 表）。拆完以后，input-runtime 对 client-core 的依赖就断了。
- **新写的模块**：`prefs_reader`（2.5 节）、`spool`、`host_support`。
- **feature**：
  - `onnx`：吸收 onnx-rerank 的 1,219 行。不放进 engine crate，这样引擎仍能编成 wasm，符合 `2026-11-01-candidate-scorer-boundary.md` 的初衷。
  - `scripts`：吸收 script-runtime 的 3.3k 行非测试代码，以及 host-api `scripts/*` 的 1.9k 行。只在桌面开启。

### 2.2 为什么这些必须进库

下面每一项都对应一个跑不了 Go，或者不能为每个键多跳一次 IPC 的场景：

| 部分 | 理由 |
|---|---|
| 每键编排与 lifecycle | TIP、Fcitx5、iOS 扩展和 HarmonyOS 每个键都要用；`docs/ARCHITECTURE.md:82` 禁止各宿主重复实现组字规则 |
| 重排与 ONNX | 实现的是 `CandidateScorer`，在 beam search 里被调用，预算 p95 ≤ 10 ms（`crates/engine/src/ordering.rs:45-82`）；iOS 和 HarmonyOS 静态链接 ORT（`platforms/ios/build-native.sh:24,37`，`platforms/harmony/build-native.sh:28-40`） |
| wasmi 脚本 | `candidates` 和 `before_commit` 在 dispatch 里同步执行（`msime_client.h:1343-1346`），跑在 IMK 和 Fcitx5 这类非 Go 进程里；确定性 fuel 是沙箱唯一的硬上限（`script-runtime/src/limits.rs:3-25`），wazero 没有等价机制；改变计量会使已发布插件的通过或陷入结果发生变化 |
| OpenCC | 键路径（multilingual）、backend-engine 和 Go 服务需要同一份分词结果 |
| `prefs_reader` 与 `preferences_patch` | iOS 扩展和 HarmonyOS 会自己改偏好（0.2 第 9 条），而且没有 Go |
| 在线编解码器 | iOS 扩展、HarmonyOS 和 TIP 本地回退需要实时的云、AI 和翻译行。Go 也通过 engine-go 调同一份实现，这样 Go、Swift 和 ArkTS 都不用再写一遍；HarmonyOS 需要用 ArkTS 重写的面也因此缩小 |
| spool | 没有 Go 的进程要把统计和遥测交给 Go |
| 词库与学习的冷路径 | Go 不许直接打开引擎的 SQLite（第 3.3 节） |

### 2.3 线程与状态

- `msime_engine_input` 句柄绑定创建线程，跨线程调用和释放返回 `MSIME_ENGINE_WRONG_THREAD`；会话含非 `Send` 的提供者和脚本状态，线程绑定是正确性要求，依据见 10.3。进程注册表只存 owner 和待刷新标志，实际会话驻留 owner 的 TLS；重入借用失败返回 `MSIME_ENGINE_BUSY`，panic 后句柄仅能由 owner 释放。
- 引擎有按线程缓存的数据：`engine/src/host/glosses.rs:55,72`，`user_dictionary/journal.rs:178`，`lattice/decode.rs:241`，`lattice/ngram.rs:615`，`ime/personal_rerank.rs:535`。同一会话固定线程也保持缓存命中；`msime_engine_release_gloss_caches` 只清理调用线程的缓存，与今天 `ffi/session.rs:442-446` 的行为一致。全局 flush 为其他线程和忙句柄标记待刷新，由下一次 owner 调用处理，不能解引用其他线程的会话或作废未指定句柄的借出视图。
- Go 侧由 engine-go 给每个会话开一条专用 worker，用 `runtime.LockOSThread` 钉住。
- 进程级状态：模型缓存、脚本开关和 spool 写线程进库；账号、社区、下载、WebDAV 调度等注册表全部归 Go。

### 2.4 新增 C 函数清单（ABI 1.2）

约定沿用 v1：

- 返回 `int32_t` 的 `MSIME_ENGINE_*` 状态码。
- 输入是借用的 `(ptr,len)`。
- 热路径输出借用的结构体，不走 JSON；冷路径用 JSON，结果字符串用现有的 `msime_engine_string_free` 释放。
- 每个结构体第一个字段是 `struct_size`。

G8 双拼校验沿用 `settings-host/src/settings.rs` 的 `ProfileParams` 与原校验器：typed-valid 的大配置也返回结构化问题，不复用偏好补丁的 1 MiB 总长度限制。P2-55 的两条真实差分已证明原实现接受大 ASCII 键，以及经 Go JSON HTML 转义后超过 1 MiB 的键；新接口提前拒绝会把 `invalid_key` 变成 `engine_error`。C ABI 回归同时核对大配置的原校验结果逐字节相等，以及无效输入不改输出；词库租约保留独立的小请求限制。G5 表与脚本描述也按各自字段和资源预算限制，不能因共用 JSON 读取器而继承偏好文档的上限。

新增视图和候选的类型名为 `msime_engine_input_view_data`、`msime_engine_input_candidate_data`，函数名仍为 `msime_engine_input_view`、`msime_engine_input_candidate`。C 的 typedef 与函数共用命名空间，二者不能同名；只改这两个尚未进入正式生成头的新类型，不改布局、函数符号或旧类型别名。生成头同时经过 C11 和 C++17 编译，CMake 示例在存在 C++ 编译器时将整头作为 C++ 对象编译；不能全局改成只生成 struct tag，那会删除既有 C typedef。

`host_json`、`paths`、`host`、`resolved`、`resolved.language_dictionaries`、`resolved.collocation_models` 都是对象；`spool`、`typing_effect` 可省略或为 `null`，有值时仍是对象。serde 结构体默认也接受位置数组，边界先检查这些位置的形状，再从原文 typed decode，保留结构字段重复键的拒绝语义；不能借形状校验收窄 `preferences.doc` 中的原始偏好数据。

```c
/* ---- G1 input session (hot path; replaces create/character/punctuation/command/key/select*/view/focus/set_*/update_preferences) ---- */
typedef struct msime_engine_input msime_engine_input;
int32_t msime_engine_input_new(const char *host_json, size_t len, msime_engine_input **out);
int32_t msime_engine_input_new_with_tables(const char *host_json, size_t len, const char *tables_json, size_t tables_len, msime_engine_input **out); /* 同一 G5 表形状，在 Runtime::new 前安装；表载荷与 host_json 的限制分开 */
  /* host_json: {api_version:1, paths, preferences:{doc:envelope}|{dir:absolute_path}, edition?,
     surface:"desktop|touch", host?, resolved?, spool?, statistics:bool, typing_effect?}; options come from prefs_reader (2.5) */
int32_t msime_engine_input_free(msime_engine_input *);
int32_t msime_engine_input_reload(msime_engine_input *, const char *prefs_doc, size_t len); /* NULL = reread preferences_dir */
int32_t msime_engine_input_reload_resolved(msime_engine_input *);                          /* skins/tables/scripts from resolved_dir */
int32_t msime_engine_input_key(msime_engine_input *, const msime_engine_key_event *, msime_engine_input_result *);
  /* kind CHAR|PUNCT|PUNCT_ASCII|KEYCODE|TOUCH; UTF-32 codepoint (lifts v1's ASCII-only limit); modifiers, caps_lock,
     context_before, touch x/y; merges character/punctuation/punctuation_with_context/key/touch_character */
int32_t msime_engine_input_command(msime_engine_input *, uint32_t command, msime_engine_input_result *);
  /* msime_client.h:960-982 numbering incl. paging 100-106, FINISH 9, segment moves 12-14, 19, 20 */
int32_t msime_engine_input_select(msime_engine_input *, uint64_t generation, uint32_t index, uint32_t op, msime_engine_input_result *);
  /* op SELECT|SELECT_ANY|PIN|REMOVE|FIX_POSITION|CLEAR_POSITION */
int32_t msime_engine_input_select_edge(msime_engine_input *, uint64_t generation, uint32_t edge, msime_engine_input_result *);
int32_t msime_engine_input_view(msime_engine_input *, msime_engine_input_view_data *);                      /* borrowed until next call */
int32_t msime_engine_input_candidate(msime_engine_input *, uint64_t generation, uint32_t index, msime_engine_input_candidate_data *);
int32_t msime_engine_input_candidates_json(msime_engine_input *, uint32_t start, uint32_t count, char **out); /* all_candidates/candidate_range */
int32_t msime_engine_input_view_json(msime_engine_input *, char **out);  /* byte-identical to today's View JSON (lib.rs:4097) */
int32_t msime_engine_input_set_mode(msime_engine_input *, uint32_t mode, int64_t value);
  /* CHINESE_PUNCT, PAIRED_PUNCT, PUNCT_LOCK, ENGLISH, WIDTH, MULTILINGUAL, NINE_KEY, KEY_GRID, CAPS_LOCK, PAGE_SIZE,
     PRIVATE_SESSION, DISPLAY_PAGE */
int32_t msime_engine_input_focus(msime_engine_input *, const msime_engine_field *, msime_engine_input_result *);
  /* FOCUS|BLUR|ACTIVATE|DEACTIVATE|TRAITS, lifecycle opt-in; ordering contract of msime_client.h:1313-1342 */
int32_t msime_engine_input_reset_cache(msime_engine_input *);
int32_t msime_engine_input_take_events(msime_engine_input *, char **out_json); /* lifecycle events, wordbook candidates */
/* msime_engine_input_result{struct_size, status_flags(handled, allows_fallback, view_changed), commit, commit_cursor_suffix,
   preedit, caret, generation, facts{counts_as_typing, selected_position, efficiency_rank, tail_chars, sound_cue,
   typing_effect, commit_source}} */

/* ---- G2 touch / mobile / context text ---- */
int32_t msime_engine_input_set_key_geometry(msime_engine_input *, const char *json, size_t len);
int32_t msime_engine_input_glide(msime_engine_input *, const msime_engine_glide_point *pts, size_t n, msime_engine_input_result *);
int32_t msime_engine_input_grid_key(msime_engine_input *, uint32_t key, uint32_t op, msime_engine_input_result *); /* KEY|HELPCODE */
int32_t msime_engine_input_nine_key(msime_engine_input *, uint32_t op, const char *arg, size_t len, msime_engine_input_result *);
  /* CHOOSE_SPELLING|SET_FILTER */
int32_t msime_engine_input_smart_punctuation(msime_engine_input *, uint32_t op, const char *ctx, size_t len, msime_engine_input_result *);
int32_t msime_engine_input_balance_paired(msime_engine_input *, const char *after, size_t len, msime_engine_input_result *);
int32_t msime_engine_input_english_completions(msime_engine_input *, char **out_json);
int32_t msime_engine_cross_commit_spacing(const char *req, size_t len, char **out);
int32_t msime_engine_language_cycle(const char *req, size_t len, char **out);

/* ---- G3 online / cloud / AI / translation seam; generation checks stay inside ---- */
int32_t msime_engine_input_pending_query(msime_engine_input *, uint32_t kind, char **query_json); /* CLOUD|AI|TRANSLATION|GLOSS|VOICE; no URLs, no secrets */
int32_t msime_engine_input_set_ai_credential(msime_engine_input *, const char *token, size_t len); /* 仅会话内存、绑定 endpoint；空文本清除，变化使旧 AI 查询失效 */
int32_t msime_engine_input_apply_online(msime_engine_input *, uint64_t generation, uint32_t kind, const char *json, size_t len,
                                        msime_engine_input_result *);
  /* merges apply_online_candidates/apply_cloud_response/resolve_online_candidates/apply_translations/voice_apply */
int32_t msime_engine_input_clear_online(msime_engine_input *, uint32_t kind, msime_engine_input_result *);
int32_t msime_engine_codec_request(uint32_t provider, const char *provider_json, size_t plen, const char *query_json, size_t qlen,
                                   char **request_json);  /* sans-IO: {method,url,headers,body_b64}; signing included */
int32_t msime_engine_codec_parse(uint32_t provider, const char *provider_json, size_t plen, const char *body, size_t blen,
                                 char **rows_json);
int32_t msime_engine_e2e_drive(const char *request_json, size_t len, char **step_json); /* 有状态 E2E 的 start/resume，不做 HTTP 或持久化 */
int32_t msime_engine_e2e_keystore(const char *request_json, size_t len, char **result_json); /* 不透明密钥串的有效性与存储身份冲突检查 */
  /* provider: GOOGLE, CUSTOM_ONLINE, AI, TR_CUSTOM, TR_TENCENT, TR_NIUTRANS, TR_ALIYUN, TR_AI, TR_LEARNED,
     DOUBAO_AUTH, DOUBAO_START, DOUBAO_AUDIO, DOUBAO_DECODE */

/* ---- G4 rerank ---- */
int32_t msime_engine_rerank_mount(const char *spec_json, size_t len);   /* process-wide defaults: {rerank_models?, settled_model?}; 120 MiB gate remains inside */
int32_t msime_engine_rerank_unmount(void);
int32_t msime_engine_input_settled_start(msime_engine_input *, msime_engine_settled_result *);
int32_t msime_engine_input_settled_poll(msime_engine_input *, uint64_t token, int32_t accept, msime_engine_settled_result *);
int32_t msime_engine_input_settled_rerank(msime_engine_input *, msime_engine_settled_result *);  /* synchronous, Win/Linux */

/* ---- G5 host-fed tables and scripts ---- */
int32_t msime_engine_input_tables_set(msime_engine_input *, const char *json, size_t len); /* command tables, phrases, mentions, symbol sets */
int32_t msime_engine_scripts_enable(int32_t enabled);                                    /* feature "scripts", desktop only */
int32_t msime_engine_input_scripts_set(msime_engine_input *, const char *packs_json, size_t len); /* grants resolved by Go */
int32_t msime_engine_script_run(const char *pack_dir, size_t dlen, const char *events_jsonl, size_t elen, char **out_jsonl); /* msime-pack run */

/* ---- G6 event spool (replaces in-dispatch statistics writes, EFFICIENCY_QUEUE lib.rs:4164-4214, IME telemetry) ---- */
int32_t msime_engine_spool_open(const char *dir, size_t len);       /* JSONL segments, temp+rename; consumed by Go/ArkTS */
int32_t msime_engine_spool_record(uint32_t kind, const char *json, size_t len);
int32_t msime_engine_spool_flush(void);

/* ---- G7 support for processes without Go ---- */
int32_t msime_engine_preferences_read(const char *dir, size_t len, char **doc_json);  /* lock-less when the dir is read-only */
int32_t msime_engine_preferences_patch(const char *dir, size_t len, const char *merge_patch, size_t plen,
                                       uint64_t expected_revision, uint64_t *new_revision);
  /* envelope only: {format_version,revision,preferences}; top-level merge patch; unknown keys kept; preferences.lock + temp+rename;
     no defaults, no migrations */
int32_t msime_engine_quiesce_state(const char *dir, size_t len, int32_t *quiesced);  /* .msime-dictionary-quiesce two-line protocol */
int32_t msime_engine_typing_fields(char **out_json);  /* typing-fields schema + version, for Go parity tests */

/* ---- G8 engine cold paths for Go core (JSON in/out) ---- */
typedef struct msime_engine_lease msime_engine_lease;
int32_t msime_engine_lease_acquire(const char *paths, size_t, uint32_t mode, uint32_t timeout_ms, msime_engine_lease **); /* SESSION|READ_ONLY|MAINTENANCE */
int32_t msime_engine_lease_release(msime_engine_lease *);
int32_t msime_engine_dictionary_request(const char *paths, size_t, const char *req, size_t, char **out);
  /* list, edit_batch, entries, entries_for_kind, validate, import(SCEL|RIME|TEXT), hans_entries, scel_text, state_revision,
     flush_personal_learning, user_words_mirror, personal_sync, collections, common_phrases, snapshot_version/inspect */
int32_t msime_engine_dictionary_state_export(const char *paths, size_t, msime_engine_lease *, const char *dest, size_t);
int32_t msime_engine_dictionary_state_merge(const char *paths, size_t, msime_engine_lease *, const char *src, size_t, char **report);
int32_t msime_engine_learning_export(const char *paths, size_t, msime_engine_lease *, const char *dest, size_t);
int32_t msime_engine_learning_merge(const char *paths, size_t, msime_engine_lease *, const char *src, size_t, char **report);
int32_t msime_engine_snapshot_stage(const char *paths, size_t, const char *src, size_t, char **token);
int32_t msime_engine_snapshot_activate(const char *paths, size_t, const char *token, size_t);
int32_t msime_engine_snapshot_discard(const char *paths, size_t, const char *token, size_t);
int32_t msime_engine_prepare_host(const char *req, size_t, char **out);
  /* prepare_options / open_prepared_options_for / merge_downloaded_wubi_dictionary / refresh_host */
int32_t msime_engine_gloss_request(const char *paths, size_t, const char *req, size_t, char **out);
  /* candidate glosses, pronunciation, breakdown, english_completions_request, format_translation_gloss, translation_gloss_save */
int32_t msime_engine_emoji_catalog(const char *req, size_t, char **out);
int32_t msime_engine_handwriting(const char *req, size_t, char **out);              /* engine/src/handwriting */
int32_t msime_engine_shuangpin_tables(const char *req, size_t, char **out);         /* key hints, zero initials, nine-key layout, builtin table, custom check, helpcode schemas */
int32_t msime_engine_convert_chinese(uint32_t variant, const char *s, size_t, char **out); /* S2T|S2TW|S2TWP|T2S */
int32_t msime_engine_hanzi_to_pinyin(const char *s, size_t, uint32_t flags, char **out_json);
int32_t msime_engine_validate(uint32_t kind, const char *s, size_t, char **out_json);
  /* PLUGIN_ARGUMENT|COMMAND_TEMPLATE(strftime)|HELPCODE_TABLE|PHRASE_TABLE|WORDBOOK|SYMBOL_SET — same parsers as the engine */
int32_t msime_engine_backend_execute(const char *req, size_t, const char *resources, size_t, const char *scratch, size_t, char **out);
int32_t msime_engine_release_gloss_caches(void);   /* calling thread only */
```

共 66 个函数（原稿正文写 63、决策摘要写约 55，按代码块重数为 66）。宿主今天调用的 `msime_client_*`（301 个导出，另有 2 个 inline 辅助函数，WP0-C 计数）分四组归宿：

- A 组：会话和按键，约 75 个，收进 G1–G5。
- B 组：引擎支撑、不依赖会话；C 组：宿主准备与资源。两组收进 G7、G8 和 codec。
- D 组：纯服务，全部交给 Go。

逐个导出的归属表由 WP0-C 生成，写进 `shared/contracts/host-api-inventory/exports.json`，作为 P1 的输入。

G3 的 `generation` 原样取对应 pending 查询：CLOUD/AI 是核心在线查询代次，TRANSLATION/GLOSS 是候选页代次，VOICE 是独立 token，不能用统一 View 代次替代。待发查询只暴露查询身份和配置摘要，不暴露 endpoint、凭据或 HTTP 描述符。`cloud_response` 回包必须携带调用方原有的 `provider_json` 对象，校验其摘要与原查询一致后，用旧配置的既有 codec 先解析并缓存，再让原 P26 检查能否应用；其他回包模式禁止该字段并保留当前配置检查。有效 G1 句柄可为旧 provider 留缓存，已释放句柄先拒绝；旧宿主在未知句柄下仍可解析缓存的无会话行为由后续 `codec_parse` 承接，不计作本组已完成。VOICE 交回原始识别文本和当前视图，不能声称旧入口提供了完整的语音提交元数据。

**过渡期规则：一个进程只有一份引擎。** P1 到 P4 之间，`libmsime_host_api` 和 `libmsime_settings_host` 依赖 engine-runtime 和 engine-capi 的 rlib，**同时导出** `msime_client_*` 和 `msime_engine_*`。engine-go 在过渡期里把 `MSIME_ENGINE_LIB`（engine-go README 的测试变量；生产代码由 `core/engine` 传绝对路径给 `msimeengine.Open`）指向同一个文件，宿主在一次迁移中途也只链接这一个库。iOS app 在过渡期里同理：engine-go 的 cgo 静态变体（2.6 节）不能再链一份 `libmsime_engine.a`，而要解析到 app 已经链接的 `libmsime_host_api.a` 里转出的 `msime_engine_*`；两个 Rust staticlib 同进一个 Mach-O 会带两份 Rust std 和两份 rusqlite 打包的 SQLite（`platforms/ios/project.yml:221` 的注释已经记过一次 SQLite 链接顺序事故），由 WP0-E 验证。

双导出机制由 `scripts/test-dual-export.sh` 检查实际动态导出表与静态符号表：引擎符号与同次构建的 engine-capi 完整集合一致，旧客户端与设置入口与固定 `4384f7f2` 基线一致，Windows/Unix 声明先按目标预处理。机制已在 Linux dev/release、Windows GNU dev、macOS dev/release 和带 ONNX 的 iOS 真机架构 release 静态库上通过；Windows GNU 只是交叉构建及导出表检查。每次新增引擎入口后还要对当前接口集合重跑，旧版本的符号数量不能代替新增入口验证；Android release 矩阵和设备运行分别记录实际终态。

### 2.5 打字偏好的单一来源

- 新建 `shared/contracts/preferences/typing-fields.json`，每一项是 `{key, type, default, engine_option, surfaces}`。它覆盖 `HostSession::update` 和 `into_engine_options` 读到的全部字段（`EngineOptions` 约 89 个，`engine/src/host/options.rs:58`）。
- Rust 侧由 `engine-runtime/build.rs` 从它生成 `prefs_reader` 的字段表；Go 侧用 `go generate` 生成 `core/prefs/typing_gen.go`。Rust 门禁 `scripts/test-typing-fields-parity.py` 检查字段读取与表的登记；Go 门禁 `scripts/test-go-typing-fields.py` 在临时目录生成并逐字节比较，不改工作树。普通 Rust 契约检查缺少精确 Go 工具链时明确跳过，Go 验证阶段必须使用 `--require-go`。Go 的 79 个访问器中 72 个保留已有业务类型、7 个保留原始 JSON；元数据带 `engine_option`、`surfaces` 和 12 个读时迁移标记，工厂默认值不从生成物反写。
- 库只读打字子集。完整 schema、恢复、写入时的规范化（如切换热键的别名归一，`client-core/src/preferences.rs:6535`）都只在 Go 里有。没有 Go 的进程写偏好时用 `msime_engine_preferences_patch`，它只认信封、不认字段，所以 schema 的所有者仍然只有 Go 一个。
- **但「读」不能只认字段表，原设计漏了两件事：**
  1. **出厂默认值依赖 edition。** 等于出厂值的字段不落盘（4.1 第 3 条），而出厂值随 edition 变：`shared/contracts/editions.json` 每个 edition 都有 `default_scheme` 和 `preference_defaults`（例如五笔版的 `wubi_mixed_pinyin = true`，`client-core/src/edition.rs:36,654`）。没有 edition 信息的 `prefs_reader` 读不出五笔版用户的方案。所以 typing-fields.json 的 `default` 要允许按 edition 和平台给值，`host_json` 里带 edition id，E 嵌入 editions.json 的打字子集（或由 Go 写一份 resolved 默认值进 resolved_dir，app 没运行过时用 E 嵌入的那份）。
  2. **读时迁移。** Rust 今天在读的时候迁移，而且其中有打字字段：`keyboard_reranker_migrated`、`smart_punctuation_migrated`、`translation_ai_migrated`、退役的触屏方案（`preferences/tests.rs:5620,7603,7948`）、Android 键位迁移（`preferences.rs:6345`）。没有 Go 的进程读到旧文档时要得到和 Go 相同的值，所以 typing-fields.json 里每个受迁移影响的字段要带 `read_migrations`，由 `prefs_reader` 执行同一份规则；parity 门禁对 `client-core/tests/fixtures/released-preferences/` 的 6 份文档逐份比较 Rust、Go 两边读出的打字子集。
- **TIP 的偏好来源要按代码更正。** 原设计写「TIP 照旧消费 runtime-options.json，能不能读偏好目录 not checked」，实际 TIP 今天就自己读偏好目录：`tsf/HostConfiguration.cpp:21-22` 调 `msime_client_load_preferences`/`try_load_preferences`，`EngineSessionAdapter.cpp:139` 定时重读后把整份快照交给 `update_preferences`；`runtime-options.json` 只在 Server 首次准备状态目录时写一次，此后不改（`tsf/HostSessionStart.h:8`）。所以 TIP 改走 `msime_engine_preferences_read` + `msime_engine_input_reload`，与 iOS 扩展同路，不需要 Go 生成的 typing 子集文件。
- **Linux 的 IBus 和 Fcitx5 只读 `runtime-options.json`**（偏好和已安装皮肤目录都只从这份文档来，上限 16 KiB，`client-services/src/linux_runtime_options.rs:3`）。迁移后由 Go 的 `prefs/runtimeopts` 生成，字节规则不变；Linux 宿主是否也改走 `prefs_reader` 由 P4 决定，两条路不能同时存在。

### 2.6 engine-go 的扩展

- 把 `nsgo/engine-go` 分支并进来（WP0-A）。为 G1–G8 补上绑定。
- 新增 cgo 变体 `load_cgo.go`（`//go:build cgo && msime_engine_static`），iOS 用静态链接，Android `:core` 用动态链接。
- purego 变体仍然是桌面默认，只支持 64 位。**x86 Windows 不跑 Go。** TIP 的 x86 构建只需要 i686 的 `msime_engine.dll`。如果产品还在发 32 位 Windows 操作系统的版本（not checked），那里就没有 msime-core，见第 10 节问题 3。

---

## 3. Go core

### 3.1 模块布局

`//go:embed` 够不到模块目录之外的文件，而 Go 需要嵌入 `shared/contracts/editions.json`（今天 Rust 在 `edition.rs:19` 引用它）和 `resources/*.lock.json`（`resource_packs.rs:26-353`）。所以 **`go.mod` 放在仓库根**，module 名 `msime`，go 1.26.0，和 settings-nsgo、engine-go 一致。`go.work` 用 `use` 纳入 `.`、`./apps/settings-nsgo` 和 `./crates/engine-capi/go`；嵌套的模块会自动被排除在根模块之外。根模块要覆盖整个仓库，`./...` 会走进 `node_modules/`（pnpm 工作区，`pnpm-workspace.yaml`）、`target/` 和 `packages/*/dist`，npm 包里带 `.go` 文件并不少见；所以根 `go.mod` 用 `ignore` 指令排除这些目录（go 1.25 起支持，本机工具链 `src/cmd/vendor/golang.org/x/mod/modfile/rule.go:543` 里有这个指令）。

```
go.mod  go.work
core/
  base/{storage,filelock,pathtrust,boundedio,text,calendar}  # client-base + path-trust port; same lock files and kinds
  base/sjson/        # serde_json-compatible encoder (4.2)
  engine/            # wraps msime/engine-go: per-session locked worker, lease RAII, purego|cgo backends
  wire/              # wire contract v1: Method/Describe/Envelope, registry (Handle/HandleJob), events ring, jobs, host RPC (grown from rusttest.go)
  router/            # transition only: per-method rust|shadow|go; MSIME_CORE_ROUTE=method=rust override; generated switches
  ipc/               # u32-LE length-prefixed JSON frames; UDS/named pipe/abstract socket server; peer uid/SID check; Go client
  owner/             # core-owner.lock election for background schedulers
  prefs/ prefs/runtimeopts/ prefs/authority/ prefs/settingsdoc/
  edition/ resources/ theme/ hostsurface/ keychord/ panels/ oobe/
  account/{client,session,storage,anonymous,signin,chat,cloudsync,devices}
  cloud/{clipboarde2e,learninge2e,dictsync,clipboardlog,snapshotqueue}
  dictionary/{personal,collections,quiesce,webdav,scheduler,updates}
  clipboard/{history,relay,webdav}
  skin/{catalog,community,sync,aijob,library,trial,image,webpanim}
  plugins/{pack,import,authoring,community,mentions,scriptgrants}
  providers/{online,ai,translation,voice,credentials,localmodels,resourcepacks}   # transport + credentials; codecs via engine
  netx/{proxy,roots}
  telemetry/ stats/ vocabulary/ phrases/ notices/ update/ diagnostics/ worldclock/
  spool/             # consumer of event-spool/v1
  resolved/          # writes resolved-skin/v1 and resolved-tables/v1 for processes without Go
  localtranslate/    # purego -> libllama (desktop only)
  platform/{macos,windows,linux}   # settings-host, host-macos, host-windows and Tauri non-UI glue
  svc/               # method table: wire v1 names -> handlers; dispatch.describe (abi 3, dispatch 1)
  cabi/              # cgo builds only: //export msime_core_init/call/string_free/set_event_sink/shutdown
cmd/
  msime-core/            # desktop daemon (CGO=0)
  msime-core-android/    # c-shared for :core (cgo + NDK)
  msime-core-bridge/     # same stdio protocol as crates/host-bridge, for differential tests
  msime-panels/          # macOS panel host
  msime-pack/ msime-mcp/ msime-backend-engine/ msime-clipboard-relay/
platforms/common/core_client/   # C++17 IPC client: Envelope call(method, json, timeout), spawn-on-demand, degrade on timeout
platforms/common/keysound/      # miniaudio renderer lifted from platforms/harmony/native/key_sound_render.cpp
```

### 3.2 部署形态

1. **桌面守护进程** `msime-core`：CGO=0，engine-go 用 purego。
2. **设置 app**：`apps/settings-nsgo` 直接 import `msime/core/svc`，core 在进程内跑；在 iOS 上编进同一个 c-archive。
3. **Android**：`libmsime_core.so`（c-shared）放在 `:core` 里。
4. **CLI**：见第 3.1 节布局里的 `cmd/`。

`cabi` 和 engine-go 的 cgo 变体是**唯一允许 `import "C"` 的地方**。其余包都必须在 CGO=0 和 cgo 两种模式下都能编译，CI 两种都跑。

`core/svc` 的引擎依赖必须是只含 Go 数据类型的轻量接口，由需要原生库的启动边界显式适配和注入，不能在公共 `Deps` 里直接暴露 `*core/engine.Engine`。P2-55 的真实 Android/arm64 `CGO_ENABLED=0` 编译已证明：具体类型会把 engine-go 的 purego 动态加载器带进 Android NSGo 设置应用，报缺少 `cgo.Dlopen`、`Dlsym` 和 `Dlclose`；同一命令在 6a5 基线通过。Android 设置应用仍使用宿主通道，不能为公共依赖增加假的加载器或改成隐式打开引擎。双拼端口使用现有偏好类型和原始 JSON 结果，原生类型转换留在启动适配器。

### 3.3 进程内规则

- **Go 进程里绝不直接打开引擎的 SQLite 或 `.dat` 文件**，所有引擎数据都经 G8 访问。原因是同一进程里会出现两份 SQLite，POSIX 锁互不协调，这是 SQLite 文档写明的损坏风险。门禁 `scripts/test-go-no-sqlite.py` 禁止 `core/` 和 `cmd/`（`msime-clipboard-relay` 除外）引入 `modernc.org/sqlite`、`mattn/go-sqlite3` 或 `database/sql`。
- **后台调度只有一个所有者。** 只有拿到 `<状态根>/run/core-owner.lock`（flock 或 LockFileEx）的进程才运行 WebDAV、云同步、遥测与统计上传、更新检查和资源包后台下载。各平台的持有者：
  - 桌面：msime-core。守护进程不在时由设置 app 接手。
  - iOS：app 在前台时持有。
  - Android：`:core`。
- **偏好写入** 一律在 `preferences.lock` 下做 CAS。Go、Rust（过渡期）、扩展里的 `preferences_patch` 三方都可以写，靠 revision 判定冲突。
- **网络策略和 HTTP 出口归同一侧。** 用户 2026-11-17 明确要求最佳方案、不要临时接口，因此不新增代理快照同步 dispatch，也不维护 Go/Rust 两份进程快照。Go 偏好正式路由与依赖该状态的 HTTP 出口成组切换；出口迁移完成前，P2-49 的有状态偏好路由继续走 Rust，纯方法可以独立推进，不能把偏好路由包或其依赖的退出条件记为完成。Rust 出口仍读取 `client-core::network::current()`，账号客户端还按该快照复用连接池；Go Store 的实例安装器不会改变这份 Rust 状态，因此只切路由仍会让后续请求继续使用旧代理。Go 的正式网络策略由明确注入的进程服务持有，跟随实际 install 点：正常、缺文档、缓存读取，保存前读取（包括随后修订号冲突），成功保存，运行时内存 salvage 和 Linux 保存回滚；导入解析失败前的读取也算。损坏文档修复成功的分支本来不 install，保留这个例外。安装策略不做文件或网络 I/O，不能在仍持 `preferences.lock` 时回调会重取同一锁的 Rust `load_preferences`；不能把最后一个 Router 捕获到全局 hook。回归覆盖冲突、失败、恢复例外、后台读取、独立服务实例不串状态，以及同一缓存 HTTP 客户端下一请求采用新策略；全部使用合成配置，不连接真实代理。Shadow 先执行 Rust，已提前安装快照，不能证明 Go 侧的归属正确。

#### 正式网络前置计划

P2-49 先独立切换 13 个纯方法；`load_preferences`、`try_load_preferences`、`save_preferences`、`restore_default_preferences`、`recover_preferences`、`repair_preferences`、`export_settings`、`import_settings` 等有状态入口仍由 Rust 处理。下面各项完成后才放行有状态偏好路由及依赖它的 P2-51 退出；这不是把原 98 个工作包的计数视为完整网络迁移范围。

| 前置切片 | 范围 | 退出证据 |
|---|---|---|
| NET-A | 明确注入的 `netx.Service`、每实例偏好 installer/store factory、全部真实安装点 | 缺文档、缓存、CAS 冲突、写失败、修复例外、runtime salvage、Linux 回滚及导入失败前读取；两个实例不串状态 |
| NET-B | 系统代理、TLS 根、连接池代次、重定向、超时取消、有界正文及流式 profile | 缓存客户端下一请求使用新策略，在途请求保留旧快照；本地和明文直连；`custom_required` 错误优先级；根集合、取消和关闭无泄漏 |
| NET-C | 账号完整调用闭包及其所有缓存客户端，包括刷新会话、社区、皮肤、插件、公告、遥测、诊断、MCP 和流式聊天 | 匿名与登录刷新、401、用户切换及注销代次、固定 origin、SSE 取消；不能用单个账号页面的探测代表全部消费者 |
| NET-D | AI endpoint 及全部实际请求方、翻译与 ASR 凭据探测、语音 HTTP 业务 | 请求字节、签名、正文上限、合成静音与 multipart、流式回压和取消、凭据不随重定向泄漏 |
| NET-E | 更新、词库文档、资源目录、语音模型与资源下载 | 持续下载不被整个请求 60 秒截断，读取停滞有界；Range、镜像、逐跳 HTTPS、固定来源与摘要、取消后暂存清理 |
| NET-F | Relay、WebDAV、云剪贴板和云词库同步及后台所有者 | 路径前缀、认证、ETag/CAS、重试及落盘格式；原后台 owner 锁，关闭后不再交付；同一客户端下一请求采用新策略 |
| NET-G | NET-A 至 NET-F 全部闭包完成后成组切正式有状态路由 | 无 Rust 预热的公开 Go 入口一路到同一 Go HTTP 服务，逐方法回滚、严格差分和落盘合同；darwin/Linux 实测，Windows 仍需 N4 |

NET-A1 用 `PreferencesStore.WithNetworkInstaller` 返回绑定安装器的 Store 副本，移除可变的全局空 hook；`svc.Deps.InstallNetwork` 将同一拥有者传入偏好读写、consent、Linux 保存回滚、导入/导出、设置预读和后台监视器。读取缓存也属于每次注册，不由另一个 core 偷走。同目录后台监视器保留唯一轮询任务，但网络安装器必须与事件接收方一起在现有转交锁内更换；已有 Store 经该任务读取当前安装器，转交返回后不能再更新旧 core。回归先复现旧拥有者仍收到更新，再验证同任务转交、旧 core 关闭无干扰与并发 race。原直接调用全局函数的自证测试改为真实 Store 的读写、缓存、CAS 冲突、失败写入、修复例外、内存 salvage 与两个实例的并发隔离，并验证导入解析失败前安装、发布失败是否回滚及纯路由零安装。安装器只能更新内存，不允许 I/O 或偏好重入。NET-A1 只提供安装端口，永久策略、HTTP 拥有者与 startup 接线由后续 NET-A2/NET-B 完成；安装端口本身不能单独放行有状态路由。 Linux 与 macOS 的偏好、服务和路由完整 race/vet、四个真实 Rust 差分区域及跨语言宿主检查通过；监视器转交回归先失败再修复，两平台重复十次 race 通过。Linux 最终完整层门禁无豁免通过；macOS 工作包的未改动 Rust 示例冷编译触发原有 120 秒限制，集成树同一检查复用已有缓存 3 秒通过，不修改测试条件；集成树最终 Linux 完整层门禁无豁免通过，macOS quick 通过（含原生宿主、共享 Apple bridge 与 pipe-only 交叉构建）。

NET-A2 的策略状态位于 `core/netx.Service`，零值为原出厂 system；`Install` 在同一互斥锁内比较原始 `NetworkPreferences` 并替换完整 `Snapshot`，`Snapshot` 领取值副本。原始字段相同不推进 generation，空白不同但规范化地址相同仍推进，A→B→A 不复用旧代次；已领取副本不随后续安装改变。偏好仍通过 `WithNetworkInstaller(service.Install)` 单向注入，避免 prefs 反向依赖 HTTP 包。真实 Store 的缓存读取、CAS 冲突预读、runtime salvage 和修复成功不 install 的例外直接核对 Service 状态；并发读取守住策略与代次不能混配。永久策略状态随后与 NET-B 的 HTTP 客户端及启动接线结合；各业务 HTTP 出口迁移和正式路由切换仍受 NET-C 至 NET-G 约束。Linux 与 macOS 的 netx、prefs、runtimeopts 全量 race 通过，同一 Go 1.27.4 的 gofmt/vet 与 CGO_ENABLED=0 netx 回归通过，Windows 交叉 vet 通过；Windows 运行仍需 N4。

`Install` 只在内存中发布不可变原始配置与代次，不做 PAC、文件或连接操作，允许在偏好文件锁内调用；每次请求比较该客户端实际缓存的原始配置，再领取对应池；不能只因全局 generation 推进就重建。旧池只关闭闲置连接，在途请求继续。系统环境与 OS 代理按原客户端构造时机采样，不能每次请求重新读取系统设置而悄悄改变生命周期。账号的固定 origin、Relay/DAV 的路径前缀和凭据作用域各自保留，不能合并为一个无差别 client。

系统代理与 TLS 根都需要单独的兼容证明。`ProxyFromEnvironment` 不代表 macOS/Windows 原生系统代理。固定的 hyper-util 0.1.20 在 macOS 实际只经 SystemConfiguration 读取 HTTP/HTTPS 的 Enable、Proxy、Port，没有执行 PAC 或读取 ExceptionsList；Windows 读取当前用户 Internet Settings 的 ProxyEnable、ProxyServer、ProxyOverride，不执行 PAC。Go 因而复用现有 purego 调用 SystemConfiguration/CoreFoundation、复用 x/sys/registry 读注册表，不新增 go-ieproxy 或 PAC 解释器，也不扩大原生功能。

环境变量保留“首个存在且 Unicode 有效的大小写版本”语义（原 env::var 会跳过无效 Unicode）：大写存在但空时不能读小写，协议空值才由 OS 补齐；CGI 按 REQUEST_METHOD 是否存在记录，后续 matcher 再按原规则禁止全部代理。快照只在原客户端构造点读取，Install 不执行这些 SDK 调用。Windows 字符串随原 as_wide 只取完整的 u16，保留中间 NUL、只裁末尾 NUL、严格 UTF-16 且不展开 EXPAND_SZ；不能直接用会提前截断的 GetStringValue，标准库编解码并回转校验。macOS 的 CF 类型、int32 转换及字符串快/慢路径与原 core-foundation 一致，Copy/Create 对象显式释放。真实合成 CFDictionary 验证类型、启用条件、端口缺失/错误、UTF-8 和 PAC/ExceptionsList 不参与规则。端口转换以 SDK 返回为权威：独立 C 探针实测当前 SDK 的 `1<<40` 转 int32 返回成功和值 0，原 core-foundation::to_i32 直接采用该返回；回归不能仅根据文档假定失败，也不在 Go 额外拒绝。SDK Boolean 在签名中显式为 uint8。

上述快照在 macOS 和 Linux 完整 netx race、vet、CGO_ENABLED=0 测试通过；Windows 交叉 vet、Android/arm64 与 iOS/arm64 的 CGO_ENABLED=0 包构建通过。Windows 原生注册表边界仍需 N4 真机验收，交叉检查不能替代。SDK 快照随后接入下述 matcher、连接池及启动点；这些基础能力不能单独放行有状态偏好路由。Rust 的实际 reqwest 特性并集决定根集合；Go 侧固定相同来源和摘要，不能用系统根或仅导入 fallback 包声称等价。

NET-B 的代理判据先由独立 Rust matcher 冻结：`tools/netx-golden/proxy_matcher.rs` 只链接宿主已构建的 hyper-util 0.1.20 与 serde_json，不新增 Cargo 依赖；`record-proxy.py` 向独立进程传合成 JSON 和明确的环境，完全不请求网络或读取 OS 代理。410 个原始向量保留源码、程序、rlib 摘要与锁文件条目，覆盖 URI/认证、大小写/CGI 和 NO_PROXY。它们是产品本地/明文直连过滤之前、reqwest connector 之前的 matcher 结果，不能据此宣称完整 HTTP 请求已经对齐；例如原 http::Uri 接受非数字端口，net/url 会拒绝，连接失败合同还需后续实际出口验证。`core/netx/proxy_exclusions.go` 先逐项回放其中全部 170 个排除向量：IP/CIDR 语法使用标准库 netip，应用原规则而非 httpproxy 的不同规则，不扩大 `*.domain` 或带端口项的含义，不把 IPv4-mapped IPv6 当成 IPv4，`*` 只匹配域名；大小写只折叠 ASCII。代理配置的适配复用 net/url、net.SplitHostPort、httpguts、现有 WHATWG PercentDecode 和 x/text UTF-8 解码器。独立 Rust 向量补充原始 host 与 port_u16：原 http::Authority 对非数字或越界端口保留文本、port() 为 None，原 hyper connector 使用 80/443；原认证取第一个 @ 前的片段，而 host 取最后一个 @ 后的片段。Go 把对照 URI 与实际连接 URL 分开保存，连接地址和错误回退不能依据 net/url 的另一套规范化结果猜测；原始 authority 中的非 ASCII 字符仍按旧 matcher 拒绝。百分号、UTF-8、Basic 认证及 host:port 不自行编码或解析。两平台全部 410 项原始向量的 URI、认证、实际 host 与显式/默认端口严格一致（包含全部 170 项排除向量），完整 netx race/vet 和 CGO_ENABLED=0 回归通过，Windows 交叉 vet 通过；另覆盖 ASCII 与 Unicode 大小写、mapped IPv6 及无效 Unicode 环境回退，不借用 Rust 偏好预热。

NET-B 根数据来自锁定的 `webpki-roots 1.0.11` 官方 crate；`scripts/gen-netx-roots.py` 先核对 Cargo.lock 版本、crate SHA-256 和 lib.rs SHA-256，再逐行取出上游自带 PEM、证书指纹、subject/SPKI 摘要及附加名称约束，生成编译期快照与原 CDLA-Permissive-2.0 许可证。当前 118 个信任锚中，唯一附加约束是 TUBITAK 的 `.tr`；未知约束拒绝生成或加载。Go 使用标准库 x509/PEM/ASN.1 构建独立根池，保留 subject/SPKI 与该约束；根自己的有效期、用途和路径长度不进入 webpki 信任锚，不能照搬为额外拒绝条件。叶子、中间证书、签名与主机名仍由标准验证器检查，不能以 InsecureSkipVerify 替代。这里对齐的是信任锚集合和根约束，不声称两个 TLS 实现的全部算法及策略完全相同；HTTP 客户端通过下述真实 TLS 服务验收，并保留标准链验证及 webpki 叶子约束。该快照复用现有锁定根数据，不新增 Go/Cargo 依赖，也不改用系统根或运行时下载根。Linux 与 macOS 的完整 netx race、CGO_ENABLED=0 及 vet 通过，Windows 交叉 vet 通过；生成器重算与 python -O 校验通过，错误归档在解包和写文件前拒绝。合成链分别证明 `.tr` 的子域可达、根域和越界 SAN 被拒绝，叶子和中间证书过期、主机名错误、无信任根均继续失败；两个返回的根池互不污染。Mac host、desktop 和 Android host 的实际 reqwest 特性图只有 webpki roots，没有 native roots，原始图保留在私有验收日志中。

长下载按每次读取停滞超时处理，不能用 `http.Client.Timeout=60s` 替代；无重定向的凭据请求、最多 5/10 跳且每跳 HTTPS 的下载、流式聊天的总字节与事件上限分别建 profile。所有验收使用合成配置、私有目录和本地测试服务，不连接真实账号、代理或用户数据。

NET-B 的 `Service.Client(Profile)` 在构造时验证 required 策略并捕获系统配置，之后按客户端上次实际观察到的原始偏好比较缓存；A→B→A 期间没有请求观察 B 时保留旧 A 的连接池和环境快照，不能仅凭 Service 的 generation 变化重建。`Install` 与系统配置读取不共持 Service 锁；构造期间的系统读取不会阻塞偏好锁内安装。新池成功后才替换旧池，失败保留旧缓存；替换只关闭空闲连接，在途响应正文持有旧池租约，完成后再次回收空闲连接，覆盖先领取、后替换、再发出的竞态。`Service.Close` 和 `Client.Close` 只取消本拥有者的请求并回收池，不重新开启已关闭实例；两个 Go startup 已分别显式创建本 core 的拥有者，全部业务 HTTP 调用方仍待迁移，因此不以基础层单测放行有状态路由。

`Profile` 明确区分固定目标与通用客户端：前者先按原 `configure_blocking_for` 判据直连本地、局域网和明文目标，再处理 required 错误；通用 system 保留原始系统 matcher，通用 custom 逐请求套用本地和明文排除，不能把两类 system 行为混成一类。根池构造时复制，生产默认仅使用已固定 Mozilla 根，不开启 InsecureSkipVerify。当前锁定 reqwest 特性没有自动 gzip 和 HTTP/2，Go 也不自动协商或解压；默认 Accept 为 `*/*`，空 User-Agent 不发送 Go 自带标记，调用方提供的头保持。代理认证只由 Transport 的代理请求和 CONNECT 使用，不成为源站 Authorization；原构建未启用 SOCKS，匹配到 SOCKS 在请求时拒绝，不能随 Go 的额外支持扩大行为。

重定向零跳返回原 3xx，正 N 与原 reqwest `previous.len() > max` 一致，允许恰好 N 跳；HTTPSOnly 每跳检查，跨主机或有效端口跳转删除 Authorization、Cookie、Cookie2、Proxy-Authorization 和 WWW-Authenticate，跳回初始源也不能恢复初始敏感头。总超时由请求 context 执行并允许单次覆盖；读取停滞超时从请求发出到响应头完成，再按每次正文 Read 重新计时，持续传输不受总 60 秒限制。建连时限覆盖拨号、CONNECT 和 TLS，通过连接 deadline 限制，并在 GotConn 后撤销，不能截断慢响应。TCP keepalive 为原 15 秒/15 秒/3 次，Linux/Android TCP_USER_TIMEOUT 为 30 秒，内核不支持时与原 hyper-util 一样不拒绝连接。正文上限使用 LimitReader 多读一个字节，不依据 Content-Length 预分配；EOF、错误和 Close 结束请求租约及计时器，策略刷新在到达 Transport 前失败也关闭请求正文。

HTTP 基础回归使用实际本地 HTTP/TLS/CONNECT 服务，验证池复用与切换、在途旧请求、两个拥有者隔离、A→B→A 不重采样环境、required 错误优先级、本地与明文排除、代理认证只在 CONNECT、恰好 N 跳与 HTTPS 降级拒绝、跨子域/端口/返回初始源均不恢复敏感头、默认与覆盖请求头、原始压缩正文、不可信根与主机名错误、注入根池复制、总超时覆盖、持续读取与停滞区别、有界正文、调用方取消、重复关闭与 Transport 脱离请求 context 后的拨号回收。macOS 与 Linux 完整 netx race/vet、CGO_ENABLED=0 通过，Windows 交叉 vet 和 Android/iOS arm64 包构建通过；两平台 prefs 与 runtimeopts 完整 race 通过。首次联动套件被本轮命令设置的 90 秒上限中断在既有全字段 salvage，改回适合完整套件的 10 分钟上限后分别 154/146 秒通过，不改变测试输入、断言或业务时限。

NET-B 另用 `tools/netx-golden/http_client.rs` 链接已构建的固定 reqwest 0.12.28、client-core 与 serde_json，并直接编译原 `client-services/src/proxy.rs` 配置函数，独立记录真实本地 HTTP/TLS 服务上的请求。45 项输入覆盖默认及覆盖请求头、原始压缩正文、JSON/显式空正文、301/302/303/307/308、恰好 N 跳、无效 Location、逐跳 Referer 与降级、HTTPS-only 错误阶段、可信/不可信 TLS、CA 充当叶子、敏感头与 Location userinfo、generic/fixed/custom/CGI 代理。记录保留原始 request-target、规范化后的目标、全部请求头、正文、结果和各原生 oracle/rlib/源码 SHA-256；动态回环端口只替换成固定标记，不改请求内容。macOS 与 Linux 分别运行原 Rust，全部记录完全一致后才合入 `testdata/http-client.json` 的双平台来源信息。首次 35 项、扩展 41 项的既有输入与结果逐项保持；补记 raw_target 是增加观测字段，不修改原结果。Go 对全部 45 项严格相等，不设差异豁免。

实测差异由 SDK 边界适配处理：显式空 GET/HEAD 使用 Header.WriteSubset 的按原样键匹配规则保留固定小写 content-length: 0，仅限标准库已明确标识的 NoBody；HTTP framing 仍由标准 Transport 完成。Location 用现有 WHATWG 与 weburl 库解析，不能用 net/url 的另一套规则替代 Rust：不可解析时返回原 3xx 并原样保留 Location 和正文，反斜线及路径百分号按原结果处理，^ 等请求目标由 net/url 的公开 Opaque 字段保留；直连/隧道与明文代理分别交给标准库发送 origin-form/absolute-form。每跳 Referer 删除 userinfo/fragment，Location 的新 userinfo 不自动变成 Authorization；HTTPS-only 在请求阶段拒绝初始明文目标，不提前改变固定目标的构造错误优先级。标准证书链验证后补齐 webpki 拒绝 CA 充当服务器叶子的规则，合成 TLS 用独立 CA 与服务器叶子，不能为让 Rust 通过而关闭校验。直接使用默认 net/http 的优点是最简单且成熟，但实测会改变请求字节、认证和错误阶段，因此保留这些由原记录约束的窄适配，不自写 HTTP/TLS/URL 通用解析器，不新增依赖。两平台完整 netx race/vet、CGO_ENABLED=0 回归及 Windows 交叉 vet、Android/iOS arm64 包构建通过。业务调用闭包与正式路由切换仍由 NET-C 至 NET-G 验收，基础对照不代替公开 ABI 验收。

关闭回归另覆盖调用方持有但尚未读取的两代响应：原实现虽取消了连接，却在关闭的 Client 中继续持有两个池；先复现该引用保留，再在关闭后清空池表与 current，正文只持有自己的租约，后续 Read/Close 仍安全归还。两平台该回归各重复 20 次 race 通过。服务联动复验还暴露此前 `ec9ee9e3e` 的监视器测试清理竞态：Core.Close 的 t.Cleanup 先注册，TempDir 的清理后注册，LIFO 导致先删目录再停后台 worker；调整为先创建目录、再注册 Core 清理，输入、默认值和断言不变，相关监视器用例在两平台各重复 20 次 race 通过。最终 netx/svc/router/bridge/设置 transport 的完整 race、vet 与 CGO_ENABLED=0 套件通过；Windows 交叉 vet 和 Android/iOS arm64 包构建通过。集成树 `143f525b` 的 Studio quick 门禁退出 0，包含原生与跨平台编译；后续 Go 修正另由上述完整 Go 套件验证。

NET-A 的实际启动接线位于 `cmd/msime-core-bridge` 与设置应用的 `gocoreOptions`：各自显式创建 `netx.Service` 并传入 `svc.Deps.Network`；`fill` 从该具体拥有者派生 Store/后台监视器安装端口，HTTP 业务使用同一指针，Register 经现有 Core.OnClose 绑定关闭。底层区域仍可仅注入内存端口进行独立验证，不另建隐藏 HTTP 服务。实际注册 Core 的集成回归把真实 load/save/cache/导入失败前读取与长期 HTTP 客户端串在一起：保存后下一请求换策略，另一个 core 不受影响，关闭第一个也不关闭第二个。Router 在注册后解析或验证路由失败时必须关闭已注册 Core，防止关闭 hook 和网络拥有者遗留；先在两个平台复现旧实现未调用 hook，再修复并验证失败后 Core 已关闭、fallback 所有权仍归调用方。macOS/Linux 的 netx、svc、router、wire、bridge 与设置 transport 模块完整 race/vet、CGO_ENABLED=0 回归通过，Windows 对服务、路由、bridge 与设置 transport 交叉 vet 通过；没有修改正式路由表。

NET-C 按账号协议/客户端、会话存储与刷新、全部业务消费者三个切片推进；涉及账号目录的 54 个 Rust 文件及 48 个 BackendAccountClient 引用文件，不能以账号页登录成功代替闭包。第一片在 `core/account` 复用现有 base/serde、sjson、netx 和 Go 1.27 标准库 uuid，先对齐错误分类、User-Agent 合同、响应模型和固定 origin 的 HTTP 请求。会话片保留原 Native/Apple 及既有只读兼容布局、每次读取共享文件、20 秒跨进程刷新锁、匿名身份、同一用户重新登录也不同的 session_id、注销/换用户代次和在途结果失效；宿主回调存储仍由原宿主提供，不把 Android SharedPreferences 改成另一种持久化格式。消费者片覆盖社区、皮肤、插件、公告、遥测、诊断、MCP 与流式聊天的真实调用方。各片注册和验证 Go 实现，但正式切换仍由 NET-G 成组验收。原 DEFAULT_USER_AGENT 为 MSIME/Android，迁移不改这个出厂回退值；宿主自报值按共享 client-agent 合同处理。

NET-C 的协议片在 `core/account` 保留 AccountError 与 AccountFailure 的两套公开码、审核提示和重试秒数；服务端错误正文使用现有 base/serde，不能用宽松 map 解码改变重复字段、必需字段和结构体数组输入的结果。User-Agent 直接运行共享 client-agent 合同，错误码另跑共享 account-errors 合同。`tools/netx-golden/account_protocol.rs` 链接原 client-services 的已构建 rlib，在 macOS/Linux 原生记录相同的 448 条合成输入；HTTP 状态与特殊错误码优先级、无效/重复字段、64 字节服务端码上限、整数秒边界、User-Agent 清洗/校验和 Native 会话的 UUID/数组/默认字段读取结果完全一致，固定在 `core/account/testdata/protocol.json`，保留两个原生 oracle 与 rlib 的 SHA-256，不设置差分例外。原 422 条输入和输出在扩充后逐项保持不变；结果比较保留整数文本，不能先转 float64 丢掉 u64 最大值的低位。HTTP 请求、会话与业务消费者仍继续迁移，本片不改路由。

`core/account.BackendClient` 显式复用 core 的 netx 拥有者，保持固定源站、原默认 User-Agent、不跟随重定向、30 秒总时限、1 MiB JSON 与 4096 字节错误正文上限，普通接口和详细接口保留各自的发送失败分类；超限错误正文整份丢弃后按状态映射，不把成功正文的读取失败报成没有拿到响应。登录、刷新、资料、改名、退出、注销、Apple 网页登录与登录方式绑定已接入；原 BackendAccountClient 的公开方法经 `tools/netx-golden/account_client.rs` 对本地合成服务实测，原生 macOS/Linux 的 91 条请求方法、Host、目标、全部头、正文和结果一致，原 39 条及中间扩展的 69 条输入与结果逐项未改变。带 ^ 或无效百分号的初始目标与已有重定向适配使用同一种 Opaque 表示，netx 只接受同一 Host 的层级形式，不能让 Opaque 指向另一个 authority；URL/HTTP 编码仍交给已固定的库和标准 Transport。

会话编码片复用共享 account-session-layouts 的八条原始文档，Native 和 Apple 可写样例按原字节写出，Native、Apple、Android v2 与旧扁平布局均保留读取。读盘先解成 serde_json::Value 的等价物，再选择布局，因此重复键取最后一个；Apple 的 expiresAt 直接使用这一次解析得到的浮点数，再按原舍入和饱和转换规则换算毫秒。UUID 使用 Go 1.27 标准库，只在入口兼容 Rust 接受的 URN 大小写，不扩大为 JSON 数组；已核对固定 uuid 1.29.0 与 serde_json 1.0.154 的调用链。用户的 email/avatar_url 是显式 serde(default)，模型标签也必须标 default，既支持对象缺字段，也支持数组尾部缺字段；新增原生对照已复现遗漏标签的误拒，修复在模型层，未改变共享解码器的契约。文件存储、宿主字节存储与刷新状态机已落地，宿主回调接线和全部消费者尚未迁移，不据此切正式路由。

上述账号客户端、编码与原生对照在 macOS/Linux 的 account、netx、svc、router、bridge 全量 race/vet 通过，account/netx 的 CGO_ENABLED=0 测试、Windows 交叉 vet 与 Android/iOS arm64 包构建通过（两平台 20261118-033730，22/21 秒）。这些是协议、包和宿主拥有者集成验证，未替代账号会话或设备验收；未增加模块依赖。

NET-C 的文件存储复用 base/storage 与 filelock，保留 account-session.json、account-refresh.lock、cloud-clipboard-keystore、64 KiB/4 KiB 上限、Unix 0700 目录及 0600 文件、文件属主等于目录属主、按已打开句柄限额读取和原子替换。退出清理即使删除会话失败，也继续删除密钥串；读取不会创建目录。共享刷新锁等待上限仍为 20 秒，轮询仍为 50 毫秒；Go 请求上下文取消会停止等待并返回 account_cancelled。旧目录接管在 Linux/Android 使用 renameat2(RENAME_NOREPLACE)，Apple 使用 RenameatxNp(RENAME_EXCL)，其他目标沿用原硬链接后移除的路径，不用通用发布器改变 Apple 的接管行为，也不让 Android 回退到 SELinux 禁止的硬链接。两平台各 20 轮并发接管 race 测试只移除唯一赢家的来源，已有会话从不被覆盖。

`tools/netx-golden/account_file.rs` 直接调用原 FileAccountSessionStorage；macOS/Linux 上 Go 与 Rust 双向互读 Native/Apple 文件、五个时间边界的写入原始字节、密钥串、退出清理与跨进程刷新互斥均通过（20261118-041040/041042）。`platforms/android/tests/device/go-account-store.sh` 用纯 Go 的 Android/arm64 PIE 测试程序在专用 AVD 运行真实存储与接管测试，只上传到本任务的独立临时目录并在退出时删除；Android 9/API 28 的 shell UID 2000 实测通过（20261118-035918），包含 /data 只允许搜索、不能读目录的前提检查，临时目录已核对移除。Android 上两条需要原 Rust 可执行文件的互操作测试明确跳过，该互操作由两个桌面原生环境验证；API 35 设备运行尚未覆盖，设备测试不代替平台产品或登录流程验收。

上述协议与客户端集成提交 f9e072a3 的整仓 quick 与 P1 分层门禁通过（20261118-033951，26 分 28 秒），已推送私有 nsgo/go-core；文件存储与后续会话状态机继续按独立切片提交。

会话迁移发现原 Rust 的外部快照接管遗漏：刷新成功后若文件已变为同账号的另一次登录，旧实现更新缓存并返回 Cancelled，却未推进 generation；下一次 load_locked 看见缓存与文件相同，旧代次仍可通过 with_generation 执行本地写入。Go 的真实 HTTP/文件复现与未修改 Rust 的公开凭据、刷新及写入守卫测试均失败（20261118-041903/041956，旧写入返回 Ok）。两端统一复用外部快照安装入口，先按用户 ID/session_id 变化推进代次，再发布缓存；退出的空快照也采用相同规则，同一登录的令牌轮换不推进代次。计数耗尽时拒绝安装，不能先更新缓存再报告 Unavailable。修复不改变自行清除被服务端拒绝会话的既有分支，也不以差分例外保留这个违背原代次契约的缺陷；新增回归同时覆盖同账号重登与计数耗尽。

Go 会话以显式 BackendClient/SessionStorage 持有状态，保留 30 秒提前刷新、进程内单飞、共享文件锁、旧会话 ID 迁移、登录前预留代次、同账号重登也换 UUID、退出先清本地再请求远端、401 单次刷新重试及完成时的账号与代次复核。真实 HTTP/文件测试覆盖 32 个并发调用共享成功或失败、失败后重新尝试、两个会话拥有者共用旧 ID 和一次刷新、登录途中退出、账号清理顺序、403 不刷新、旧请求在另一登录后不再重试或返回成功、注销失败保留会话。macOS/Linux 全 account race、会话 20 轮重复 race 与 vet 通过（20261118-042906/042908）；原 Rust 账号 423 条测试及 Clippy 在两平台通过（20261118-042649/043008），修正断行后 Mac 的 fmt 与笔记校验通过。其他登录流程和全部业务消费者仍在迁移，正式路由未切换。

宿主存储片保留原 SessionStoreBackend 的四项编号、64 KiB/4 KiB 容量、两槽隔离、Native/Apple 字节布局和 AnonymousIdentity 不覆盖发布合同。HostStoreLocks 在宿主锁外补进程内槽互斥，整个作用域固定 OS 线程，先登记整个 store 再等待槽；同线程跨槽重入也立即拒绝，解锁在原线程以相同 item/token 恰好调用一次，异常返回和 panic 都按相反顺序释放。线程 ID 复用现有 x/sys 与 purego，未新增依赖或手写系统调用。真实文件/OS 锁回调测试、共享八文档、两平台 20 轮 race、vet、桌面 CGO_ENABLED=0、Windows 交叉 vet、Android 包构建通过（20261118-043320/043322）；iOS 的 purego 固定版本明确要求 cgo，纯 Go 编译拒绝，不加无效线程桩绕开，改用 Apple SDK/arm64 的 cgo 包构建通过（20261118-043408）。这仍是字节与锁层验证，不等于各宿主安全存储回调已切到 Go。

匿名身份片保留 anonymous-account.json 的 subject/secret 形状，以标准库 crypto/rand.Int 在原 36 字符表上均匀抽样；目录和宿主存储都按不存在才发布，并发首次注册采用唯一赢家，已有坏文档不替换。anonymous-session.json 仍直接解 Native 结构体、拒绝已知字段重复，不套用登录文件的多布局/Value 解码；刷新与登录会话共用 account-refresh.lock，退出只清匿名会话、不清可复用身份。注册失败或会话损坏后使用同一身份重登，宿主不共享存储时也更新缓存会话；目录注册在保存前复核身份，不能覆盖期间接管的新身份/会话。共享令牌保留登录账号优先、仅未登录/撤销时退回匿名账号、绑定用户不跨账号回退、401 只重试一次与 account_identity_changed 分类。

原 account_file oracle 扩充匿名读写、清理和身份读取操作，仍链接冻结的原 client-services rlib（Linux d4dc3e57、Mac 8b229974，摘要与协议片一致），两平台真实 Go/Rust 双向读取、五个时间边界、数组/重复字段/未知字段解码和退出保留身份均通过。Linux 20261118-044118、Mac 044217 的 account/netx/svc/router/bridge race、vet、匿名与回退 20 轮 race、桌面 CGO_ENABLED=0、Windows 交叉 vet、Android PIE 编译及 iOS SDK/cgo 包构建通过。扩充的 API 28 设备测试在原专用 AVD 上通过（044344），覆盖实际宿主 OS 锁、匿名身份并发发布、失败重登、令牌回退及原文件测试；所需原 Rust 可执行文件未在 Android 上提供的四条互读测试明确跳过，互读由两个桌面原生环境覆盖。设备临时目录已移除，未安装 APK、未改输入法或账号设置；API 35 尚未覆盖，未据此宣称产品流程验收完成。

Apple/Google 原生 ID token 流程要求 challenge 带非空 nonce，缺失、空值或类型不对都按后端不可用处理。Google 回环授权码保持 2048 字节 ASCII graphic 上限，Google ID token 保持 12000 字节、三段非空 base64url 字符形状，只由服务端验签；不在客户端额外解码各段改变原接受范围。WithCurrentIdentity 在会话锁内交回用户与代次，未登录时是空身份；Apple 登录与注销的清理回调沿用保存新用户之后、删除本地会话之后的顺序。真实 HTTP 边界测试、相同账号重登代次、终值拒绝登录/刷新但仍可退出及注销回调顺序在两平台 account race、20 轮重复和 vet 通过（20261118-044731/044810）。

Apple 网页登录的 verifier 是标准库 crypto/rand 的 32 字节随机数、无填充 base64url，首次请求只发 SHA-256/S256 摘要；回调 grant 要求规范的 32 字节 base64url，verifier 保留 43–128 字节 unreserved 字符规则。授权链接保留原 Apple HTTPS 主机、固定路径、单一非空 state、禁止原始空白/控制字符/危险字符的合同。查询参数复用已有 WHATWG SDK，而不用 net/url.ParseQuery 改变无效百分号、分号或有损 UTF-8 的处理；QueryValues 在 SDK 克隆上访问会惰性初始化的 SearchParams，保持共享 URL 的只读查询没有写竞态。原独立 S256 向量、新 verifier 不复用、首次请求不泄露 verifier、端点/正文/规范尾位和 URL 变体均由真实 HTTP、原生语料及竞态测试覆盖。

邮箱、Google ID token 和 Apple 网页绑定都带当前账号令牌与 purpose:link；完成绑定只接受同一用户的新令牌，在共享刷新锁内复核用户与代次，再推进代次并保存新 UUID 会话。申请 challenge 可以按通用鉴权规则刷新并重试一次，完成绑定的 401 则不刷新、不重试：服务端也用它表示验证码错误，重试会额外消耗 challenge。绑定被拒保留当前会话，请求期间同账号重登时丢弃旧结果，服务端返回别的用户时报告不可用并保留旧会话。两平台 91 条原生录制完整一致、Go 严格对照无例外；account/weburl/netx/svc/router/bridge race、vet、桌面 CGO_ENABLED=0、Windows 交叉 vet、Android 包及 iOS SDK/cgo 包构建通过（20261118-051233/051234），PKCE/绑定/查询适配另跑 20 轮 race。整仓 quick 与 P1 分层在 98d7b13e 通过（051914，16 分 18 秒），inventory 已恢复，该提交已推送私有分支；正式路由仍未切换。

Google 桌面浏览器登录只监听 127.0.0.1 的随机端口，后端保有 PKCE verifier 和客户端 secret；授权链接必须指向原 Google 主机、单一回跳地址和 state，等待期从 challenge 请求之前计时，预留 30 秒交换时间且最多等 300 秒，u64 最大寿命不能溢出 Go Duration。后一次登录取消前一次，显式取消、超时、打开浏览器失败和成功完成都关闭监听器与已接入的连接，并等待本次服务及连接 goroutine 结束。HTTP 解析复用标准库，单连接排队复用已有 x/net/netutil；原始读入限定 8 KiB，头和写出各限定 2 秒，不让标准库内部 4 KiB 缓冲余量扩大限制，也不让默认 500 个头值上限缩小字节范围。忽略无关路径或错误 state，匹配 state 的拒绝/坏码结束本次登录，只有合法授权码到达后端。页面直接内嵌原 HTML 模板，只替换常量，不把输入、state 或授权码回显，也不在交换完成前宣称已经登录。

`tools/netx-golden/account_google.rs` 直接调用原 google_loopback_plan/google_loopback_reply，在 macOS/Linux 冻结原 rlib 上录制相同的 67 个合成场景，固定于 core/account/testdata/google-flow.json，记录工具、原源码、模板、原生二进制与库的摘要。Go 对照授权链接/寿命、有效 HTTP 请求的判定、完整页面字节与响应元信息，无差分例外。该对照不声称迁移鸿蒙专用的原始请求头 C ABI：其宽松 HTTP 首行行为及宿主 socket 路径仍由 Rust 承接，桌面端使用成熟 HTTP 栈。两个桌面原生环境的真实后端和回环 socket 测试覆盖保存会话、重复/伪造 state、拒绝/坏码、取消/替换/超时、慢连接、8 KiB 恰好与越界、600 个小请求头和浏览器失败，race 各重复 20 轮并通过 vet（053944/053946）。首次响应头对照将标准库已移入 Response.Close 的 Connection: close 误判为缺失；按固定 SDK 源码修正读取断言，未改变页面或生产协议。完整 account/weburl/netx/svc/router/bridge race 和 vet、桌面 CGO_ENABLED=0、Windows 交叉 vet、Android 包与 iOS SDK/cgo 包构建通过（054055/054057），笔记校验通过；基础账号片的正式入口接线和剩余业务消费者继续推进。

NET-A/B 最终集成提交 ba09066c 的整仓 `verify-local.sh --quick` 与 `p1-layer-checks.sh` 在 macOS 原生运行通过（20261118-025318，20 分 20 秒）；后者临时重新生成的两份 inventory 已恢复，集成树保持干净。

账号头像片沿用原 URL 允许范围、PNG/JPEG/WebP 魔数前缀、上传仅 PNG/JPEG、1 MiB 上传和 2 MiB 下载上限，不把原有前缀检查扩大为完整图片解码。上传发送原始图片正文而非 JSON，保留 60 秒时限；下载使用同一 Go 网络拥有者，保留 15 秒时限、不跟随重定向、不发送账号令牌或 User-Agent。文件读取复用已有 storage 与 boundedio，拒绝相对路径、符号链接、非普通文件、空文件和超限文件。头像展示只读保存的用户，即使令牌过期也不额外请求资料或刷新；上传/删除完成后只为同一登录代次读取并保存新资料。两平台原公开客户端的 HTTP 语料扩充为 106 条，原 91 条及中间 104 条输入和结果逐项不变；二进制请求正文额外固定 base64，避免 JSON 的无效 UTF-8 替换掩盖字节差异。原头像 URL/文件检查由独立 account_avatar oracle 直接执行，两平台原生差分和文件边界通过（054837/055859），HTTP 原生录制完整一致（060014）。

头像真实 TLS、原始上传与删除、401 刷新一次、同账号重登丢弃结果、大小边界和只读展示的 race 在两平台各重复 20 轮通过（054658/054659），Linux 原生 URL/文件与 HTTP 差分通过（054837）。完整 account/weburl/netx/svc/router/bridge race、vet、桌面 CGO_ENABLED=0、Windows 交叉 vet、Android 编译和 iOS SDK/cgo 包构建通过（060115/060111），笔记校验通过。API 28 在已有专用 AVD 上用包含空值修复的程序复验通过（060318），覆盖真实文件、TLS 与账号测试，包括旧账号/匿名/宿主锁回归；七条需要原 Rust 执行文件的用例明确跳过，桌面原生环境负责互操作。设备目录已移除，未安装 APK、未改输入法或账号，未启停模拟器；API 35 未运行。

账号页转换复用同一头像允许规则与昵称校验，保留 camelCase 字段、只省略 None 的选项、avatarUploaded 为 false 时省略、空状态 user:null、登录方式首次出现的顺序和去重，以及未知登录方式按原标识显示。昵称先按已有 UI 空白规则裁剪，空昵称按用户 ID 的前六个 Unicode 码点构造原回退名，只把 ASCII 小写转为大写，不改显示名的存储原文或默认值。challenge 页响应只含 challengeId/expiresIn，不交出 nonce 或授权链接。account_page oracle 直接序列化原公开 page/name 转换，两平台 52 条输入与输出相同，固定在 testdata/page.json（055632/055859），包含 BOM/U+0085、64/65 码点、非 ASCII ID、空邮箱、头像过滤、字段省略、未知方式和 u64 最大寿命。

页面对照暴露了这次 Go 迁移中的标签误用：固定 JSON v2 的 omitempty 按 JSON 空值判断，保留 false、却会省略非 nil 指针指向的空字符串；Rust 的 skip_serializing_if 则分别表示只省略 None 或 false。新页面的 avatarUploaded 改用 omitzero，同时广度扫描修正此前 AccountUser 的 email/avatar_url 和新页面的对应字段，使 Some("") 仍明确写成空字符串。独立标准 JSON 编码器把空选项送给原 Rust 文件写入器，避免测试输入先经过待测的 sjson 丢值；055543 在修复前确实得到 Go/Rust 原始字节差异，修复后 Native/Apple 原始字节在两平台通过，Linux/Mac 各重复 20 轮（055632/055859）。默认回归另以真实 FileSessionStorage 保存/读取空值和缺字段两种会话，HTTP 与页响应语料也明确保留空邮箱。未改共享序列化器、UUID 选项或其他模块的字段规则。

Google 浏览器切片 ad723200 的整仓 quick 与 P1 分层门禁通过（054154，15 分 47 秒），inventory 已恢复并推送私有分支。头像、页响应与空值修复继续按同一基础集成；正式有状态路由与剩余业务消费者仍受 NET-C 至 NET-G 的退出条件约束。

账号云设置片复用 prefs.AccountPreferenceValue 的既有标量与序列化；映射值在每一项读取时立即交给已有标准 json.Unmarshaler，不为 untagged 值另造 JSON 解析器。不能先保存整张 RawMessage 表、最后才校验：先非法对象后合法标量的同名键，在原实现中会当场失败，延后校验则会被覆盖后误放行。serde 只为没有派生标记且实现标准接口的结构体开放该委托；已有派生结构体、普通原语和枚举走原路径。字段表按原契约同时接受 maximum_bytes/maximumBytes、update_mode/updateMode、revision_required/revisionRequired；同一字段的两种写法同时出现是重复字段，不是两个独立选项。现有 serde 的 17 个直接导入文件及其调用方共享字段匹配，因此只扩充已有结构体元数据的别名匹配，别名集合、重复字段名和错误位置直接对照固定 serde_derive 1.0.229 的原生输出，原无别名的解析与错误合同不变。实施分为别名适配、云设置校验/合并、真实 HTTP 与会话代次三个可独立验证的切片，不提前切路由或安装云端的网络策略。

tools/netx-golden/serde_alias.rs 直接调用固定 serde 派生器，两平台录得相同的 54 条值与完整错误诊断，固定于 core/base/serde/testdata/field-alias.json；字段别名按每字段 BTreeSet 排序后按声明顺序展开，重复和缺字段都报告规范字段名，数组的元素数不因别名增加。既有 prefs 全部子包及 svc/wire/router race 在 Linux/macOS 通过（061833/061848），包括五个平台默认分支的源码叠加回归；未减少断言或改变旧前置条件。

云设置模型直接使用同一个派生结构体，不保留第二套传输模型。校验保持修订号非负、最多 512 字段、键最长 128 字节、字符串最长 1 MiB 和有限数；合并复制基础表、保留其他平台与未来字段、仅允许字段表中的替换项，number 字段额外接受 integer，按原 JSON 字节数核对 maximum_bytes。tools/netx-golden/account_preferences.rs 直接调用原校验、合并及页面转换，两平台 53 条结果相同，固定于 testdata/preferences.json；页面转换同时守住 camelCase 与 false/零值字段的保留。

字段表、云设置 GET/PUT 的普通与详细客户端均复用同一 netx 拥有者、固定 origin 和现有请求限制。HTTP 原生录制扩充为 152 条，两平台请求与结果相同，原 106 条与此前 91 条逐项不变；覆盖别名与重复、逐项标量失败、u64 到 f64、超限、409 与详细失败元信息。PutPreferencesChecked 在取凭据之前把非法文档映射为 Invalid、序列化超限映射为 TooLarge，绑定用户与代次；409 不重试，401 最多刷新重试一次，同账号重新登录也丢弃旧结果。完整 account/serde/weburl/netx/svc/router/bridge race、vet、桌面纯 Go、Windows 交叉 vet、Android 编译和 iOS SDK/cgo 包构建通过（062516/062518），会话与受检写入另各重复 20 轮；页面字段表追加原始对照通过（062910/062911）。宿主的设置导出/应用映射与全部账号消费者仍未完毕，不据此切正式路由。

新增云设置用例与原账号/匿名/头像/宿主存储回归在已有 API 28 专用 AVD 上通过（063022）；覆盖真实 HTTP、共享会话文件、字段别名、合并不改原表、刷新与跨账号保护、前置超限拒绝。设备上的八条原生 oracle 用例明确跳过，其对照由两个桌面原生环境完成；临时目录已移除，未安装 APK、未改输入法或真实账号、未启停 AVD。API 35 与产品宿主流程仍未验收。

头像、页面与空值修复集成提交 812939ae 的整仓 quick、P1 分层在 macOS 通过（060437，15 分 40 秒），inventory 已恢复并推送私有分支。云设置切片继续独立集成，Rust 回退和八个有状态偏好路由的退出条件保持不变。

宿主同步映射的版本过滤位于 core/account，不能放回 core/edition 造成 prefs 与 edition 循环依赖。逐项保留原过滤的非直观边界：无版本信息在这两个过滤函数中表示未知版本，不擅自改为 full；单方案或未知版本移除方案及随它的触屏布局，多方案只移除已识别却不提供的方案，缺字段、未知字符串或其他标量留给后续平台校验。上传另外移除本版本不提供的双拼/五笔配置，下载不做这一步，不改变任何平台的出厂默认值。

settings-edition.json 记录两平台原公开函数的 224 个合成场景，输入、输出与源文件摘要一致，保留各原生程序和 core 库摘要；幂等、未知字段保留及共享版本表不变另有行为测试。

桌面云设置映射由 core/account/settings_export.go、settings_apply.go 和 settings_apply_macos.go 承接，宿主通过显式 DesktopHost 选择原有同步范围：Windows 不上传或应用本机没有开关的共享字段，Linux 和 macOS 保持原共享设置页范围，只有 macOS 处理候选窗主题、字体和几何字段。账号未收录的方案、自定义/智能 ABC 双拼和新世纪五笔保留本机选择，不用账号保留的旧值覆盖；五笔版本只在使用五笔时导出。应用先整体检查文档和服务端字段类型，再按原顺序逐键验证完整偏好，未知值或超范围只跳过该键，排序后报告；浮点转整数显式保留 Rust 的饱和语义。智能标点总开关值没有变化时不重写数字/字母子开关，避免每次同步冲掉本地微调；可选 macOS 几何值的 -1 保持清除选择的意义。

settings-export.json 的 44 个场景和 settings-apply.json 的 528 个场景分别直接调用 macOS、Linux 原公开宿主入口，不伪称 Windows 已做原生实测；Windows 的范围由与两平台已验证的共享映射和排除无控件字段的行为测试守住。应用基准同时录下原平台的完整初始偏好，跨平台回放以相同初始数据比较逐键结果：macOS 与 Linux 的混输默认值不同，不能用录制机器或回放机器的出厂值替代另一平台的输入。原库各自生成输入默认值，不修改产品默认值，也不从 Go 生成期望结果。

settings_session.go 保留原两阶段流程：上传读取会话代次、字段表、云文档和本地快照，再按宿主、版本和字段表过滤后合并，写入携带最初的代次与云修订号；准备应用复制调用方云设置后过滤，检查页面账号和当前代次，读取本地快照，只交回修订号与应用结果，由宿主 CAS 写回。准备阶段不写文件，换号、同账号重新登录、云冲突、本地修订变化均不能静默覆盖。测试使用真实 HTTP 和临时偏好存储，并检查未知本地字段在 CAS 写回后保留；公开路由仍未切换，不调用 Rust 回读或新增快照过渡接口。

新增会话行为测试在两平台各跑 20 轮 race；完整 account、serde、weburl、netx、svc、router 和 bridge 的 race、vet、无 cgo 回归通过（Linux 065514、macOS 065515）。Android arm64 PIE 构建及 Windows 交叉 vet 通过；现有测试 AVD 的 API 28 隔离测试通过（065218），涵盖真实文件、修订 CAS 和登录保护，临时设备目录已清理，测试程序摘要为 408f14c094baa46a8ad6bf0522e744bcb88d8925447da5484a4f5a4ec62401d8。API 35 未运行，未安装 APK、未触碰日用输入法或启停 AVD。

iOS 的 App Group 契约单独放在 core/ioskeyboard，字段、可选平板值、设备能力只读字段和 800 000 字节的 JSON 对象皮肤校验逐项对应原 IosKeyboardPreferences，不把它混进共享偏好或制造宿主存储替身。core/account 的 iOS 导出和 IOSPreferencePlan 保留原两阶段模型：先算 requested native，宿主实际保存后再用实际 native 应用共享偏好；后一步失败前可能已改写共享值，回滚仍由宿主负责。未知的云端布局按缺失处理，旧文档中的全拼不覆盖本机 14/18 键；账号未收录的方案、原生主题上传限制、新世纪五笔保护、启用方案集合与中文方案记忆都沿用原函数。计划交回的皮肤和原生可选值独立复制，不把可变指针泄露给下一次复用。

iOS 原公开函数对照发现皮肤边界的反序列化差异：serde 容器允许缺字段、序列形式和重复未知字段，但拒绝重复已知字段；直接沿用文档 JSON 解码会让账号导出漏掉皮肤。账号 ABI 显式调用 prefs.DeserializeTouchKeyboardSkinDesign，从现有 TouchKeyboardSkinDesign 的字段标签生成原始值载体，复用 serde 处理结构与已知字段重复，再用既有字段类型解码器读取值并保留完整默认值，不手写 JSON 解析，也不另抄一份皮肤字段表。文档入口的 TouchKeyboardSkinDesign.UnmarshalJSON 与 sjson 策略保持原样，旧回归仍验证数组拒绝规则；原库对照验证账号入口的数组兼容规则。sjson 会在自定义解码器执行之前拒绝重复键，因此不能只替换 UnmarshalJSON，也不能为了账号 ABI 改写已有文档测试的前置条件。

原生 iOS 测试基准分别调用原 IosKeyboardPreferences、local_account_preferences、IosPreferencePlan 的公开函数，独立记录各平台共享偏好的初始值；覆盖方案和布局组合、未知与错型字段、设备实际保存结果、部分应用后校验失败以及皮肤容器形式，不用 Go 生成期望值。跨平台回放与设备能力字段分开验证，Go 账号测试文件命名为 ios_settings_test.go，避免 *_ios_test.go 被 Go 当成只在 iOS 编译的文件而在 macOS/Linux 录制中漏跑。

settings-ios.json 记录两平台各 573 个原库场景及独立原生程序、services 库和源文件摘要。偏好文档原有回归、服务、wire 和路由在两平台保持通过（070832，Linux 3 分 08 秒、macOS 3 分 09 秒）；正式皮肤入口另外使用 serde 的单元枚举读法，支持字符串或单键对象，枚举表直接取原 Go 类型的同一份表。共享偏好原字段与文档读取函数未改，Clone 独立复制皮肤所有可选指针，iOS 计划复用和 App Group 可选值不与返回结果共享可变存储。

Android 的设置导出、逐键应用与宿主本地设置白名单位于 core/account/settings_android_*。保留 19 项本地设置、各整数范围和档距、按 Unicode 标量计的音包/语言长度、786 432 字节的 JSON 数组皮肤库，以及反馈三个键的原类型和访问时机。只有文档与字段表都涉及反馈时才交回宿主反馈；可应用的反馈缺少宿主当前值报告 Storage，未知振动强度只跳过该键。插入本地设置的拒绝键排序，单独读取本地设置的 skipped 保留原字段表顺序，最终宿主合并全部 skipped 后再排序；不为了注释中的「排序」改变原函数实际返回顺序。

settings-android.json 的两平台各 1 500 个原库场景覆盖导出、共享偏好应用、白名单、反馈需求与皮肤库。白名单外的隐私、开发者选项、数据贡献和凭据字段不从本机导出；已经在云文档里的其他设备和未来字段仍按原合并规则保留。录制输入通过 sjson 保持 JSON 数字的整数/浮点类别，避免通用 map 解码把 3 变成 3.0 而让原 u8 偏好构造失败；期望结果由原函数计算，未更改默认设置。

移动设置的完整关联回归在 Linux 072143（1 分 29 秒）和 macOS 072144（1 分 19 秒）通过：account、ioskeyboard、serde、weburl、netx、svc、router 和 bridge 的 race、vet、无 cgo 测试，以及真实 iOS SDK 的 cgo arm64 包构建；Android arm64 PIE 与 Windows 交叉 vet 在 071928 通过。API 28 隔离测试 072518 通过，新增 iOS 计划所有权、原生 JSON 对象/字节界限和 Android 白名单、反馈所有权、皮肤库大小行为在设备上执行，原有真实文件与会话回归也通过；程序摘要 b86c00bf794d54a0a35d8c7157f5b4176828872ea1b55040fad11fa576cf9924，临时设备目录已清理。API 35 未运行，不把包交叉编译或隔离 Go 测试写成输入法 UI/真机验收。

云剪贴板的四个管理操作先迁到 Go：开关、删除、置顶、保留天数沿用原空响应客户端，false 和零天数仍写入请求；令牌只用原通用 Bearer 校验，不擅自收紧为账号令牌的十六进制格式。会话仍先取凭据再在认证闭包里校验参数，401 至多刷新重试一次，409 不重试，结果绑定最初登录代次。驱动传输只接受原四种方法与剪贴板路径，保持原始 JSON 正文、全部 HTTP 状态和 2 MiB 成功响应上限；非成功正文最多 4 KiB，超限、读取失败或非法 UTF-8 交回空正文，由 Rust 驱动解释状态。

管理与驱动传输的原 HTTP corpus 扩为 253 条，两平台请求、结果与源文件摘要相同，新增前 152 条输入和结果逐项不变；覆盖 false/零天数、可选删除编号、通用令牌校验、方法与路径限制、原始空正文、状态透传和 UTF-8/大小边界。四项管理会话的真实 HTTP 与文件存储回归在两平台各跑 20 轮 race，验证先鉴权、401 仅刷新一次、409 不重试、同账号重新登录或换号丢弃旧结果；完整 account race 在 macOS 通过。

加密实现与输入习惯同步直接共享私有辅助函数，因此两个 sans-IO 模块及原测试一并迁到 engine-runtime::codec，旧 client-core::cloud 路径只重导出同一份实现；原 domain 分派入口也迁入 codec，不复制密码学原语、不把私有辅助函数临时提升为公开接口。clipboard-codec 为可选特性，复用已批准的锁定 chacha20poly1305 0.11.0、x25519-dalek 3.0.0、hkdf/hmac 0.13.0、base64 0.23.1、getrandom 0.4.3 和 flate2 1.1.10；移动端只启用该特性不会引入桌面 scripts 解释器或本地时间依赖。依赖调整已于 2026-11-18 单独确认。密码格式、压缩、状态流转与持久化冲突策略保持原实现，正式路由仍未切换。

迁移前在 Linux 对原 client-core 执行 64 条 E2E 回归；搬迁后两平台同一组 64 条通过，已知答案、信封、批准与换钥状态流转的断言只改模块路径。两平台同时启用 clipboard-codec 和 scripts-test-support 的完整运行时回归各有 726 条通过、4 条沿用原忽略项，client-core 编译与运行时 clippy 通过。原协议文档和实现笔记同步到新源码位置，历史授权盘点保留原快照路径。

有状态驱动不塞进无状态 provider 的 request/parse 二元接口：正式 ABI 1.3 追加 msime_engine_e2e_drive 和 msime_engine_e2e_keystore，保留旧 start/resume JSON 与 clipboard/learning 域分派，输入分别限为 16 MiB 和 64 KiB；不编入 clipboard-codec 时符号仍存在、返回 UNSUPPORTED。keystore 只判断有效性和 OtherIdentity，不在 Go 解析私钥；保存方在跨进程刷新锁内比较身份并写入，发出首个请求前只允许采用已发布身份重启一次，请求发出后身份变化报告 clipboard_keystore_conflict。旧 Host API 只通过重导出调用同一实现，不新增过渡 dispatch；正式 Go 绑定同时覆盖动态与静态装载，core/engine 继续持有进程唯一库。

新 Engine ABI 的 drive 上限不能照搬旧宿主的 2 MiB 缓冲：账号 HTTP 允许 2 MiB 正文，交回状态机时还会包进一层 JSON，控制字符最坏扩成六倍，另有少量状态。真实回环回归以小于 2 MiB、含大量转义引号的合法 keys 正文复现了 account_unavailable；正式入口改为 16 MiB，覆盖正文转义及状态，HTTP 上限仍为 2 MiB，keystore 检查仍为 64 KiB，旧 msime_client ABI 的 2 MiB 限制保持原样。原公开驱动的两平台对照另外包含同一恢复场景，不通过减少 HTTP 正文上限绕开差异。

新增 E2E 符号遵守 SDK 已冻结 ABI 1.2 的约定，单独追加为 1.3；pkg-config 与库版本同步为 1.3.0，SONAME 主版本仍为 1。Go 的最低 ABI 保持 1.1，旧函数的 group 仍是 1.2，只有 E2E group 要求 1.3，避免旧 1.2 库因缺少新符号而无法加载。旧常量与布局断言全部保留，只把当前版本元数据的精确断言从 1.2 更新为 1.3。

正式边界在 macOS 083918 和 Linux 083933 通过全部 42 条启用 codec 的 Rust ABI 回归、三种 C SDK 示例与新 Go 动态绑定；171 条 E2E corpus 的输入、原库输出及探针源码摘要在两平台完全相同，覆盖两个域的状态恢复、密钥串检查和正文转义边界，不为平台放宽断言。两平台另以静态链接回放同一 171 条，并实际加载已冻结的 1.2 共享库，验证旧双拼表 group 仍可调用且新 E2E group 返回 Unsupported。原库输出由冻结依赖视图内的旧公开函数生成，不拿迁移后的实现生成期望值。

共享 Rust 的源码迁移之前，原库对照依赖固定于各原生镜像的 target/oracles/account-legacy：已确认的 services、core、serde 和 serde_json 库按 SHA-256 钉住，原用户 crate 复制为独立 inode，锁定的其他第三方编译产物从同一活跃镜像引用。后续原库探针只从该固定依赖视图链接，不再按最近修改时间选择 test-support 库；镜像和原始库在迁移验证完成前不能删除，冻结视图不能跨镜像搬运，以免嵌入的原生链接路径失效。原 1.2 共享库另行冻结，用真实装载验证新 Go 绑定仍能调用旧 group，并把新 E2E group 报为 Unsupported。

Go 账号会话通过 E2ECodec 的三个纯数据方法接收宿主注入的同一个引擎，不直接导入原生加载器；这是与现有双拼设置相同的依赖边界，默认 Android 设置服务的生产和测试图继续排除 core/engine。列表、上传与设备管理保留原校验顺序、serde 模型、错误白名单和设备名来源；驱动每次变更密钥串都先持刷新锁、检查登录代次、比较身份，再写盘和发下一请求。真实引擎的双设备批准解密、首个身份竞争、退出清理、合法正文转义、401 单次刷新与发送后身份冲突在两平台各跑 20 轮 race；API 28 的同六组流程与真实存储、锁和旧会话回归通过（092032），测试程序摘要 df7696dc4ab6030e7c1cc7bd9ef7ae5956678803f09d5cbc48b2d6c7b687c9de，Rust 库摘要 9b5bbfbed59553045872f78fb0f8a6049c502fb11782712bda17d93087d8c554，隔离目录清理完成。真实 iOS SDK 的 Go cgo 包和 Rust aarch64-apple-ios 加密库、Android NDK 28.2 的加密库和 Go PIE 均编译通过；这些不是输入法 UI 或真机验收，API 35 仍未运行。

共享实现只增加 Cargo.lock 中 engine-runtime 的六条既有依赖边，未改变任何第三方包版本、校验和或解析器。serde 别名 corpus 因总锁文件摘要变化，在两个平台重新调用同一冻结探针和原 serde 库；54 条输入、输出、探针源码及两平台二进制/库摘要逐项不变，只更新当前锁文件摘要，原来源检查和全部断言保留。最终关联组在两平台的 092256 通过：账号、ioskeyboard、serde、weburl、netx、svc、router、bridge 的 race、vet 和无 cgo 回归，以及 Windows 交叉 vet；原 Android 设置依赖图检查也通过，没有放宽测试断言或超时。Linux 此前的依赖图超时定位到 Go 为测试程序读取 VCS 信息时的 git status 文件 I/O 等待，刷新本任务索引后同一原命令通过，不修改源码或 Go 构建参数绕过。

常用语与下载链接的后续切片继续使用同一账号 HTTP 拥有者。常用语发送前按原列表规则校验并检查 256 KiB 的 serde 请求字节，返回列表按 1 MiB 响应上限和原模型验证，409 不重试；会话预检先于鉴权。下载链接只接受原七个平台名，收件地址由服务端决定，2xx 正文不合规只返回缺省 sent_to，不把已完成的发送报告为失败。新增方法先对照冻结原库的公开 AccountApi 录制 HTTP，再接会话的登录代次与单次刷新守卫；不触及真实账号或邮件服务。

常用语和下载链接的 HTTP corpus 在两个原生平台扩为 336 条，全部输入、原函数输出与探针/模块源码摘要一致，原 253 条输入和输出逐项不变；原 services 库摘要也保持不变。新增 83 条覆盖常用语 serde 结构、Unicode/UTF-16 和请求/响应上限、原七个平台白名单、下载成功响应的容错与详细账号错误；15 种会话组合在两平台各跑 20 轮 race，守住单次刷新、409 不重试和同账号重登/换号丢弃结果。API 28 新程序继续跑六组实际加密流程、真实存储和常用语/下载会话，全部通过并清理隔离目录；程序摘要 d2081bb15d22164146257d2d32cd87ef9f03d65a77d0b71771edfd57e466e4b4，Rust 库与上一轮相同。真实 iOS SDK/cgo 和 Android NDK/PIE 构建通过，没有新增第三方依赖。新增接口后的完整关联组在 macOS 093001、Linux 093224 通过 race、vet、无 cgo 和 Windows 交叉 vet，旧 Android 依赖图检查继续通过。

模型目录和非流式聊天的后续切片复用同一账号客户端与网络代次。模型目录保留默认模型必须存在、最多 33 个唯一模型和每个 ID 的 200 字节限制；请求保留最多 16 条消息、每条 16 KiB、序列化后 64 KiB、固定 max_tokens=2048 与 stream=false。响应仍只取首个 assistant 选项，但先完整反序列化全部 choices，HTTP 正文与回复分别受原 16 KiB 上限约束，总超时 125 秒覆盖完整读取。旧 Chat 先鉴权，ChatChecked 在取凭据前检查参数和序列化长度；旧错误只交回 AccountError，checked 保留 AccountFailure。流式聊天单独迁移，不能拿本片通过作为 NET-C 全闭包完成的证据。

非流式聊天的原 HTTP corpus 在两平台扩为 466 条，新增 130 条模型/消息/响应场景，原 336 条输入和结果逐项不变，探针源码与原 services 摘要一致。20 种会话组合在两平台各跑 20 轮 race，覆盖刷新次数、审核错误和同账号重登/换号守卫；超大合法请求使用含非空白前缀的消息，单独验证 64 KiB 预检先于鉴权。全部 466 条在 API 28 的隔离 Go 程序回放，并继续运行实际 Rust 加密和文件存储回归；程序摘要 f8b8d680d56c45477b09c8b423c71d300bd2e5de882304ec0e7d5e6d08b4323d，Rust 库仍为 9b5bbfbed59553045872f78fb0f8a6049c502fb11782712bda17d93087d8c554，设备目录清理完成。完整关联组在两平台的 095435 通过 race、vet、无 cgo 和 Windows 交叉 vet，真实 iOS SDK/cgo 与 Android NDK/PIE 也通过；ABI 1.3 默认 Go 绑定的单测和 vet 在两平台 094614 通过。

登录设备的网络切片保留服务端会话 ID 的 64 位小写十六进制、外层 sessions 数组、先截取前 50 行再跳过坏行，以及未知平台和空的客户端元信息。时间兼容以锁定的 time 0.3.55 为准：标准库 time.Parse 负责日历、时区和小数秒；有界词法适配保留原库允许的任意单字节日期分隔符、小写 z 与月末 UTC 的闰秒，并排除 Go 额外接受的一位小时、逗号小数与越界时区。原始时间文本保持原样；设备查询和撤销均从同一账号网络拥有者出站，后续会话组合仍需验证注销与登录代次。

设备 HTTP 的两平台原库 corpus 各有 240 条，输入、输出、源文件摘要完全一致；覆盖 128 种单字节分隔符、UTC 月末闰秒、时区与 64 字节上限、逐字段错型、未知平台、空元信息和先截取再过滤。API 28 同一个隔离程序完整回放这 240 条，并与上述 466 条账号 HTTP、实际引擎和存储测试同跑。设备网络客户端已实现，设备会话的组合动作与其余账号消费者继续按 NET-C 闭包推进。

流式聊天继续沿用无 I/O codec 的边界：既有解码器只识别带冒号的 data: 行，对未结束事件、1 MiB 单行/拼接数据和 4 MiB 总输入保留自己的合同；标准 SSE 库的 bare data、EOF 派发与按整事件限额不能直接替代。后续只将已有分帧、BOM 和字节界限提取到 engine-runtime 的共享 sans-IO codec，经正式追加 ABI 的流句柄增量调用；Go 继续持有 HTTP、令牌、125 秒取消、回压、JSON 增量的账号规则、回调与请求 ID 的所有权。这样保留同一份既有协议实现，不在 Go 重写 SSE 分帧，也不为过渡期另设 dispatch；流句柄在结束或取消时释放，不能累积跨 chunk 的 JSON 状态拷贝。本片仍须用原公开流式客户端的实际输出验证后，才实施与切换调用方。

流式分帧按 ABI 1.4 追加 new/feed/free 三个入口，构造时显式传入单行、拼接数据和总字节上限，返回原始事件字节与失败前的事件；账号 JSON、[DONE]、回复长度和错误分类由 Go 处理。Rust 的迭代式分帧允许旧消费者在 [DONE] 或账号错误处停止，保持同一块里先输出、后报错的顺序；C ABI 的句柄保存跨块状态，禁止用逐块 JSON 恢复复制整个缓冲。Go 最低 ABI 和既有 group 不变，仅新流 group 需要 1.4。两平台实际 ABI 1.3 共享库已独立冻结，摘要分别为 macOS 7c45217a3ea9bbbbf592f4de0d923c401b43b9fcda3dba1d4f3f8401345b6257、Linux 4fa119486d365777ddadaf896420be6a3011f0910b2fcec078aaf4c4c837f62e；冻结时通过公开元数据函数确认版本，不推测二进制对应的提交。

### 3.4 Go 依赖

以下依赖都不需要 cgo，但新增依赖都要用户逐个确认；版本 not checked。

| 模块 | 用途 |
|---|---|
| 标准库 | `net/http`、`crypto/{ecdh,hkdf,hmac,sha256,md5,rand}`、`compress/{gzip,bzip2}`、`archive/{zip,tar}`、`encoding/{json,xml,base64,binary}`、`image/{png,jpeg,gif}`、`mime/multipart`、`time/tzdata` |
| `golang.org/x/sys` | flock、openat、renameat2、LockFileEx、注册表、SO_PEERCRED（已是间接依赖） |
| `golang.org/x/crypto` | `chacha20poly1305.NewX`；TLS 根集合由 NET-B 单独验证并固定，不能仅靠 `x509roots/fallback` 导入断言与 reqwest 的 webpki 根等价 |
| `golang.org/x/image` | WebP 静帧、vp8、vp8l；动画 WebP 自己写 ANMF 解复用（`x/image@v0.45.0/webp/decode.go:164` 不解析动画） |
| `golang.org/x/net` | idna；webdav 只在测试里用 |
| `golang.org/x/text` | scel 的 UTF-16LE |
| `github.com/ebitengine/purego` | 引擎、libllama、macOS SystemConfiguration 代理、Security.framework、TIS 和 NSWorkspace（已有） |
| `github.com/go-json-experiment/json` | 实现 `sjson` 的基础，可控制转义 |
| `github.com/pelletier/go-toml/v2` | plugin.toml、skin.toml |
| `uuid`（Go 1.27 标准库） | 会话 ID 的生成、解析与文本编码；沿用 Rust 接受的四种形式，URN 前缀大小写由边界兼容层规范化 |
| `github.com/nationallibraryofnorway/whatwg-url` | 偏好里 URL 的 WHATWG 解析，与 rust-url 一致（v0.9.0，要求 go 1.27；用户 2026-11-16 批准，见 10.3 节） |
| `github.com/rivo/uniseg` | 统计时的字形簇切分 |
| `github.com/yuin/goldmark` | 通知的 Markdown（已在 NSGo 的依赖图里） |
| `github.com/coder/websocket` | Doubao ASR 传输（帧编解码在 E 里） |
| `github.com/kettek/apng` | APNG 帧计数；是否满足帧预算 not checked |
| `github.com/nathan-osman/go-sunrise` | 世界时钟的日出日落；结果可能与 Rust 的 sunrise 差几秒 |
| `github.com/fsnotify/fsnotify` | 偏好监视（取代 desktop_monitor） |
| `github.com/godbus/dbus/v5` | Linux 上 IBus/Fcitx 的安装与探测 |
| `github.com/Microsoft/go-winio` | named pipe 服务端与 DACL |
| `github.com/modelcontextprotocol/go-sdk` | 只给 msime-mcp，官方 SDK |
| `modernc.org/sqlite` | 只给 msime-clipboard-relay，独立进程 |

不用的库：

- go-pinyin：改用 `msime_engine_hanzi_to_pinyin`。
- Go 版 OpenCC：改用 `msime_engine_convert_chinese`。
- wazero、wasmtime-go、wasmer-go：脚本留在 E 里。
- `gen2brain/webp`：自己写 ANMF 解复用，不引入。

### 3.5 本机 IPC（core-ipc/v1）

- **传输**
  - macOS、Linux：Unix stream socket，目录权限 0700，socket 0600，用 `getpeereid`/`SO_PEERCRED` 校验 uid。macOS 的 `sun_path` 上限是 104 字节，所以 socket 放在 `$TMPDIR/msime-<uid>/core.sock`，这里不在偏好目录下（not checked：`$TMPDIR` 在 IMK 进程里是否稳定）。
  - Windows：named pipe，DACL 只放行当前用户。
  - Android：abstract socket，用 SO_PEERCRED 校验。
  - 不用 TCP。
- **帧格式**：`u32 LE 长度` 加 UTF-8 JSON。
  - 请求：`{"id","method","params"}`
  - 回复：`{"id","envelope"}`，信封就是 wire v1 的信封，与 `crates/host-bridge` 和 `rust.Transport`（`apps/settings-nsgo/internal/rust/transport.go:8`）相同。
  - 推送：`{"event","data"}`。
  - 单帧上限 1 MiB，大内容只传路径。连接后先调 `dispatch.describe`，必须返回 abi 3 和 dispatch 1。
- **宿主会用到的方法**

| 方法 | 频率 |
|---|---|
| `config.subscribe`，推送 `config.changed{generation}`；宿主收到后调 `input_reload` | 偏好变更时 |
| `online.fetch{query}`：core 用 codec 建请求，带上凭据发 HTTP，再 parse，把 rows 交给宿主去 `apply_online`；`translation.fetch`、`gloss.fetch`、`voice.stream.*` | 每次停顿（Windows 去抖 500 ms，`input-runtime/src/lib.rs:76`） |
| `events.commit[]`（最多 250 ms 合并一批）、`telemetry.record`、`clipboard.capture` | 单向发送，不等回复 |
| `panel.open`、`clipboard.history.*`、`skin.resolve`、`resource.status`、`account.status` | 用户操作时 |

- **降级**：连不上守护进程时，打字不受影响。在线行不出现；事件写进有上限的 spool，满了丢最旧的；每 5 秒重连一次。最后一个客户端断开 5 分钟后，如果没有待跑的任务，守护进程退出。
- **门槛**：4 KiB 帧往返 p99 < 1 ms，在每个平台上实测（WP0-H）。

---

## 4. 数据兼容规则

原则：**文件名、锁的种类、JSON 字节都和今天一致**。过渡期里，Rust 写入方（还没迁移的宿主）和 Go 写入方会同时锁同一批文件，所以锁协议就是双方之间的接口。

### 4.1 文件层

1. **路径与锁。** 文件名、目录和锁文件名完全不变。原稿写「清单见 client-services 读者 §3」，但那份只读清单没有提交进仓库（`.agents/notes` 下没有），所以清单改由 WP0-O 生成到 `shared/contracts/persisted-state/inventory.json`：每个文件的路径模板、格式（JSON/JSONL/二进制/目录）、编码器（serde pretty、compact、自定义）、锁文件与锁种类、写入方（今天的 crate 与进程）、读取方、是否字节敏感。偏好以外的格式（打字统计、遥测队列、剪贴板历史、生词本与背单词、皮肤库、插件安装目录、账号会话、凭据文件、通知缓存、更新状态、资源包状态、Linux 的 `runtime-options.json`）的兼容规则以这份清单为准，P2 之后每迁一个写入方就在清单里改它的 owner。`.msime-dictionary-access.lock` 的名字和锁类型受 `crates/engine/src/access.rs:17,428` 约束，Go 不自己加这把锁，一律经 `msime_engine_lease_*`。锁的种类：Unix 用 flock，Windows 用 LockFileEx，Android 用 flock（`client-base/src/file_lock.rs:215-235,368-380`）。
2. **原子写。** 目录 0700、文件 0600；先写临时文件并 fsync，然后 `renameat2(RENAME_NOREPLACE)`，不支持时退回 link（`client-base/src/storage.rs:487-580`）；路径走 O_NOFOLLOW 逐级打开；读取有上限。
3. **偏好。**
   - 信封 `{format_version:1, revision, preferences}` 用 `deny_unknown_fields`（`preferences.rs:5680-5686`），按 revision 做 CAS（`:6347-6356`），内容相同不重写（`:6541`），用 pretty 格式输出（`:6553-6556`）。
   - 未知键和未知数组元素原样带回（`:6056-6064,6849`）。
   - 文件损坏时备份为 `.corrupt-YYYYMMDD-HHMMSS`，revision 以 epoch 秒重启（`:6564-6642`）。
   - 目录只读时不加锁直接读（`:6012-6016`）。
   - 等于出厂默认值的字段省略；迁移标记只增不减（`:6519-6531`）。
4. **旧格式只读解码。** HarmonyOS 的扁平会话布局，`expires_at` 以毫秒计（`account/file_storage.rs:5`）；Android 的 `state.bin`，魔数 `MSQ1` = 0x4d535131，大端（`cloud/snapshot_queue/android_v1.rs:1-14`）。
5. **新增文件。**
   - `shared/contracts/event-spool/v1`：JSONL 段文件，每行 `{kind, ts, payload}`。 持久化清单的 `event-spool` 条目显式记录库级写入、原子发布和读取上限；扫描器不识别该写入器的 `OpenOptions`、`write_all`、`rename` 组合，不能以生成器没有发现调用点为由省略。宿主尚未接入的阶段不把目标平台进程记成现有写入者，接入时再补实际进程归属。
   - `resolved-skin/v1`、`resolved-tables/v1`，都带 generation。
   - `run/core.lock`、`run/core-owner.lock`，以及 socket 或 pipe。
   - iOS App Group 里的 spool，Android 的 `files/core-spool/`。

### 4.2 字节敏感的地方

`core/base/sjson` 必须与 serde_json 的输出逐字节一致。规则：

- serde_json 没开 `preserve_order`（`Cargo.toml:35`），所以 map 键排序；结构体按 Rust 声明顺序输出。
- 不转义 `<>&`、U+2028、U+2029。
- 浮点按最短表示，指数带符号：写 `1e+21`、`1e-7`、`1.0`、`-0.0`，十进制指数 -5..=15 内用定点（WP0-K2 实测；锁定的 serde_json 1.0.154 用 zmij，不是 ryu，`zmij/src/lib.rs:270,320,606-619`）。解码沿用 serde_json 未开 `float_roundtrip` 的算法，Go 与 Rust 读出的值相同，但不一定是正确舍入的值。
- 不能用 `encoding/json` 的默认编码：它把 `<>&` 转义，serde_json 不转义（WP0-H）。一律走 `core/base/sjson`；`core/wire` 的成功、失败信封、额外错误字段和事件同样遵守这条，`SetEscapeHTML(false)` 仍会转义 U+2028/U+2029，不能替代兼容编码器。无参数的方法保留 `args: null`，没有 job 的事件省略 `job` 字段，分别用参数列表的 JSON 编码和零值省略标签固定这两个协议形状。
- 支持 pretty 输出。
- 遇到重复键报错；只在对应的结构体上 `DisallowUnknownFields`。
- base64 一律 `RawURLEncoding.Strict()`。

必须逐字节一致的位置：

- `ResourceSet::generation()`（`client-core/src/resources.rs:20-34,132-136`）
- cloud_sync 的 `value_digest`（`account/cloud_sync/policy.rs:246-248,269`）
- 偏好文件的 pretty 输出
- `runtime-options.json` 的大小
- msime-pack 的 `hash`（`scripts/build-official-plugins.sh:9`）

不一致的后果：所有用户已安装的资源被当成新的，同步基线被全部判为已修改。

### 4.3 协议

以下协议**一律不升级**，只用 known-answer 向量和 Rust、Go 双向互解来验收：

- 云剪贴板 E2E `v1.`（`cloud/clipboard_e2e.rs:20-25`）
- MSL1 学习同步：Padmé 填充，gzip 的 mtime 为 0（`learning_e2e.rs:25-48,222-236`）。gzip 压出来的字节可以不同，Padmé 长度必须相同。
- 词库 WebDAV：HKDF info、AAD、哈希链、HLC 与 LWW（`cloud/dictionary_sync/crypto.rs:1-24`，`log.rs:88-90,181-187`）
- 剪贴板 WebDAV（`clipboard_webdav.rs:60-97`）
- 后端约 90 个 `/v1/*` 路径（`account.rs:15`）
- 第三方接口签名：TC3、ACS3、NiuTrans。这部分已经在 E 的 codec 里，Go 不再实现。

X25519 的差异：Go 拒绝全零共享密钥，dalek 不拒绝。只有恶意输入会触发，记录在案。TLS 继续用内置根证书；代理继续读系统设置：macOS 用 purego 调 SystemConfiguration，Windows 读注册表。

---

## 5. HarmonyOS、Win7 与 32 位 Windows

**HarmonyOS** 是唯一在 Go 这条路上达不到目标的平台。

- 按键路径：P4 之后，`client_napi.cpp` 只包 E。ArkTS 键盘直接得到每键编排、偏好读写、在线编解码、spool 和引擎冷路径，所以今天 149 个 NAPI 导出里，大约 75 个会话类和约 30 个引擎或编解码类都落在 E 上。这个数字是估计，以 WP0-C 的分类为准。
- 剩下大约 45 到 70 个是纯服务调用：账号、云同步、皮肤管理、插件、遥测上传、通知、更新、剪贴板同步等。**推荐用 ArkTS 重写**，放在 `platforms/harmony/entry/src/main/ets/core/`。网络走 `@ohos.net.http`，加密走 `@ohos.security.cryptoFramework`；该框架有没有 XChaCha20 not checked，这决定 E2E 云剪贴板能不能直接移植。验收用和 Go 同一批 `shared/contracts/*/cases.json`、E2E 向量和录制语料。
- 重写完成前，HarmonyOS 冻结在 host-api 的最后一个发布分支（`release/harmony-host-api`）上。**这段时间设备上的 Rust 不止 libmsime_engine**，这是本设计唯一的产品 Rust 例外。
- 值得花一天做的 spike：用 `GOOS=linux GOARCH=arm64` 编出的静态 Go 能否在 HarmonyOS NEXT 的应用沙箱里执行或加载。结论 not checked；如果可行，可以少做 ArkTS 重写。
- 设置页另有一条可能的路：把 NSGo 的 web 目标（WASM，`embedding.md:26,42-48`）放进 ArkWeb，可行性 not checked。这条路只能解决设置 UI。

**Win7** 冻结在最后一个基于 host-api 的版本，单开 LTS 分支，只修安全问题。

**32 位 Windows 操作系统**：TIP 的 x86 构建照常发布，只依赖 i686 的 `msime_engine.dll`。msime-core 只发 amd64 和 arm64，原因见 0.2 第 6 条。产品是否支持 32 位 Windows 10，not checked，见第 10 节问题 3。

---

## 6. 设置 app：从 `msime_client_call` 切到进程内 Go

1. **S1 路由 transport。** 新增 `apps/settings-nsgo/internal/rust/transport_gocore.go`，在 `client.go:85-93` 的 `open` 里把 `platformTransport` 包成 `router.New(fallback)`。它必须响应 `dispatch.describe`，返回 abi 3 和 dispatch 1（`describe.go:10-12`）；方法表是 Go 与 Rust 的合并结果。页面、`prefs`、`widgets` 一行不改：97 个页面文件里的 349 处调用，以及 26 个 `CheckMethods` 测试文件继续有效。
2. **S2 逐方法切换。** 每个方法的状态是 `rust`、`go` 或 `shadow`。
   - **shadow 只用于纯函数**（请求构建、解析、markdown、world_clock、`*_endpoint_issue`），只在开发版上开：两边都调，以 Rust 结果为准，不一致就写诊断。
   - **有状态的方法** 在 CI 差分全过、dogfood 一周后**直接切换**，不做双写。
   - 紧急回退：`MSIME_CORE_ROUTE=<method>=rust`。
   - 过渡期 Go ring 是事件的权威来源。Rust 方法产生的事件由一个 goroutine 长轮询后转发进来；job id 用最高位标记来源。这些转发代码在 S3 删除。
3. **S3 收尾。** fallback 为空以后：
   - 删除 `transport_purego.go` 里加载 host 库的路径、`initHost`，以及 `host.call`/`ServeHost` 里只为 Rust 回调存在的分支（`client.go:349-418`）。
   - `transport_ios.go` 改为直接调同一 c-archive 里的 Go。
   - Android 换成 `transport_socket.go`，删除 `msime.call`、`NsgoHostLedger` 和 `NsgoCalls`（`NsgoHostHandlers.java:89,229-240`），保留 `native.*` handler（`:90-155`）。
   - `store:true` 会话存储注入（`client.go:251-308`）改为 Go 服务经 `host.call` 调 `native.session_store`。
4. **S4（可选）：** 改成类型化的 Go API。等差分全部通过后再决定，不在本计划内。

---

## 7. 测试与等价性

1. **引擎层不动。** `crates/engine/tests/golden.rs` 的 300 个场景和 4 个 real 集保持原样。`engine-capi/tests/golden_replay.rs` 扩展到 G1–G3：`REPLAYED_FLOOR` 从 240 提到 300（`:43`），今天被跳过的九键、键格、在线、`reset_cache`（`:141-148`）和非 ASCII 键（`:202-205`）都改为真实回放。engine-go 上写一份 Go 版 replay。
2. **宿主层 golden，在 P0 就录。** 趁 host-api 还完整，`tools/host-golden/` 用今天的 `msime_client_*` 跑 `crates/host-api/tests/golden/scenarios/*.json`，逐步录下 View JSON、commit 和 facts，存为 `expected/`。场景格式沿用引擎 golden 的 `{name, options, steps:[{op,arg}]}`，op 扩展出 touch、glide、grid、nine_key、online_apply、lifecycle 等。种子场景从 host-api 的 1,294 个测试和 input-runtime 的 482 个测试里挑。回放分三层：`engine-capi/tests/input_replay.rs`、engine-go，以及 Android 和 iOS 的 instrumented 子集。
   - **Go 宿主回放的夹具边界。** `stage_golden` 复用 P38 的 Rust 夹具铺设，真实旧宿主提供完整偏好文档，再用 TypingPreferences::defaults(full, Macos) 还原原录制的 macOS full 打字配置，按相同 HostOptions 映射产生 G1 构造文档，并由正式插件包读取器解析初始短语表。输出路径只含 `$ROOT` 占位符，目标目录必须为空且先规范为绝对路径；不让相对路径改变包信任校验。Go 只按字节复制数据库，在两份独立临时根上重复回放，通过 `InputSession` 执行每个正式操作；SQL 由 Rust 执行。夹具声明的文本文件与构造文档在每次回放前替换 `$ROOT`。JSON 解码保留整数，按原 recorder 规则只归一化根路径和数字 session 标识，generation、其它数字及全部视图字段保持。220 个可达场景全部运行两次，并逐步对照原 `expected/`；另外 13 个延期 G2 场景的名称与首个缺入口操作固定为 P38 的同一集合，新的未知操作直接失败。Go 调用的成功或失败也逐次对照原录制，不靠视图未变吞掉驱动错误。 生命周期的原始标量返回经 G1 的 answer/applied 真值比较；结束记录先真正 Close，再按 recorder 约定记无视图，不访问已释放句柄。Linux 同提交的 CAPI 与双导出 host 库已通过动态/静态、普通/race 的八组完整 Go SDK 标签测试；每组包含 220 场景两次回放。两个静态程序各只含一份 engine、engine-runtime、rusqlite 和 libsqlite3_sys。缺少 MSIME_GOLDEN_STAGED 的独立负例确实失败于所需参数，Linux vet、Windows amd64/arm64 交叉 vet 和无 allow 分层门禁通过。macOS 集成后重新构建同提交的 CAPI 和双导出 host 产物，完整 examples clippy、动态/静态各库的普通/race 八组 Go SDK 回放、vet、缺夹具负例均通过；静态程序的 engine、runtime、rusqlite、libsqlite3_sys 各只有一份。静态系统链接参数取自本次 rustc 实际打印的 native-static-libs，不借另一镜像的活动产物或库路径。 集成 quick 门禁在同一生产代码上通过（14 分 52 秒）；notes 校验与 diff 检查通过。 原宿主录制 README 的命令使用 macOS 构建；Linux 的 `source_ai_default()` 固定为关、endpoint/model 为空，直接用 Linux 出厂配置回放现有金文件会出现 17 个在线场景差异，其中一例连候选应用也不同。这里显式携带 recording.platform=macos/edition=full，不改金文件或产品默认值；Linux 本机出厂行为继续由已有 polish_and_ai_first_run_follow_the_source_on_desktop_ports 及 P38 真实旧宿主/G1 原始字节对照守住。
3. **P1 的搬迁靠原有测试守护。** host-api 改为建在 engine-runtime 上之后，现有约 1,780 个测试原样守着搬过去的代码。另加 `view_json` 与旧 `msime_client_view` 的逐字节对照。P1C-38 的每个场景使用同一测试程序、同一份双导出库，两条 ABI 分别在全新子进程中顺序运行，并重铺完全相同的临时根目录；`Runtime::new_with_touch_layout` 的进程全局 `NEXT_SESSION` 让同进程里先后创建的两个会话必定有不同的 `View.session`，不能为凑逐字节相等而重置产品计数器或归一化原串。子进程隔离同时保留初始计数、学习和连接缓存的一致起点；P1C-39 另行核对每个产物只含一份引擎与 SQLite。新延迟入口的计时标签明确为 `key + view_json + string_free`，旧基准的 `character + string_free` 已在 `character` 内序列化 View，不能把二者误称为相同的调用序列。 `TypingPreferences` 不是完整当前偏好文档：基准构造文档须同时保留 `smart_punctuation_migrated`、`translation_ai_migrated`、`keyboard_reranker_migrated`，并经权威读取器行为测试确认 off/on 不被旧文档迁移合法翻转。
- **P1 退出时的账号时间前提。** Linux 全量回归暴露升级会话用例的偶发失败：当前代码独立运行 12 次有 4 次失败，补充诊断又有 2/12 次失败；失败时键盘和设置应用的 `expires_at_unix_ms` 精确相同（一次为 `1794925150573`）。原测试在真实系统时钟的同一毫秒内执行两次固定 15 分钟有效期的刷新，却断言第二份必定更晚；旧基线 12 次通过只能说明未碰到该时序，不能证明该假设。修复仅在测试构建里为会话提供签发时刻，升级链路明确使用相差 1 毫秒的两个时刻，并断言生成的过期时间；正式构建仍使用系统时钟，严格较晚才采用的契约不变，原有相同过期时间、两个导入方向均保持本地的回归不变。拒绝通过 sleep 等待时钟推进，因为它仍依赖调度和墙钟；也不放宽采用断言、不改固定有效期、不改金文件。
- **P1 退出时的遥测测试连接模式。** macOS 的独立 `client-services` 全量运行在遥测回环服务器的 `read_exact` 得到 `WouldBlock`，同一测试单跑通过，生产遥测代码与 P1 基线未变。原生 `accept` 探针确认 macOS 会继承监听器的 `O_NONBLOCK`；监听器为了给 accept 设置有界等待而开启非阻塞，接受的连接却直接按阻塞方式读请求，只在请求字节已到齐时碰巧通过。测试服务器接受连接后显式 `set_nonblocking(false)`，继续保留原有 5 秒读取超时、请求正文/无凭据检查和重定向陷阱；不延长超时、不重试吞错误、不改正式客户端。
- **远程构建的原生测试夹具。** macOS `shortcut-test` 的日文真实会话回归原先只按 `__FILE__` 找仓库金文件，Studio 编译出的绝对路径在本地图形会话不存在，单独拉回二进制无法执行完整 suite。该用例复用宿主 golden 已有的 `MSIME_HOST_TEST_REPO` 约定读取指定仓库；未设置时继续使用编译路径，指定路径缺文件仍由原断言失败。拉回二进制时核对远端/本地 SHA-256，并从与二进制同版本、夹具字节相同的仓库运行；不创建伪造的编译机绝对路径、不删用例、不安装日常输入法。
- **原生偏好覆盖检查跟随实际读取方。** P1C-41 全量门禁的 `preference-coverage` 漏扫了从 host-api 搬到 `engine-runtime/src/session/options.rs` 和 `session/state.rs` 的生产读取代码，把搭配权重、触屏方案、候选翻译范围等误报为无人消费。扫描集合只补这两个实际读取文件，不包含定义所有字段的 `prefs/types.rs`，不新增 `NOT_APPLICABLE` 豁免；同一入口恢复为 472 项中 400 项可达、72 项按原说明不适用，包含 283 个嵌套字段。
4. **服务差分。**
   - 双 transport：同一请求发给 `crates/host-bridge`（Rust）和 `cmd/msime-core-bridge`（Go），两边各用独立的临时状态根，比较规范化之后的信封和落盘的文件树。规范化处理路径、revision、时间戳和随机 id，手法同 `golden_replay.rs:208-232`。4.2 节列的文件做字节比较，其余做语义 JSON 比较。
   - 语料来自 22 个 bridge 测试文件（68 个测试）、录下来的设置会话、fuzz 生成的参数，以及过渡期在 host-api 里用环境变量开启的调用录制器。
   - **删除 Rust 之前**，把这些输出冻结到 `testdata/recorded/*.jsonl`，oracle 删掉以后回归保护仍然有效。
   - 录制值与当前 Rust A 的比较仅允许已核实的环境字段漂移：同版本的合法发布日期、macOS 系统版本和设备列表、同 bundle 的 `.app` 显示后缀，以及实际 Linux 会话 `settings.host_capabilities` 的架构、系统名称、内核、可选设备名和 `read_aloud`。Linux 字段逐项校验存在性、类型、支持的架构及有界干净文本。Linux `settings.oobe_status` 的 `system_enabled`、`system_current` 来自实际系统输入源探针，字段必须存在且为 `null` 或布尔值；只允许这两个探针事实与旧录制不同，`preferences_saved`、`resources_ready`、`onboarding_seen` 及未知字段不变。不能放宽系统字体、输入框架、候选限制、原生画布能力或其他业务字段。A-B、事件和文件树比较保留完整值，不能用录制规范化隐藏 Go 实现差异。服务差分构建必须保留有效的 Git VCS 日期，或与 Rust 构建传入同一份明确发布日期；`-buildvcs=false` 会让 Go 日期为 `null`，不是可以放宽 A-B 的环境差异。
   - 普通回放步骤完成前不得发送下一步；仅检测到等待后续 `host.reply` 的真实 host call 时允许推进。等待受 session context 与请求的 `StepTimeout`（默认一分钟）控制，请求失败或截止即中止并回收两侧进程、pump 与请求 goroutine。Linux 状态探针在 Rust 和 Go 中均允许四十秒，三十秒后静默推进会让后续修复偏好的步骤改变尚未读完的 OOBE 结果。
   - 设置页的桥接回归按实际平台定位控件：Linux 语音地址属于独立服务凭据编辑器，其他桌面平台属于偏好地址输入框。非法 HTTP 地址、错误提示和不保存的断言都保持；不能为了让选择器命中而把实际 Linux 测试改成模拟其他平台。
5. **直接复用的夹具。**
   - `client-core/tests/fixtures/released-preferences/` 里 6 个版本的偏好文件：load 再 save，必须逐字节相同。
   - `client-services/tests/fixtures/plugin-packs/{valid,invalid}` 的 101 例：中文拒绝文案必须完全一致（`plugins/tests.rs:1911-1917`）。
   - `candidate-skins/verify-*`。
   - `shared/contracts/*/cases.json`。
   - `onnx-rerank/tests/fixtures/golden.jsonl`，随 E 保留。
6. **跨语言向量，Rust 删除前必须提交。** `shared/contracts/e2e-vectors/`（clipboard v1、MSL1、dictsync），`shared/contracts/serde-bytes/`（generation、value_digest、偏好 pretty 输出）。词库同步的模拟测试（1.8k 行）移植到 Go，再跑一组混合副本（Rust 与 Go 混用）的收敛测试。
7. **跨语言并发锁。** Rust 进程、Go 进程和 C 调用方（`preferences_patch`）交替对 preferences 做 CAS，再加上 quiesce 和访问租约，跑 N 轮，断言不丢更新、revision 单调递增。 测试默认一千次成功保存，按通道通知限制两种语言的成功次数领先量，避免快的一方耗尽总次数却把调度差异误报为没有竞争；丢失更新、冲突、交接次数和每个中间修订均能由两边读取的断言不减少。场景预算默认四分钟，慢机可通过 `MSIME_PREFS_CROSSLANG_TIMEOUT` 指定正值且不超过三十分钟；单次桥调用的两分钟上限保持独立。验证剪贴板历史时按同一份偏好的容量读取，不能用默认五十条截断配置为一千条的夹具。
8. **IPC 测试。** 对帧解码器做 `go test -fuzz`。混沌测试：打字过程中反复杀掉 msime-core，打字不能中断，事件不能重复上报。
9. **黑盒测试。** `crates/mcp-server/tests/stdio.rs`（1,454 行）改为指向 Go 版 msime-mcp。
10. **延迟。** 每个宿主在迁移前后都用 latency-3 的同一份语料（1791 键）测一遍，p50 和 p95 都不得劣于基线超过 5%。latency-3 是 `crates/input-runtime/examples/{convert_eval,rerank_latency}` 在 runtime 层测的（`docs/measurements/2026-10-19-runtime-embedding-direct-write/README.md:19-22`），不是宿主端到端：P1 把这两个 example 连同 `resources/eval/` 的用法搬进 engine-runtime（第 9 节），并新增一个走 `msime_engine_input_*` 的同语料测量入口；宿主层的「迁移前」基线要在 P1 之前用今天的 `msime_client_*` 录一次，否则迁移前后没有同口径的数字可比。iOS 在最老的支持机型上测 footprint。
11. **源码文本门禁。** `scripts/test-*.py` 中有 65 个引用 `crates/`，逐个改为对照 Go 源码，或者下线。
12. **前置条件。** settings-nsgo 的测试基线必须先全绿（WP0-B）。
13. **进程内重建。** 桌面 monitor 保留进程级唯一实例，关闭状态归属注册它的 Core token；最新成功的 start 接管实例与事件接收者，同目录复用原轮询 goroutine。关闭旧 Core 只回收它仍持有的实例，不能永久禁用后续 Core 或误杀新所有者的 monitor；显式 stop 仍为进程级命令。全局语音配置 helper 保持 Rust 的有界异步契约，不把轮询已退出说成所有异步工作均已结束。
14. **注册唯一性。** 按当前 GOOS 分别在独立 Core 注册各 svc 区，检查方法名不相交；不能只看最终 `dispatch.describe`，因为 registry 的覆盖会让重复注册静默消失。
15. **偏好测试迁移归属。** 每条 Rust 用例只由一条完整的 Go 用例持有 `rust:` 标记，输入和全部断言必须在归属用例中保留；文件层的补充回归照常保留，但不能重复认领标记。发现断言分散在文件层和偏好层时，先补全归属用例，再消除重复标记；标记唯一不等于行为覆盖完整。
   - 全部 328 条 Rust 偏好测试在普通 Go 测试中启用，不再依赖 `prefsport` 标签或已清空的失败账本。免写保存复用精确 JSON 树等值比较，使合法的浮点数正负零与 Rust `PartialEq` 一致；保留整数精度、Option、顺序和空集合语义，等值请求仍须检查 revision，并返回原快照和原文件。
16. **契约门禁也可能编译。** `p1-layer-checks.sh` 调用的 `run-checks.sh` 包含会执行 `cargo run` 的语音目录检查和编译 Swift 的 iOS 检查，不能当成纯文本扫描。磁盘不足时完整门禁与显式 build/test 一样放到合适的远端执行；不通过隐藏工具或改断言来跳过检查。Cargo 的全局 `build-dir` 可能把中间产物放在工作树之外，评估本机是否发生编译时必须结合具体检查日志和配置，不能只看该工作树的 `target/` 大小；共享缓存不按单个工作树的归属清理。
17. **回放隔离也要隔离工具 shim。** 替换 HOME、清空 XDG 后继续继承主机 Mise shim 会失去原工具解析上下文；Linux 回放曾使 `python3 /usr/bin/msime-linux-setup --status --json` 实际反复进入 Mise，产生约七万九千线程。`IsolatedEnv` 按替换前的 HOME、XDG 和 Mise 目录变量定位 shim，以规范化的整项路径从继承 PATH 剔除，保留直接工具目录、普通路径、顺序和调用方显式 fixture PATH；不通过忽略文件树污染或删共享缓存来掩盖问题。仅在全局 TOML 中指定、未通过标准目录或环境暴露的任意自定义 shim 目录需要显式 `MISE_SHIMS_DIR`。回归使用只输出标记的合成 shim；真实工具解析验证只查路径、不执行 shim，并由 systemd 临时服务限制任务数和运行时长，结束检查服务已回收。

---

## 8. 分阶段计划与退出条件

**P0 基线、决策与 spike（3–4 周；第一阶段的工作包见同目录的 `2026-11-15-nsgo-go-core-work-packages.json`）**

- 内容：settings-nsgo 测试转绿；并入 engine-go；生成导出清单分类；录制宿主 golden；搭 `core/` 骨架（wire、router 的全 rust 模式、sjson、filelock、差分 harness），差分在 Rust 对 Rust 时为零。
- 六个 spike：
  1. cdylib 双导出；
  2. engine-go 的 cgo 变体（iOS c-archive、Android NDK c-shared）；
  3. IPC 延迟；
  4. macOS non-activating NSPanel 里放 NewView；
  5. iOS 扩展只带 E 时的内存；
  6. Android `:core` 的内存与存活。
- 交付证据，供用户拍板第 10 节的问题：贡献者统计（`git shortlog`）。
- 持久化状态清单（WP0-O）：4.1 节原来引用的「client-services 读者 §3」没有落进仓库，P2 开始写 Go 之前要有一份机器可读的清单。
- 退出条件：基线全绿；Rust 对 Rust 零差异；router 在全 rust 模式下 macOS 上的设置 app 测试全过（WP0-K1），Windows 和 Linux 上用用户的机器各跑一遍 settings-nsgo 的单元测试和 bridge 测试（`rbuild` 只有 macOS，见第 0 节开头）；每个 spike 有数据；WP0-O 的清单通过它自己的一致性测试；第 10 节问题 1–3 有答复。

**P1 engine-runtime 与 ABI 1.2（8–12 周）**

- 内容：完成 A1 的重新授权后，新建 `crates/engine-runtime`，按 2.1 节搬代码；接入 `onnx` 和 `scripts` 两个 feature；新增 typing-fields.json、prefs_reader、codec、spool；engine-capi 加 G1–G8 和 JNI shim；engine-go 补绑定；engine-wasm 改为依赖 engine-runtime；host-api 和 settings-host 改为经 engine-runtime 工作，并按 2.4 节双导出符号。`msime_client.h` 不变。
- 退出条件：Rust 全部测试通过；golden_replay 300/300；宿主 golden 回放通过；`view_json` 与旧 View 逐字节相同；latency-3 不劣于基线；各平台出包不变；`crates/host-api/src/lib.rs` 里不再有 `runtime.dispatch`。

**P2 Go 地基与设置 app 第一批（6–9 周）**

- 内容：`core/base`、`prefs`（先把 11.6k 行偏好测试移植过来当规格）、`prefs/runtimeopts`、`edition`、`resources`、`svc`、`owner`。设置 app 接入 S1。第一批迁移 settings-host 和从 Tauri 拆出来的模块：linux_setup、linux_data_directory、linux_runtime_options、desktop_monitor、credentials_file；再加纯 sans-IO 方法。
- 退出条件：released-preferences 6/6；serde-bytes 向量通过；跨语言锁测试通过；这些方法的差分为零；`crates/settings-host` 删除。

**P3 Go 服务全量（26–40 周）**

依赖顺序如下，每一批的流程都是：差分为零 → 方法切到 `go` → 对应的 Rust 测试移植到 Go。

- B2：词库、个人词典队列、collections、快照、学习同步（用 G8）。
- B3：主题、皮肤（含动画 WebP）、插件与脚本授权、resolved 产物。
- B4：账号、云同步、E2E、剪贴板 relay 与 WebDAV。
- B5：provider 的传输与凭据、语音、AI、资源包、词库更新、本地翻译（llama）。
- B6：遥测、统计（消费 spool）、通知、更新检查、诊断、剪贴板历史、单词本。

退出条件：设置 app 不经 fallback 就能跑完全部测试；Go 与 Rust 两边 `dispatch.describe` 的方法集合相等；在 macOS、Windows、Linux 和 iOS 上不再加载 Rust 宿主库。

**P4 msime-core 守护进程与桌面宿主（10–14 周，每个宿主只改一次）**

- 内容：`cmd/msime-core`、`core/ipc`、CoreClient、socket activation 与按需拉起、owner lock。宿主顺序：
  1. Linux IBus 和 Fcitx5，同时合并链接 host 库的 10 个辅助进程，并把 Python 服务（`msime-linux-online-provider`、`msime-linux-voice-provider`、`msime-linux-provider-session`、`msime-linux-setup`、`msime-linux-clipboard-monitor`、`msime_voice_local.py`）从 ctypes 调 host 库改为由 msime-core 接管或经 CC 调用，systemd 单元一并改；
  2. macOS IMK，连同 IMK 里的 Swift 后端（`MSIMERustClient.h` 函数表改指向 CC 的 C shim）；
  3. Windows Server、TIP 和 `msime-client-panels.exe`，`MSIME_WINDOWS_PANEL_HOST=native` 改为默认，手写识别从 `host-windows/src/ink*.rs` 改写成面板宿主里的 C++。

  键音改由 `platforms/common/keysound`（miniaudio）根据 `facts.sound_cue` 播放。HarmonyOS 的 `key_sound_render.cpp` 只覆盖解码，kira 今天另外做的打字旋律（变调）、上屏与成就音效、背景音乐的流式播放和混音（`host-api/Cargo.toml:44`）要在 keysound 里补齐，验收用 `crates/host-api/src/key_sound/tests.rs` 改写成的 C++ 测试。Tauri 里的麦克风采集（cpal + rubato）随 P6 的面板一起换掉，归属见第 10 节问题 11。
- 每个宿主的退出条件：源码里没有 `msime_client_` 符号（门禁 `scripts/test-host-no-host-api.py`，扫描范围包括 `.py`、`.swift`、`.java` 和 `shared/`，不只 C/C++）；杀掉 core 后打字正常；延迟不劣于基线；平台测试和真机打字验收通过；TIP 在它今天的每个架构上都能加载 `msime_engine.dll`。今天 Rust 只出 x64、x86、arm64 三份（`platforms/windows/Build-RustOutputs.ps1:38`），TIP 是 ARM64X，ARM64 半边 delay-load arm64 的宿主 DLL（`tsf/Arm64XDelayLoad.cmake`）；ARM64EC 半边加载哪一份 not checked，P4 前要按代码确认，原设计写的「x86、x64、ARM64EC 三份」不准确。

**P5 移动端（10–14 周）**

- 内容：Android 的 `:core`（c-shared）和 JNI shim，`:ime` 只链接 E，NSGo 设置改用 `transport_socket`，主进程的 Java 改用 Java `CoreClient`（`client_jni.cpp` 的 188 个入口按 WP0-C 拆分）。iOS app 用 c-archive，设置页以外直接调 `msime_client_*` 的 Swift 改为 `msime_core_call`；扩展只链接 E，接上 resolved 产物、spool 和 `preferences_patch`，扩展里的云剪贴板、账号释义和 AI 聊天按第 10 节问题 10 的决定处理。
- 退出条件：两个平台都不再有 host-api；iOS 扩展在 WP0-G 用的同一台设备上打字时 phys_footprint 不高于 WP0-G 测得的产品基线，Android `:ime` 与 `:core` 的 PSS 之和不高于 WP0-F 测得的产品 `:ime` 基线加 WP0-F 推荐方案的实测增量；延迟门槛同第 7 节第 10 条；键盘离线可用；在扩展里改偏好后立即生效，不需要 app 运行；五笔版和全拼版各一份没写过方案的偏好文档在扩展里读出的方案与 Go 一致。

**P6 去掉 Tauri 与 CLI（12–18 周）**

- 内容：
  - macOS 面板改用 `msime-panels`。
  - Linux 面板按第 10 节问题 5 的决定处理。
  - `legacy.Open` 的 14 个调用点，以及 macOS 上的输入源安装与卸载、OOBE 修复、数据目录迁移、Sparkle（settings 迁移笔记 §1.2），全部做成原生实现。
  - Go 版 msime-mcp、msime-pack（`run` 调 `msime_engine_script_run`）、msime-backend-engine、msime-clipboard-relay。
- 退出条件：设置 app 源码里没有 `legacy.Open` 调用；GTK 低于 4.14 的发行版按第 10 节问题 6 的答复落地（不支持就在安装脚本里拒绝并给出提示，支持就有可运行的最小设置页）；stdio.rs 黑盒测试通过；pack hash 逐字节一致。

**P7 删除（2–3 周）**

按第 9 节表格删除。退出条件：发给用户的二进制里，除 libmsime_engine 外没有 Rust（HarmonyOS 例外分支除外），由新门禁 `scripts/test-packages-rust-free.py` 对每个平台的发布产物逐个检查：解包后列出每个 Mach-O、PE、ELF，除 `libmsime_engine.*` 和 `msime_engine.dll` 外不得含 Rust 运行时的符号或字符串（`rust_begin_unwind`、`__rust_alloc`、`/rustc/` 路径）；workspace 只剩保留的 crate。

**PH HarmonyOS（不在本次范围，见 10.1 问题 2）**

原计划是 ArkTS 服务层加 NAPI 收窄（12–20 周）。用户决定先不做鸿蒙，本次只在 P7 之前切出 `release/harmony-host-api` 冻结分支。日后重启时的退出条件不变：`client_napi.cpp` 只包 E，冻结分支退役。

**工作量**：主线 P0–P7 约 77–114 工程师·周，即 18–27 工程师·月；HarmonyOS 不在范围内，不计入（原估约 3–5 个工程师·月）。一个人主导、并行跑多个 agent、人工审核时，日历时间约 10–15 个月。瓶颈在六个平台的真机验收，以及跨语言字节与锁的一致性，加人加 agent 压缩不了。最容易超支的三处：P3 B4（账号、同步、E2E）、P6 面板、P5 iOS 扩展。

---

## 9. 各 Rust crate 的删除时间表

| crate / 目录 | 去向 | 删除时点 |
|---|---|---|
| `crates/engine` | 保留 | 不删 |
| `crates/engine-capi` | 保留，扩为 ABI 1.2 | 不删 |
| `crates/path-trust` | 保留；Go 另有移植 | 不删 |
| `crates/engine-runtime`（新） | 保留 | 不删 |
| `crates/input-runtime` | 除 `providers.rs` 外并入 engine-runtime（原稿的搬迁清单漏了 `engine.rs` 570 行和 `lib.rs` 112 行，`lib.rs:76` 的 Windows 去抖常量也在这里）；`providers.rs` 移到 Go；`examples/` 9.3k 行测量工具（latency-3 用的 `convert_eval`、`rerank_latency`，以及 `typing_sim` 等）随 engine-runtime 搬，作为开发工具不进发布产物 | P1 结束时变成 re-export 薄壳；P4 Linux 宿主完成后删除 |
| `crates/onnx-rerank` | 并入 engine-capi 的 `onnx` feature | P1 结束 |
| `crates/script-runtime` | 并入 engine-capi 的 `scripts` feature | P1 结束 |
| `crates/settings-host` | Go `core/platform/*` | P2 结束 |
| `crates/host-api` | 逐键部分进 E，服务部分进 Go | 逐键部分在 P1 搬走；dispatcher 在 P3 结束时删；整个 crate 在 P5 结束、录制语料冻结后删 |
| `crates/client-core` | Go `core/*`；键路径用的 helper 进 engine-runtime | P5 结束 |
| `crates/client-services` | Go `core/*` | P5 结束 |
| `crates/client-providers` | Go `core/providers`；codec 进 E | P5 结束 |
| `crates/client-base` | Go `core/base`；OpenCC 进 E | P5 结束 |
| `crates/host-macos` | Go `core/platform/macos` | P5 结束 |
| `crates/host-windows` | Go `core/platform/windows` | P5 结束 |
| `crates/local-translation` | Go `core/localtranslate`（purego libllama） | P3 B5 切换后，P5 结束 |
| `crates/host-bridge` | Go `cmd/msime-core-bridge`；Rust oracle 留到 P5 结束 | P7 |
| `crates/mcp-server` | Go `cmd/msime-mcp` | P6 结束 |
| `crates/pack-tool` | Go `cmd/msime-pack` | P6 结束 |
| `crates/backend-engine` | Go `cmd/msime-backend-engine` + `msime_engine_backend_execute` | P6 结束 |
| `crates/clipboard-relay` | Go `cmd/msime-clipboard-relay` | P6 结束 |
| `apps/desktop/src-tauri` | 非 UI 逻辑进 Go；面板改由 msime-panels 和 Windows 原生宿主承担 | P6 结束，同时删 `packages/ui` 里只给面板用的 React；HarmonyOS 的 ArkWeb 设置仍依赖 `packages/ui`，那部分保留 |
| `crates/engine-wasm` | 改为依赖 engine-runtime | 保留（例外，问题 4） |
| `crates/dict-builder` | 构建期工具，依赖引擎内部（`dict-builder-artifact-diff.yml:13-24`），产物要逐字节一致（`scripts/build-web-engine.sh:4`） | 保留（例外，问题 4） |
| `crates/script-sdk`、`plugins/script/*` | wasm 插件；重写会改变内容哈希，使所有用户的授权失效 | 保留（例外，问题 4） |
| `fuzz/` | 测试 | 跟随被测对象 |
| `docs/script-plugin-template` | 给插件作者的 Rust 模板，编成 wasm，与 script-sdk 同类 | 保留（例外，问题 4） |
| `docs/measurements/2026-10-23-*` 下的 `.rs` | 历史测量记录，不在 workspace 里 | 保留为文档 |
| `platforms/linux/scripts` 的 Python 服务（不是 Rust，但调 host 库） | msime-core 接管 | P4 Linux 宿主完成时 |
| HarmonyOS 冻结分支上的 host-api | 不迁移（10.1 问题 2） | 到鸿蒙重新立项 |
| Win7 LTS 分支 | 不迁移 | 到 LTS 终止 |

---

## 10. 需要用户决定的问题

1. **许可证。** 把 input-runtime、host-api 的逐键代码、script-runtime 和 onnx-rerank 改授权为 MPL-2.0 并入 libmsime_engine（推荐，前提是 WP0-L 确认没有外部贡献者）。另一个选择是给 libmsime_engine 另加一个 GPL 的 runtime 构建，但这会改变第三方嵌入引擎时的许可证情况。
2. **HarmonyOS。** 推荐 ArkTS 重写服务层，期间冻结在 host-api 分支，也就是接受一段时间设备上还有产品 Rust。另外两个选择：长期保留 ohos 版 host-api；或者砍掉在线、同步、AI 等功能。另外：是否批准一天的 `GOOS=linux` 静态 Go spike？
3. **Windows 产品线的边界。** Win7 冻结在 LTS 分支（推荐）。32 位 Windows 10 上能接受没有 msime-core 吗？那样就没有云、账号和同步。
4. **例外清单。** dict-builder、engine-wasm、script-sdk 和官方 wasm 插件都保留为 Rust（推荐）。如果「只剩 libmsime_engine」指的是整个仓库，dict-builder 还要另加 3–5 个人月，而且要重新发布 dict-v 版本。
5. **Linux 上需要定位的面板**（屏幕键盘、手写、表情）。NSGo 做不了，Linux 上也没有原生实现。三个选择：用原生 C++（GTK3 或 X11 加 layer-shell）新写；在 Linux 上去掉这些面板；等 NSGo 补上第 13 条风险里列的缺口。
6. **GTK 低于 4.14 的 Linux 设置界面。** Tauri 删掉之后就没有退路了。选择：明确不支持，或者做一个原生的最小设置页。
7. **Android 的 Go 放在哪个进程。** `:core` 绑定服务（本设计的默认方案，以 P0 实测为准），还是把 c-shared 直接加载进 `:ime`，设置进程走 EngineProxy。
8. **新增 Go 依赖。** 逐个批准第 3.4 节的表格，其中 MCP 官方 Go SDK 是 msime-mcp 必需的。
9. **TLS 与代理行为。** 保留内置根证书和读取系统代理（推荐，与 reqwest 一致），还是改用系统根证书、只读环境变量里的代理。
10. **iOS 键盘扩展里的账号类功能**（云剪贴板与 E2E v1、relay、走账号的候选释义、AI 聊天，0.2 第 12 条）。扩展里没有 Go，三个选择：(a) 把这些协议也放进 E 的 sans-IO codec（E 会长出账号与 E2E，偏离「服务归 Go」）；(b) 用 Swift 再实现一份，协议向量照第 4.3 节验收（同一协议第三份实现）；(c) 扩展里去掉，改为跳到 app 完成。推荐 (c) 先落地，用户反馈后再定是否做 (a)。HarmonyOS 已经按 ArkTS 重写，不受影响。
11. **macOS 面板用哪套实现。** IMK 里已经有一套 AppKit/SwiftUI 的原生面板和后端（0.2 第 12 条，`2026-11-03-all-native-ui.md` 说约 1.36 万行，已冻结），本设计原来推荐新写 Go 的 `msime-panels`。两条路：复用并解冻 Swift 面板（它们在 IMK 进程里，天然不抢焦点，IMK 里也已经有原生录音代码 `platforms/macos/src/voice/VoiceInputService.mm`（用 AVAudioEngine 或 AudioUnit 之一，具体 not checked），能否直接给面板用 not checked）；或者按原计划写 Go 面板（要自建 NSPanel，WP0-I，麦克风要经 purego 调 AVAudioEngine）。Linux 的麦克风采集（今天是 Tauri 里的 cpal）在问题 5 的决定里一起定。
12. **TIP 的遥测同意。** TIP 今天调 `msime_client_telemetry_consent`、`telemetry_begin`、`telemetry_clear`（`tsf/TsfCrashCapture.cpp:118,238`）。改为写 spool 以后，是 E 在写 spool 前检查同意（E 要读偏好里的同意字段），还是一律写、由 Go 在消费时丢弃（未同意时崩溃记录也会先落盘）。推荐前者。

### 10.1 用户的决定（2026-11-15）

- 问题 1 许可证：同意改授权为 MPL-2.0 并入 libmsime_engine。WP0-L 查出 9 个外部作者不在 2026-10-29 的同意名单里（10.2 节），用户 2026-11-16 交给设计决定，定为重写，不逐个征求同意。顺序是：P1 先把代码原样搬进 `crates/engine-runtime`，期间 license 字段仍是工作区的 GPL-3.0-only（本实验不发布二进制，过渡期没有分发问题）；golden 和宿主 golden 锁住行为后，按 `docs/measurements/2026-11-go-core-p0/relicensing-evidence.md` 第 7–9 节和第 12 节逐文件列出的外部作者存活行逐段重写，写法以测试和设计描述的行为为准，不照原文改写，归给外部作者的测试也一起重写；重写后在同一基线上重跑该页第 2 节的 `git blame -w -M -C -C`，外部作者在 engine-runtime 和 engine-capi 新增文件里的存活行为 0，才把这两处的 license 改为 MPL-2.0。该页第 6 节引用 msime-windows 参考实现的 8 处、`Claude <noreply@anthropic.com>` 的 196 行和第 11 节没核对的事项，在改 license 之前核对完。
- 问题 2 HarmonyOS：先不做（2026-11-15 用户改定，取代先前同意的 ArkTS 重写）。HarmonyOS 不在这次迁移范围内：不做 ArkTS 服务层重写，也不做 `GOOS=linux` 静态 Go spike（WP0-N 取消）。在 P7 删除 Rust 之前，从当时的主线切出 `release/harmony-host-api` 分支，HarmonyOS 留在该分支上继续用今天的 host-api，只修安全问题，与 Win7 LTS 同样处理；主线从 P7 起不再构建 HarmonyOS。E 的 sans-IO codec 和偏好读写照常设计成平台无关，日后重新做鸿蒙时可以直接用。核实依据：NSGo upstream main `ec83a11` 的平台表（`ARCHITECTURE.md` Platforms 一节）和 `internal/platform/` 都没有 HarmonyOS，仓库 issue 里没有相关计划；go1.26.0 的 `go tool dist list` 没有 ohos 目标。 2026-11-17 更新：NSGo upstream 已合并 HarmonyOS 预览目标（nsgo-dev/nsgo#79，`docs/architecture/harmonyos.md`），但它把 Go 编成 `GOOS=js/wasm` 跑在 ArkWeb 里，HAP 不签名、只在模拟器上验证过；wasm 里的 Go 读写不了应用存储，也调不了 native 库（没有 cgo/purego），所以 core 的文件读写和 `libmsime_engine` 都接不上。决定不变，仍不做鸿蒙；缺口已提为 nsgo-dev/nsgo#477（应用存储的文件读写）、#478（调用随包的 native 库）、#479（用 AppGallery Connect 证书签名），NSGo 补齐后再评估。本设计锁定的 NSGo 版本（`apps/settings-nsgo/go.mod` 的 `3f45b10`，2026-11-14）早于 #79。
- 问题 3 Windows：同意 Win7 冻结在 LTS 分支；32 位 Windows 10 只发 TIP 加引擎库，没有 msime-core、云、账号和同步。
- 2026-11-16 用户重申：这次迁移不做 HarmonyOS 和 Win7。两者都不进任何工作包，不为它们写代码、做验证或补测试；P1/P2 的工作包本来就没有针对它们的内容（各包只在通用规则里写明 HarmonyOS 不在范围内）。主线从 P7 起不再构建这两个目标，只在删除 Rust 之前各切出一个停在 host-api 上的分支。注意 `platforms/windows/panels/win7` 只是目录名：它编出的 `msime-client-panels.exe` 也是 Win10/11 上的原生面板宿主（`MSIME_PANELS_MODERN_WINDOWS`，0.2 第 11 条），照常保留和迁移。
- 问题 4 例外清单：同意 dict-builder、engine-wasm、script-sdk 和官方 wasm 插件保留为 Rust。
- 问题 5 Linux 需要定位的面板：等 NSGo 补上能力，缺口已提为 [nsgo-dev/nsgo#243](https://github.com/nsgo-dev/nsgo/issues/243)。在它落地之前，Linux 上的屏幕键盘、手写、表情面板继续由 Tauri 提供，所以 P6 在 Linux 上删除 Tauri 的退出条件依赖 #243；其余平台不受影响。
- 问题 6 GTK 低于 4.14：明确不支持，不做原生最小设置页。
- 问题 8 新增 Go 依赖：第 3.4 节表格全部批准。版本在第一次写进 `go.mod` 时取当时的最新稳定版并钉死，记录在对应工作包的提交里。
- 问题 10 iOS 键盘扩展里的账号类功能：用户要求最佳体验，也就是功能留在键盘里，不跳到 app。选 (a)：云剪贴板 E2E v1、relay 交换、走账号的候选释义和 AI 聊天的请求构造与响应解析放进 E 的 sans-IO codec，扩展里由 Swift 做网络 I/O、从共享容器读账号令牌。Go core 也调用同一份 codec，不再写 Go 版，所以这些协议只有一份实现；HarmonyOS 的 ArkTS 层同样调用它，ArkTS 要重写的面也随之变小。协议向量仍按第 4.3 节由今天的 Rust 输出冻结。
- 问题 11 macOS 面板（交给设计决定）：复用并解冻 IMK 里现有的 AppKit/SwiftUI 面板和 Swift 后端。理由是它们在 IMK 进程里，天然不抢焦点，已有原生录音（`VoiceInputService.mm`），而 NSGo 的 NSPanel 会成为 key window（#243）。Swift 后端今天经 `MSIMERustClient.h` 调的服务导出（函数表 22 项，IMK 实际用到 11 个），改为经 CoreClient 调 msime-core，按键相关的改调 E。WP0-I（Go 写的 macOS 面板宿主 spike）因此取消。
- 没有单独问用户、按推荐执行的：问题 7 Android 的 Go 默认放 `:core` 绑定服务，以 WP0-F 实测为准；问题 9 保留内置根证书和系统代理读取；问题 12 由 E 在写 spool 前检查遥测同意。

### 10.2 P0 实测结论（2026-11-16）

数字和命令都在 `docs/measurements/2026-11-go-core-p0/` 和各工作包的提交里，这里只记影响设计的结论。

- 双导出（WP0-D）：Rust cdylib 和 staticlib 依赖 engine-capi 的 rlib 时，38 个 `msime_engine_*` 在 macOS、Linux（容器）、Windows gnu、iOS、Android 上都原样导出，不需要转发函数；单引擎往返在 macOS、Linux、Wine 上都通过。所以过渡期由 host-api 直接带出 `msime_engine_*`，一个进程只有一份引擎。
- 两份引擎的风险（WP0-E）：今天的 `libmsime_host_api.a` 和 `libmsime_engine.a` 同时链进 iOS 时不报重复符号，但会有两份 msime_engine 和 rusqlite。这只能靠构建脚本检查，P1 要加一道检查：链接产物里 msime_engine 的 crate 前缀只能出现一次。
- iOS 变体选择（WP0-E）：nsgo 构建会覆盖 `-tags`，所以 engine-go 在 `cgo && (msime_engine_static || ios)` 时用静态变体。nsgo `-embed` 固定 5 个切片，`-dynamic` 只导出 `NSGoStart`。
- Android（WP0-F，仅模拟器）：`:core` 闲置 PSS 约 25 MB，比 Go 直接进 `:ime` 多 16–20 MB，但 `:core` 不会单独死，也不改变 `:ime` 被杀的次数。默认方案维持 `:core`。被杀后系统重启服务约 1.1–3.2 s，压力下可能拖到 30–108 s，所以 `:ime` 必须在 `:core` 不在时照常打字。低端真机的数字还没有。
- 本机 IPC（WP0-H）：4 KiB 帧 p99 在 macOS 正常负载下 85–386 µs，Linux 虚拟机 83–93 µs，满足 1 ms 门槛；机器严重超载时 macOS 到过 11.7 ms，慢在调度排队，与帧大小无关。时间主要花在 JSON 上（64 KiB 约 0.5 ms）。macOS socket 保留 `$TMPDIR/msime-<uid>/core.sock`；守护进程遇到空 TMPDIR 要报错退出，IMK 里用 `confstr(_CS_DARWIN_USER_TEMP_DIR)` 取目录。Windows 没测。
- 宿主层延迟基线（WP0-J）：九键语料，每键从 `msime_client_character` 到 `msime_client_string_free`，keyboard model 关时 p50 3.94 ms、p95 7.53 ms，开时 p50 5.08 ms、p95 13.65 ms（Studio，有 CI 负载）。这是 P1 之后按键路径的对照基线，与 latency-3 的口径不同，不能直接相减。另录了 150 个以上宿主层 golden 场景。
- 文件锁（WP0-K3）：Go 和 Rust 的锁在 macOS 和 Linux 上双向互斥，两边交替 CAS 各 1000 轮不丢更新。发现一个两边都有的行为：目录可被同组写入时，不加锁的读者可能在写者替换文件的瞬间读失败（`crates/client-base/src/storage.rs:261`、`crates/path-trust/src/lib.rs:100`）。P0 保持两边一致不改，P3 移植 storage 时再决定。
- 许可证（WP0-L）：要并进 libmsime_engine 的代码里，12 个外部作者身份有 2,983 行存活代码（4.69%）。2026-10-29 那次同意按原话只覆盖引擎和 path-trust，名单上 9 个作者不在其中。问题 1 的前提因此没有满足，已定为在 P1 重写这部分代码（10.1 节问题 1）。
- ABI 1.2 待补（WP0-C）：进程级 flush、释放插件表缓存、返回已解析的打字特效、G3 的 VOICE 种类，以及问题 10 新增的 4 个 codec provider。P1 定 ABI 时补进 2.4 节。

### 10.3 P1 规划时按代码做的更正（2026-11-16）

P1 和 P2 的工作包在同目录的 `2026-11-16-nsgo-go-core-p1-work-packages.json`（Rust 线，P1C-xx，延后项 P1D-xx）和 `2026-11-16-nsgo-go-core-p2-work-packages.json`（Go 线，P2-xx）。拆包时只读 agent 对照代码查出下面这些与本设计不符的地方，工作包已按更正后的写法拆分；与前文冲突时以本节为准。

- **会话句柄绑定线程（2.3）。** Runtime 存着没有 `Send` 约束的 `Box<dyn CandidateTransform>` 和 `Box<dyn CommandProvider>`（`crates/input-runtime/src/transform.rs:107,128,285,309`），脚本集以 `Rc<RefCell<ScriptSet>>` 在 lifecycle 和脚本 transform 之间共享（`crates/host-api/src/lifecycle.rs:570`，`scripts/set.rs:636`）。所以 `msime_engine_input` 不是「任何线程都能调」：句柄记下创建它的线程，别的线程调用返回新增的 `MSIME_ENGINE_WRONG_THREAD`。今天的 `SESSIONS` 本来就是 `thread_local`，行为不变；engine-go 的每会话 worker 用 `runtime.LockOSThread` 正好满足。`msime_engine_flush_all` 因此要一个进程级注册表，按线程把 flush 投递给各会话的线程，跳过忙的句柄（今天的 `msime_client_flush_all` 只 flush 调用线程的会话，`ffi/lifecycle.rs:158-172`）。
- **onnx 和 scripts 放在 engine-runtime（第 9 节写错）。** 第 9 节说并入 engine-capi 的 feature，2.1 节说在 engine-runtime；以 2.1 为准，engine-capi 只转发同名 feature。`scripts` 今天不是 cargo feature 而是 target cfg（`script-runtime/src/lib.rs:12-16`），engine-runtime 保留桌面 target 门控再叠加 feature。script-runtime 的使用方除了 host-api 还有 client-services（`plugins.rs:748`、`script_pack.rs:41`、`script_grants.rs:20`、`script_storage.rs:12`）和 pack-tool（`run.rs:14-19`），一并改依赖。根 `Cargo.toml:107-109` 的 `[profile.dev.package.msime-script-runtime] opt-level = 3` 随 crate 搬到 engine-runtime。各平台 host 库今天都静态链接精简 ORT（不只 iOS 和 HarmonyOS），host-api 的 `onnx-rerank` feature 名保留为别名，各平台构建脚本不改。
- **依赖方向。** 偏好 schema 里有 codec 类型（`client-core/src/preferences.rs:2331` 的 `CloudCandidatePreferences`、`:2623` 的 `AiAssistantPreferences`），所以是 client-core 依赖 engine-runtime 并 re-export，不是反过来。input-runtime 变成薄壳后仍依赖 client-core：留下的 `providers.rs` 用到它（`providers.rs:15-49,90-92`），Tauri 也用 `providers.rs` 的 `UnixSocketProvider` 等类型（`apps/desktop/src-tauri/src/lib.rs:85-86`），删除时点仍按第 9 节。`examples/` 依赖 client-core 的 `Preferences`、`ResourceStore` 等，搬过去后作为 engine-runtime 的 dev-dependency，不进发布产物。
- **2.1 的搬迁清单。** `character_width` 本来就在 `input-runtime/src/lib.rs:4-35`；`chinese_conversion`、`is_bounded_text` 在 client-base（client-core 只 re-export，`client-core/src/lib.rs:29,52-63`）；`candidate_shortcut` 已经在 input-runtime（`runtime.rs:959`）。漏列的键路径依赖：`WubiCandidateSelectionPreferences`、`SecondThirdCandidatePreferences`（`runtime.rs:132,136,933`）、`BracketStyle`、`TranslationRun`、`translation_runs`、`cloud::candidates`（`types.rs:47,387`）和 `providers.rs:9-57` 的三个 sans-IO 函数。只读守卫里只有 `CANDIDATE_EDITING_UNAVAILABLE` 和 `edits_dictionary`（`read_only_state.rs:22-37`）是逐键的，其余是宿主准备，归 G8 `prepare_host`。`chinese_english_spacing.rs` 用的是 client-services 的 `is_han_character`，范围比 `msime_engine::text::is_han` 窄（后者多 U+3007 和 U+30000-U+323AF），搬的时候带走原函数，不换成引擎的。
- **lifecycle 只搬核心。** 事件推导和每会话状态进 E；内置消费者里的键音、音乐（kira/cpal）和打字特效样式（`key_sound/effect.rs`）依赖桌面音频和 client-services，留在 host-api，P4 由 keysound 接手。`HostSession::update` 里的 `msime_client_local_translation_cancel`、键音设置、`set_ai_provider_cache` 和 `Preferences::validate` 是宿主步骤，留在 host-api，在同一时点调用。`into_engine_options` 还是 28 处服务和词库调用的入口，那些调用方改调 E 的同名函数。
- **G1。** `view_json` 要逐字节对齐的是 `msime_client_view` 返回的 `serialized_runtime_view`（`ffi/providers.rs:18-19`），不是 `lib.rs:4097` 的 transition 序列化。`KEYCODE` 种类实际是 `msime_client_key` 的 lifecycle 轮次起点（`ffi/lifecycle.rs:125`），改名 `PRESS`。`msime_client_typing_effect` 的事件 4、5 不是按键（`msime_client.h:1348`），单独加 `msime_engine_input_typing_effect(event)`。
- **G1/Core 的例外必须经过正式宿主核实。** 维护者已批准按正式 ABI 边界验收，Core 300 与原 v1 240 回归保持不变。`golden_replay_input/boundaries.rs` 对每个例外固定场景、步骤及全部预期差异，额外字段、值或缺入口步骤变化都使回归失败。已核实的五个英文/表情场景中，桌面固定最短混输前缀 5、缺 `msime-others.db` 时关闭 emoji 本地模式；旧 `msime_client_character` 在同一输入文档上与 G1 一致，不能把 Core 的较小前缀或缺库模式当成正式宿主可达偏好。另有三个已实测场景：位置 6 与拼写索引 999 由正式宿主报错，14 键组字里的越界数字由 runtime 吞掉；Core 对应调用只返回 unhandled，逐项固定其 error/handled 差异。在线驱动只把 Core 候选来源 2/3 映射到正式 G3 种类 0/1；Core 来源 0 是本地词库，不能因编号与 G3 cloud 相同就提交为云回包。不在这两个来源中的步骤明确记为没有正式映射，已完成前缀仍对照，不伪造 applied:false，也不自动新增例外。 online_quanpin_slots 第六步的来源 0 已经逐项审阅：当前 l14 旧宿主前五步实测同 G1，仅允许步骤 1/5 的两个云占位差异；固定在该步骤记无映射，额外字段或应用结果差异仍失败。缺日文模型的 temp_japanese_enter 与半角人民币的 qp_idle_chinese_punctuation 也经同一旧宿主二进制实测：前者关闭临时日文并原样提交 Rka，后者只把本次标点尾字 ￥ 改为 ¥；精确允许五处视图差异和一处 commit 差异，保留其余步骤。模式切换的正式错误也必须记录为该步骤结果，不能由驱动 assert 中止；真实组字中开启九键的回归验证报错后视图不变，不用 Cancel 消除错误，也不因此放行整个 nine_key_session。四个方案切换场景另经旧 msime_client_update_preferences 实测：qp_backspace_raw_cancel_switch、temp_english_mode、ri_raw_edit_japanese、ri_raw_edit_shuangpin 的末步在组字未结束时保留原方案、文本和候选；Core 同步 switch_scheme 则立即清空切换。按各场景的 6/7/5/5 处精确视图差异登记，未改成提前 Cancel。qp_paging_and_page_selection 的末页翻页以及 qp_selection_completes_composition 的六次越界选择分别由旧正式命令和选择入口实测，确认末页钳制与 StaleCandidate；仅允许一处候选差异和十二处 error/handled 差异。ri_pin_replay_quanpin/shuangpin/wubi 的空闲置顶与越界置顶也在各自原夹具前四步经旧 msime_client_pin_candidate 验证：两次 StaleCandidate 与 G1 一致，中间有效置顶生效且拒绝时视图不变；后续结束组字、新代次和日志仍与 Core 全量比较。六个在线场景 online_autocorrected_cache/cloud_and_ai_slots/japanese_cloud_only/repeated_composition/mixed_english_slots/shuangpin 又经当前 l14 双导出库的旧 online_query/apply_online_candidates 完整逐步实测：云占位、英文前缀与保留在线行的候选顺序和 G1 一致，仅允许各自 2/2/1/2/5/6 处精确候选差异，应用成功与拒绝结果、所有其它视图仍对照。按词指定的操作若找不到正式候选身份，驱动返回具体的操作与词，按未完成步骤处理并保留全部已完成前缀；不能捏造索引去触发另一种正式错误。真实缺英文前缀与缺日文模型场景先复现 panic，再验证精确停点和保留视图；数字越界仍执行正式 ABI、记录错误并继续。此驱动修复不自动登记缺词场景为例外。 六个具体场景随后已单独核实：四个英文 he→help 操作在步骤 2 的旧 all_candidates 中为空，两例缺模型日文的步骤 5/3 只有 Rka；按各自真实操作、词和步骤及精确前缀差异登记，并对空前缀、改字段和额外上屏增加拒绝断言。三种方案的 ri_fixed_position 在原夹具前四步确认位置 0/6 拒绝、位置 1 成功；专用和临时英文的 ri_english_pin_replay 确认有效 help 置顶成功、999 拒绝。各自只允许精确 error/handled 差异，不改组字、候选顺序或其余步骤。另八个五笔混输、unicode切换及标点场景由当前 l14 旧宿主完整回放，35 个相关差异字段逐值核对：拼音来源的五笔反查注释不受原生码提示开关影响，第五码混输扩展、等待空闲的偏好与 ASCII 标点完成高亮候选都是正式宿主行为；只按各场景 3/1/2/5/2/7/7/8 处精确差异登记。输入文档证据保留首次打开的原名，后续 reopen/new_generation 分别带 open 序号，避免改过选项的重开覆盖首次快照；远端捕获路径使用仓库 target 下的绝对路径。300 个场景中只有 vi_telex_modern_classic 在 reopen 中更改选项，它不属于此前 67 个已审阅例外；既有例外没有由最终选项冒充初始选项。通用 diff 为避免移位噪声，在数组长度不同时只打印摘要；这种摘要不能单独作为例外验收。G1 的 comparison 额外按路径锁定 Core 与 G1 两侧完整数组，当前 42 个已审阅场景的 61 份候选数组均与真实旧宿主的全部六个候选字段逐值核对；Core 侧也固定原值。来源、编码、注释、纠错和固定位置的任意一侧变异必须失败，新的数组差异或未清理的旧合同同样失败。Core 300 与旧 v1 比较器及基准保持原样，不能为美化诊断而改变它们。十五个句子备选、纠错、英文前缀与在线候选场景经当前 l14 旧宿主完整回放，45 处差异字段逐项核对；受数组长度摘要影响的完整候选也全部纳入上述 Core/G1 合同，不能只锁文字与行数。捕获证据另带未截断的逐字段差异，主测试仍保留原有诊断输出上限。其它未核实差异继续报错，不凭同类推断批量豁免，也不改变产品默认值。
- **G3 与 codec。** 描述符要带 `timeout_ms`、`connect_timeout_ms`、`max_response_bytes`（`client-providers/src/ai.rs:266-268`），阿里云用 `body_utf8`。`TR_LEARNED` 读写 `translation-glosses.db`（`learned_translation.rs:82-165`），不是 sans-IO，改归 G8 `gloss_request`。中继交换今天自己联网（`ffi/host.rs:2944-3025`），进 E 的只有 HTTP relay 的请求构造和响应解析；WebDAV 虚拟中继是多请求、带本地缓存和锁的驱动，延到 P5（P1D-06）。`msime_client_cloud_clipboard_e2e` 还服务学习同步的 MSL1（`client-core/src/cloud.rs:18-33`），进 E 的只有剪贴板域，MSL1 留在 client-core 等 P3 的 Go 移植。E2E 加密要能注入随机数，冻结的向量才能重放（`clipboard_e2e.rs:77` 调 `getrandom::fill`）。iOS 上调 AI 聊天的是 app（`KeyboardChatModel.swift:95`），不是扩展；没有 Go 的调用方是 Android `:ime`（`client_jni.cpp:1426`）。
- **G3 的内存凭据属于会话契约。** `online_ai_last_slot_and_resolve` 的真实旧宿主回放需要 `msime_client_set_ai_credential`；重载偏好不能替代它的 endpoint 绑定、重复安装幂等和凭据变化后旧候选与查询失效。永久追加 `msime_engine_input_set_ai_credential`，两套 ABI 委托 `InputSession` 的唯一实现；旧宿主保留原输入校验与响应字节。E 仅保存这一会话的内存值，不写文件、不联网、不序列化凭据，G3 查询仍不含密钥。这不是代理偏好同步的临时桥：Go 的凭据存储与 HTTP 传输所有权不变，iOS 和 Android IME 等没有 Go 的调用方也需要相同的会话失效规则。
- **G4。** 120 MiB 门控不是宿主传进来的预算，是 iOS 上在进程内用 `os_proc_available_memory` 测的（常量在 `ffi.rs:606`，测量在 `:620-635`；2.1 引用的 `:483,765` 不是门控）。模型路径和挂载种类按会话给，`rerank_models_root` 依赖 client-providers 的资源包校验（`ffi.rs:500,522`），所以路径由调用方解析好再传入。settled 的签名沿用今天的契约：start 只要会话，poll 带 token 和 accept（`ffi/settled.rs:213,243-247`）。
- **G5。** `msime_engine_script_run` 不读 pack 目录：读 pack、解析清单、算内容哈希都是 client-services 的事，所以它收一个带模块字节、声明和事件的请求。脚本的 persist_data 写入要在插件根锁内复查授权和 epoch（`script_storage.rs:63-87`），E 通过宿主提供的存储回调完成，不自己读 Go 的授权文件。
- **engine-go 的完整 1.2 绑定。** G3–G7 分组经已有 registry 接入，保持 v1 的 38 项绑定；静态表解析全部 82 个正式头函数，不把第二份 CAPI archive 链到 host archive 旁边。在线查询、回包、凭据与落定任务沿用会话 owner worker；宿主文档和初始表分开传入构造器，首帧不人为推进代次。Go 的 `ScriptStorage` 只由 owner 的两个全进程复用 trampoline 调用，C 上下文携带整数注册号，不携带 Go 堆指针；每次换包新建一对 purego 回调会耗尽不可释放的固定槽，因此不采用。成功替换或 free 后才撤销旧注册；失败保留原 worker、句柄和上下文，`InputSession.Flush` 在 owner 上显式重试。回调的 panic 只在外国展开边界转换为失败，错误内容和存储字节不进入诊断；回调内同会话调用在排队前返回 `BUSY`。
- **G1 剩余宿主边界的完整回放。** 剩余 26 个场景均用当前 l14 的旧 `msime_client_*` 逐步执行，投影后的初始视图、每一步全部视图字段、操作结果、查询行和日志与 G1 一致；其中五例需要先经已有 ABI 1.1 `prepare_runtime` 准备合成资源及代次，输入操作仍全部走旧宿主。重开前先销毁并准备真实新代次，首次偏好与后续重开偏好分别读取，不能用最终偏好覆盖起点。26 例均未要求末尾日志，步骤内日志没有省略。已逐项检查正式偏好：桌面固定英文门槛、固定句子备选、缺资源的本地模式门禁、延后方案切换、注音的高亮选择编排、五笔关闭混输时仍顶字，以及固定回车原样学词均不能靠等价偏好消除。总回车英文学词开关同时影响 Core 原本开启的专用英文契约，不能只为对齐关闭；也不能翻转原场景混输、删除云占位或改变输入索引。按每例具体实现及 310 处精确差异登记，另将 finish(9999) 固定为步骤 5 的不可达操作，只对已完成前缀比较，不用导航伪造。新的逐字段差异合同独立存放，避免继续扩张旧边界文件。完整数组合同现覆盖 57 个场景、132 处数组，包含候选全部六个字段、九键拼写和日志行，两侧值全部固定；缺失对象的差异本身已经完整序列化，不需要另设摘要例外。适配器补传正式可达的 `shuangpin_preedit_separated`，四种 raw/separated 组合经真实 reader 的回归先失败、补齐后通过；产品默认值不变。 Linux 完整 G1 验收为 192 严格一致、108 精确边界、零未解释失败；20 个 G1 驱动/边界测试及严格 clippy 通过。原 Core 300 和旧 v1 240 保持并再次通过，完整 CAPI 测试为 50 项通过；真实词库集未设资源环境，本次不计为已运行。Linux 无 allow 分层门禁通过。macOS 当前生产代码的旧宿主 golden 及 P38 原始字节复验通过：220 个可达场景、2508 份视图，13 个明确延期 G2 场景。 集成后 macOS 的 G1、Core 300、旧 v1 240 和严格 clippy 再次通过；Linux 的 P38 在本机出厂偏好下也完成同样 220/2508 的原始字节对照，无 allow 分层门禁通过。直接用 Linux 出厂值回放 macOS 录制的旧宿主金文件另有 17 个在线配置差异，source_ai_default 明确规定 Linux 默认关闭 AI 且 endpoint/model 为空，不能修改产品默认值或重录金文件掩盖；macOS 原录制回放保持通过。已有本机出厂 AI/润色回归以完整限定名实际执行 1 项并通过，未把零用例命中的命令算作验证。 集成结果的 macOS quick 门禁最终通过；没有使用 allow 或跳过必需检查。
- **完整绑定的验收。** Linux amd64 与 macOS arm64 均运行真实 82 项库的动态/静态两变体、各自的 race 和 vet；静态测试只链接同源 host archive，最终 Go 可执行文件的 engine、runtime、rusqlite、libsqlite3_sys 均只有一份。合成 WASM 从 WAT 经已锁定的 wat 编译，走真实后台编译；输入追加存储字节后验证拒绝清缓冲、失败保留并重试、read 错误/panic/超长返回空存储与 epoch 0，回调内公开方法与直接 C 重入均返回 BUSY。脚本关闭库单独验证导出存在且脚本操作为 UNSUPPORTED；跨平台 vet 覆盖 Linux、Windows、macOS 的 amd64/arm64。分层门禁不带 allow 项运行。
- **G5 有初始表和热更新两个正式时机。** P38 的四个真实短语场景证明，旧宿主在 runtime 创建前填表、首 View 的 generation 为 0；`tables_set` 是合法热更新，先递增 generation，再刷新。保留热更新语义，永久追加 `msime_engine_input_new_with_tables`，表参数和有界 `host_json` 分离，复用同一 G5 对象形状、重复字段检查和类型转换，不把合法大表重新塞进偏好文档的总字节限制。E 的窄 `InitialTables` 快照在 `InputSession::new` 前填已允许的表选项；不开放任意 EngineOptions 回调或测试后门。`typing_effect` 按初始快照最后安装的顺序覆盖旧 top-level 值；无表的原构造入口保持不变。首 View 与旧宿主逐字一致，后续 live setter 照常推进代次，不通过测试删步、计数器重置或 JSON 归一化凑相等。
- **搬迁后的命令守卫执行共享解码器。** Android 的旧源码 grep 在 `host-api/ffi/input.rs` 查找 8、9、10、16 的 match 分支，P25 搬迁后 quick 门禁误报。共享单测直接调用 `engine-runtime/session/actions::command`，断言 DeleteForward、Finish、CycleKanaVariant、ConvertHanja 及未知编号；删除对应的四处 Rust 源码 grep，保留 Android 具名常量和宿主调用约束。真实输入行为继续由宿主 golden、G1 与原生冒烟覆盖，不把守卫改成搜索另一份源码。
- **桌面脚本的系统环境复用已锁定库。** 用户 2026-11-17 批准 `engine-runtime` 的桌面 `scripts` 特性追加可选 `getrandom 0.4.3` 和 `time 0.3.55`（`local-offset`），用于 `/` 命令的系统随机数和本地时间。不新增锁文件中的包，不手写各平台系统调用，不扩展到移动端脚本或其他依赖。
- **G6。** `spool_open` 收 `{dir, preferences_dir}`：问题 12 的同意检查要读 `usage_reporting` 和它的 epoch（`preferences.rs:6186-6196`，`telemetry/consent.rs:8-27`）。`msime_client_personal_wordbook_add` 的返回值决定给用户看的提示（`ffi/host.rs:3371-3378`），不能做成只写不回的 spool 记录，留作同步调用。
- **G7。** Rust 的 `apply_patch` 是递归合并，还会拒绝替换含有更新版本未知元素的列表（`preferences/patch.rs:28-41,62-83`），`preferences_patch` 照这份语义实现，不是只合并顶层。`migrate_android_key_layout`（`preferences.rs:6340-6350`）是一次加锁、带期望 revision 的显式写，不是读时迁移，不进 `read_migrations`。
- **G8。** `dictionary_request_json` 里的 `Operation::Updates` 走网络（`host-api/src/dictionary.rs:814-816`），不属于 G8，留给 Go；`msime_client_snapshot_restore` 经 `BackendAccountClient` 上传（`dictionary_snapshot.rs:2245-2249`），也归 Go。
- **engine-wasm。** 它今天只依赖 msime-engine，故意用核心 Session，因为 `host::Session` 构造时会写翻译 sidecar，wasm 没有文件系统（`engine-wasm/src/host.rs:5`）；input-runtime 从来没为 wasm32 编过。engine-runtime 要先能在 wasm32 下关掉文件写入、rustix、onnx、scripts 和 codec 才能给 engine-wasm 用，engine-wasm 不在 Go 的路径上，这一步延到 P1 之后（P1D-05），编不过就保留 engine-wasm 现状并记录原因。
- **engine-capi 的发布。** engine-capi 今天是 MPL，在 CI 里 `cargo package`（`ci-platforms.yml:433`）。P1 期间它依赖未发布、仍是 GPL 的 engine-runtime，`cargo package` 会失败，二进制的许可证也会变。本实验不发布，P1 期间接受这一点；许可证翻转（P1D-07）之后再决定 engine-runtime 是否随 engine-capi 一起发布。许可证翻转只改 engine-runtime 的 license 字段和 engine-capi 的说明注释，engine-capi 的字段本来就是 MPL-2.0。
- **许可证核验的方法。** 本分支的历史从快照提交开始，在本分支上重跑 blame 没有意义。P1D-07 的门禁把本分支的改动嫁接到上游基线上再 blame，并加一道近似逐字比对；msime-windows 参考实现本机没有（`scripts/reference_source.py:19-32` 指向的目录不存在），预检要先只读克隆一次。b3c82051ab 的存活行按逐文件表是 196 行（证据页正文写 195），其中 160 行进 engine-runtime，`providers.rs` 的 36 行随 providers.rs 留在 GPL。
- **其他事实更正。** 宿主层 golden 有 233 个场景（桌面 186、触屏 47），在 `tools/host-golden` 和 `crates/host-api/tests/golden`，不在 `docs/measurements/2026-11-go-core-p0`；其中没有一个覆盖 settled、rerank 或脚本，这几块只能靠 host-api 单元测试和 pack-tool 测试守住。`lib.rs` 里 `runtime.dispatch` 出现两次（`:4028` 的文档注释和 `:4058` 的调用），退出门禁两处都要清掉。`exports.json` 记录每个导出的 Rust 行号，`crates/host-api/src` 的任何改动都会让 `gen-host-api-inventory.py --check` 过期，每层结束时由主会话统一重新生成，不由各包分别生成。
- **P1 收窄为 Go 接手所需的最小切分（用户 2026-11-16 重申目标：业务逻辑全部进 Go，引擎当库用）。** P1 只做：engine-runtime 建立并切断对 msime-client-* 的依赖（打字子集由 typing-fields.json 生成，host-api 在边界转换）、按键与会话层搬迁、重排与 settled、scripts feature、G1、G3 接缝、G4、G5（不含 script_run）、G6、G7、flush_all、typing_effect，以及 Go 线删除 settings-host 需要的 `msime_engine_shuangpin_tables` 和 `msime_engine_lease_acquire`/`lease_release`。ABI 1.2 就是这些函数；延后的函数以 1.3 起的追加版本发布。延后项和各自要在哪个阶段之前落地：G8 其余冷路径（P3 B2）、在线 codec 含问题 10 (a)（P3 B5、P5）、G2 其余和 JNI（P5）、script_run 与 msime-pack run（P6）、engine-wasm（P1 之后）、WebDAV 中继驱动（P5）、许可证重写与翻转（首次对外发布之前）。P2 的 Go 线与 P1 并行，只经 typing-fields.json、engine-go 绑定、host-api 双导出和 settings-host 删除窗口衔接。
- **G1 会话照旧持有下载词库的代次租约。** `GenerationLease` 从 client-providers 的 `dictionary_updates.rs:102-136` 搬进 engine-runtime 的 `support::generation`，client-providers re-export。client-services 的 `DictionaryAccess` 只是包了引擎的 `msime_engine::DictionaryAccess`（`client-services/src/dictionary/access.rs:4,12-38`），是同一把锁。
- **golden_replay 的例外。** 用户 2026-11-17 确认按正式 ABI 边界验收：除运行时层分页、排序和偏好不可达的核心选项外，逐项实证的核心专用操作（旧宿主和 G1 都没有对应入口，如 `reset_context`）及核心 harness 与正式选择/错误契约的差异也可列入 G1 例外。每项给出场景、操作、实现位置及可调用时的旧宿主实测，测试断言完整例外集合和 `REPLAYED_FLOOR = 300 - G1_EXCEPTIONS.len()`；原核心 300 和旧 v1 的 240 回归保持。驱动错误和未解释差异不能当作例外，不为测试开选项后门；P38 单独守住每个可达宿主场景的原始 View 字节。
- **settings-host 过渡期也会导出 `msime_engine_*`。** rustc 会导出 cdylib 链接进来的每个库里的 `#[no_mangle]` 符号（`docs/measurements/2026-11-go-core-p0/dual-export.md`），settings-host 带默认 feature 链接 host-api（`settings-host/Cargo.toml:19,28`），所以 host-api 双导出后 settings-host 也会带出这些符号。这不违反「一个进程一份引擎」：设置 app 进程只加载 settings-host 这一个库，engine-go 就把它当引擎库用。P2-51 删除 settings-host 后这一现象随之消失。
- **Go 工具链升到 1.27（用户 2026-11-16 决定）。** 为了用 `github.com/nationallibraryofnorway/whatwg-url` v0.9.0（原 `nlnwa/whatwg-url`，Apache-2.0，要求 go 1.27；用户批准，补进 3.4 节的依赖表）在 Go 里复现 rust-url 的 WHATWG 解析，所有 go.mod/go.work 改为 `go 1.27.0`，命令用 `GOTOOLCHAIN=go1.27.4`。NSGo 固定版本不用 `go:linkname`，上游 main 已是 go 1.27.3。由 P2-00 完成，其余 Go 工作都依赖它。
- **执行方式。** 每个工作包在自己的 worktree（`~/worktrees/msime-gocore-wp/<包号>`，分支 `gocore-wp/<包号>`）里做，从该层开始时的 `nsgo/go-core` 切出；每层结束时由主会话合并，统一重新生成 `msime_engine.h`、`exports.json`、`call-sites.json` 和 `Cargo.lock`，再跑层检查。Linux 验证使用 `ubuild` 的真实 Ubuntu，macOS 使用 Studio，Go 均为 1.27.4；早期工作包中的本机 Go 与 Studio Docker 命令已由该方式取代。Windows MSVC 和运行检查仍需 Windows 机器，交叉检查单独记录。

- **跨 worktree 的 Rust 缓存只作为可重建的编译缓存。** 缓存筛选要基于完整 Cargo targets（包括自动集成测试与 bench），只按 workspace 包名或 lib 名排除会漏掉旧测试二进制。独立 inode 的 clone 和清掉 workspace 包仍不充分：P38 的真实重建发现 `libsqlite3-sys`、`ring`、`mime_guess` 的 build-script 输出带旧 mirror 的绝对 native 链接路径。复制后扫描目标目录的 build 输出和实际编译参数，对仍引用旧路径的包定向 `cargo clean -p` 并在新路径重建，再验证新产物；不改生成的 output 文本冒充重建。旧 mirror 只能在目标不再依赖它后清理，跨 mirror 的短复制与长任务分开，长任务只引用自己的目录。

## 备选方案

- **在 Go/Rust 之间新增无文件 I/O 的网络快照同步 dispatch。** 它能较小改动地保持现有 Rust 请求出口，并覆盖锁内读取、失败分支和内存 salvage；但会扩展 `dispatch.describe`，维持两份进程状态及专用过渡协议。用户 2026-11-17 要求不要临时方案，因此不采用；代价是偏好正式切换必须等待 Go 的网络出口，不能再把 P2 的路由表改动当作独立完成条件。
- **把 Go 嵌进每个我们自己的 IME 进程**（engine-first 设计的 libmsime_core 方案）。好处是少一个进程、少一跳 IPC。没选的原因：一次 panic 会让打字进程崩溃；Windows 要用 llvm-mingw 或 zig 编 cgo，再让 MSVC 编的 Server 加载；Fcitx5 仍需要另起 agent；IMK 和设置 app 会各自跑一份调度器。如果 P0 的 IPC 延迟门槛不过，这是后备方案。
- **IME 宿主改成 Go 可执行文件**，例如 macOS 用 purego 写 IMKServer，IBus 用 godbus。没有先例；NSGo 也没有 IMKServer 的预启动钩子（`run_macos.go:11-16`）；而且宿主今天本来就不是 Rust，改写对目标没有帮助。只作为 P7 之后的可选 spike。
- **runtime config 全部由 Go 预先生成，宿主只读。** iOS 扩展和 HarmonyOS 自己改偏好之后配置会过期（0.2 第 9 条），所以改为在库里用 typing-fields 直接读。
- **脚本改用 Go 的 wazero，ONNX 改成 Go 回调。** wazero 没有确定性 fuel；ONNX 回调要在 beam search 的外来线程上回调 Go，p95 只有 10 ms；而且 iOS 扩展和 HarmonyOS 里没有 Go。所以两者都留在 E。
- **在线编解码器只在 Go 里实现。** 那样 iOS 扩展要用 Swift 再写一份、HarmonyOS 要用 ArkTS 再写一份，同一套逻辑三份实现，所以放进 E，Go 通过 engine-go 调用。
- **Windows 和 Linux 面板由一个只做面板的瘦 Tauri 承载**（绞杀设计 P4）。Tauri 是 Rust，而且要等 NSGo 上游；Windows 上已经有原生面板宿主，所以不选。
- **设置 app 在所有服务移植完以后一次性切换**（守护进程设计）。回滚粒度太粗，而且很晚才有收益，改为逐方法路由。
- **Android 用 EngineProxy**（host channel 到 Java，再经 JNI 进 E）。每次调用都要经过 UI 线程（settings 迁移笔记风险 #15），改用 `:core`；`:core` 实测不过时退回这条路。
- **Windows Server 改写成 Go。** 候选窗的 D2D、UILess 和游戏覆盖层都和 UI 框架无关，改写收益小，不在本计划内。

## 验收标准

- 第一阶段每个工作包以 `2026-11-15-nsgo-go-core-work-packages.json` 中该包的 `done` 为完成标准，用它的 `verify` 验证。凡是 cargo 命令都走 `rbuild`，Go 命令在本机带 `GOTOOLCHAIN=go1.26.0` 运行。
- 每个阶段以第 8 节的退出条件为准。删除 crate 必须等第 9 节规定的时点和前置条件（录制语料、向量都已提交）满足以后。
- 全程满足：
  - 打字延迟不劣于 latency-3 基线超过 5%；
  - 所有老用户文件可读、可写回，格式与锁和今天互通；
  - 同步与 E2E 协议不升级；
  - 宿主进程里没有 Go runtime（iOS app 与 Android `:core` 不算宿主进程）；
  - Go 进程不直接打开引擎的 SQLite。
- 本实验私有：不 push，不开 PR，不提 issue，不上传，不向 NSGo 提 issue。NSGo 的缺口只记在本篇。

## 风险

| # | 风险 | 证据 | 处置 |
|---|---|---|---|
| 1 | 改授权受阻 | 工作区 GPL（`Cargo.toml:30`）；engine-capi MPL（`Cargo.toml:7-8`） | WP0-L 查清贡献者；不行就做 GPL runtime 构建 |
| 2 | HarmonyOS 达不到目标 | `go tool dist list`；`$N/ARCHITECTURE.md:64-74` | 第 5 节例外轨道；冻结分支 |
| 3 | 过渡期出现两份引擎、两份 SQLite | SQLite 的 multiple copies 风险 | 单引擎规则；WP0-D spike；退路是生成转发函数 |
| 4 | sjson 与 serde_json 字节不一致 | 4.2 节 | 字节向量与差分；不一致就不切换 |
| 5 | 跨语言锁不一致导致丢更新 | `file_lock.rs:215-235,368-380` | 并发锁测试列入每阶段的门槛 |
| 6 | iOS 扩展内存超限 | `2026-11-02-ios-keyboard-reranker-memory.md:7,10` | 扩展里不放 Go；WP0-G 实测只带 E 时的 footprint |
| 7 | Android `:core` 的内存和回收 | 估计 20–40 MB，没有实测 | WP0-F 实测；退路见备选方案 |
| 8 | 守护进程的生命周期（拉起、单实例、重连） | 新增组件 | flock 单实例；socket activation；混沌测试 |
| 9 | macOS `sun_path` 104 字节上限，`$TMPDIR` 在 IMK 里是否稳定 | not checked | WP0-H 实测；必要时改用 `/tmp/msime-<uid>/`，目录权限 0700 |
| 10 | TIP 的权限边界与文档不符 | README:196 与 `tsf/CMakeLists.txt:437-442` 矛盾 | 按代码重新确认；TIP 继续读 `runtime-options.json` |
| 11 | engine-go 不支持 32 位 | `abi.go` 头注释 | x86 不跑 Go（问题 3） |
| 12 | 脚本和 ONNX 进库后，库变大、初始化顺序改变 | 2.2 节 | 两者都做成 feature；iOS 扩展不开 `scripts`；延迟门槛 |
| 13 | NSGo 缺少不抢焦点、能定位的 surface；Windows 和 Linux 没有面板和托盘 | 0.2 第 2 条 | macOS 用 NewView 加自建 NSPanel；Windows 用原生面板宿主；Linux 见问题 5 |
| 14 | settings-nsgo 的 HEAD 是 WIP，测试基线未知 | `0d42ec7` 的提交正文 | WP0-B 先跑绿，差分才有意义 |
| 15 | Rust oracle 必须能一直构建到 P5 | 7 节 | 删除前把录制语料和向量冻结、提交 |
| 16 | 规模大，长期两套实现并存 | 约 17 万行生产 Rust 改写成 Go | 按方法、按宿主分批，每批都可以发布 |
| 17 | 重新实现的同步协议与旧设备互操作出错 | 4.3 节 | KAT 向量、混合副本模拟测试，协议不升级 |
| 18 | purego 调 libllama 的按值返回结构体和外来线程回调 | purego README Tier 1；回调安全性 not checked | 只在守护进程里加载，加载失败时禁用本地翻译 |
| 19 | 动画 WebP 自写解复用器的工作量与正确性 | `x/image/webp/decode.go:164` | 用现有的 `skin/webp_preflight.rs` 夹具做差分 |
| 20 | Unicode 版本、sunrise 算法差异导致统计或时间有细微偏差 | client-services 读者 §2（这份读者清单没有提交进仓库，证据要在 WP0-O 里补） | 逐项登记，由用户确认是否接受 |
| 21 | 构建、发布与签名没有 Go 的位置 | 21 个 workflow 调 cargo（`grep -l cargo .github/workflows/*.yml`）；Studio 同时是 CI 机且没有 Go（settings 迁移笔记风险 #17）；Windows 包按 SignPath 清单签名（`platforms/windows/README.md:594`）；macOS 要对 `Contents/Helpers/msime-core` 做 Developer ID 签名与公证 | P2 之前定下：CI runner 装 Go 1.26 的方式、每个平台的 Go 产物进安装包和签名清单的位置、Go 模块的第三方声明（`Collect-Notices.ps1`、`platforms/linux/data/THIRD_PARTY_NOTICES.txt`）怎么生成、`verify-local.sh` 与 pre-push 门禁加哪些 Go 检查。没有工作包，见遗留问题 |
| 22 | 偏好读取在没有 Go 的进程里与 Go 不一致 | edition 默认值与读时迁移（2.5 节） | typing-fields 带 edition 默认值和 `read_migrations`；released-preferences 6 份的跨语言 parity 门禁 |
| 23 | 桌面音频（按键音、背景音乐、麦克风）没有归属 | `crates/host-api/Cargo.toml:42-49`（0.2 第 13 条） | keysound 补齐 kira 的功能（P4）；麦克风随第 10 节问题 11 |
| 24 | host-api 的非 C/C++ 调用方被漏掉 | 0.2 第 12 条 | WP0-C 的调用方扫描覆盖 `.py`、`.swift`、`.java`、`shared/`；`test-host-no-host-api.py` 同样覆盖 |

**NSGo 缺口**（第 1–3 条已按用户要求合并提为 [nsgo-dev/nsgo#243](https://github.com/nsgo-dev/nsgo/issues/243)；其余只在内部记录）：

1. 没有不抢焦点、能按坐标定位的 surface（`core/window.go:58-66,215-287`；macOS `app.go:143-148`）。
2. Windows 嵌入视图按下就 `SetFocus`，不处理 `WM_MOUSEACTIVATE`（`windows.go:1857-1862`）。
3. Linux 忽略窗口位置，也没有 layer-shell（`system.go:559-560`）。
4. Windows 和 Linux 没有面板、托盘、多窗口、全局快捷键和单实例（`application.md:39`，`roadmap.md:62-73`）。
5. Android arm64 强制 CGO=0，导致 purego 无法 dlopen（`android.go:40-41`，`roadmap.md:81`）。
6. iOS 的 `-dynamic` 只导出 `NSGoStart`，静态 archive 会删掉 cgo 头文件（`embed.go:202-205,250`）。
7. 没有 IME 或 app extension 目标；iOS 后端直接调 `UIApplication.sharedApplication`（`ios.go:624`）。
8. 没有 HarmonyOS 目标；Windows 没有 x86；不支持 Win7（`build.go:331`）。
9. 没有剪贴板变化监听（`services.md:13-17`），也没有 keychain API。
10. NewView 模式下没有内容自适应尺寸。
11. `NsgoView` 在 Service context 里拿不到 Activity（`NsgoView.java:2816-2821`）。

## 核实记录（相对三份候选设计的更正）

1. **x86 Windows。** 守护进程设计说 msime-core 能借 engine-go 跑在 `windows/386` 上，这是错的：engine-go 的 `abi.go` 头注释把 struct 镜像限定在 64 位桌面目标。本设计改为 x86 只发 TIP 加 E（第 5 节）。
2. **iOS 扩展自己写偏好**（`MetasequoiaInputSessionBridge.swift:76,80`）。绞杀设计的 (b) 和守护进程设计的 Swift 退路，都会让配置在键盘里改完后过期。本设计用 typing-fields、`prefs_reader` 和 `preferences_patch` 修复（2.5 节）。
3. **TIP 确实链接并 delay-load host 库**（`tsf/CMakeLists.txt:437-442`），`platforms/windows/README.md:196` 已经过时。
4. **Windows 原生面板宿主已存在**（`README.md:86,594`，`Build-Client.ps1:131`）。绞杀设计在 Windows 上保留瘦 Tauri，前提就错了，本设计改为用它。Linux 上没有对应的原生面板（本次 `grep -rli 'emoji\|handwrit' platforms/linux/src` 只找到请求辅助代码），所以列为问题 5。
5. **engine-first 设计把 Go 以 cgo 形式放进 IMK、IBus 和 Windows Server。** 评审指出这样隔离性差、工具链复杂，本设计在桌面改用守护进程。
6. **绞杀设计的事件环合并、job id 标记等过渡机制。** 保留，但限定在 S2 期间，S3 删除；shadow 只用于纯函数（第 6 节）。
7. **在线编解码器。** engine-first 设计把签名留在 Go，iOS 扩展因此缺少翻译编解码（`shared/apple/MSIMEClientSession.mm:217-311` 由 macOS 和 iOS 共用）。本设计把全部 sans-IO 编解码放进 E，Go 也调用同一份实现。
8. **`nsgo/engine-go` 分支还没并进 `nsgo/go-core`**（工作树里没有 `crates/engine-capi/go`；`git merge-base --is-ancestor nsgo/engine-go HEAD` 返回不是祖先），由 WP0-A 处理。
9. **单引擎规则依赖未验证的 cdylib 双导出。** 绞杀设计没有给退路，本设计补上：生成显式转发函数（2.4 节）。

### 完备性复核（2026-11-15，对照代码）

10. **TIP 的偏好来源写错了。** 原稿说 TIP 只吃 `runtime-options.json`、能不能读偏好目录 not checked；代码里 TIP 自己读偏好目录（`tsf/HostConfiguration.cpp:21-22`，`EngineSessionAdapter.cpp:139`），`runtime-options.json` 只写一次（`tsf/HostSessionStart.h:8`）。已改 2.5 节和第 1 节表格。
11. **`prefs_reader` 不带 edition 默认值和读时迁移就读不对。** `editions.json` 有 `preference_defaults` 和 `default_scheme`，等于出厂值的字段不落盘，迁移在读时发生。已改 2.5 节。
12. **Linux 辅助进程是 12 个不是 7 个**，另有约 5k 行 Python 服务经 ctypes 调 host 库（0.2 第 12 条）。已改第 1 节表格与 P4。
13. **漏掉的 host-api 调用方**：macOS IMK 的 Swift 后端、iOS 扩展里的账号类功能、iOS app 的 Swift、Android 主进程的 Java。已加 0.2 第 12 条、表格行、P4/P5 内容和问题 10、11。
14. **Windows 原生面板的手写识别在 Rust**（`host-windows/src/ink*.rs`）。已改表格与 P4。
15. **桌面音频在 Rust**（cpal、rubato、kira、symphonia）。已加 0.2 第 13 条、P4 与问题 11。
16. **TIP 的架构**：Rust 今天出 x64、x86、arm64（`Build-RustOutputs.ps1:38`），不是原稿写的 ARM64EC。已改 P4 退出条件，ARM64EC 半边 not checked。
17. **数字更正**：client-providers 24.0k 行；input-runtime 36.6k 行（不是 20k）；本机盘剩 19 GB。input-runtime 的 `engine.rs`、`lib.rs` 和 `examples/` 不在原搬迁清单里，已补进第 9 节。
18. **`rbuild` 只有 macOS**：工作包里写「Linux via rbuild」的地方做不到，经 `rbuild` 生成的文件要 `--pull`。已改工作包。
19. **4.1 节引用的「client-services 读者」没有进仓库。** 加 WP0-O 生成持久化状态清单。
20. **P5、P6、P7 的退出条件原来不可测**（「达标」「有定论」「没有 Rust」），已改成具体数字或门禁。

Unix 显式服务与设置应用 socket 接线已在[Unix Core IPC 实施笔记](../../implemented/architecture/2026-11-22-unix-core-ipc-go.md)落地；原生 IME、Windows／移动端通道、部署生命周期与大内容路径交付仍未完成。

原生 Unix `CoreClient` 和 Linux 词库命令的显式通道见[原生客户端实施](../../implemented/architecture/2026-11-22-native-unix-core-client.md)；尚未接入整个 IME 或改变默认安装部署。

词库个人页按[HostOptions 与来源契约](../../implemented/architecture/2026-11-22-dictionary-personal-page-go-contract.md)覆盖各 edition 和 `user_only`，并经真实 Host API 对照；[词库读取 Go 编排](../../implemented/architecture/2026-11-22-dictionary-read-go-orchestration.md)进一步补齐完整列表、浏览、导出、计数和资源选择，追加 ABI 1.19–1.20 读取原语。其他写动作、同步与部署仍未完成，整个目标保持进行中。
