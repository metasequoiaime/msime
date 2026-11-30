# Agent Note: 插件删除和脚本卸载事务迁到 Go

Status: implemented

## Problem

`plugins` 的 `remove` 操作此前整条交给 Rust。数据类插件删除只需要插件根目录锁、包目录安全删除和内置音效保留规则；脚本卸载还需要撤销授权、清除设置和持久存储。Go 已持有这些文档与事务原语，继续经过 Rust 会保留无必要的业务边界。

## Decision

Go 接管 `sound`、`music`、`command_table`、`effect`、`phrase_table`、`helpcode`、`wordbook`、`symbol_set` 和桌面 `script` 的删除。处理过程复用 `core/base/storage` 的已打开目录、目录内重命名和不跟随符号链接的树删除，使用与 Rust 相同的 `plugins/packs.lock` 和进程内写锁。删除前校验平台支持的插件种类和 `text.SafeID`，内置音效和背景音乐返回 `plugin_reserved`；官方包只删除用户目录的副本，不修改应用自带的包、内置授权和数据。显式 `MSIME_CORE_ROUTE=plugins=rust` 仍可整方法回退。

用户脚本在同一把锁内先撤销授权并推进授权代次，再删除持久存储、清空设置并推进存储代次，最后移走包目录。撤销后若清除或删包失败，授权不回滚。未知格式的授权与设置文档保持原样；损坏或缺失授权没有目标条目，不产生授权文件。类别目录不存在时直接成功，不创建锁、不修改脚本状态；类别目录存在而包不存在时仍执行完整清理，再返回成功，重复卸载会继续推进存储代次。

删除按 `StatEntry` 的不跟随链接元数据分类：散落文件与链接只删自身，真实目录先改名为 `.old-<id>-<uuid>` 再清理。不可读的真实目录仍走目录路径，不能因打开失败改走文件删除；移走后清理失败保留点前缀残留，后续导入可清扫。路径拼接保留未解析的父组件，缺失目录和链接检查不因提前消去 `..` 而绕过。

请求外层与删除动作改用共享 `serde` 解析，保持 Rust 的必需字段、结构体位置数组、重复字段拒绝和未知字段规则。缺少 `id` 返回 `invalid`，显式空 id 才返回 `plugin_invalid`；坏请求与未知动作不再进入原生 dispatcher。其他尚未迁移的合法动作保留各自边界。

## Alternatives considered

- **在删除服务里直接改写授权和设置 JSON。** 这样可以只改一个服务文件，但会重复维护文档容错、代次推进和大小限制。卸载复用已有脚本设置清理事务，仅为授权模块增加持锁删除条目的操作。
- **直接使用 `os.RemoveAll`。** 这会失去打开目录后的路径绑定和符号链接不跟随规则，不能覆盖 Rust 与 Go 并发写入时的目录替换场景。
- **删除前重新扫描并校验完整包。** 删除契约只按类型和 id 定位已安装目录，扫描会把损坏包变成不可删除的额外条件，改变现有行为。

## Consequences

插件删除不再调用 Rust dispatcher；不改变出厂设置和宿主界面。删除目录先移到点前缀目录再清理，进程中断时不会留下仍被扫描识别的半成品。授权、设置、目录与存储状态保持原有非原子失败顺序，而非承诺所有文件一起回滚。[基础数据包导入与授权](../architecture/2026-11-22-plugin-source-import-go.md)持有共用文档、锁与安装及准入事务规则；Wasm 校验与执行仍归 Engine。[社区图库迁移](../architecture/2026-11-22-community-plugin-go.md)提供共享的内置名称规则。

## Verification

- `GOTOOLCHAIN=go1.27.4 GOEXPERIMENT=none go test -timeout 2m ./core/... ./cmd/...`
- `GOTOOLCHAIN=go1.27.4 GOEXPERIMENT=none go vet ./core/plugins ./core/svc`
- `GOTOOLCHAIN=go1.27.4 GOEXPERIMENT=none go test -race ./core/plugins ./core/svc -run 'Plugins|ScriptGrant' -count=1`
- Ubuntu 复用已构建的 Rust Host API：`MSIME_PLUGIN_RUST_LIBRARY=<库路径> go test -tags bridge ./core/svc -run 'TestPlugins(RemoveMatchesRustHostAPI|RequestMatchesRustHostAPI)$' -count=1 -v`，211 个删除案例比较完整应答与授权、设置、存储、包、残留目录及锁状态；22 个原始请求帧另比较拒绝语义与副作用。仅归一化测试窗口内的微秒授权代次，其余字节、权限与目录状态严格比较。
- `pnpm run verify-notes`
- `git diff --check`
- Ubuntu 复用已有构建树运行 `bash scripts/verify-local.sh --quick` 通过，Linux 原生宿主 128 项测试通过；Android、HarmonyOS 和其他缺少工具链的阶段按日志明确跳过，不作对应设备验收。

普通行为测试独立覆盖先撤销再清理、重复卸载保留存储代次、官方用户副本不改内置状态、存储链接失败时保留包但不恢复授权、缺少类别目录不改状态和请求缺字段拒绝。不可读包目录的普通回归另确认：即使清理失败，原包已移走、点前缀残留仍在、授权不恢复且存储已清除。真实 Android 设备权限与完整安装包仍未验收，本 PR 不合并。
