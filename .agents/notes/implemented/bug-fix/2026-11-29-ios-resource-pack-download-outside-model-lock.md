# Agent Note: 资源包下载等网络时不持 App Group 里的模型目录锁

Status: implemented

## Problem

#11975（修 #11973 时发现）：iOS 上资源包（日文、五笔、语言词库等）装在 `<App Group>/resource-packs`（`IOSResourcePacks.root` → `MetasequoiaInputSessionBridge.sharedStateDirectory`）。`local_models::install_files_with` 和 `install_archive_members_with` 一开始就取模型目录锁 `<root>/.models.lock`（`acquire_model_lock`），在整个下载期间持有，包括阻塞的 `reqwest` 读取；没下完的文件也在 `<root>/.partial-<id>/`。用户在下载中途离开 App，iOS 带着共享容器里的这把 `flock` 挂起 App，RunningBoard 以 `0xdead10cc` 结束它，与 #11973 是同一种故障。后台任务兜不住：大约 30 秒到期，停滞的读取最长 60 秒才看得到取消。

## Decision

下载分成两段，等网络的那一段只持下载目录里的锁，模型目录锁只罩住本机的暂存、校验和发布。

- **新的下载目录 `downloads`**：`install_files(_with)` 和 `install_archive_members(_with)` 多一个参数 `downloads`，没下完的文件放在 `<downloads>/.partial-<id>/`，续传、按锁文件长度和 SHA-256 校验、换源的规则都不变。其他平台 `downloads` 就是 `root`，磁盘布局和以前一样。
- **下载锁 `<downloads>/.downloads.lock`**：下载阶段取它（`acquire_download_lock`，取法和等待时可取消都与 `acquire_model_lock` 相同，见 [本地模型安装等锁可取消](2026-11-02-local-model-import-lock-wait-and-card-notice.md)），保证同一个下载目录同时只有一次安装在写续传文件；它一直持到发布结束，搬运时续传文件不会被另一次安装改动。每个下载目录一把，不按 id 分：原来模型目录锁就把所有资源包的下载串在一起，这里保持同样的排队。
- **取锁顺序固定为下载锁 → 模型目录锁**：`download_and_publish` / `download_and_extract` 先在下载锁下把全部文件（或归档）下完，才 `begin_publishing`：取模型目录锁、清理这个 id 被中断的暂存目录、建 `<root>/.staging-<id>-*/model`，之后报 `verify` 进度、写清单、移入文件（或从归档取出成员）、发布。其他取模型目录锁的操作（卸载、收编、语音模型安装）不取下载锁，不会死锁。
- **跨文件系统时复制**：续传文件移进暂存目录先试改名；改名失败（下载目录和模型目录不在同一个文件系统上，或系统不允许跨容器改名）就复制一份并落盘，原件留在 `.partial-<id>` 里，发布失败时不用放回。改名移过去的文件在发布失败时照旧放回 `.partial-<id>`。
- **旧版本留下的续传文件**：下载目录不是 `root` 时，`begin_publishing` 删掉 `<root>/.partial-<id>`（#11975 之前续传目录总在那里，再也不会被续上）。是不是同一个目录按打开的目录句柄（`dev`、`ino`）判断，不按路径字符串，`/var/...` 和 `/private/var/...` 不会被当成两个目录而误删正在用的续传文件。
- **host-api 契约**：`msime_client_resource_pack_install` 的请求多一个可选的 `download_root`，交给 `resource_packs::install_for_channel(state_root, downloads, ...)`，缺省是 `<state_root>/resource-packs`。iOS 上联网安装（没有 `files`）缺这个字段时返回 `invalid download root`，不让一个漏传的调用方静默回到持着 App Group 锁等网络的老路。从本机文件导入（`resource_packs::import`）不联网，仍以 `root` 作下载目录。
- **iOS 宿主**：`IOSResourcePacks.install` 联网安装时传 `downloadRoot()`，即本进程自己容器里的 `Library/Caches/resource-pack-downloads`。下载锁和续传文件都不在 App Group 里；Caches 不进备份，被系统清掉只是下次从头下载。资源包只由主应用下载（键盘扩展只读已发布的包），所以按进程取自己的容器即可。

## Alternatives considered

- **照 #11977 在 iOS 上把下载阶段的互斥换成进程内的锁，续传文件留在 App Group**——不用给 host-api 和 Swift 加字段，App Group 里也不再有被持着的锁。不用：资源包的下载入口不止 host-api 的登记表一处（`resource_packs` 里还有从词库更新代次复制的安装路径），模型目录锁原本就是跨进程的，桌面上设置应用和输入法都可能装包；换成进程内锁要按平台分两套实现，而续传文件放在 App 自己的容器里之后，iOS 上照样可以用跨进程文件锁，所有平台一套逻辑。几百 MB 的续传文件也不再占着共享容器。
- **下载阶段完全不加锁，靠 host-api 的 `Task` 登记表保证同一个包只有一个安装**——最简单。不用：登记表只在一个进程里有效，`download_partial` 的文档要求同一个 `.partial-<id>` 同时只有一个下载，两个进程同时续传同一个文件会写坏它。
- **按 `HOME` 环境变量在 Rust 里推出 iOS 的私有目录，不改 host-api 契约**——宿主不用动。不用：隐式依赖进程环境，测试覆盖不到，换了宿主进程（例如以后键盘扩展也装包）会悄悄换目录；显式字段在系统边界上写清楚了契约。
- **只用 `UIApplication.beginBackgroundTask` 包住下载**——#11977 的笔记里已经否过：后台任务约 30 秒到期，下载要几分钟，停滞的读取 60 秒才看得到取消。

## Consequences

- **收益**：iOS 上资源包下载等网络期间，App Group 里没有这次安装持有的锁，App 被挂起不再因此触发 `0xdead10cc`；挂起后连接断开，下次安装从 `Caches/resource-pack-downloads/.partial-<id>` 续传。
- **收益**：所有平台上模型目录锁只在暂存和发布期间持有，卸载、收编和语音模型安装不再被几分钟的资源包下载挡住（卸载原来会报 `local_model_install_running`）。
- **代价**：iOS 上下载目录和 App Group 不在同一个容器里，改名失败时要多复制一遍（日文词典约 66 MB，五笔码表近百 MB），这一步在模型目录锁内。
- **残留风险**：暂存、复制、`fsync` 和发布仍持着 App Group 里的模型目录锁，恰好在这几秒里被挂起仍可能被结束，与 [词库在线更新的修复](2026-11-28-ios-dictionary-update-no-app-group-lock-across-network.md) 的残留相同。
- **不涉及**：本机语音模型（`install_model`）仍在模型目录锁下下载，但 iOS 上它的根目录是 App 自己容器里的 `Application Support/voice-models`（`LocalSpeechModelLocation.root`），不在 App Group，不受这个问题影响。语法模型的 `download_dynamic_file` 下载时本来就不取锁。
- **平台差异**：只有 iOS 宿主传 `download_root`；Android、HarmonyOS、Windows、macOS、Linux 不传，续传目录和锁文件都在 `<state_root>/resource-packs` 下，多出一个 `.downloads.lock`。

## Verification

- `voice::local_models::tests::resource_pack_downloads_hold_no_lock_in_the_model_root_while_fetching`：按 iOS 的布局把模型目录和下载目录分开，假传输在每次请求时去取模型目录里每个 `*.lock` 的独占锁；两次逐文件安装（第二次时锁文件和已发布的包都已存在）和一次归档安装的每次请求都取得到。
- `voice::local_models::tests::the_model_lock_is_free_while_fetching_when_downloads_share_the_root`：下载目录就是模型目录时，每次请求时 `.models.lock` 都空着。
- 把 `begin_publishing` 挪回下载之前（即改动前的持锁范围），上面两条测试都失败。
- `downloads_outside_the_root_resume_there_and_leave_nothing_in_the_root`：连接中途断开时没下完的部分留在下载目录、模型目录连建都没建；下次安装从断点续传，发布后下载目录清空。`a_partial_left_in_the_root_by_an_older_version_is_removed_when_downloads_move`：旧版本留在模型目录里的 `.partial-<id>` 在下载目录分开后被删掉。
- `cargo test -p msime-client-providers --lib` 全部通过（352 项），`cargo test -p msime-host-api --lib pack` 通过；`cargo clippy -p msime-client-providers -p msime-host-api --all-targets -- -D warnings` 无警告，`--target aarch64-apple-ios` 下 client-providers 无警告、host-api 编译通过（host-api 在 iOS 目标上原有的两条 clippy 错误在没改动的 `dictionary_webdav.rs`、`ffi/plugins.rs` 里）。
- `IOSResourcePacks.swift` 只做了 `swiftc -typecheck`（配桩），没有在模拟器或真机上跑 iOS 测试，也没有在真机上复现和复验 `0xdead10cc`；跨容器改名失败后的复制分支没有测试覆盖；Windows 上的非 Unix 分支没有编译验证。
