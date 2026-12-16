# Agent Note: 切栈守卫放在 C ABI 总入口，不只守建会话

Status: implemented

## Problem

#11893：Windows 上水杉是当前输入法、中文状态，Unreal 编辑器 5.6/5.8 启动时以 `EXCEPTION_STACK_OVERFLOW` 退出。[建会话在宿主的小栈线程上切到自己的栈](2026-11-27-session-creation-grows-stack.md)（#11933，`9d0938064f`）给 `create_session` 加了 `stacker::maybe_grow` 之后，报告者用含它的 nightly（run `45923093007`，安装目录显示为 0.6.1.2）复验仍然崩，栈从 43 帧变成 46 帧，`msime_host_api_tip` 从 7 帧变成 10 帧。

用同一个 run 的符号包 `msime-symbols-windows-full-0.6.1` 还原（dmp 里两个模块的 RSDS GUID 与 PDB 一致：`msime_host_api_tip` `{B36B554D-2E1F-4267-9A48-BA98EFF36505}`，`MetasequoiaImeTsf` `{47F40555-BB85-4E7E-AA2F-5FA04020AEA8}`），栈帧大小取自 PDB 的 `S_FRAMEPROC`：

| 帧 | 函数 | 栈帧 |
| --- | --- | --- |
| 1 | `__chkstk+0x37` | — |
| 2 | `msime_engine::ime::ImeSession::new+0x16` | 22,480 B |
| 3 | `msime_engine::session::input::InputSession::new+0x81b` | 39,520 B |
| 4 | `msime_engine::session::Session::new+0xd7` | 11,408 B |
| 5 | `msime_engine::host::session::Session::new+0x10b` | 9,712 B |
| 6 | `msime_host_api::HostSession::apply_pending+0x10a4` | 14,608 B |
| 7 | `msime_host_api::HostSession::update+0xe54` | 4,464 B |
| 8 | `LocalKey<RefCell<HashMap<u64, HostSession>>>::with`（`with_session`）`+0x324` | 11,288 B |
| 9 | `response<msime_client_update_preferences::{closure}>+0x4ea` | 7,816 B |
| 10 | `msime_client_update_preferences+0x3f` | 104 B |
| 11 | `msime::tsf::EngineSessionAdapter::update_preferences+0x68` | 32 B |
| 12 | `msime::tsf::create_host_session+0x85` | 144 B |
| 13–16 | `InitializeHostSession`、`SetupLanguageProfile`、`_AddTextProcessorEngine`、`ActivateEx` | 约 0.8 KiB |

所以这次溢出的根本不是建会话：`create_host_session`（`platforms/windows/tsf/HostSessionStart.h`）先 `create`，紧接着 `update_preferences` 套用户当前的偏好快照。`create` 那一步确实切了栈、成功返回了（栈上还留着它的返回地址 `EngineSessionAdapter::create+0x49c`），但快照和 runtime-options.json 里的偏好不同，空闲的会话在 `apply_pending` 里就地重建 Engine，`host::session::Session::new` 往下那条一百多 KiB 的链在宿主栈上重新展开，而这条路径没有守卫。多出来的帧是 `update` 这条链本身，不是 `maybe_grow` 的帧。

现场的栈也比上一轮以为的小、但不是 86 KiB：minidump 的线程栈描述只是 RSP 到 StackBase，代表已用部分，不是整条栈。这次两个 dmp 的写保护页地址都在 StackBase 下 `0x1d000` 处（上一轮的两个 dmp 也一样），即一条 128 KiB 的保留区、栈底 12 KiB 是保护区；入口线程由 `UnrealEditor-ApplicationCore` 直接从 `BaseThreadInitThunk` 起，和 UE 闪屏线程 `CreateThread(…, 128 * 1024, …)` 对得上。TIP 进来时 MSCTF、user32、UE 窗口过程用掉约 7.5 KiB，溢出时已用 107,952 B，`ImeSession::new` 还要 22 KiB。

## Decision

守卫挪到 C ABI 的总入口：`crates/host-api/src/lib.rs` 的 `response` 只剩 `on_host_stack(|| respond(operation))`，`on_host_stack` 是 `stacker::maybe_grow(HOST_STACK_RED_ZONE = 256 KiB, HOST_STACK_SIZE = 1 MiB, …)`，原来的本体改名 `respond` 并带 `#[inline(never)]`。几乎所有会碰会话的 C ABI（建会话、更新偏好、按键派发 `dispatch_call`、焦点、资源包刷新）都经过 `response`，所以宿主线程剩余栈不足 256 KiB 时，这一整次调用都在同一条线程上的一块 1 MiB 栈上跑，不再关心是哪一层的大栈帧。

`#[inline(never)]` 是这个守卫生效的前提：各个 C ABI 的闭包是内联进 `response` 的，这一层在 #11893 里就有 7.8 KiB；如果本体内联回 `maybe_grow` 所在的函数，`__chkstk` 会在比较剩余栈之前就把它整块摊在宿主栈上。

`ffi::session::create_session` 仍然经 `on_host_stack` 守一次，给不经 C ABI、在本进程里直接建会话的 `candidate_preview`；从 `response` 进来时那一次已经在大栈上，只多一次比较。两个常量从 `ffi/session.rs` 挪到 `lib.rs`，和 `response` 放在一起。

`with_host_session` 等少数不经 `response`、返回裸值的 C ABI 只读写会话里的几个开关，不重建 Engine，不加守卫。

**Android 不切栈（#12064）。** 合入后 `main` 上的 Android 设备作业几乎都红：应用首次启动时崩在 `NativeClient.resourcePackInstallRaw` 里的 `java.lang.StackOverflowError`（线程栈 1038 KB、调用很浅），或者会话存储验收回复 `account_storage`。原因是 `stacker` 0.1.25 只给 linux、windows、macos 和几种 BSD 实现了栈底探测，`target_os = "android"` 落到 fallback，剩余栈恒为 `None`，`maybe_grow` 量不出就每次都切栈；本改动之前只有建会话切栈，之后 Android 上每一次 C ABI 调用都跑在一块新 mmap 的栈上。Rust 在那块栈上经 JNI 回到 ART（会话存储回调、listener）时，ART 按线程原本的栈界判成栈溢出；会话存储回调按约定清掉 Java 异常、按失败返回，所以表现为 `account_storage`。是否报出来大概取决于新栈落在线程栈的哪一侧，所以时红时绿。`on_host_stack` 在 Android 上直接调用 `operation`：调用方都是 ART 线程，主线程 8 MiB、其它 Java 线程约 1 MiB，#11893 那种小栈宿主线程在 Android 上没有；在 Android 上切栈本身就不安全，因为 Rust 会在切过去的栈上回调 Java。鸿蒙（`*-linux-ohos`）的 `target_os` 是 linux，有探测，不受影响。iOS 同样没有探测、每次都切栈，但 Swift 侧没有 ART 那样的栈界检查，iOS CI 也是绿的，这里不改。

## Alternatives considered

- **只在 `apply_pending` 重建 Engine 的地方再加一个 `maybe_grow`。** 最强理由是改动最小、只在真正的大帧前切栈。不选：这正是上一轮的错法，守住一处、漏掉另一处。重建之外，`update` 这条链在 `Session::new` 之上自己就有约 38 KiB（`response` 7.8 KiB、`with_session` 11.3 KiB、`update` 4.5 KiB、`apply_pending` 14.6 KiB），这些帧在 `apply_pending` 内部的守卫之前就已经压在宿主栈上；以后再有哪条路径在宿主栈上构造大对象，还得再补一次。
- **把 `maybe_grow` 放进 `msime_engine::host::Session::new`。** 能覆盖所有重建 Engine 的调用方。不选：engine 还要编给 Web（wasm）等目标，给它加 `stacker` 是新的依赖边；而且同样守不住 `Session::new` 之上那几十 KiB 的宿主侧帧。
- **TIP 侧不在 `ActivateEx` 里同步建会话和套偏好，推迟到第一次按键。** 同一条线程同一块栈，只是把崩溃挪到更难复现的时机，而且第一次按键前候选窗和 TIP 的方案对不上（#10867）。
- **把建会话和重建挪到独立的大栈线程。** 会话是 `!Send`、会话表是线程本地的，[上一篇](2026-11-27-session-creation-grows-stack.md) 已经否过。
- **继续削帧。** 宿主给的栈没有下限，上一篇和 [建会话别再把 16 KiB 的 `InputSession` 摊在输入线程栈上](2026-11-25-session-construction-heap-stack.md) 已经证明这条路没有终点。

## Consequences

- 栈够用的宿主线程每次 C ABI 调用多一次「当前 SP 减线程本地缓存的栈底」的比较，没有分配。这只在 `stacker` 量得出栈底的平台上成立：量不出的平台（iOS）每次调用都切一次栈；Android 因此整个跳过守卫（见上）。
- 剩余栈不足 256 KiB 的线程上，每次 C ABI 调用都切一次栈：Windows 上是 `ConvertThreadToFiber` + `CreateFiber(1 MiB)` + 切回后 `DeleteFiber`，Unix 上是一次 mmap / munmap。目前只知道 Unreal 闪屏线程这一类宿主线程会走到，它只在激活时调几次；如果以后有宿主在这种线程上持续打字，开销值得再量。
- 宿主在我们的 C ABI 里回调宿主自己的代码时，那段代码也跑在这块 1 MiB 的栈上，比宿主原来的栈还大。
- 重建 Engine、建会话以外的大栈路径今后也被覆盖，不需要再逐个找。

## Testing

- `crates/host-api/tests/host_options_small_stack.rs` 改名 `session_creation_and_rebuild_fit_a_96_kib_thread_stack`：在 96 KiB 的线程上建会话后，照 `create_host_session` 的顺序紧接着用一份不同的偏好（`learning = false`）调 `msime_client_update_preferences`，空闲会话就地重建 Engine，要求回复 `ok`。
- 回归确认：把 `response` 改回不切栈（只保留 `create_session` 里的守卫，即 `9d0938064f` 的状态），这条测试的子进程在更新偏好时溢出；恢复本改动后通过。
- Windows 上真正走 fiber 的那条路径由 `ci-platforms.yml` 的 Windows 作业跑同一条测试覆盖；Unreal 编辑器里的真机验收仍要报告者在含本改动的 nightly 上复验。
- Android 的例外没有宿主测试能覆盖（`target_os = "android"` 只在 Android 构建里生效），由 Android 设备作业的 `smoke.sh --risk` 和 `--crash-only` 覆盖：首次启动就绪和会话存储 JNI 验收。
