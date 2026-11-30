# Agent Note: msime 全平台设置迁到 NSGo：最终设计（内部实验，已按对抗审查核实）

Status: proposed

## Problem

五个平台的设置界面现在各是一套实现：macOS 是 Tauri（另有冻结的 AppKit 回退），Linux 是 Tauri，Windows 是 WinUI，iOS 是 SwiftUI，Android 是 Java 页，第 3 节的回退链就是这几套。本篇是一次内部实验的设计：把这些设置页合并成一个 Go + NSGo 应用，输入法宿主和面板不动（第 1 节）。

工作树是 `/Users/e-hu/worktrees/msime-nsgo-migration`，在 `nsgo/migration` 分支上，`git status` 干净，还没有 `apps/settings-nsgo`、`crates/settings-host`、`crates/host-bridge`。NSGo 模块缓存是 `nsgo@v0.0.0-20261114081444-3f45b10448ad`，下文记作 `$N`。

整个过程只读：没有构建，没有提交，没有 push，没有提 issue 或 PR，也没有上传任何东西。按用户「不要任何公开信息」的要求，所有 NSGo 缺口只记在第 5 节，不对外提交。

## 方案（0. 结论与硬约束）

### 0.1 设计结论

- 设置界面合并成一个 Go + NSGo 应用 `apps/settings-nsgo`。它通过 Rust 的唯一通用入口 `msime_client_call(method, params)` 工作：内建方法按名字查表，长任务走 job，事件靠 `events.poll` 长轮询。
- 各平台的传输方式：

| 平台 | 传输 | 绑定的符号 |
|---|---|---|
| macOS、Linux、Windows | purego，三个平台用同一份代码 | 新 cdylib `msime-settings-host` 自己导出的 `msime_settings_host_*`。不依赖 cdylib 把 rlib 里的 `#[no_mangle]` 再导出 |
| iOS | cgo 直接调用 | 由 MSIMEApp 最终链接时解析 `msime_client_call` |
| Android | NSGo host channel → Java 线程池 → JNI → `msime_client_call` | 调用跑在 app 主进程，能用到 AndroidKeyStore 注册的 session store |
| 测试 | stdio bridge `crates/host-bridge` | 只给 `CGO_ENABLED=0 go test` 打真实 Rust 用；不是 Android 的降级路径，那条路实际走不到 |

### 0.2 环境与工具链

- **磁盘：** 本次复测本机只剩 **4 GB**（`/bin/df -g` 第 4 列，之前是 9、8、7 GB）。所有 cargo 命令都写成 `rbuild …`。
  - Studio 有 265 GB 空闲，装了 iOS 模拟器运行时（`simctl` 能看到 2 个 iOS 运行时）、`x86_64-pc-windows-gnu` 和 mingw，但**没有 Go**（`command -v go` 为空）。
  - 本机没有任何 iOS 模拟器运行时（`simctl list runtimes` 里 iOS 计数为 0）。
  - 所以 NSGo 产物（包括 `-embed` 出的 xcframework 和 AAR）只能在本机用 Go 构建，输出到 `apps/settings-nsgo/out/`。rbuild 不同步 `target/` 和 `dist/`，这样 Xcode 和 Gradle 那一步才能在 Studio 上拿到产物。
  - 4 GB 装 Go 1.26 工具链、模块缓存和 `.app` 已经很紧，见风险 #17。
- **Go 版本：** 本机是 go1.25.5，NSGo 要求 `go 1.26.0`（`$N/go.mod:3`）。命令一律带 `GOTOOLCHAIN=go1.26.0`，`nsgo` 通过 `go.mod` 的 `tool` 指令用 `go tool nsgo` 调用。

### 0.3 与项目方向的冲突

`docs/ARCHITECTURE.md:39` 定的方向是「所有界面改为原生，不再使用 WebView……迁完后删除 Tauri、`packages/ui` 与 `apps/desktop`」。本实验在这个方向之外，不改文档，不删 React。HarmonyOS 仍然依赖 `packages/ui`。

---

## 1. 范围

### 1.1 迁移的部分

- macOS、Windows（现代版）、Linux、iOS、Android 的 `settings` 和 `settings:<category>` 路由，页 id 以 `packages/ui/src/settings/settings-page-registry.ts` 为准。
- 只在移动端原生存在的设置子页：常用语、联系人、备份、我的设备、应用图标、平板、按键布局样式。

### 1.2 不迁的部分

| 不迁 | 原因或证据 |
|---|---|
| IME 宿主：IMK、TSF DLL 与 Server、IBus/Fcitx5、iOS 键盘扩展、Android `:ime` | 输入法本体有线程和内存约束；跨进程的变更走持久化 |
| 面板：表情、屏幕键盘、手写板、语音、剪贴板、云剪贴板、云词库、背单词 | 只有以 `settings` 开头的路由才分流过来 |
| 移动端 `home` 和 `try-keyboard` | 它们是宿主 Tab 的根，不是设置页。`try-keyboard` 需要在真实输入框里用 msime 键盘打字，原生实现更合适。NSGo 收到这两个路由时走 `native.open_legacy` |
| HarmonyOS | 没有 OHOS 目标 |
| Win7 | NSGo 的 Windows 后端依赖 d3d11、dcomp、d2d1、dwrite |
| macOS AppKit 回退窗口 | 已冻结（`ARCHITECTURE.md:56`） |
| macOS 上需要 AppKit 主线程或 Sparkle 的流程：安装/卸载输入源、OOBE 修复、数据目录搬迁、应用内更新 | `crates/host-macos/src/lib.rs:676`（`pick_application`）、`:749`（`stop_input_method`）都写着「必须在 AppKit 主线程上调用」；`:775-787` 的 Sparkle 依赖 Tauri bundle 的 Info.plist。安装和卸载的实现在 Tauri 的 `lib.rs:2770,3576`。原型阶段这些都走 `legacy.Fallback` |
| Tauri 的 `--sync-omarchy-theme` | 仍由 Tauri 处理 |
| 所有会话类导出和带函数指针的导出 | 见第 2.6 节的排除表 |

---

## 2. 目标架构

### 2.1 数据流

```
NSGo graph goroutine ──(禁止同步 Call)──┐
  core.NewResource fetch / rust.Do goroutine
    └─ rust.Client.Call(ctx, method, params, &out)
         └─ Transport.Call(method, paramsJSON) → envelope bytes
              desktop : purego → libmsime_settings_host → msime_settings_host_call
              iOS     : cgo → msime_client_call（App 链接 libmsime_host_api.a）
              Android : root.Post → root.CallHostTimeout("msime.call",{method,params:string},T) → Java 线程池 → NativeClient.callRaw → JNI → msime_client_call
              tests   : msime-host-bridge（JSON lines over stdio）
  rust.Pump goroutine : loop Call("events.poll",{after,max:64,wait_ms:25000}) → root.Post(分发)
  host.call 处理      : 每个事件起一个 goroutine 处理，再 Call("host.reply")，与长轮询互不阻塞
```

### 2.2 Rust 侧

#### A. `crates/host-api/src/dispatch/`（新模块，`lib.rs` 只加一行 `pub mod dispatch;`）

现有的 `fn response()`（`lib.rs:3994`）是私有的。`lib.rs:4021` 里的 `fn dispatch(handle, action)` 不同名空间，可以共存，不需要改。

| 文件 | 内容 |
|---|---|
| `mod.rs` | 公开面：`register(Method)`、`Method{name, origin, flags, handler, cancel}`、`Origin{Builtin < HostApiExt < SettingsHost}`、`Flags{JOB_REQUIRED, JOB_ALLOWED, CANCELLABLE, ACCEPTS_STORE, WRITES_PREFERENCES}`、`Request{params:&[u8], job:Option<&JobCtx>}`、`JobCtx{id, is_cancelled(), progress(Value), delta(&str), emit(type, Value)}`、`envelope_ok(Value)`、`envelope_err(code, extra)`、`catch(f)`（panic-safe，panic 时与 `response()` 一样返回 `internal runtime failure`）、`emit_event`、`host_call(op, data, timeout)`、`host_serves(op)`、`add_post_hook(method, fn)`，以及 `#[no_mangle] msime_client_call` |
| `table.rs` | 内建方法表，每个导出一行，每行带自己的 `#[cfg]` |
| `jobs.rs` | 8 个 worker；队列 64，满了返回 `dispatch_busy`；结果表；取消映射 |
| `events.rs` | 环形队列，容量 1024，Condvar 长轮询，同一 job 的 progress 合并 |
| `host_rpc.rs` | `host.serve`、`host.reply`、`host_call` |
| `watch.rs` | `events.watch` 和 `events.unwatch` |
| `debug.rs` | `#[cfg(feature="dispatch-test")]` 下的 `debug.echo`、`debug.progress {steps, delay_ms}`、`debug.host_call {op}`、`debug.cancel_probe` |
| `ext/mod.rs` | `register_all()` 依次调用各领域文件 |
| `ext/{input,providers,skin,dictionary,account,support}.rs` | WP0-R 只建空的 `pub(crate) fn register_all() {}`，之后转给对应的页包 |
| `parity.rs`（测试） | 见下 |

扩展方法的规则：

- **注册优先级：** 同名方法保留 `origin` 最高的那条，与注册先后无关。同级重复注册时，测试构建直接 panic。
- **注册时机：** `ext::register_all()` 由 `Once` 在第一次 `msime_client_call` 或 `msime_settings_host_init` 时执行。桌面的 Go 端必须先调 `msime_settings_host_init`，再调 `dispatch.describe`。
- **parity 检查按文本做，不写死数量：**
  - 参考现有测试 `src/tests.rs:15886-15908`，按 `#[no_mangle]` 切分，取 Rust 导出集合。本次核实的结果是 300 个 Rust 导出、header 里 302 个函数名，多出的两个是 inline 的 `key_dispatch_allows_fallback` 和 `key_event_valid`。
  - 断言 `Rust 导出 ∪ {call} == table 条目 ∪ excluded 条目`，并且两边不相交。
  - 这条检查在所有目标上运行：它比对的是名字，不受 cfg 影响。

#### B. `crates/settings-host/`（新 crate，cdylib，只给桌面用，`#![allow(unsafe_code)]`）

`[lib] crate-type = ["cdylib"]`。依赖：

- `msime-host-api`，桌面目标打开 `local-translation` feature，见 `crates/host-api/Cargo.toml:13-14`。
- `msime-client-core`、`msime-client-services`、`msime-client-providers`、`serde_json`。
- macOS 加 `msime-host-macos`，Windows 加 `msime-host-windows`。

导出（Go 只绑这四个名字）：

```c
int32_t msime_settings_host_abi(void);                                   /* = 1 */
char *msime_settings_host_init(const uint8_t *json, size_t len);         /* {platform,edition,host_options_path} → envelope */
char *msime_settings_host_call(const uint8_t *m, size_t ml, const uint8_t *p, size_t pl); /* 转发 msime_client_call */
void  msime_settings_host_string_free(char *s);                          /* 转发 msime_client_string_free */
```

模块文件和各自的归属见第 4 节。`registry.rs` 提供 `register_desktop(Method)`，固定以 `Origin::SettingsHost` 注册。

#### C. `crates/host-bridge/`（新 bin `msime-host-bridge`，`#![allow(unsafe_code)]`）

- 协议：stdin 每行 `{"id":n,"method":"…","params":<json>}`；stdout 每行 `{"id":n,"envelope":<信封对象>}`。
- 用线程池执行，stdin 遇到 EOF 就退出。
- feature `dispatch-test` 透传到 `msime-host-api/dispatch-test`，后者是 host-api 新增的 feature，由 WP0-R 修改 `crates/host-api/Cargo.toml`。

#### D. 从 Tauri 下沉的代码

被下沉的 Tauri 模块文件留在原处，改成调用下沉后的函数。只有 P-lin 改 `apps/desktop/src-tauri/src/lib.rs`。

| 原位置 | 目标 | 包 |
|---|---|---|
| `lib.rs:1928` 的 `sync_runtime_options`，以及 `:1528`（recover）和 `:1669`（save）两处调用 | `crates/client-services/src/linux_runtime_options.rs` | P-lin |
| `platform/linux/linux_provider_credentials.rs` | `crates/client-providers/src/credentials_file.rs` | WP3 |
| `platform/linux/linux_setup.rs`、`linux_data_directory.rs` | `crates/client-services/src/{linux_setup,linux_data_directory}.rs` | WP12 |
| `platform/desktop/desktop_preferences_monitor.rs` 里与 Tauri 无关的部分 | `crates/client-services/src/desktop_monitor.rs` | WP14 |
| `platform/macos/macos_input_source.rs:407` 的 `configure_global_voice` | `crates/host-macos/src/global_voice.rs` | WP14 |

新文件的 `mod` 声明和空文件都由 WP0-R 一次建好，避免 `lib.rs` 被多个包同时修改。

### 2.3 Go 模块布局 `apps/settings-nsgo`

```
go.mod            module msime/settings-nsgo; go 1.26.0; require nsgo v0.0.0-20261114081444-3f45b10448ad, purego v0.11.2; tool github.com/nsgo-dev/nsgo/cmd/nsgo
nsgo.yaml         name; id app.msime.settings-nsgo; i18n.source: zh-Hans; build.output: out; build.installers: false
.gitignore        out/
main.go           platform.Preflight(); nsgo.Run(shell.Root, nsgo.WindowSize(1040,720))；nsgo.Run 之前不做任何 Rust 调用（iOS 有 10 s 限制）
locales/          app 级目录：zh-Hans.yaml（源语言，全量）、en.yaml（可选）、catalog_gen.go（由 nsgo 生成，禁止手改）
internal/rust/    client.go、job.go、pump.go、errors.go、goid.go、cstring.go、
                  transport.go(接口)、transport_purego.go、open_unix.go、open_windows.go、
                  transport_ios.go、transport_hostchannel.go、transport_stdio.go
internal/hostenv/ route.go、env.go、state.go
internal/instance/ instance_desktop.go（(darwin&&!ios)||(linux&&!android)||windows）、instance_mobile.go（ios||android）
internal/prefs/   Store
internal/caps/    能力投影与页面显隐
internal/shell/   Root、desktop.go（SidebarShell）、mobile.go（base.Nav 栈，不用 TabShell）、router.go、search.go、registry.go
internal/widgets/ row/、switchrow/、selectrow/、sliderrow/、textrow/、secretrow/、colorrow/、filerow/、banner/、packrow/、hotkey/、reorder/
internal/theme/   theme.go（WP0-G）、apptheme.go（WP4）
internal/platform/ native.go（常量）、platform.go（接口）、shell_macos.go（darwin&&!ios）、shell_windows.go、
                  shell_desktoplinux.go（linux&&!android）、preflight_desktoplinux.go、preflight_other.go、
                  shell_ios.go（ios）、shell_android.go（android）
internal/legacy/  Fallback(cx, id)
internal/pages/all/all.go
internal/pages/<pkg>/          每个包自己带 locales/（zh-Hans.yaml 加 catalog_gen.go）和 *_test.go
internal/pages/input/          frame.go：标签注册表 RegisterTab(id, order, New)（WP0-G）
internal/pages/input/{scheme,habits}/        WP1 / WP2
internal/pages/skin/           frame.go（WP0-G）；skin/{local,theme}（WP4）；skin/{editor,ai,community}（WP5）
internal/pages/community/      frame.go（WP0-G）；community/{home,resources}（WP11）；community/skins（WP5）；community/plugins（WP10）
packaging/<os>/
out/                           nsgo 构建产物（不入库，rbuild 会同步）
```

- **页包：** `expression`、`shortcuts`、`dictionary`、`vocabulary`、`appearance`、`floatingtoolbar`、`screenkeyboard`、`handwriting`、`voice`、`tools`、`typingstats`、`plugins`、`ai`、`mcp`、`chat`、`account`、`blockedauthors`、`privacy`、`developer`、`about`、`feedback`、`help`、`usagereporting`、`download`、`phrases`、`contacts`、`backup`、`devices`、`appicon`、`tablet`、`keylayoutstyles`，加上 `input`、`skin`、`community` 三个框架包及其子包。
- **WP0-G 建的初始 `page.go`：** 每个页包先只调用 `legacy.Fallback(id)`。这是迁移期间的真实行为，没迁的页直接拉起旧设置并定位到同一页。
- **i18n：**
  - 不另写 `tools/mergelocales`。每个页包有自己的 catalog 目录，`catalog_gen.go` 由 `go tool nsgo i18n <dir>` 和 dev/build/test 生成（`$N/cmd/nsgo/i18n.go:17-37`），NSGo 本身支持按包分 catalog。
  - `nsgo.yaml` 里设 `i18n.source: zh-Hans`。默认值是 `en`（`$N/cmd/nsgo/project.go:345-346`），源语言文件必须包含每一条文案（`i18n.go:179`）。
  - 子包的源语言怎么识别，没有实测。WP0-G 在 handwriting 包里先跑通 `go tool nsgo i18n`，确定后其他包照做。

### 2.4 传输层与 build tags

| 文件 | build tag | 要点 |
|---|---|---|
| `transport_purego.go` | `(darwin && !ios) \|\| (linux && !android) \|\| windows` | `RegisterLibFunc` / `RegisterFunc`，签名 `func(*byte, uintptr, *byte, uintptr) *byte`。返回 `*byte` 而不是 `uintptr`，所以 vet 的 `unsafeptr` 检查不会报。`cstring.go` 用 `unsafe.Add` 求长度，再 `unsafe.String` 拷贝，然后立刻 `msime_settings_host_string_free`。参数用 `unsafe.SliceData` 加 `runtime.KeepAlive`；空参数传 nil 和 0 |
| `open_unix.go` | `(darwin && !ios) \|\| (linux && !android)` | `purego.Dlopen(abs, RTLD_NOW\|RTLD_LOCAL)` |
| `open_windows.go` | `windows` | `syscall.LoadDLL(abs)`，用 `FindProc(name).Addr()` 交给 `purego.RegisterFunc`（purego 的 `func.go:4` 包含 windows） |
| `transport_ios.go` | `ios` | `#cgo CFLAGS: -I${SRCDIR}/../../../../crates/host-api/include`，`#include "msime_client.h"`。c-archive 里符号留空，由 MSIMEApp 的 `-lmsime_host_api` 解析。不能用 `-dynamic` |
| `transport_hostchannel.go` | `android` | 绑定到 **root Scope**（page scope 被 dispose 后 `done` 永远不会回调，见 `$N/core/host.go:401-409`）。`root.Post` 后调 `root.CallHostTimeout("msime.call", {"method":m,"params":string(p)}, T, done)`。`T` 对 `events.poll` 取 `wait_ms+15s`，其余 120 s，不用 0。等待时同时监听 `ctx.Done()`。回复是信封字符串 |
| `transport_stdio.go` | 无 | 只在设置了 `MSIME_HOST_BRIDGE` 时使用，开发和测试专用 |

`rust.Open(root, env)` 的步骤：

1. 设置了 `MSIME_HOST_BRIDGE` 就用 stdio，否则用平台默认传输。
2. 桌面上调 `msime_settings_host_init`。
3. 调 `dispatch.describe`，要求 `abi==3 && dispatch==1`。失败时整个应用只显示「无法连接输入法核心」和「打开旧设置」。

**线程规则：**
- `Client.Call` 和 `Job.Wait` 在 graph goroutine 上调用时，直接返回 `rust.ErrGraphGoroutine`。graph goroutine 的 id 在 Open 时通过 `root.Post` 取得，`goid.go` 解析 `runtime.Stack` 拿到 id，只用于这一项断言。
- 页面读数据用 `core.NewResource`，它的 fetch 跑在独立 goroutine 上（`$N/core/resource.go:67`）。写操作用 `rust.Do(cx, fn, done)`，结果经 `cx.Post` 回到 graph goroutine。

```go
func Open(ctx context.Context, root *core.Scope, env hostenv.Env) (*Client, error)
func (c *Client) Call(ctx context.Context, method string, params, out any) error   // out 解 value；失败返回 *Error
type Error struct{ Code string; Extra map[string]json.RawMessage }
func (c *Client) Start(ctx context.Context, method string, params any) (*Job, error)
type Job struct{ ID uint64; Cancellable bool }  // Progress()/Delta() 是 signal；Wait(ctx,out)；Cancel(ctx)
func (c *Client) On(eventType string, fn func(Event)) (stop func())               // fn 在 graph goroutine 上执行
func (c *Client) ServeHost(op string, fn func(ctx context.Context, data json.RawMessage) (any, error)) // fn 在独立 goroutine 上执行
func Do(cx *core.Scope, fn func(ctx context.Context) error, done func(error))
```

**移动端的 session store 注入：** 如果 `hostenv.SessionStore != 0`，并且方法在 describe 里标了 `store:true`、params 里没有 `directory`，`Client` 会自动补上 `session_store`。

### 2.5 参数来源（`internal/hostenv`）

| 项 | 桌面 | iOS / Android |
|---|---|---|
| route | 先读 `--route=<r>`，再读 `MSIME_CLIENT_ROUTE`（Windows 用子进程环境变量传，见 `ShellSurfaces.h:156-205`）。只接受 `[a-z0-9:-]`，最长 64；别名 `settings:mcp→ai`、`settings:feedback→about`（桌面）；未知路由回到 `settings` | `HostParams()["route"]`，后续变更走 `OnHostEvent("route")` |
| host options | `MSIME_CLIENT_HOST_OPTIONS`（绝对路径；macOS 启动器总会设置） | params `host_options` |
| 偏好、账号、资源路径 | 调 `settings.host_paths` → `{preferences_directory, account_directory, resources, state_directory}`，由各平台包在 settings-host 里实现；`MSIME_CLIENT_STATE_DIR` 可以覆盖 | params `preferences_directory`、`resources` |
| 账号存储 | 目录模式（`account_directory`）。macOS 桌面也是文件 `account-session.json`，不是钥匙串，见 `shared/backend/account/BackendRustSessionStore.swift:14-15` | params `session_store`（u53）。Swift / Java 在主进程注册后传进来；拿不到时 Go 调 `native.session_store` 重新取 |
| host 库 | 先读 `MSIME_HOST_LIBRARY`（三个桌面平台都支持，开发时覆盖用）。否则 macOS 用 `Contents/Frameworks/libmsime_settings_host.dylib`，Windows 用 `<exeDir>/msime_settings_host.dll`，Linux 用启动器导出的路径 | 不需要 |
| shell | 桌面用 SidebarShell | 嵌入式：`base.Nav` 栈，不显示 Tab |

### 2.6 线协议 v1（Rust 和 Go 各自独立实现的契约）

**C ABI**（在 `msime_client.h` 末尾追加；ABI 仍是 3，只新增导出）：

```c
/* 通用分发。method 为 UTF-8，匹配 ^[a-z][a-z0-9_]*(\.[a-z][a-z0-9_]*)?$，最长 128 字节；不带点的是导出名去掉 msime_client_ 前缀，带点的是适配或扩展方法。
   params 为 UTF-8 JSON，长度 0 视为 null。返回信封 JSON，用 msime_client_string_free 释放。任何线程可调，不得在 UI 主线程调用。 */
char *msime_client_call(const uint8_t *method, size_t method_length, const uint8_t *params, size_t params_length);
```

草案里的 `msime_client_poll_events` 删掉了，所有调用都只经过一个入口。

**信封：**
- 成功：`{"ok":true,"value":V}`。失败：`{"ok":false,"error":"<code>", …extra}`。
- 返回 `char*` 的内建方法，函数返回的字节**原样**交给调用方，`detail`、`retry_after_seconds` 等字段得以保留。

**错误码**（分发器自己的错误都带 `dispatch_` 前缀，不会和被调函数的码重名）：

| code | 何时 | extra |
|---|---|---|
| `dispatch_unknown_method` | 表里没有，或当前目标没有编译这个方法 | `method` |
| `dispatch_excluded` | 方法在排除表里 | `method` |
| `dispatch_invalid_params` | 形状不符；u64 超过 2^53−1；对 `resource_pack_cancel` 或 `local_translation_cancel` 传空值 | `method`, `detail` |
| `dispatch_requires_job` | `JOB_REQUIRED` 的方法被同步调用 | `method` |
| `dispatch_job_pending` | `job.result` 时 job 还没结束 | `job` |
| `dispatch_unknown_job` | job 不存在、已被取走或已被淘汰 | `job` |
| `dispatch_busy` | job 队列已满（64） | — |
| `dispatch_cancelled` | `job.result` 取到的结果：`job.cancel` 在方法开始之前就到了（还在排队，或 worker 已接手但导出还没调用） | `job` |
| `host_unavailable` / `host_timeout` | op 没有被 `host.serve` 声明；或等待回复超时（默认 20 s） | `op` |
| `internal runtime failure` | panic（与 `lib.rs:3994-4004` 相同） | — |

**内建方法的映射（`table.rs` 每个导出一行，带 `#[cfg]`）：**

| 字段 | 取值 |
|---|---|
| `shape` | `buf`：单个 `(ptr,len)`。`void`：无参数。`multi`：多个参数，params 是对象，键名等于 C 参数名（去掉 `_length` 伴随参数），多余的键报 `dispatch_invalid_params` |
| 每个缓冲参数的 `enc` | `json`：任意 JSON 值。`buf` 形状下原样转发 params 字节，`multi` 形状下重新紧凑序列化。`text`：必须是 JSON 字符串，转发它的 UTF-8。`opt_text`：字符串，或 null 表示 NULL/0。标量参数：`u64`（整数，≤2^53−1）、`i32`、`bool` |
| `ret` | `envelope`（`char*`，原样透传）；`text`（返回裸字符串的 `char*`，包成 `{ok:true,value:"..."}`，NULL 是 `{ok:false,error:"invalid"}`，如繁简转换）；或 `i32`/`u32`/`bool`/`void`（包成 `{ok:true,value:n\|null}`） |
| 哨兵 | `typing_statistics_enabled` 和 `vocabulary_due_count` 返回 −1 时，变成 `{ok:false,error:"invalid"}`（h:440-444、h:476） |
| `job` | `never`、`allowed` 或 `required` |
| `cancel` | 见下面的取消映射 |
| `store` | 这几个方法为 true：`account`、`community`、`account_cloud_clipboard`、`account_access_token`、`cloud_dictionary`、`ai_skin_generate`、`ai_skin_job`、`cloud_sync`（h:88） |
| `writes_preferences` | 这几个方法为 true：`save_preferences`、`restore_default_preferences`、`import_settings`、`recover_preferences`、`repair_preferences`、`update_preferences`（会话类，已排除），以及 `account`（当 `action.operation=="preferences_apply"`） |

`enc` 不能靠参数名推断。比如 `import_settings.document` 是**文件文本**，是 `text`（h:377-378）；`save_preferences.snapshot` 是 `json`。每个方法的每个参数都在 `table.rs` 里显式写出，`dispatch.describe` 原样暴露。

**排除表**（显式按名字列出，parity 测试会核对）：
- 所有第一个参数是 `uint64_t handle|session` 的导出。本次解析得到 70 个，审查报告里有 67 和 71 两种数字，以 parity 测试的文本比对为准。
- 带函数指针、又没有适配的导出：`voice_provider_stream`、`voice_provider_stream_events`、`voice_provider_stream_feedback`、`voice_provider_stream_feedback_cancelled`、`skin_image_decode`、`skin_animation_decode`。另外 4 个带回调的由 job 适配：`account_chat_stream`、`ai_skin_generate`、`voice_local_model_install`、`resource_pack_install`。
- 进程级或 IME 专用的导出：`set_diagnostic_sink`（全局只有一个 sink，不能串联，`src/diagnostics.rs:39-43`）、`scripts_enable`、`release_process_cache`、`release_gloss_caches`、`local_translation_shutdown`、`dictionary_sync_start`、`dictionary_sync_stop`、`flush_all`、`prepare_host`、`refresh_host`、`refresh_host_from`、`create`、`prepare_session`、`snapshot_prepare`、`snapshot_discard`、`snapshot_activate`、`session_store_register`、`session_store_unregister`、`windows_voice_session_create`、`windows_voice_session_control`、`windows_voice_session_recognize`、`doubao_start_frame`、`doubao_audio_frame`、`voice_capture`、`ai_translation_reply_failed`、`custom_translation_reply_failed`、`niutrans_translation_reply_failed`、`google_loopback`、`string_free`、`abi_version`（由 describe 提供）、`call`。
- 输入是二进制而不是文本或 JSON 的导出：`doubao_decode_frame`（解原始 WebSocket 帧，JSON 值和 JSON 字符串都不能逐字节承载）。

**适配方法：**

| 方法 | params | value |
|---|---|---|
| `dispatch.describe` | null | `{abi:3, dispatch:1, settings_host:1\|null, platform, methods:[{name, shape, args:[{name,enc}]\|null, ret, job, cancel, store, writes_preferences}]}`，只列当前目标编译进来的方法 |
| `events.poll` | `{after:u53, max?:1..256=64, wait_ms?:0..25000=0}` | `{events:[Event], next:u53, dropped:bool}`。`dropped` 为真表示 `after` 早于最旧的事件，Go 要对仍在等待的 job 调 `job.result` 补齐，并重新加载状态 |
| `events.watch` | `{preferences_directory, clipboard_directory?}` | `{watch:u53}`。每秒检查一次 revision 和 mtime |
| `events.unwatch` | `{watch}` | null |
| `job.start` | `{method, params, request_id?}` | `{job:u53, cancellable:bool}`。`request_id` 的取值规则：要求 request_id 的方法（`account_chat_stream`、`ai_skin_generate`、`local_translation`、`local_translation_batch`、`local_translation_query`），如果 params 里没有，分发器填入 `job-<n>`（符合 `[A-Za-z0-9_-]{1,64}`） |
| `job.result` | `{job}` | 被调函数的信封，以 **JSON 对象**形式放在 value 里；取一次即删。没结束时报 `dispatch_job_pending` |
| `job.cancel` | `{job}` | `{cancelled:bool, detached:bool}`。`cancelled`：job 会停下（还在排队；方法自己看取消标志；或取消调用被接受，按下面的确认方式判断）。`detached`：方法没有任何取消办法，继续跑。两者都为假：取消已发出，但分发器停止观察时 job 还没结束，结局看它的 `job.done` |
| `host.serve` | `{ops:[string]}` | null |
| `host.reply` | `{call:u53, result?:any, error?:string}` | null |
| `host.unserve` | `{ops:[string]}` | null。调用方关闭时撤回 `host.serve` 声明过的 op；还在等这些 op 回复的 `host_call` 立刻以 `host_unavailable` 结束 |
| `settings.host_paths` | null | `{preferences_directory, account_directory, resources, state_directory}`。settings-host 自带桌面默认：从 init 记下的 HostOptions 文档取 `preferences_directory`（同时作为 `state_directory`）和 `resources`，账号目录 macOS 为 `~/Library/Application Support/<settings_bundle_id>`、Windows 为 `%LOCALAPPDATA%\<user_data_directory>\account`、Linux 为共享状态目录。平台包需要更准的规则时用 `registry::set_host_paths_resolver` 覆盖，不改 `settings.rs`。拿不到时报 `host_paths_unavailable {detail}` |
| `settings.save_preferences` | `{directory, expected_revision, snapshot}` | 与 `save_preferences` 相同。Linux 上还会执行 P-lin 的 post-hook：同步 runtime-options，遇到 `TooLarge` 回滚到上一份 |
| `settings.restored_draft` | `{directory}` | 不保存的默认草稿 |
| `settings.host_capabilities` | `{platform}` | 与 Tauri 的 `host_capabilities` 命令相同：能力 export 的结果，并上 `system_fonts`、`os_version`、`arch`、`candidate_panel_limit`；Linux 上再做 `apply_linux_native_canvas` 并填内核、桌面会话、输入法框架、设备型号和 `read_aloud`；按 macOS 或省略语言词库的安装去掉锁文件没固定的方案，否则去掉没装词库的方案；最后按 init 的 edition（没有就用 HostOptions 文档的）`narrow_to_edition` |
| `settings.read_skin_stylesheet`、`settings.validate_shuangpin_custom_profile`、`settings.builtin_shuangpin_table`、`settings.export_personal_vocabulary`、`settings.oobe_status` | 与 Tauri 命令同形 | 与 Tauri 命令同形 |
| `macos.*`、`linux.*`、`windows.*`、`desktop.*` | 见第 4 节各包 | — |

**`JOB_REQUIRED` 的方法：** `account_chat_stream`、`ai_skin_generate`、`voice_local_model_install`、`resource_pack_install`、`cloud_sync`、`dictionary_sync`、`local_translation`、`local_translation_batch`、`local_translation_query`；`account` 在 `params.action.operation ∈ {google_login, chat}` 时也算。operation 在嵌套的 `action` 对象里，见 `src/ffi/account.rs:73,86`。

**`JOB_ALLOWED` 的方法：** `account`（其他 operation）、`community`、`cloud_dictionary`、`dictionary_collections`、`notices`、`update_check`、`test_api_credential`、`test_voice_credential`、`ai_models`、`ai_test`、`mcp_install`、`resource_pack_check_grammar_updates`、`community_skin_install`、`skin_import`、`settings_dictionary`、`voice_local_model_import`。

走 job 的理由是：不占用调用 goroutine、可以取消、可以报告进度。和 NSGo 的 30 s `HostCallTimeout` 无关，因为只有 Android 经过 host channel，而且它显式传了超时。

**取消映射：**

| job 方法 | `job.cancel` 实际做的事 |
|---|---|
| `account_chat_stream` | `account_chat_cancel {request_id}`（h:206） |
| `ai_skin_generate` | `ai_skin_cancel {request_id}`（h:223） |
| `voice_local_model_install` | `voice_local_model_cancel`，请求形状按 h:710，相应字段从 start 的 params 复制 |
| `resource_pack_install` | `resource_pack_cancel(pack)`，pack 非空 |
| `local_translation`、`_batch`、`_query` | `local_translation_cancel(request_id)`，request_id 非空。传 NULL 或 0 会取消全部并卸载模型（h:747），分发器必须拒绝 |
| `account{google_login}` | `account {directory\|session_store, legacy_directory?, client_agent?, action:{operation:"google_cancel"}}`，除 action 外从 start 的 params 原样复制。会话按 `(directory, client_agent)` 区分（`account.rs:41`），漏掉 `client_agent` 就取消不到同一个登录 |
| 其他 | 返回 `detached:true` |

取消调用的回答按确认方式解读（`CancelAck`）。job 先被标成 Running，导出随后才登记要取消的那件事，中间这段时间到达的取消要有办法补上：
- `Remembered`（`account_chat_cancel`、`ai_skin_cancel`）：没见过的 id 会记下，开始时立即取消。回答 `ok` 即算取消，不看 value 是真是假。
- `Repeated`（`resource_pack_cancel`、`voice_local_model_cancel`）：导出登记后、任何 I/O 前先报一次进度，并允许在进度回调里重入取消；分发器的回调发现 job 已被标记取消时再发一次。回答 `ok` 即算取消。
- `Unconfirmed`（`local_translation_cancel`、`account` 的 `google_cancel`）：没登记的 id 直接忘掉，也不报告是否取消了什么。`job.cancel` 每 20 ms 重发一次，最多 1 s，只有看到 job 结束才报 `cancelled:true`。
- 另外，worker 在调用导出前检查取消标志，已取消的 job 不再调用导出，结果是 `dispatch_cancelled`。

**结果保留：** 最多 128 条，或 15 分钟，或总字节 ≤128 MiB，先满足哪个先淘汰。淘汰后再取会得到 `dispatch_unknown_job`。`ai_skin_generate` 的 value 可能接近 30 MiB（h:221）。

**事件：** 格式 `{seq:u53, type, job?:u53, data}`，`seq` 单调递增。

| type | data |
|---|---|
| `job.progress` | 被调函数的进度 JSON；`resource_pack_install` 规范化为 `{phase, done, total}`。同一 job 还没被取走的旧 progress 会被替换 |
| `job.delta` | `{text}` |
| `job.done` | `{ok:bool}` |
| `host.call` | `{call:u53, op, data}`；op 有 `open_url {url}` |
| `preferences.changed` | `{directory, revision}` |
| `clipboard_history.changed` | `{directory}` |
| `linux_setup.stage` / `linux_setup.output` | `{stage}` / `{line}` |

草案里的 `diagnostic` 事件删掉了：分发器不安装诊断 sink，以免在宿主进程里接管宿主自己的日志。

**host RPC 规则：**
- 只有 op 已经被 `host.serve` 声明过，`host_call` 才会入队 `host.call` 事件，否则立刻返回 `host_unavailable`。
- 任何事件入队都会唤醒正在等待的 `events.poll`。验收标准：poll 等待期间发出 `host.call`，poll 必须在 100 ms 内返回。
- Go 在独立 goroutine 上处理每个 `host.call`，再调 `host.reply`。这个 goroutine 和长轮询的 pump 是分开的。

**测试注意：** `cfg(test)` 下，`resource_pack_tasks`（`pack_downloads.rs:27-33`）和 `TEST_ORIGIN`（`account.rs:52-56`）是 thread_local。job 和 cancel 的测试一律用 `debug.*` 方法做，不经过这些真实导出。

**移动端 native host channel**（Go 调原生宿主，和 Rust 的 `host.call` 是两回事；常量在 `internal/platform/native.go`）：

| 名称 | 说明 |
|---|---|
| `msime.call` | 仅 Android。`{method, params:string}` → 信封字符串。Java 必须用 try/finally 保证一定有回复 |
| `native.session_store` | → `{session_store:u53}`，在主进程里按需注册 |
| `native.open_ime_settings` / `native.show_ime_picker` / `native.ime_status` | 系统输入法设置与状态 |
| `native.authenticate {reason}` | 生物识别门禁 |
| `native.set_app_icon {name}` | 仅 iOS |
| `native.open_legacy {route}` | 打开旧设置 |
| `native.close` | 关闭 NSGo 设置 |
| `native.backup_export` / `native.backup_import` | Android SAF |
| `native.pick_contacts` | Android 联系人 |
| 事件 `route` | 宿主推送新路由 |

### 2.7 外壳（WP0-G）

- **导航：**
  - 桌面用 `ui.SidebarShell`，分 6 组（`settings-page-registry.ts:133-140`），合并页按 `:159-162`，子页的父页按 `:143-151`。
  - 移动端是嵌入式 `base.Nav` 栈，不用 TabShell：宿主自己有 Tab，NSGo 再画一层会出现两层 Tab 栏。
  - 桌面窄窗口靠 SidebarShell 自己隐藏侧栏，不切换成 TabShell。
- **「?」规则**（`ARCHITECTURE.md:60-70`），实现在 `widgets/row`：
  - 标题旁放 `ui.HoverCard{Trigger: ui.IconButton{Label:"<标题>的说明"}}`。HoverCard 在桌面上悬停或聚焦时打开，在触屏上按下打开（`$N/ui/hovercard.go:10-21`）。`ui.Popover` 不合适：它的 Trigger 只能是 `ui.Button`（`popover.go:16-24`）。
  - 桌面「点一下固定」用 `Open`/`OnOpenChange` 实现。
  - 组标题也有「?」。
  - 整行禁用时只禁用控件，「?」仍然可以点。
  - 状态、当前值、校验、进度、前置条件、宿主限制必须常驻显示。
  - 读屏关联（describedby）的 API 没找到（not found），先用 IconButton 的 Label 承担。
- **草稿与冲突：** `prefs.Store` 持有 revision。保存返回 `conflict` 时重新加载，提示条给「重新应用我的修改」和「放弃」。收到 `preferences.changed` 且本地没有草稿时静默刷新。
- **单实例：**
  - 第一个实例监听 `<state>/settings-nsgo.sock`。后来的实例连上去发 route 和自己的 pid，然后退出。
  - macOS 启动器用 `createsNewApplicationInstance = YES`（`DesktopSettingsLauncher.h:37`），每次点击都是一个新进程，所以这一步不能省。
  - 第一个实例收到 route 后，在 graph goroutine 上交给 Router，再调 `cx.MainWindow().Focus()`（`$N/core/window.go:250-256`），或者 `desktop.OrderFront(cx)`（`$N/desktop/desktop.go:183-185`）。
  - Windows 上，由第二个实例在退出前对第一个实例的 pid 调 `AllowSetForegroundWindow`。

---

## 3. 各平台接入

| 平台 | 构建 | 开关（默认关） | 分流点 | 回退链 |
|---|---|---|---|---|
| macOS | `go tool nsgo build -target macos_arm64`，CGO=0（`build.go:581`）。之后由 `packaging/macos/bundle.sh` 把 dylib 放进 `Contents/Frameworks`，**整个 bundle 重签**：`build.go:615` 最后做了 ad-hoc `codesign`，晚放进去的 dylib 会破坏封签 | IME defaults 域里的键 `MSIMESettingsHost=nsgo`，域名从 `EditionIdentity.h` 取 | `MSIMEOpenDesktopRouteWithContext`（`DesktopSettingsLauncher.h:9`）：route 以 `settings` 开头且开关打开时，先找 NSGo app。`--route=`、`MSIME_CLIENT_HOST_OPTIONS`、`createsNewApplicationInstance` 都不变 | NSGo 缺失或启动失败 → Tauri → AppKit |
| Windows | `go tool nsgo build -target windows_x64`。不要用裸 `go build`：nsgo 会通过 `-X` 注入 appID 等元数据（`project.go:407-410`），缺了它数据目录会退化成 `"default"`（`internal/engine/storage.go:60-63`） | `setx MSIME_CLIENT_SETTINGS_COMMAND <abs>/msime-settings-nsgo.exe`（`server_main.cpp:126`，README:592） | Server 只用它处理设置请求；面板照旧走 `MSIME.exe` | 删掉环境变量即回到 WinUI |
| Linux | `go tool nsgo build -target linux_x64`，CGO=0（`build.go:643`） | 标记文件 `${XDG_CONFIG_HOME:-$HOME/.config}/msime-client/settings-nsgo`，目录与模板 `msime-linux-settings.in:24` 一致 | 只改模板：先从 `"$@"` 里解析出 `--route=*` 和 `--sync-omarchy-theme`。宿主是把 `--route=` 放在剩余参数里传进来的（`:9-15`），不能只看 `--panel` 设出的 `$route`。实际路由是 `settings`、`settings:*`，或者三者都没有（裸启动），并且开关打开、可执行文件存在时，`exec msime-linux-settings-nsgo`，同时导出 `MSIME_HOST_LIBRARY` | `preflight_desktoplinux.go`：用 purego 依次探测 GTK≥4.14 以及 GLib、GObject、GIO、Pango、PangoCairo、Cairo，候选 soname 与 `$N/internal/platform/linux/gtk.go:44-70` 一致。失败就 `syscall.Exec` 到 `msime-linux-desktop`，argv 不变 |
| iOS | 本机 `go tool nsgo build -embed -target ios`，cgo（`ios.go:108`），输出到 `out/`。会同时编 Catalyst 和 x86_64 模拟器 slice（`embed.go:180-184`）。xcframework 只给 MSIMEApp 链接 | `UserDefaults` 布尔值，在 DeveloperOptionsView 里切换，或用启动参数 `-msimeNSGoSettings YES` | `MainTabView`（在 `MetasequoiaImeApp.swift` 里）的设置 Tab 根换成 `NSGoSettingsView`。`NSGoView` 放在单例 `NSGoHost` 里持有，不随 SwiftUI 重建而释放（embedding 文档：view 释放时应用就停止）。`NSGoStart()` 只在开关打开时在主线程调用；它会阻塞主线程，最多 10 s（`$N/embed_ios.go:36-41`）。host params 带 `route`、`preferences_directory`、`resources`、`session_store`、`platform`、`edition` | 开关关闭即回到 SwiftUI |
| Android | 本机 `go tool nsgo build -embed -target android_arm64`，CGO=0（`android.go:40-41`）。从 AAR 里拆出 `libnsgo.so`、`classes.jar`、`assets/`，并把 AAR manifest 里的 `dev.oneo.nsgo.FileProvider`（authorities 为 `${applicationId}.nsgo.files`，见 `embed.go:398-401`）手工合进 msime 的 manifest | Developer 页的开关，存在 app 私有的 SharedPreferences | `HomeActivity` 遇到设置页时，把 `PageId` 转成 route，`startActivity(NsgoSettingsActivity)`。新 Activity 在主进程，`exported=false`，并转发 `onActivityResult`、`onRequestPermissionsResult`、`onBackPressed`、`onDestroy→view.stop()`（参照 `$N/.../NsgoActivity.java:69-90`）。`msime.call` 的 handler 在 UI 线程上立刻把任务交给 8 线程池（`Host.java:110` 本身会 `ui.post`） | `useLegacyPackaging=true`（`build.gradle.kts:236`）；开关关闭即回到 Java 页 |

---

## 4. 并行工作包

### 4.1 通用规则

1. **归属不重叠。** 只写 `owns` 里列出的路径。WP0 建的空文件和初始页包，在 WP0 合入后整个转给接手的包。
   - 只有 WP0-R 动 `Cargo.lock`、`crates/settings-host/Cargo.toml`、根 `Cargo.toml`、`crates/host-api/Cargo.toml`。其他包确实需要新依赖时先停下来问用户（全局规则）。
   - 只有 P-lin 动 Tauri 的 `lib.rs`。
2. **Go 本机验证：**
   ```
   cd apps/settings-nsgo
   GOTOOLCHAIN=go1.26.0 CGO_ENABLED=0 go vet ./...
   GOTOOLCHAIN=go1.26.0 CGO_ENABLED=0 go test ./...
   ```
   交叉编译：
   ```
   for t in windows/amd64 linux/amd64 android/arm64; do
     GOOS=${t%/*} GOARCH=${t#*/} GOTOOLCHAIN=go1.26.0 CGO_ENABLED=0 go build ./...
   done
   GOTOOLCHAIN=go1.26.0 GOOS=darwin GOARCH=arm64 CGO_ENABLED=1 go build -tags ios,nsgoembed ./internal/...   # Catalyst
   ```
   catalog 检查：`go tool nsgo i18n` 只接受一个 catalog 目录，不接受包模式，所以对每个含 `zh-Hans.yaml` 的目录各跑一次，前后比较所有 `catalog_gen.go` 的校验和（生成文件还没提交时 `git diff` 比不出差别）；命令见 WP0-G 的 verify。
3. **Go 与真实 Rust 的集成测试：** 在工作树根目录执行
   ```
   rbuild --pull target/debug/msime-host-bridge -- cargo build -p msime-host-bridge --features dispatch-test
   cd apps/settings-nsgo
   MSIME_HOST_BRIDGE=$PWD/../../target/debug/msime-host-bridge GOTOOLCHAIN=go1.26.0 CGO_ENABLED=0 go test -tags bridge ./...
   ```
4. **Rust：** `rbuild cargo test -p <crate>`，以及 `rbuild cargo clippy -p <crate> --all-targets -- -D warnings`。
5. **页面测试：**
   - 用 `nsgotest.Start(t, Root, nsgotest.Environment(core.Environment{Locale:"zh-Hans"}))`（`nsgotest.go:73`，`core/shared.go:88`）。
   - 需要联网的方法只断言请求形状，用 `_test.go` 里的录制 Transport。
   - Android 的 hostchannel 用 `nsgotest.Host(h)` 扮演宿主（`nsgotest.go:77-81`）。
6. **页包的 Rust 方法测试：** 必须有一条 Go 测试，用 describe 核对自己 DTO 的参数名和 `enc`（`rust.CheckMethods`）。

### 4.2 各包要点

各包的完整 `owns`、`verify`、`done` 以末尾 JSON 为准，这里只写设计上的取舍。

- **WP0-R：** 第 2.2 节 A、B、C 的骨架；第 2.6 节的全部契约；第 2.2 节 D 里所有新文件的 `mod` 声明和空文件。
- **WP0-G：**
  - 第 2.3–2.5、2.7 节的全部内容。
  - 三个页面框架 `input`、`skin`、`community` 的标签注册表，以及 `widgets/{packrow,hotkey,reorder}`。这样 WP2、WP5、WP7、WP10 不必等 WP1 或 WP4。
  - 最小可用的 `shell_macos.go`：OpenPanel、OpenLegacy、OpenURL、OpenDirectory。其他 OS 的 shell 文件把对应能力报为不可用，UI 据此隐藏按钮。
  - 端到端示范页 `handwriting`。
- **页包 WP1–WP13：** 页面内容同草案。依赖调整如下：
  - WP2 不再依赖 WP1；WP5 只依赖 WP4 的 `widgets/candidatepreview`；WP7 和 WP3 用的 `packrow` 来自 WP0-G。
  - WP2 用 NSGo 的 `PickFiles` 选 `.app`（`$N/core/services.go:456`），再调 `macos.application_info {path}` 取 bundle id 和显示名。不使用 `pick_application`：它要求 AppKit 主线程，见 `host-macos/src/lib.rs:676`。
  - WP8 拥有 `settings-host/src/macos_quiesce.rs`；WP12 不再碰 macOS 相关文件。macOS 的安装、卸载、数据目录、Sparkle 都走 legacy。
  - WP11 的 Google 登录：`ffi/account.rs:353` 非 Windows 的 `open_browser`，改为在 `dispatch::host_serves("open_url")` 为真时走 `host_call`，否则保持返回 `Unavailable`。
  - WP13 不再包含 `home` 和 `trykeyboard`。
- **WP14（新增）桌面常驻职责：**
  - Tauri 的 monitor 只在 Tauri 进程活着的时候运行。设置改由 NSGo 打开后，剪贴板捕获、`clipboard_history_limit` 的执行、macOS 全局语音的 `configure_global_voice` 都会失效（`desktop_preferences_monitor.rs` 的 `poll()`）。
  - WP14 把这些逻辑下沉到 `client-services` 和 `host-macos`。NSGo 打开期间由 settings-host 的 `desktop.monitor_start` 跑同一份逻辑，Tauri 改成调用同一份。
  - 在 WP14 合入之前，这项退化写进原型的已知问题。
- **P-mac / P-win / P-lin / P-ios / P-and：** 见第 3 节和 JSON。

**推荐顺序：**
1. 先做 WP0-R 和 WP0-G，两者并行。WP0-G 的 stdio 测试依赖 WP0-R 的 bridge。
2. 再做 P-mac、WP4、WP1、WP2，本机就能端到端验证。
3. 其余页包、WP14、P-win、P-lin 并行展开。
4. 最后做 P-ios、P-and：依赖本机 Go 构建，再到 Studio 上做 Xcode 或 Gradle 构建，磁盘最紧。

---

## 备选方案

正文各节已经比较过、没有选的做法：

- **桌面用 cgo 调 Rust。** NSGo 在桌面和 Android arm64 上强制 CGO=0（风险 #1），所以桌面用 purego 绑定新 cdylib `msime-settings-host` 自己导出的 `msime_settings_host_*`，也不依赖 cdylib 把 rlib 里的 `#[no_mangle]` 再导出（第 0.1 节）。Windows 同样用 `purego.RegisterFunc`，不用 `proc.Call`（核实记录第 17 条）。
- **Android 走 stdio bridge。** stdio bridge 只给 `CGO_ENABLED=0 go test` 打真实 Rust 用，不是 Android 的降级路径，那条路实际走不到；Android 走 NSGo host channel → Java 线程池 → JNI，调用跑在 app 主进程，能用到 AndroidKeyStore 注册的 session store（第 0.1 节）。
- **移动端用 TabShell。** 宿主自己有 Tab，NSGo 再画一层会出现两层 Tab 栏，所以用嵌入式 `base.Nav` 栈（第 2.7 节）。
- **Windows 用裸 `go build`。** nsgo 通过 `-X` 注入 appID 等元数据，缺了它数据目录会退化成 `"default"`，所以用 `go tool nsgo build`（第 3 节）。
- **WP2 用 `pick_application` 选应用。** 它要求 AppKit 主线程；改用 NSGo 的 `PickFiles` 选 `.app`，再调 `macos.application_info`（第 4.2 节）。
- **按 `docs/ARCHITECTURE.md:39` 的方向把设置全部做成各平台原生。** 那是项目定的方向；本实验在这个方向之外，不改文档，不删 React（第 0.3 节，风险 #18）。

## 验收标准

- 每个工作包以末尾 WORK_PACKAGES 里它的 `done` 为完成标准，用它的 `verify` 和第 4.1 节第 2–6 条的命令验证。同目录的 `2026-11-15-nsgo-settings-work-packages.json` 与末尾的 JSON 内容相同。
- 各平台的开关默认关；开关关闭或 NSGo 不可用时，回到第 3 节回退链里的原有实现。
- 第 1.2 节不迁的部分保持原样。

## 风险（5. 风险与仅限内部的 NSGo 缺口，不提 issue）

| # | 风险或缺口 | 证据 | 内部绕行 |
|---|---|---|---|
| 1 | 桌面和 Android arm64 强制 CGO=0 | `build.go:581/628/643`，`android.go:40-41` | 桌面用 purego；Android 用 host channel |
| 2 | AAR 强制 `extractNativeLibs=true` | `embed.go:398`，`build.gradle.kts:236` | 改成 `useLegacyPackaging=true` |
| 3 | 每个 ABI 一个 AAR，`classes.jar` 重复；拆 AAR 会丢掉 FileProvider 和 assets | `embed.go:386-453` | 只做 arm64，手工合并 manifest 和 assets |
| 4 | iOS 总会编 Catalyst 和 x86_64 模拟器 slice | `embed.go:180-184` | 接受；Catalyst 加进 Go 交叉检查 |
| 5 | GTK、Pango、Cairo 任何一个缺失，`Run` 都会 panic | `linux.go:236-240`，`gtk.go:44-75` | 自己做全量探测，失败就 exec 回 Tauri |
| 6 | 没有带参数的二次启动事件 | `macos.go:671` | AF_UNIX 转发，再 `Window.Focus` |
| 7 | `ui.Settings` 的说明是常驻文字；Popover 只接受 Button | `ui/settings.go:370-371`，`popover.go:16-24` | `HoverCard` 加 `IconButton` |
| 8 | 没有快捷键录制控件 | `element.go:442-444` | `widgets/hotkey`；单独的修饰键改用下拉 |
| 9 | 没有可排序列表 | `core/list.go` | `widgets/reorder`：拖动加上下按钮 |
| 10 | Windows 文本框走 IMM；macOS 失焦时不提交组字 | roadmap:220-221 | `OnBlur` 时先提交；用 msime 自己手测，这是高风险项 |
| 11 | 没有自定义 scheme 回跳 | `runtime/AndroidManifest.xml:31-34` | 复用 msime 已有的 `AuthRedirectActivity` |
| 12 | Windows 和 Linux 上 APNG 只显示首帧；`ColorEyeDropper` 被禁用（`ColorPicker` 可用） | `docs/architecture/images.md:39-45`，`roadmap.md:240` | 预览显示静态帧，不提供屏幕取色 |
| 13 | host inbox 只保留 256 条；`CallHost` 30 s 超时；`maxHostCalls` 为 1024；`done` 只回到未 dispose 的 scope | `core/host.go:51-57,401-449` | 事件走 `events.poll`；Android 绑 root scope，并显式给超时 |
| 14 | host channel 里 JSON 数字是 float64 | `embedding.md:149` | params 和回复按字符串传；u64 ≤ 2^53−1 |
| 15 | Android 上每个 `msime.call` 都要经过 UI 线程 | `Host.java:110` | handler 立刻交给线程池；滑块保存做节流 |
| 16 | 设置应用不常驻，剪贴板捕获和全局语音配置会退化 | `desktop_preferences_monitor.rs`，`lib.rs:2020` | WP14 |
| 17 | 本机只剩 4 GB；Studio 没有 Go；本机没有 iOS 模拟器 | `df`、`ssh macmini` | Go 构建在本机做，输出到 `out/`，再用 rbuild 同步到 Studio；iOS 在 Studio 上跑 simctl（SSH 下跑测试没有实测）。是否在 Studio 装 Go 1.26 由用户决定 |
| 18 | 与 `ARCHITECTURE.md:39` 的方向冲突 | 同左 | 只做内部实验 |
| 19 | 会话类导出跨线程调用会失败 | `lib.rs:295-297,4006-4018` | 一律排除 |
| 20 | macOS 主线程 API 在 NSGo 进程里不可用 | `host-macos/src/lib.rs:589,676,749,775` | 选文件用 NSGo 的 picker；其余走 legacy |
| 21 | macOS 发版签名：hardened entitlements 里没有 disable-library-validation | `sign.go:147-165` | dylib 和 app 用同一个 Team ID 签名；ad-hoc 签名的原型暴露不了这个问题 |
| 22 | `libnsgo.so` 的 16 KB 对齐没有核实 | `verify-native.sh:13` 只检查 3 个库 | P-and 把它加进检查 |
| 23 | MCP 需要 `msime-mcp` 和宿主可执行文件放在一起 | h:1298 | 打包时 P-mac、P-win、P-lin 各自放一份 |
| 24 | Tauri 保存后的 `desktop_crash_reporting::refresh()` 没有移植 | `lib.rs:1683-1684` | 原型接受：崩溃上报的同意状态要到 Tauri 下次启动才生效 |

---

## 核实记录（相对草案的更正）

**环境**
1. 磁盘剩余是 **4 GB**（本次 `/bin/df -g`），不是 9 GB。Studio 有 265 GB 空闲、2 个 iOS 运行时、mingw 和 windows-gnu target，但没有 Go。本机 iOS 运行时为 0。

**Rust 契约**
2. 导出计数改为由测试按文本比对：Rust `#[no_mangle]` 有 300 个，header 有 302 个函数名（其中 2 个 inline）。草案按类给的数字（125/36/15/41/27 和 69）互相重叠，删掉，不再写死。
3. 带函数指针的导出有 10 个（本次解析），其中 6 个没有出现在草案的任何列表里，现在全部显式排除。另外补进排除表：`dictionary_sync_start`/`stop`、`scripts_enable`、`release_*`、`local_translation_shutdown`、`prepare_host`/`refresh_host*`、`voice_capture`、`*_reply_failed`、`google_loopback`、`string_free`、`abi_version`、`call`。`flush_all` 是无参数导出（不是会话类），仍然排除。
4. `mod dispatch;` 改为 `pub mod dispatch;`，并定义公开面。原来扩展 handler 的签名 `fn(&[u8]) -> *mut c_char` 带不了 job 上下文、取消和事件，改为接收 `Request{params, job: Option<&JobCtx>}`。
5. 注册优先级固定为 `SettingsHost > HostApiExt > Builtin`，与注册顺序无关。init 必须先于 describe。
6. `table.rs` 每行带 `#[cfg]`：`providers.rs` 和 `voice.rs` 里有 14 个 `#[cfg(unix)]` 导出，`ffi.rs:1067-1092` 有 android 和 windows 的条件编译。
7. `multi` 形状的每个缓冲参数都写明 `enc`。`import_settings.document` 是文本（h:377-378）。
8. `account` 的 operation 在 `params.action.operation` 里（`account.rs:73,86`）。取消 Google 登录时必须复制 `client_agent`，因为会话按 `SessionKey=(PathBuf, Option<String>)` 区分（`:41`）。
9. `local_translation*` 改为三个具体名字；对 cancel 拒绝空 id（h:747 写着 NULL 会取消全部并卸载模型）。`resource_pack_cancel` 同样处理（h:755）。
10. 哨兵值除了 `typing_statistics_enabled`，还有 `vocabulary_due_count`（h:476）。
11. 补全了 `job.result` 在 job 未结束时的语义（`dispatch_job_pending`）；嵌在 value 里的信封是 JSON 对象；结果表加了字节上限。
12. 删掉 `diagnostic` 事件：sink 是全局唯一的，不能串联（`diagnostics.rs:39-43`）。
13. 「pump 永不阻塞」这个说法不对：pump 本身就阻塞在长轮询里。改为「入队唤醒 poll」，加上「host.call 由独立 goroutine 处理并 reply」，并有 100 ms 测试。
14. job 和 cancel 测试只用 `debug.*` 方法：真实导出的测试状态是 thread_local。
15. 桌面不再依赖 cdylib 把 rlib 的符号再导出，Go 一律绑 `msime_settings_host_*`。新 crate 要加 `#![allow(unsafe_code)]`，因为工作区设了 `unsafe_code="deny"`（根 `Cargo.toml:57`）。
16. Claim 8 的出处从 h:613 改为 h:610-612（save_preferences 的签名）。

**Go 与 NSGo**
17. 把 `uintptr` 转回 `unsafe.Pointer` 会被 vet 的 `unsafeptr` 检查报出来。改为 purego 返回 `*byte`；Windows 也用 `purego.RegisterFunc`（`func.go:4` 支持 windows），不再用 `proc.Call`。
18. 文件后缀规则：`GOOS=android` 会匹配 `_linux`，`GOOS=ios` 会匹配 `_darwin`，Catalyst 是 darwin 加 ios tag。所以 shell 文件改名为 `shell_macos.go` / `shell_desktoplinux.go`，并显式写 `//go:build`，与 `$N/run_macos.go`、`run_linux.go` 的做法一致。
19. 窗口前置的 API 确实存在：`Window.Focus`（`core/window.go:250-256`）和 `desktop.OrderFront`（`desktop/desktop.go:183-185`）。删掉草案里的 not found。
20. 「?」改用 `ui.HoverCard`：Popover 的 Trigger 只能是 Button。
21. `catalog_gen.go` 由 nsgo 生成，删掉 `tools/mergelocales`；源语言设为 `zh-Hans`（默认是 `en`，见 `project.go:346`）。
22. 桌面构建一律用 `go tool nsgo build`：裸 `go build` 不会注入 `-X` 的 appID（`project.go:407-410`），数据目录会退化成 `"default"`（`storage.go:60-63`）。
23. 「没有取色器」改为「没有屏幕取色」：`ColorPicker` 存在（`ui/colorpicker.go`）。APNG 的出处是 `docs/architecture/images.md`。
24. nsgotest 的写法改为 `nsgotest.Environment(core.Environment{...})`；float64 那条的出处是 `embedding.md:149`。
25. 30 s `HostCallTimeout` 不能作为走 job 的理由。Android 不再传 0 超时，因为 Java 不回复时调用会永远挂起，并一直占用 1024 的配额。
26. Android 传输绑定到 root scope，加 `ctx.Done()`，并在 graph goroutine 上同步调用时报错。
27. 移动端的 `session_store` 补进了 host params、`native.session_store` 和 Client 的自动注入（h:88；`AccountStore.java:73-74`；`IOSRustAccount.swift:14`）。
28. stdio bridge 在 Android 上不可达，降为只给开发和测试用。
29. macOS 钥匙串风险删掉：桌面账号存储是 `account-session.json` 文件（`BackendRustSessionStore.swift:14-15`；`account.rs:61`）。
30. iOS 和 Android 不再用 TabShell，避免和宿主的 Tab 叠成两层。`NSGoView` 由单例持有。`NSGoStart` 只在开关打开时调用。

**平台**
31. macOS 主线程 API（`pick_application`、`pick_file`、`stop_input_method`、Sparkle）在 NSGo 进程里用不了。WP2 改用 NSGo 的 PickFiles，macOS 的安装和数据目录走 legacy。
32. Linux 模板必须从 `"$@"` 里解析 `--route=`（模板 `:9-15`）。runtime-options 同步除了 save，还要覆盖 recover（`lib.rs:1528`）和其他会写偏好的方法，改用 post-hook 实现。
33. Linux 的 preflight 除了 GTK，还要探测 GLib、GObject、GIO、Pango、PangoCairo、Cairo。
34. macOS 打包要整体重签，并要求同一个 Team ID（`build.go:615`；`sign.go:147-165`）。`MSIME_HOST_LIBRARY` 在三个桌面平台都可用。
35. Android 必须转发 Activity 生命周期，合并 FileProvider 和 assets，Java 必须保证有回复，`verify-native.sh` 要加 `libnsgo.so`。
36. Windows 的 route 通过环境变量 `MSIME_CLIENT_ROUTE` 传入（`ShellSurfaces.h:156-205`），草案里「argc==2」的说法删掉。
37. 剪贴板捕获和全局语音的退化单独拆成 WP14。

**归属**
38. `macos_support.rs` 原来同时归 WP8 和 WP12，现在拆开：WP8 拿 `macos_quiesce.rs`，WP12 不碰 macOS。
39. `community/` 拆成框架包加子包。
40. input 和 skin 的框架、`packrow` 移到 WP0-G。
41. WP0 的 shell 依赖 P-* 形成循环，现在由 WP0-G 自带最小的 macOS shell，打破循环。
42. `Cargo.lock`、`settings-host/Cargo.toml` 和各新文件的 `mod` 行统一归 WP0-R；Tauri `lib.rs` 只归 P-lin。
43. MCP 打包、`local-translation` feature、app 主题（WP4 拥有 `theme/apptheme.go`）都已分配到具体包。

## Claims（保留并修正后的关键证据）

1. `crates/host-api/src/lib.rs:3994`：`fn response(...)` 是私有的；panic 时返回 `"internal runtime failure"`。
2. `crates/host-api/src/lib.rs:295-297`：`SESSIONS` 是 thread_local。
3. `crates/host-api/Cargo.toml:11`：`crate-type = ["cdylib", "staticlib", "rlib"]`；`:13-14` 定义 `local-translation` feature；`:64-66` 在 windows 上依赖 `msime-host-windows`。
4. `msime_client.h:610-612`：`save_preferences(directory, expected_revision, snapshot)`；`:372-373`：`restore_default_preferences` 按 CAS 写回；`:411`：`load_preferences`。
5. `msime_client.h:88`：可以用 `{session_store:id}` 代替 `{directory}` 的 8 个入口。
6. `src/tests.rs:15886-15908`：现有的 header↔导出 parity 检查是按文本做的。
7. `src/ffi/account.rs:41,60-73,86,103-104,345-355`：SessionKey、AccountRequest、operation 标签，以及只有 Windows 能用的 `open_browser`。
8. `$N/go.mod:3`：`go 1.26.0`；`:5`：purego v0.11.2。
9. `$N/cmd/nsgo/build.go:581,615,628,643`、`android.go:40-41`、`ios.go:108`、`embed.go:22,236-242,398-401`。
10. `$N/core/host.go:51-57,395-449`：inbox、超时、配额，以及 `done` 只回到未 dispose 的 scope。
11. `$N/core/resource.go:67`：fetch 跑在独立 goroutine 上。
12. `$N/ui/hovercard.go:10-21`、`popover.go:14-26`、`core/window.go:250-256`、`desktop/desktop.go:183-185`。
13. `$N/cmd/nsgo/i18n.go:17-37,179`、`project.go:97-103,345-346`。
14. `$N/embed_ios.go:34-42`：10 s 后 panic。
15. `platforms/linux/data/msime-linux-settings.in:9-17,24,94-97`。
16. `platforms/macos/src/core/DesktopSettingsLauncher.h:9,37`。
17. `platforms/windows/src/entrypoints/server_main.cpp:126`；`README.md:592`。
18. `crates/host-macos/src/lib.rs:676-678,749-751`：要求主线程。
19. `apps/desktop/src-tauri/src/lib.rs:1528,1656-1686,1928`：Linux 的 runtime-options 同步与回滚。
20. `platforms/android/gradle-app/app/build.gradle.kts:236`：`jniLibs.useLegacyPackaging = false`。
21. `docs/ARCHITECTURE.md:39,56,60-70`。
22. `packages/ui/src/settings/settings-page-registry.ts:133-140,143-151,159-162`。

## WORK_PACKAGES

```json
[
  {
    "id": "WP0-R",
    "title": "Rust dispatch foundation: msime_client_call, jobs, events, host RPC, settings-host and host-bridge skeletons",
    "owns": [
      "crates/host-api/src/dispatch/",
      "crates/host-api/src/lib.rs (only the line `pub mod dispatch;`)",
      "crates/host-api/Cargo.toml (only the new `dispatch-test` feature)",
      "crates/host-api/include/msime_client.h (only the appended msime_client_call section)",
      "crates/host-bridge/",
      "crates/settings-host/Cargo.toml",
      "crates/settings-host/src/lib.rs",
      "crates/settings-host/src/registry.rs",
      "crates/settings-host/src/settings.rs",
      "crates/settings-host/src/{macos_shell,macos_input,macos_apps,macos_translation,macos_quiesce,windows_shell,linux_shell,linux_runtime,linux_credentials,linux_dictionary,linux_setup,linux_data_directory,desktop_voice,desktop_monitor}.rs (empty skeletons, transferred after merge)",
      "crates/client-services/src/lib.rs (only mod lines for linux_runtime_options, linux_setup, linux_data_directory, desktop_monitor)",
      "crates/client-services/src/{linux_runtime_options,linux_setup,linux_data_directory,desktop_monitor}.rs (empty, transferred)",
      "crates/client-providers/src/lib.rs (only mod line for credentials_file)",
      "crates/client-providers/src/credentials_file.rs (empty, transferred)",
      "crates/host-macos/src/lib.rs (only mod line for global_voice)",
      "crates/host-macos/src/global_voice.rs (empty, transferred)",
      "Cargo.toml (workspace members/default-members)",
      "Cargo.lock"
    ],
    "depends": [],
    "prompt_brief": "Implement wire contract v1 exactly as section 2.6 of the design. Add `pub mod dispatch;` to crates/host-api/src/lib.rs with the public surface: register(Method), Origin{Builtin<HostApiExt<SettingsHost}, Flags{JOB_REQUIRED,JOB_ALLOWED,CANCELLABLE,ACCEPTS_STORE,WRITES_PREFERENCES}, Request{params,job:Option<&JobCtx>}, JobCtx{id,is_cancelled,progress,delta,emit}, envelope_ok/envelope_err, catch (panic-safe, yields 'internal runtime failure'), emit_event, host_call/host_serves, add_post_hook. Export #[no_mangle] msime_client_call. table.rs has one line per export with its own #[cfg], shape (buf/void/multi), per-arg enc (json/text/opt_text/u64/i32/bool), ret, job, cancel, store and writes_preferences. Write an explicit excluded list (session-handle-first exports, the 6 unadapted callback exports, and the process-global list in section 2.6). The parity test compares by text, the way src/tests.rs:15886-15908 does: Rust #[no_mangle] exports plus call must equal table plus excluded, with no hard-coded counts. Jobs: 8 workers, queue 64, result retention of 128 entries / 15 min / 128 MiB total, dispatch_job_pending while running, and the cancel map with action.operation detection and client_agent copying. Events: ring of 1024, per-job progress coalescing, any enqueue wakes events.poll, dropped flag. events.watch polls revision and mtime once a second. host.serve, host.reply and host_call with a 20 s default timeout. Under feature dispatch-test, add debug.echo, debug.progress, debug.host_call and debug.cancel_probe. Reject empty ids for resource_pack_cancel and local_translation_cancel. Map -1 to {ok:false,error:'invalid'} for typing_statistics_enabled and vocabulary_due_count. Do not install a diagnostic sink. Create the crate settings-host (cdylib, #![allow(unsafe_code)], deps: host-api with local-translation on desktop, client-core, client-services, client-providers, serde_json, host-macos on macos, host-windows on windows). It exports msime_settings_host_abi, _init, _call and _string_free; registry.rs provides register_desktop; settings.rs provides settings.host_capabilities, settings.restored_draft, settings.save_preferences (no Linux hook yet), settings.read_skin_stylesheet, settings.validate_shuangpin_custom_profile, settings.builtin_shuangpin_table, settings.export_personal_vocabulary and settings.oobe_status. Create crates/host-bridge (JSON lines over stdio, thread pool, exit on EOF, feature dispatch-test). Create every empty skeleton file listed in owns, with its mod line behind the right cfg, so later packages never touch shared lib.rs or Cargo files. Private experiment: no push, no PR, no issue. Cargo only through rbuild because the local disk is under 50 GB.",
    "verify": [
      "rbuild cargo test -p msime-host-api dispatch",
      "rbuild cargo test -p msime-host-api --features dispatch-test dispatch",
      "rbuild cargo test -p msime-host-bridge --features dispatch-test",
      "rbuild cargo test -p msime-settings-host",
      "rbuild cargo clippy -p msime-host-api -p msime-host-bridge -p msime-settings-host --all-targets -- -D warnings",
      "rbuild cargo check -p msime-settings-host --target x86_64-pc-windows-gnu",
      "rbuild --pull target/debug/libmsime_settings_host.dylib -- cargo build -p msime-settings-host && nm -gU target/debug/libmsime_settings_host.dylib | grep -E '_msime_settings_host_(abi|init|call|string_free)$'"
    ],
    "done": [
      "Text-based parity test passes on macOS, Linux and Windows targets with no hard-coded counts",
      "debug.progress coalesces progress, job.result returns dispatch_job_pending before done and dispatch_unknown_job after it is taken, and the cancel map is covered by table-driven tests using debug.* only",
      "events.poll returns dropped:true when after is older than the oldest event, and returns within 100 ms when a host.call is enqueued during a 25 s wait",
      "host_call returns host_unavailable for an op nobody serves and host_timeout after the deadline",
      "A u64 param equal to 2^53 is rejected with dispatch_invalid_params; empty cancel ids are rejected",
      "A panic inside a handler yields {ok:false,error:'internal runtime failure'}",
      "settings-host exports its four symbols on macOS (nm) and the Windows gnu target checks"
    ]
  },
  {
    "id": "WP0-G",
    "title": "Go app foundation: module, transports, client, shell, widgets, page frames, handwriting end-to-end page",
    "owns": [
      "apps/settings-nsgo/go.mod",
      "apps/settings-nsgo/go.sum",
      "apps/settings-nsgo/nsgo.yaml",
      "apps/settings-nsgo/.gitignore",
      "apps/settings-nsgo/main.go",
      "apps/settings-nsgo/locales/",
      "apps/settings-nsgo/internal/rust/",
      "apps/settings-nsgo/internal/hostenv/",
      "apps/settings-nsgo/internal/instance/",
      "apps/settings-nsgo/internal/prefs/",
      "apps/settings-nsgo/internal/caps/",
      "apps/settings-nsgo/internal/shell/",
      "apps/settings-nsgo/internal/widgets/{row,switchrow,selectrow,sliderrow,textrow,secretrow,colorrow,filerow,banner,packrow,hotkey,reorder}/",
      "apps/settings-nsgo/internal/theme/theme.go",
      "apps/settings-nsgo/internal/platform/{native.go,platform.go,preflight_other.go}",
      "apps/settings-nsgo/internal/platform/{shell_macos.go,shell_windows.go,shell_desktoplinux.go,preflight_desktoplinux.go,shell_ios.go,shell_android.go} (initial versions, transferred to P-* after merge)",
      "apps/settings-nsgo/internal/legacy/",
      "apps/settings-nsgo/internal/pages/all/",
      "apps/settings-nsgo/internal/pages/input/{frame.go,locales/}",
      "apps/settings-nsgo/internal/pages/skin/{frame.go,locales/}",
      "apps/settings-nsgo/internal/pages/community/{frame.go,locales/}",
      "apps/settings-nsgo/internal/pages/handwriting/",
      "apps/settings-nsgo/internal/pages/<every other page package>/{page.go,locales/} (initial legacy.Fallback versions, transferred)"
    ],
    "depends": ["WP0-R"],
    "prompt_brief": "Build apps/settings-nsgo per sections 2.3, 2.4, 2.5 and 2.7. go.mod: go 1.26.0, nsgo pinned to v0.0.0-20261114081444-3f45b10448ad, purego v0.11.2, and `tool github.com/nsgo-dev/nsgo/cmd/nsgo`. nsgo.yaml: i18n.source zh-Hans, build.output out, build.installers false. Transports: transport_purego.go binds msime_settings_host_{abi,init,call,string_free} and returns *byte, never uintptr, so vet passes; open_unix.go uses purego.Dlopen; open_windows.go uses syscall.LoadDLL plus purego.RegisterFunc; transport_ios.go uses cgo against crates/host-api/include and leaves symbols for the app link; transport_hostchannel.go binds to the root scope, posts to it, uses CallHostTimeout with timeout wait_ms+15s for events.poll and 120 s otherwise, and also selects on ctx.Done; transport_stdio.go is used only when MSIME_HOST_BRIDGE is set. The Client API is as in section 2.4. Call and Wait return ErrGraphGoroutine on the graph goroutine. Pump: a dedicated goroutine long-polls; host.call events are handled on their own goroutines and replied with host.reply. Mobile session_store is injected into store:true methods. hostenv reads --route= then MSIME_CLIENT_ROUTE, MSIME_CLIENT_HOST_OPTIONS, MSIME_HOST_LIBRARY and settings.host_paths. instance does AF_UNIX forwarding, then Router and cx.MainWindow().Focus(). Shell: SidebarShell on desktop with 6 groups, merged pages and sub-page parents from settings-page-registry.ts; on iOS/Android an embedded base.Nav stack, no TabShell. widgets/row implements the '?' rule with ui.HoverCard{Trigger: ui.IconButton}, pin on click on desktop, group-title '?', only the control disabled. Page frames input, skin and community expose RegisterTab registries. Each page package gets its own locales catalog generated by `go tool nsgo i18n` (no custom merge tool). Every page package starts as legacy.Fallback(id). shell_macos.go (//go:build darwin && !ios) implements OpenPanel, OpenLegacy, OpenURL and OpenDirectory by launching the Tauri app; the other OS shell files report those capabilities as unavailable so the UI hides the buttons. Use explicit //go:build lines (linux && !android, darwin && !ios). The handwriting page has the board theme select and 'open recognition board' (desktop only); the wait-time, stroke-width and colour controls are HarmonyOS-only MobileKeyboardFeedback in React and are not shared preferences, so they are not ported, using load_preferences, settings.save_preferences, events.watch and settings.host_capabilities. Private experiment: no push, no PR, no issue, no upload.",
    "verify": [
      "cd apps/settings-nsgo && GOTOOLCHAIN=go1.26.0 CGO_ENABLED=0 go vet ./... && GOTOOLCHAIN=go1.26.0 CGO_ENABLED=0 go test ./...",
      "cd apps/settings-nsgo && for t in windows/amd64 linux/amd64 android/arm64; do GOOS=${t%/*} GOARCH=${t#*/} GOTOOLCHAIN=go1.26.0 CGO_ENABLED=0 go build ./... || exit 1; done",
      "cd apps/settings-nsgo && GOTOOLCHAIN=go1.26.0 GOOS=darwin GOARCH=arm64 CGO_ENABLED=1 go build -tags ios,nsgoembed ./internal/...",
      "cd apps/settings-nsgo && sum() { find . -name catalog_gen.go -exec shasum {} + | sort | shasum; } && before=$(sum) && for d in $(find . -name zh-Hans.yaml -exec dirname {} \\; | sort); do GOTOOLCHAIN=go1.26.0 go tool nsgo i18n $d || exit 1; done && test \"$before\" = \"$(sum)\"",
      "rbuild --pull target/debug/msime-host-bridge -- cargo build -p msime-host-bridge --features dispatch-test && cd apps/settings-nsgo && MSIME_HOST_BRIDGE=$PWD/../../target/debug/msime-host-bridge GOTOOLCHAIN=go1.26.0 CGO_ENABLED=0 go test -tags bridge ./...",
      "cd apps/settings-nsgo && GOTOOLCHAIN=go1.26.0 go tool nsgo build -target macos_arm64 && open -n --env MSIME_HOST_LIBRARY=<pulled dylib> --env MSIME_CLIENT_HOST_OPTIONS=<abs> -a out/<app> --args --route=settings:handwriting"
    ],
    "done": [
      "All Go gates pass: vet, test, 3 CGO=0 cross builds, Catalyst compile, catalogs stable",
      "The bridge-tagged tests cover a job round trip, progress coalescing, cancel, events.poll dropped recovery, and host.call to host.reply",
      "Handwriting page: choosing the board theme (handwriting_theme) bumps the revision by 1 and writes the right value (re-scoped from 'moving a slider': the React page's recognition delay, stroke colour and stroke width are MobileKeyboardFeedback, rendered only for HarmonyOS in packages/ui/src/settings/handwriting-settings-section.tsx, and Android and iOS keep them outside the shared preferences document, so the desktop page has no shared-preference slider; the first page package with one, such as the candidate window page, carries the slider end-to-end check through prefs.Store and settings.save_preferences); an external write triggers preferences.changed and the UI refreshes; a conflict shows the banner; '?' opens, has the right label and stays pressable when the row is disabled",
      "Route aliases settings:mcp->ai and settings:feedback->about work on desktop; an unknown route falls back to settings",
      "Calling Client.Call on the graph goroutine returns ErrGraphGoroutine (nsgotest)",
      "On macOS the NSGo handwriting page reads and writes the shared preferences and Tauri shows the same value (settings.host_paths answers from the HostOptions document by default; P-mac may install a stricter resolver)"
    ]
  },
  {
    "id": "WP1",
    "title": "Input schemes, shuangpin/nine-key/helpcode/wubi editors, scheme resource packs",
    "owns": [
      "apps/settings-nsgo/internal/pages/input/scheme/",
      "crates/host-api/src/dispatch/ext/input.rs",
      "crates/settings-host/src/macos_input.rs"
    ],
    "depends": ["WP0-R", "WP0-G"],
    "prompt_brief": "Port the input page's scheme tab and its sub-pages (custom shuangpin key editor, nine-key shuangpin, helpcode page, wubi lookup, scheme resource packs) from packages/ui/src/settings/pages/input-page.tsx, input-tabs.ts, input-scheme-settings-content.tsx, pages/helpcode-page.tsx and settings/{shuangpin,nine,helpcode,wubi,custom,resource}-*. Register the tab through input.RegisterTab. Methods: resource_packs; job resource_pack_install, cancellable via resource_pack_cancel; resource_pack_remove; job resource_pack_check_grammar_updates; settings.validate_shuangpin_custom_profile; settings.builtin_shuangpin_table; nine_key_shuangpin_layout; shuangpin_key_hints; shuangpin_zero_initials; helpcode_schemas; settings_dictionary with the wubi_codes action; macos.enabled_input_modes and macos.shuangpin_keymap_legacy, implemented in settings-host/src/macos_input.rs via register_desktop. Use widgets/packrow for downloads. Respect the '?' rule. Private experiment: no push, no PR, no issue.",
    "verify": [
      "cd apps/settings-nsgo && GOTOOLCHAIN=go1.26.0 CGO_ENABLED=0 go vet ./... && GOTOOLCHAIN=go1.26.0 CGO_ENABLED=0 go test ./internal/pages/input/...",
      "cd apps/settings-nsgo && MSIME_HOST_BRIDGE=$PWD/../../target/debug/msime-host-bridge GOTOOLCHAIN=go1.26.0 CGO_ENABLED=0 go test -tags bridge ./internal/pages/input/scheme/...",
      "rbuild cargo test -p msime-host-api dispatch::ext::input",
      "rbuild cargo clippy -p msime-host-api -p msime-settings-host --all-targets -- -D warnings"
    ],
    "done": [
      "Switching the shuangpin scheme writes the correct preference",
      "Custom key conflicts show the issues Rust returns, in the offending cells",
      "Resource-pack install progress reaches 100% and cancel works",
      "'Restore built-in table' equals settings.builtin_shuangpin_table",
      "The rust.CheckMethods test passes for every method this package uses"
    ]
  },
  {
    "id": "WP2",
    "title": "Input habits tabs (mode, selection, candidates, output, advanced) and shortcuts",
    "owns": [
      "apps/settings-nsgo/internal/pages/input/habits/",
      "apps/settings-nsgo/internal/pages/shortcuts/",
      "crates/settings-host/src/macos_apps.rs"
    ],
    "depends": ["WP0-R", "WP0-G"],
    "prompt_brief": "Port the input page's mode, selection/paging, candidates/association, output and advanced tabs (fuzzy pinyin, quick modes, app exceptions, Vim) and the shortcuts page from settings/{fuzzy,app-input-mode-rules,keybinding,shortcuts,mixed,learning,frequency,candidate-paging,select}-* and pages/shortcuts-page.tsx. Register the tabs through input.RegisterTab. The hotkey recorder uses widgets/hotkey with check_toggle_hotkey and toggle_hotkey_chords; lone-modifier toggles use a select. For app exceptions on macOS, pick the .app with core.Scope.PickFiles, then call macos.application_info {path} -> {bundle_identifier, display_name}, implemented in settings-host/src/macos_apps.rs with host_macos::bundle_identifier_at and display_name_at. Never use pick_application: it requires the AppKit main thread. Private experiment.",
    "verify": [
      "cd apps/settings-nsgo && GOTOOLCHAIN=go1.26.0 CGO_ENABLED=0 go vet ./... && GOTOOLCHAIN=go1.26.0 CGO_ENABLED=0 go test ./internal/pages/input/habits/... ./internal/pages/shortcuts/...",
      "cd apps/settings-nsgo && MSIME_HOST_BRIDGE=$PWD/../../target/debug/msime-host-bridge GOTOOLCHAIN=go1.26.0 CGO_ENABLED=0 go test -tags bridge ./internal/pages/input/habits/... ./internal/pages/shortcuts/...",
      "rbuild cargo clippy -p msime-settings-host --all-targets -- -D warnings"
    ],
    "done": [
      "Recording yields chords like ctrl+shift+KeyJ, and conflicts show the owner",
      "Fuzzy-pinyin toggles write correctly",
      "On macOS, adding and removing an app exception stores the bundle id"
    ]
  },
  {
    "id": "WP3",
    "title": "Expression (punctuation, translation, sentence/grammar models), AI, MCP, chat; Linux credentials move",
    "owns": [
      "apps/settings-nsgo/internal/pages/{expression,ai,mcp,chat}/",
      "crates/host-api/src/dispatch/ext/providers.rs",
      "crates/settings-host/src/{linux_credentials,macos_translation}.rs",
      "crates/client-providers/src/credentials_file.rs",
      "apps/desktop/src-tauri/src/platform/linux/linux_provider_credentials.rs"
    ],
    "depends": ["WP0-R", "WP0-G"],
    "prompt_brief": "Port pages expression, ai, mcp and chat (pages/{expression,ai,mcp}-page.tsx, expression-tabs.ts, ai-tabs.ts, settings/{punctuation,translation,tencent,niutrans,sentence,ai,mcp,credential,endpoint,provider,secret}-*, packages/ui/src/chat/*). Methods: translation_endpoint_issue, ai_endpoint_check, ai_provider_catalog, ai_provider_update; jobs test_api_credential, ai_models, ai_test and mcp_install; mcp_status; job account_chat_stream with job.delta, cancelled via account_chat_cancel; account with action.operation chat_models; jobs local_translation, local_translation_batch and local_translation_query; local_translation_catalog; local_translation_settings. macOS: macos.on_device_translation_languages and macos.open_translation_language_settings. Linux: linux.provider_credentials_status, linux.save_*_credential and linux.clear_*_credential, plus socket variants of test_api_credential, ai_models and ai_test. Move the credential file logic from the Tauri linux_provider_credentials.rs into client-providers credentials_file.rs (mode 0600) and leave the Tauri module as a thin caller. Do not touch Tauri lib.rs. Secrets never echo back. Private experiment.",
    "verify": [
      "cd apps/settings-nsgo && GOTOOLCHAIN=go1.26.0 CGO_ENABLED=0 go vet ./... && GOTOOLCHAIN=go1.26.0 CGO_ENABLED=0 go test ./internal/pages/expression/... ./internal/pages/ai/... ./internal/pages/mcp/... ./internal/pages/chat/...",
      "rbuild cargo test -p msime-client-providers credentials_file",
      "rbuild cargo test -p msime-host-api dispatch::ext::providers",
      "rbuild cargo clippy -p msime-client-providers -p msime-host-api -p msime-settings-host --all-targets -- -D warnings",
      "rbuild scripts/verify-local.sh --quick"
    ],
    "done": [
      "Secret fields never show plaintext",
      "A credential test longer than 30 s runs as a job without blocking the UI and can be cancelled",
      "Chat streaming can be stopped",
      "The Linux credential file is 0600, and the Tauri Linux credential behaviour is unchanged"
    ]
  },
  {
    "id": "WP4",
    "title": "Appearance, floating toolbar, skin local/theme tabs, app theme",
    "owns": [
      "apps/settings-nsgo/internal/pages/{appearance,floatingtoolbar}/",
      "apps/settings-nsgo/internal/pages/skin/{local,theme}/",
      "apps/settings-nsgo/internal/widgets/{candidatepreview,toolbarpreview,fontpicker}/",
      "apps/settings-nsgo/internal/theme/apptheme.go",
      "crates/host-api/src/dispatch/ext/skin.rs"
    ],
    "depends": ["WP0-R", "WP0-G"],
    "prompt_brief": "Port pages appearance and floating-toolbar, and the skin page's light/dark, custom theme and local skins tabs (register them through skin.RegisterTab), from pages/{appearance,floating-toolbar,skin}-page.tsx, candidate-tabs.ts, desktop-skin-tabs.ts, settings/{candidate,floating,preedit,window,theme,skin}-* and packages/ui/src/{candidate,theme}/*. Methods: skin_catalog, skin_delete, skin_resource, skin_toolbar_stylesheet, settings.read_skin_stylesheet, job skin_import, resolve_theme, theme_catalog, app_theme_catalog, resolve_app_theme, candidate_color_update, list_font_families, resolve_font_families. The candidate preview uses core.View and core.Text; nine-slice images use core.Canvas with DrawImageFrom; APNG shows only the first frame on Windows and Linux. apptheme.go drives the app's own colours from the user's app_theme preference through resolve_app_theme. The Linux skin catalog is republished by P-lin's post-hooks, so do not call it here. Private experiment.",
    "verify": [
      "cd apps/settings-nsgo && GOTOOLCHAIN=go1.26.0 CGO_ENABLED=0 go vet ./... && GOTOOLCHAIN=go1.26.0 CGO_ENABLED=0 go test ./internal/pages/appearance/... ./internal/pages/floatingtoolbar/... ./internal/pages/skin/local/... ./internal/pages/skin/theme/... ./internal/widgets/... ./internal/theme/...",
      "rbuild cargo test -p msime-host-api dispatch::ext::skin"
    ],
    "done": [
      "Switching skins changes the preview according to resolve_theme",
      "An unavailable font catalog shows the unsupported state",
      "The app theme follows the app_theme preference and dark mode"
    ]
  },
  {
    "id": "WP5",
    "title": "Skin editor, keyboard skin designer, AI skin, community skins",
    "owns": [
      "apps/settings-nsgo/internal/pages/skin/{editor,ai,community}/",
      "apps/settings-nsgo/internal/pages/community/skins/"
    ],
    "depends": ["WP0-R", "WP0-G", "WP4"],
    "prompt_brief": "Port the candidate skin editor, touch keyboard skin designer, AI skin and community skins from packages/ui/src/skin/*, community/{candidate-skin-*,community-candidate-skin-*,community-skin-*} and keyboard/{touch-keyboard-skin-*,ai-skin-generation.tsx,use-ai-skin-generation.ts,touch-skin-*}. Register skin tabs via skin.RegisterTab and the community tab via community.RegisterTab. Methods: candidate_skin_editor, custom_skin_library, keyboard_skin_design, keyboard_skin_trial, skin_package; job ai_skin_generate, cancelled via ai_skin_cancel with request_id, result up to about 30 MiB; ai_skin_job; ai_skin_plan; community with the candidate_skin_* and skin_* operations; job community_skin_install. On mobile, session_store is injected automatically. Reuse widgets/candidatepreview. Private experiment.",
    "verify": [
      "cd apps/settings-nsgo && GOTOOLCHAIN=go1.26.0 CGO_ENABLED=0 go vet ./... && GOTOOLCHAIN=go1.26.0 CGO_ENABLED=0 go test ./internal/pages/skin/editor/... ./internal/pages/skin/ai/... ./internal/pages/skin/community/... ./internal/pages/community/skins/..."
    ],
    "done": [
      "A newly created skin appears in the local list",
      "AI generation can be cancelled",
      "Publish-dialog validation matches the Rust error codes (recorded transport)"
    ]
  },
  {
    "id": "WP6",
    "title": "Screen keyboard, key feedback, touch layouts, key layout styles (Android), tablet (iOS)",
    "owns": [
      "apps/settings-nsgo/internal/pages/{screenkeyboard,keylayoutstyles,tablet}/",
      "apps/settings-nsgo/internal/widgets/keyboardpreview/"
    ],
    "depends": ["WP0-R", "WP0-G"],
    "prompt_brief": "Port pages/screen-keyboard-page.tsx, settings/{screen,touch,mobile}-*, keyboard/{screen-keyboard-preview.tsx,keyboard-layouts.ts,touch-key-layout-styles.ts}, Android KeyLayoutStylesPage.java and iOS TabletSettingsView. Methods: key_sound_pack, music_pack, text_trackpad_options, touch_quick_symbols, and migrate_android_key_layout (Android only). Open the keyboard panel through the platform shell's OpenPanel('keyboard'). Reordering uses widgets/reorder (drag plus up/down buttons). Hide desktop-only items on mobile. Private experiment.",
    "verify": [
      "cd apps/settings-nsgo && GOTOOLCHAIN=go1.26.0 CGO_ENABLED=0 go vet ./... && GOTOOLCHAIN=go1.26.0 CGO_ENABLED=0 go test ./internal/pages/screenkeyboard/... ./internal/pages/keylayoutstyles/... ./internal/pages/tablet/... ./internal/widgets/keyboardpreview/..."
    ],
    "done": [
      "Sidebar order can be changed by drag and by buttons, and the result is persisted",
      "Desktop-only items are hidden on mobile"
    ]
  },
  {
    "id": "WP7",
    "title": "Voice page, local models, capture devices",
    "owns": [
      "apps/settings-nsgo/internal/pages/voice/",
      "crates/settings-host/src/desktop_voice.rs"
    ],
    "depends": ["WP0-R", "WP0-G"],
    "prompt_brief": "Port pages/voice-page.tsx, voice-settings-content.tsx, settings/{voice,doubao,polish,model,local}-* and packages/ui/src/voice/*. Methods: voice_provider_catalog, voice_provider_update, voice_endpoint_issue, voice_credential_issue, voice_model_setting_check, job test_voice_credential, voice_local_models, job voice_local_model_install (cancelled via voice_local_model_cancel, request shape per msime_client.h:710), voice_local_model_remove, job voice_local_model_import (pick the directory with core.Scope.PickFiles, never host_macos::pick_voice_model_directory), voice_hotwords. Capture devices: voice_capture_devices on Windows; desktop.voice_capture_devices on macOS and Linux, in settings-host/src/desktop_voice.rs (macOS through host_macos::voice_capture_devices, Linux ported from Tauri linux_audio_devices.rs without editing that file). Push-to-talk reuses widgets/hotkey; downloads use widgets/packrow. Private experiment.",
    "verify": [
      "cd apps/settings-nsgo && GOTOOLCHAIN=go1.26.0 CGO_ENABLED=0 go vet ./... && GOTOOLCHAIN=go1.26.0 CGO_ENABLED=0 go test ./internal/pages/voice/...",
      "rbuild cargo clippy -p msime-settings-host --all-targets -- -D warnings"
    ],
    "done": [
      "Model downloads can be cancelled",
      "Fields are cleared on provider switch the same way Rust does it",
      "Capture devices are listed on macOS"
    ]
  },
  {
    "id": "WP8",
    "title": "Dictionary (browse, manage, cloud, sync) and vocabulary",
    "owns": [
      "apps/settings-nsgo/internal/pages/{dictionary,vocabulary}/",
      "crates/host-api/src/dispatch/ext/dictionary.rs",
      "crates/settings-host/src/{macos_quiesce,linux_dictionary}.rs"
    ],
    "depends": ["WP0-R", "WP0-G"],
    "prompt_brief": "Port pages/dictionary-page.tsx, dictionary-tabs.ts, settings/dictionary-* and packages/ui/src/dictionary/*; locate the vocabulary React page with grep. Methods: job settings_dictionary (browse, list, edit, import, export and the other actions), dictionary_scel_text, job dictionary_sync, job cloud_dictionary, job dictionary_collections, vocabulary_review, settings.export_personal_vocabulary, personal_wordbook_add, read_aloud_text. In settings-host, register desktop overrides for the settings_dictionary write actions: macOS writes the quiesce lease and calls host_macos::quiesce_input_sessions (no main-thread requirement); Linux needs no write override (dictionary.settings and dictionary.sync already hold the IBus and Fcitx5 hosts off through the shared quiesce lease) and adds linux.read_aloud through spd-say. linux.dictionary_downloads and job linux.run_dictionary_update moved to WP12: both run msime-linux-setup through the runner WP12 moves into client-services, and only account/linux-setup-page.tsx calls them. Import and export go through PickFiles and SaveFile. Private experiment.",
    "verify": [
      "cd apps/settings-nsgo && GOTOOLCHAIN=go1.26.0 CGO_ENABLED=0 go vet ./... && GOTOOLCHAIN=go1.26.0 CGO_ENABLED=0 go test ./internal/pages/dictionary/... ./internal/pages/vocabulary/...",
      "rbuild cargo test -p msime-host-api dispatch::ext::dictionary",
      "rbuild cargo clippy -p msime-host-api -p msime-settings-host --all-targets -- -D warnings"
    ],
    "done": [
      "The paged table supports edit and delete",
      "Import and export work through the native pickers",
      "On macOS, the IME releases dictionary sessions during writes",
      "Read-aloud is hidden where unavailable"
    ]
  },
  {
    "id": "WP9",
    "title": "Clipboard settings/history and typing statistics",
    "owns": [
      "apps/settings-nsgo/internal/pages/{tools,typingstats}/",
      "apps/settings-nsgo/internal/widgets/{chart,heatmap}/"
    ],
    "depends": ["WP0-R", "WP0-G"],
    "prompt_brief": "Port pages/tools-page.tsx and settings/{clipboard,statistics,typing,cloud}-*. Methods: desktop_clipboard_history, mobile_clipboard_history, load_clipboard_history and remove_clipboard_history (Linux), account_cloud_clipboard, relay_cloud_clipboard, cloud_clipboard_webdav_probe, typing_statistics, and account with the typing_upload* operations. Subscribe to clipboard_history.changed via events.watch {clipboard_directory}. Charts are built on base/plot. On mobile, call native.authenticate before entering statistics or clipboard history. Capture itself is WP14's job. Private experiment.",
    "verify": [
      "cd apps/settings-nsgo && GOTOOLCHAIN=go1.26.0 CGO_ENABLED=0 go vet ./... && GOTOOLCHAIN=go1.26.0 CGO_ENABLED=0 go test ./internal/pages/tools/... ./internal/pages/typingstats/... ./internal/widgets/chart/... ./internal/widgets/heatmap/..."
    ],
    "done": [
      "Heatmap and trend data match typing_statistics",
      "Pin, delete and copy work",
      "The mobile authentication gate is enforced"
    ]
  },
  {
    "id": "WP10",
    "title": "Plugins and community plugins",
    "owns": [
      "apps/settings-nsgo/internal/pages/plugins/",
      "apps/settings-nsgo/internal/pages/community/plugins/"
    ],
    "depends": ["WP0-R", "WP0-G"],
    "prompt_brief": "Port pages/plugins-page.tsx, settings/plugin-* and community/community-plugin-*. Methods: all plugins operations (catalog, import, remove, authoring_*, mentions, script_*, reorder) and community with the plugin_* operations. Register the community tab via community.RegisterTab. Reordering uses widgets/reorder. Script grants go through a confirmation dialog. Private experiment.",
    "verify": [
      "cd apps/settings-nsgo && GOTOOLCHAIN=go1.26.0 CGO_ENABLED=0 go vet ./... && GOTOOLCHAIN=go1.26.0 CGO_ENABLED=0 go test ./internal/pages/plugins/... ./internal/pages/community/plugins/..."
    ],
    "done": [
      "The script grant dialog works",
      "Drag-reorder is persisted",
      "Bulk add in the plugin editor works"
    ]
  },
  {
    "id": "WP11",
    "title": "Account, community home and resources, privacy, blocked authors; Google login via host.call",
    "owns": [
      "apps/settings-nsgo/internal/pages/{account,blockedauthors,privacy}/",
      "apps/settings-nsgo/internal/pages/community/{home,resources}/",
      "crates/host-api/src/dispatch/ext/account.rs",
      "crates/host-api/src/ffi/account.rs (only the non-Windows open_browser at lines 351-356)"
    ],
    "depends": ["WP0-R", "WP0-G"],
    "prompt_brief": "Port packages/ui/src/account/* (except the macOS install, Linux setup and onboarding pages), settings/settings-account-page.tsx, community/{community-resource-*,community-block*,community-report*} and pages/{blocked-authors,privacy}-page.tsx. Methods: account (request_code, login, job google_login, preferences_*, qq_link*, sessions_list and so on, always with the operation inside action), account_name, client_agent, community with the resource_*, report and block* operations, community_resource_library. Desktop uses directory mode with settings.host_paths.account_directory; mobile uses the injected session_store. Change the non-Windows open_browser in ffi/account.rs: when dispatch::host_serves(\"open_url\") is true, call dispatch::host_call(\"open_url\", {url}); otherwise keep Err(Unavailable). The Go side does ServeHost(\"open_url\") with cx.OpenURL. Show retry_after_seconds. Private experiment.",
    "verify": [
      "cd apps/settings-nsgo && GOTOOLCHAIN=go1.26.0 CGO_ENABLED=0 go vet ./... && GOTOOLCHAIN=go1.26.0 CGO_ENABLED=0 go test ./internal/pages/account/... ./internal/pages/blockedauthors/... ./internal/pages/privacy/... ./internal/pages/community/home/... ./internal/pages/community/resources/...",
      "rbuild cargo test -p msime-host-api --features dispatch-test account",
      "rbuild cargo clippy -p msime-host-api --all-targets -- -D warnings"
    ],
    "done": [
      "Email-code login request shapes are correct (recorded transport)",
      "google_login on macOS and Linux emits host.call open_url when served, and is unchanged when not served",
      "google_login cancel reaches the same session (client_agent copied)",
      "retry_after_seconds is displayed"
    ]
  },
  {
    "id": "WP12",
    "title": "Support pages, Linux setup and data directory (macOS install flows stay legacy)",
    "owns": [
      "apps/settings-nsgo/internal/pages/{developer,about,feedback,help,usagereporting,download}/",
      "crates/host-api/src/dispatch/ext/support.rs",
      "crates/settings-host/src/{linux_setup,linux_data_directory}.rs",
      "crates/client-services/src/{linux_setup,linux_data_directory}.rs",
      "apps/desktop/src-tauri/src/platform/linux/{linux_setup,linux_data_directory}.rs"
    ],
    "depends": ["WP0-R", "WP0-G"],
    "prompt_brief": "Port pages/{developer,about,feedback,usage-reporting,download}-page.tsx, help-settings-page.tsx, about-tabs.ts, settings/{about,feedback,diagnostic,platform}-* and account/linux-setup-page.tsx. Methods: notices, notice_dismiss, job update_check, update_pending, telemetry_consent, diagnostic_bundle, account with the feedback and diagnostics_upload operations, markdown_to_html, export_settings and import_settings (document is text), settings.oobe_status, linux.setup_status, job linux.run_setup emitting linux_setup.stage and linux_setup.output through JobCtx.emit, linux.dictionary_downloads (msime-linux-setup --list-downloads --json, as linux_dictionary_downloads), job linux.run_dictionary_update (--update --download with the same stage and output events, then the runtime_resources_ready recheck and the dictionary-outdated marker removal of run_linux_dictionary_update; moved here from WP8), linux.open_fcitx5_configtool, linux.data_directory_status, and job linux.data_directory_move (stop the IME first). Move the Tauri linux_setup.rs and linux_data_directory.rs logic into client-services and leave the Tauri modules as thin callers; do not touch Tauri lib.rs. macOS install/uninstall/OOBE repair, the macOS data directory and Sparkle updates use legacy.Fallback, because they need the AppKit main thread or the Tauri bundle. Private experiment.",
    "verify": [
      "cd apps/settings-nsgo && GOTOOLCHAIN=go1.26.0 CGO_ENABLED=0 go vet ./... && GOTOOLCHAIN=go1.26.0 CGO_ENABLED=0 go test ./internal/pages/developer/... ./internal/pages/about/... ./internal/pages/feedback/... ./internal/pages/help/... ./internal/pages/usagereporting/... ./internal/pages/download/...",
      "rbuild cargo test -p msime-client-services linux_",
      "rbuild cargo clippy -p msime-client-services -p msime-settings-host --all-targets -- -D warnings",
      "rbuild scripts/verify-local.sh --quick"
    ],
    "done": [
      "An update check longer than 30 s does not block the UI",
      "Linux setup output streams line by line",
      "The data directory move stops the IME first",
      "Tauri Linux setup behaviour is unchanged",
      "macOS install pages open legacy settings"
    ]
  },
  {
    "id": "WP13",
    "title": "Mobile-only settings pages: phrases, contacts, backup, devices, app icon",
    "owns": [
      "apps/settings-nsgo/internal/pages/{phrases,contacts,backup,devices,appicon}/"
    ],
    "depends": ["WP0-R", "WP0-G"],
    "prompt_brief": "Port iOS CommonPhrasesSettingsView and AppIconSettingsView, and Android PhrasesPage, ContactsPage, BackupPage and DevicesPage. Methods: common_phrases, account with the sessions_list, session_revoke and phrases_* operations (session_store injected), plugins for the mention import. Native calls: native.pick_contacts, native.backup_export, native.backup_import, native.set_app_icon. home and try-keyboard are out of scope; route them to native.open_legacy. Private experiment.",
    "verify": [
      "cd apps/settings-nsgo && GOTOOLCHAIN=go1.26.0 CGO_ENABLED=0 go vet ./... && GOTOOLCHAIN=go1.26.0 CGO_ENABLED=0 go test ./internal/pages/phrases/... ./internal/pages/contacts/... ./internal/pages/backup/... ./internal/pages/devices/... ./internal/pages/appicon/...",
      "cd apps/settings-nsgo && GOOS=android GOARCH=arm64 GOTOOLCHAIN=go1.26.0 CGO_ENABLED=0 go build ./..."
    ],
    "done": [
      "nsgotest.Host tests cover every native.* call these pages make",
      "Phrase CRUD round-trips through common_phrases"
    ]
  },
  {
    "id": "WP14",
    "title": "Desktop resident duties: clipboard capture/limit and macOS global voice while NSGo settings is open",
    "owns": [
      "crates/settings-host/src/desktop_monitor.rs",
      "crates/client-services/src/desktop_monitor.rs",
      "crates/host-macos/src/global_voice.rs",
      "apps/desktop/src-tauri/src/platform/desktop/desktop_preferences_monitor.rs",
      "apps/desktop/src-tauri/src/platform/macos/macos_input_source.rs"
    ],
    "depends": ["WP0-R"],
    "prompt_brief": "Move the Tauri-independent part of desktop_preferences_monitor.rs (clipboard capture on macOS and Linux, enforcing clipboard_history_limit, reacting to preference changes) into client-services desktop_monitor.rs. Move configure_global_voice and its helpers from macos_input_source.rs:407 into host-macos global_voice.rs. Make the Tauri modules thin callers without touching lib.rs. In settings-host, add desktop.monitor_start and desktop.monitor_stop: a background thread runs the same monitor and emits clipboard_history.changed through dispatch::emit_event; on macOS it calls global_voice when voice_input.enabled or voice_input.hotkey_global changes. Go starts it at Open on desktop. Private experiment.",
    "verify": [
      "rbuild cargo test -p msime-client-services desktop_monitor",
      "rbuild cargo test -p msime-host-macos",
      "rbuild cargo clippy -p msime-client-services -p msime-host-macos -p msime-settings-host --all-targets -- -D warnings",
      "rbuild scripts/verify-local.sh --quick"
    ],
    "done": [
      "With only NSGo settings open on macOS, copying text adds a history entry and the limit is enforced",
      "Toggling global voice in NSGo configures the LaunchAgent like Tauri does",
      "Tauri behaviour is unchanged"
    ]
  },
  {
    "id": "P-mac",
    "title": "macOS integration: launcher switch, packaging, host paths",
    "owns": [
      "platforms/macos/src/core/DesktopSettingsLauncher.h",
      "platforms/macos/tests/settings/DesktopSettingsLauncherTest.mm",
      "apps/settings-nsgo/internal/platform/shell_macos.go",
      "apps/settings-nsgo/packaging/macos/",
      "crates/settings-host/src/macos_shell.rs"
    ],
    "depends": ["WP0-R", "WP0-G"],
    "prompt_brief": "In MSIMEOpenDesktopRouteWithContext, when the route starts with 'settings' and the IME defaults key MSIMESettingsHost == nsgo (domain from EditionIdentity.h), launch the NSGo app: found by bundle id during the prototype, later at Contents/Helpers/<Name>.app. Keep --route=, MSIME_CLIENT_HOST_OPTIONS, createsNewApplicationInstance and activates unchanged; fall back to Tauri, then AppKit. packaging/macos/bundle.sh copies libmsime_settings_host.dylib and msime-mcp into the NSGo app and re-signs the whole bundle (nsgo already ad-hoc signed it at build.go:615); release builds need the same Team ID because the hardened entitlements lack disable-library-validation. In settings-host macos_shell.rs, implement settings.host_paths for macOS (port the default runtime-options and account directory logic from Tauri platform/macos/macos_launch.rs and macos_account.rs without editing them), open a directory, and open input source settings. Extend shell_macos.go. Private experiment.",
    "verify": [
      "rbuild cmake --build <macos build dir> --target DesktopSettingsLauncherTest && rbuild ctest -R desktop-settings-launcher",
      "cd apps/settings-nsgo && GOTOOLCHAIN=go1.26.0 go tool nsgo build -target macos_arm64 && packaging/macos/bundle.sh out/<app> <pulled dylib> && codesign --verify --deep out/<app>",
      "log stream --predicate 'eventMessage CONTAINS \"desktop_route_\"'"
    ],
    "done": [
      "Three test cases: settings route with the switch on goes to NSGo; a panel route goes to Tauri; missing NSGo falls back to Tauri",
      "The bundle verifies after re-sign, and the dylib loads",
      "A second launch focuses the first window and navigates it"
    ]
  },
  {
    "id": "P-win",
    "title": "Windows integration: packaging, state directory, launch via MSIME_CLIENT_SETTINGS_COMMAND",
    "owns": [
      "apps/settings-nsgo/internal/platform/shell_windows.go",
      "apps/settings-nsgo/packaging/windows/",
      "crates/settings-host/src/windows_shell.rs"
    ],
    "depends": ["WP0-R", "WP0-G"],
    "prompt_brief": "Build with `go tool nsgo build -target windows_x64` (never a bare go build: nsgo injects the -X metadata). packaging/windows places msime_settings_host.dll and msime-mcp.exe beside the exe. settings-host windows_shell.rs implements settings.host_paths through msime_host_windows state directory resolution. The route arrives via MSIME_CLIENT_ROUTE (ShellSurfaces.h:156-205). The prototype switch is `setx MSIME_CLIENT_SETTINGS_COMMAND <abs exe>`, with no C++ change. The second instance calls AllowSetForegroundWindow on the first instance's pid. Private experiment; runtime checks are on real Windows only, never Wine.",
    "verify": [
      "cd apps/settings-nsgo && GOTOOLCHAIN=go1.26.0 go tool nsgo build -target windows_x64 && file out/*.exe",
      "rbuild --pull target/x86_64-pc-windows-gnu/debug/msime_settings_host.dll -- cargo build -p msime-settings-host --target x86_64-pc-windows-gnu",
      "rbuild cargo clippy -p msime-settings-host --target x86_64-pc-windows-gnu -- -D warnings"
    ],
    "done": [
      "The exe is a PE32+ GUI binary",
      "On real Windows, tray->settings and tray->theme open NSGo while emoji still opens MSIME.exe"
    ]
  },
  {
    "id": "P-lin",
    "title": "Linux integration: launcher template, GTK preflight, runtime-options sync move and post-hooks",
    "owns": [
      "platforms/linux/data/msime-linux-settings.in",
      "platforms/linux/CMakeLists.txt",
      "platforms/linux/cmake/packaging.cmake",
      "platforms/linux/package-container.sh",
      "platforms/linux/tests/core/settings_launcher_contract.py",
      "apps/settings-nsgo/internal/platform/{shell_desktoplinux.go,preflight_desktoplinux.go}",
      "apps/settings-nsgo/packaging/linux/",
      "crates/settings-host/src/{linux_shell,linux_runtime}.rs",
      "crates/client-services/src/linux_runtime_options.rs",
      "apps/desktop/src-tauri/src/lib.rs"
    ],
    "depends": ["WP0-R", "WP0-G"],
    "prompt_brief": "Template: parse --route=* and --sync-omarchy-theme out of \"$@\" (hosts pass --route= as a remaining argument), then exec msime-linux-settings-nsgo with MSIME_HOST_LIBRARY exported when the effective route is settings or settings:* or there is no route at all, the marker ${XDG_CONFIG_HOME:-$HOME/.config}/msime-client/settings-nsgo exists, and the binary is executable; otherwise keep the current Tauri exec. Preflight: purego-probe GTK>=4.14 plus GLib, GObject, GIO, Pango, PangoCairo and Cairo using the soname candidates of $N/internal/platform/linux/gtk.go:44-70; on failure syscall.Exec msime-linux-desktop with the same argv. Move sync_runtime_options (lib.rs:1928) with read/write and skin catalog publishing into client-services linux_runtime_options.rs, and have Tauri call it at lib.rs:1528 and 1669. In settings-host linux_runtime.rs, add post-hooks: save_preferences gets sync plus TooLarge rollback; restore_default_preferences, import_settings, recover_preferences, repair_preferences and account preferences_apply get sync; skin_import, skin_delete and community_skin_install republish the catalog. linux_shell.rs implements settings.host_paths and open directory/URL. Add GTK 4.14 as Recommends. Private experiment.",
    "verify": [
      "python3 platforms/linux/tests/core/settings_launcher_contract.py",
      "rbuild cargo test -p msime-client-services linux_runtime_options",
      "rbuild cargo clippy -p msime-client-services -p msime-settings-host --all-targets -- -D warnings",
      "rbuild scripts/verify-local.sh --quick",
      "cd apps/settings-nsgo && GOTOOLCHAIN=go1.26.0 go tool nsgo build -target linux_x64"
    ],
    "done": [
      "Contract test: '--panel about' and a bare launch go to NSGo; '--route=emoji' as a bare argument, '--sync-omarchy-theme' and switch-off go to Tauri",
      "Saving in NSGo updates runtime-options.json, and an oversized document rolls back",
      "On debian bookworm (GTK<4.14) the binary execs back to Tauri",
      "The IBus menu's settings item opens NSGo"
    ]
  },
  {
    "id": "P-ios",
    "title": "iOS integration: embed xcframework in MSIMEApp, NSGoHost singleton, native.* handlers",
    "owns": [
      "platforms/ios/project.yml (MSIMEApp target only)",
      "platforms/ios/App/Sources/MetasequoiaImeApp.swift",
      "platforms/ios/App/Sources/app/SettingsRouter.swift",
      "platforms/ios/App/Sources/app/NSGoSettingsView.swift",
      "platforms/ios/App/Sources/app/NSGoHost.swift",
      "platforms/ios/App/Sources/settings/DeveloperOptionsView.swift",
      "apps/settings-nsgo/internal/platform/shell_ios.go",
      "apps/settings-nsgo/packaging/ios/"
    ],
    "depends": ["WP0-R", "WP0-G"],
    "prompt_brief": "Build locally with `go tool nsgo build -embed -target ios` into apps/settings-nsgo/out/ (Studio has no Go; rbuild syncs out/). Link the static xcframework into MSIMEApp only; libmsime_host_api.a stays before $(inherited) and -lsqlite3 (project.yml:221). NSGoHost is a singleton that calls NSGoStart() on the main thread only when the switch is on, and owns one NSGoView for the app lifetime. NSGoSettingsView is a UIViewRepresentable wrapping that view; it replaces the settings tab root in MainTabView. Host params: route, preferences_directory, resources, session_store (after BackendRustAccount.registerShared), platform, edition. SettingsRouter.handle sends the 'route' event. Implement native.session_store, open_ime_settings, ime_status, authenticate, set_app_icon, open_legacy and close in Swift. The switch lives in DeveloperOptionsView or launch argument -msimeNSGoSettings YES. Private experiment.",
    "verify": [
      "cd apps/settings-nsgo && GOTOOLCHAIN=go1.26.0 go tool nsgo build -embed -target ios",
      "rbuild sh -c 'cd platforms/ios && xcodegen && ./build-app.sh <resources> simulator'",
      "rbuild xcodebuild test -project platforms/ios/MSIME.xcodeproj -scheme MSIMEClientTests -destination 'platform=iOS Simulator,name=<device>'",
      "nm -g <go c-archive> | grep ' T _msime_client_' && exit 1 || true"
    ],
    "done": [
      "Preferences written by NSGo are visible in native pages and the keyboard",
      "Only one Rust copy is linked (no msime_client_* definitions in the Go archive)",
      "Switching tabs does not restart the Go app",
      "With the switch off, NSGoStart is never called"
    ]
  },
  {
    "id": "P-and",
    "title": "Android integration: NsgoSettingsActivity, msime.call JNI bridge, AAR unpacking, packaging",
    "owns": [
      "platforms/android/gradle-app/app/build.gradle.kts",
      "platforms/android/AndroidManifest.xml",
      "platforms/android/assets/nsgo/",
      "platforms/android/java/app/msime/android/home/HomeActivity.java",
      "platforms/android/java/app/msime/android/home/NsgoSettingsActivity.java",
      "platforms/android/java/app/msime/android/home/NsgoHostHandlers.java",
      "platforms/android/java/app/msime/android/home/DeveloperPage.java",
      "platforms/android/java/app/msime/android/core/NativeClient.java",
      "platforms/android/native/client_jni.cpp",
      "platforms/android/check-host.sh",
      "platforms/android/verify-native.sh",
      "apps/settings-nsgo/internal/platform/shell_android.go",
      "apps/settings-nsgo/packaging/android/"
    ],
    "depends": ["WP0-R", "WP0-G"],
    "prompt_brief": "Build locally with `go tool nsgo build -embed -target android_arm64` into out/. packaging/android/unpack.sh extracts libnsgo.so into target/android/jniLibs/arm64-v8a, classes.jar once, and the AAR assets into platforms/android/assets/nsgo/. Merge dev.oneo.nsgo.FileProvider (authorities ${applicationId}.nsgo.files) into AndroidManifest.xml. Set useLegacyPackaging=true. Add libnsgo.so to verify-native.sh's 16 KB alignment check. NsgoSettingsActivity runs in the main process (exported=false, configChanges) and forwards onActivityResult, onRequestPermissionsResult, onBackPressed and onDestroy->view.stop() to NsgoView. NsgoHostHandlers registers msime.call: on the UI thread it submits to an 8-thread pool and always replies in try/finally with NativeClient.callRaw(method, params bytes) as a String, plus native.session_store (AccountStore in the main process), open_ime_settings, show_ime_picker, ime_status, authenticate, open_legacy, close, backup_export, backup_import and pick_contacts. Add one JNI entry callRaw forwarding to msime_client_call, and update check-host.sh's expectations. HomeActivity routes settings PageIds to NsgoSettingsActivity when the DeveloperPage switch (app-private SharedPreferences) is on. Private experiment.",
    "verify": [
      "platforms/android/check-host.sh",
      "rbuild sh -c 'MSIME_ANDROID_ABIS=arm64-v8a platforms/android/build-apk.sh <resources>' with --pull of the APK, then unzip -l <apk> | grep lib/arm64-v8a/libnsgo.so",
      "adb -s <msime-api35> install -r <apk>; change a preference in NSGo; adb logcat shows the :ime process applying it within 1 s",
      "platforms/android/tests/device/smoke.sh"
    ],
    "done": [
      "The account page reads the KeyStore-backed session (proves the main-process path)",
      "PickFiles and SaveFile return results (activity forwarding)",
      "No duplicate classes; libnsgo.so passes the alignment check",
      "A Java exception in callRaw still produces a reply and Go does not hang"
    ]
  }
]
```