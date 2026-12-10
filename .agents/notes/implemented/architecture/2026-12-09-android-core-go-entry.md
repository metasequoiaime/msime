# Agent Note: Android Go Core 的无引擎构建入口

Status: implemented

## Problem

Android 的 NSGo 进程被强制使用 `CGO_ENABLED=0`，而 `cmd/msime-core` 原先无条件编译 `engine-go` 和 `core/input`，导致 Android 构建进入 purego 的 `cgo.Dlopen`、`Dlsym` 和 `Dlclose` 路径。架构要求由 Android `:core` 的 cgo 服务持有 Engine，NSGo 进程和宿主通过 IPC 使用 Go service，因此 Android Go service 需要先有不加载 Engine 的构建入口。

## Decision

桌面 `cmd/msime-core` 入口继续保留 Engine 打开、输入会话注册和输入辅助方法。Android 使用独立的 `main_android.go`，只启动 `core/svc`、`core/ipc` 和网络服务，不编译 `engine.go`、`engine_queries.go` 与 `input_*` 文件。它接受 `--socket` 或 `MSIME_CORE_SOCKET`，初始化 Android 平台的 Go service 后监听本地 IPC。Android `:core` 通过 `cmd/msime-core-android` 生成 c-shared JNI 库，`CoreService` 调用 `GoCore.nativeStart` 启动同一个 `core/androidservice`，键盘进程绑定该 Service 并用 `CoreClient` 完成一次协议握手。Engine 注入仍留给后续 Android `:core` cgo 切片，当前库只提供无引擎 Go service，不能把它当成已完成的产品输入服务。Android 宿主共用 `platforms/android/java/app/msime/android/core/CoreClient.java`，经 abstract `LocalSocket` 使用同一套 `core-ipc/v1` 长度帧、`dispatch.describe` 握手、当前 UID 校验、并发调用和事件推送边界。它的流接口由 JVM 冒烟注入，避免在没有 Android 运行时的门禁里复制一份协议或依赖 JNI。Go 端 `core/ipc` 在 `linux && android` 下使用 `@` 前缀的 abstract socket，并在 `Accept` 与 `Dial` 两端调用 `SO_PEERCRED`，不把 Android 端点误当成桌面文件 socket。

## Alternatives considered

- **继续让 Android 编译 desktop `cmd/msime-core` 并给 purego 增加假的动态加载器。** 这会掩盖 Engine 必须由 cgo `:core` 持有的架构边界，也可能让运行时在 Android 上调用不可用的动态加载接口，因此没有采用。
- **复制一套 Android 专用 `core/svc`。** 这会产生第二份路由和错误码实现，破坏 Go service 的共享边界，因此只按 build tag 切启动入口。
- **让主进程和 `:ime` 各自实现 socket 帧。** 连接可以暂时工作，但握手、事件溢出和迟到响应会在两个宿主里漂移，因此统一收进 `CoreClient`，由后续 `:core` 接线提供真实 Android 通道。
- **在 Android 创建文件系统 Unix socket。** Android 的 `LocalSocket` 端点使用 abstract namespace，文件路径权限不能约束它；两端统一用 `SO_PEERCRED` 检查当前 UID，并保留桌面文件 socket 的权限规则。
- **把 Go service 直接嵌进 `:ime`。** 这会把 cgo、网络和 Go runtime 带入输入法进程，违反 Android 的进程优先级和 NSGo CGO 边界，因此使用独立 `:core` Service，`CoreBinding` 只负责绑定和握手。
- **让 `CoreClient` 依赖 Android `org.json`。** `android.jar` 提供的是不能在 JVM 门禁执行的桩，协议控制面改用 `CoreJson` 的纯 Java 有界解析器，生产和无 Android 运行时的冒烟共用同一规则。

## Consequences

Android arm64 的无引擎 Go service 现在可以生成 Android ELF，`:core` 的 c-shared JNI 外壳、生产 Manifest、Service 绑定和一次握手路径已经接入，桌面入口和测试保持原有 Engine 行为。设置主进程的 `TypingPage` 读取 `helpcode_schemas` 时优先经 `CoreClientCalls.hostCapabilities` 调用 Go `host_capabilities`，翻译设置页的后台读取也优先经 `CoreClientCalls.translationEndpointIssue` 调用 Go `translation_endpoint_issue`，公告页的后台读取和关闭操作优先经 `CoreClientCalls.call` 调用 Go `notices` 与 `notice_dismiss`，联系人页的后台读写优先经同一调用调用 Go `plugins`，共享 `HostStore` 的偏好读写优先经 `CoreClientCalls.loadPreferences` 与 `CoreClientCalls.savePreferences` 调用 Go `load_preferences` 和 `save_preferences`，世界时钟的设置页和键盘面板后台操作优先经 `CoreClientCalls.worldClock` 调用 Go `world_clock`，语音设置页后台读取服务目录优先经 `CoreClientCalls.voiceProviderCatalog` 调用 Go `voice_provider_catalog`，这些路径只在 Core 连接失败、协议失败或响应不是合法 envelope 时回退旧 JNI；Core 返回的业务失败保持原样，不再用 JNI 重试。偏好保存仍保持原有修订号比较、格式版本和设置同步脏标记。点击翻译保存时仍使用原 JNI 校验，避免在 UI 线程同步等待 socket。`cmd/msime-core-android` 现在支持 `msime_engine_static` 构建标签，通过 Android `libmsime_engine.so` 的 cgo 绑定把 Engine 窄接口注入 `core/svc`；Android 入口同时注册 `core/input` 的 `input_session_*` 方法，后续 Java 宿主可复用同一 socket 搬迁会话生命周期和按键操作。`CoreService` 将同目录库路径传给 Go，native 校验检查 `libmsime_core.so` 对 Engine 的依赖。为使 Android C ABI 可生成，Engine 的手写识别导出已与 `engine-capi` ABI 保持一致。`CoreInputClient` 现在持有一条经过握手的连接，覆盖输入会话的打开、按键、焦点、视图、候选、选择、模式、几何、九键筛选、在线查询、AI 凭据、停顿重排和关闭等 IPC 调用。Android 输入宿主通过 `InputSessionTransport` 统一选择 `input_session_*` 或旧 JNI，会话创建失败时只回退创建路径，已经创建的 Core 会话不会再拿同一个编号调用 JNI。Core 尚未提供滑行、智能标点和候选释义的旁路 ABI，这些可选路径在 Core 会话中跳过或保留失败即忽略的显示行为，在线候选请求仍在迁移中。Android 设备验收仍未完成。Engine C ABI 的九键筛选参数固定为 `{single_character,strokes}` JSON，并在 Go Core 侧复用 `NineKey` 能力接口。这个回退只覆盖已迁移的会话操作，不能报告 Android 输入服务迁移已经完成。Java `CoreClient`、Go 端 Android abstract socket listener、静态 Engine cgo 构建和 c-shared 包装均已完成交叉或桩编译检查，但尚未运行 Android 模拟器。
