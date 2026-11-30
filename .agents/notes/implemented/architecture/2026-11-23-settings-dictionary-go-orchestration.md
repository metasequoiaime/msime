# Agent Note: 设置页词库由 Go 完整编排（分批、租约与 dictionary.settings）

Status: implemented

## Problem

`settings_dictionary` 的边界层已由 Go 校验请求大小和顶层字段，但请求本身仍整份转给 Rust：导入要由 Rust 切成宿主装得下的批次、累加每批报告并把行号对齐整份文件，写动作要先让输入宿主放开词库（Linux 和 macOS 是租约，Windows 是 Server 加租约），macOS 还要在租约挂上时立刻唤醒输入法。`dictionary.settings` 同样由 macOS 的 Go 包装把整份请求转给 Rust，再靠轮询租约来补唤醒；页面的错误码映射也只存在于 Rust。

这留下三处 Rust 直达：桌面设置页的导入分批、写动作的宿主放开、以及 macOS 的唤醒时机。只要这些还在 Rust，Go 侧的 Engine 适配器就无法单独决定一次导入写了什么、何时放开宿主、以及页面拿到的错误码。

## Decision

Go 在 `core/svc` 完整实现 `settings_dictionary` 与 `dictionary.settings`，Rust 只保留 Engine 原语与 C 入口：

- `settings_dictionary_batch.go` 移植 `send_dictionary_action`：非导入动作原样发出；超过一个宿主请求的导入按行切成转义后不超过 60 KiB、且不超过 `import::MAX_ENTRIES` 行的批次，请求 ID 按批次编号延长并在 120 字符上限处拒绝。每批报告累加 `applied`/`failed`、`truncated`/`swapped` 和按行号偏移的前 5 条失败；一批全部被 Engine 拒绝时按行重放解析、点名这些行并计入失败，整份导入没有任何落库且所有批次都被拒时整单失败。整份文件的列序和 Gboard 识别在第一次解析后固定下来，后续批次不会因缺文件头或被拒批次而单独翻转。Rime 的 YAML 头在批次里换成空行而不是丢掉，行号因此始终对得上。
- `settings_dictionary_quiesce.go` 移植 `QuiescedHosts`：只有 `edit`、`import`、`reset` 需要独占；宿主的词库忙才挂上放开并重试 2500 ms、每 50 ms 一次，其他原因原样返回；租约在动作的每个后续请求之前续期，单个请求跑得比租约长时在请求执行期间也续期；动作结束撤销。Linux/macOS 用 `quiesce.Lease`，Windows 用 Server 的辅助管道加同一份租约（`settings_dictionary_release_windows.go`，与 `WindowsRelease` 一致：租约写不下时照旧只问 Server，撤放时先撤租约再让 Server 恢复）。
- `settings_dictionary.go` 的顶层边界保持不变（请求上限 2×3 MiB+1 MiB、缺 `options`/`action` 为 storage），把动作交给上述分批与租约路径；失败 envelope 的 `error` 经 `settingsDictionaryErrorCode` 映射成页面的错误码。五笔查码保留既有严格规则：合法请求在 Go 的适配器缺失时回 `engine_unavailable`、调用失败回 `engine_error`，不静默交给 Rust 的第二个实现（[既有决策](2026-11-21-settings-dictionary-wubi-fallback-removal.md)）。
- `dictionary_settings.go` 实现 `dictionary.settings`：HostOptions 文档按 Tauri 设置壳的方式读（绝对路径、常规文件、拒绝符号链接、2 MiB、JSON 对象，Linux 桌面发布的 `candidate_skin_catalog` 丢掉），参数按 `SettingsParams` 的 serde 形状逐字拒绝，动作走同一份 `settingsDictionaryAnswer`。macOS 的唤醒改为租约第一次挂上后由 `dictionarySettingsAnnounce` 直接发通知，`macos_hooks` 因此不再服务 `dictionary.settings`，只保留 `dictionary.sync` 的转发与轮询唤醒。
- `dictionary.go` 抽出 `dictionaryAction`/`dictionaryAnswer`，让 `dictionary` 路由与设置页分批共用同一份分发；`dictionary.settings` 的路由从 darwin 扩到 darwin/linux/windows，`settings_dictionary` 的既有路由不变。

Windows 原生设置（`platforms/windows/settings/main.cpp`）仍直接调用 C 入口 `msime_client_settings_dictionary`，走 Rust 的实现；这条保留边界与移动端（Android、iOS、HarmonyOS）的 Rust 路由都不在本次切片内。

## 既有笔记审计

- [设置词库入口迁到 Go 边界层](2026-11-20-settings-dictionary-go-boundary.md)：被本篇接替，边界校验仍在，但"具体操作交给 Rust"不再成立；原文保留当时的切片范围。
- [设置词库五笔查码移除 Rust 回退](2026-11-21-settings-dictionary-wubi-fallback-removal.md)：继续有效，本篇在共享分发之前保留这条严格规则，并补上 `dictionary.settings` 的同一路径。
- [词库写入与导入重置由 Go 编排](2026-11-22-dictionary-write-go-orchestration.md)：互补，那一篇是 `dictionary` 的写原语与维护窗口，本篇是设置页的整文件分批、宿主放开和页面错误码。
- [词库读取由 Go 编排](2026-11-22-dictionary-read-go-orchestration.md)：互补，读取语义与租约仍在那一篇。

## Alternatives considered

- 继续让 Rust 分批和放开宿主，只在 Go 做顶层校验：省掉这一轮移植，但设置页的导入会继续由两个实现各写一半，错误码也只能从 Rust 的字符串再翻译一次，因此不采用。
- 在 Go 里每批都重新解析整份文件来决定列序：可以少记状态，但每批都重复整份解析，且被拒批次会按自己的内容翻转列序，和单请求行为分叉。
- 让 Rust 的 `settings_dictionary::request` 留在 macOS 的 `dictionary.settings` 路径、Go 只轮询租约：可以不改唤醒实现，但租约挂上到唤醒最多要等一个轮询间隔，且设置页的写动作仍有一部分在 Rust。
- 把五笔查码也交给共享分发、Engine 缺失时回退 Rust：会让已确定的严格边界重新变成静默双实现，因此维持原决策。

## Testing

- Go：`go test ./core/...` 全部通过；`go test -race ./core/svc/` 通过；`go vet ./core/...` 与 `git diff --check` 通过。
- 分批对照 `crates/host-api/src/settings_dictionary/tests.rs`：新增的 Go 测试覆盖 Rime 声调跨批、Gboard 识别固定在整份文件、5000 行与 2 MiB 文件的文件行号、重放幂等、报告溢出、Rime 长头跨批、列序翻转、被拒批次的逐行点名与整单失败、hans 分批、单请求原样、超长单行、60 KiB 与 5 条失败上限、请求 ID 边界、错误码映射。
- 租约：真实 `quiesce.Acquire` 下词库忙一次后成功、租约在动作期间存活并在结束后撤销、没有 `user_data` 或相对路径时不挂租约、非忙原因不重试、每个请求之前续期、请求执行期间续期、租约目录写不下时报词库忙。
- `dictionary.settings`：HostOptions 的路径、缺失、目录、符号链接、超过 2 MiB、非对象各自的结果；`SettingsParams` 的 null、未知字段、缺字段与类型错误的逐字 detail；`candidate_skin_catalog` 被丢掉后 list 才成功；写动作在词库忙时挂租约重试并撤销，读动作不挂租约、把词库忙报成 `dictionary_busy`。
- 路由：`core/router` 的生成表与 macOS 回退测试按新归属更新，`go test -count=1 ./core/internal/difftest/` 的录制对照通过。
- `GOOS=windows/linux/darwin/android GOARCH=arm64 go build ./core/svc/` 通过；iOS 需要 `CGO_ENABLED=1`（purego 的既有约束），以此构建通过。
- 未运行：本机磁盘约 36 GiB，低于仓库规定的 50 GiB 新构建门槛，`scripts/verify-local.sh --quick` 没有执行；Rust 侧没有改动，未重新构建 Rust 或跑 C 入口对照。Windows 原生设置、移动端、真实 macOS 输入法唤醒与整套安装验收都没有在真机上验证。

## Consequences

桌面设置页的导入、写入和页面错误码现在只有 Go 一份编排，Rust 的 `settings_dictionary::request` 只服务 Windows C 入口和移动端。分批边界、租约续期和动作结束后的撤销由 Go 测试覆盖，页面看到的错误码与 Rust 的 `error_code` 表一致。macOS 的唤醒不再依赖轮询，但 `dictionary.sync` 仍在 `macos_hooks` 里转发并轮询。没有注入 Engine 的宿主会在写动作上得到 `storage`，不再被 Rust 的实现掩盖；升级时各设置宿主必须继续提供 `DictionaryRequestEngine`、`DictionaryMutationEngine` 和 `WubiCodesEngine`。数据库格式、出厂默认值和宿主协议不变。
