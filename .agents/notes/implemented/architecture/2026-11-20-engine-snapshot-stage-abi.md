# Agent Note: Engine 词库快照暂存 ABI

Status: implemented

## Problem

快照准备仍由 host-api Rust 直接持有，Go 无法把状态记录流交给 Engine。直接在 Go 建 SQLite 会产生第二套词库实现和锁语义，无法满足 Engine 作为唯一数据所有者的目标。

## Decision

追加 ABI 1.5 的 `msime_engine_snapshot_stage`。调用方传入运行时根目录、目标 generation 目录、内容代次、记录上限、方案位集合和逐行 JSON 回调。Engine 在回调 EOF 后调用现有 `stage_dictionary_state_for`，负责目录独占创建、SQLite 事务、记录边界、方案资源复制和失败清理，成功返回四个暂存根目录的 JSON。

记录协议只包含 `entry`、`position` 和 `selection` 三种 Engine 状态记录。回调返回正字节数表示一行 JSON，0 表示确认 EOF，负数表示传输失败。目录激活、备份、学习合并和回滚仍留在后续 ABI。

## Alternatives considered

- **让 Go 直接打开 SQLite 并创建 generation** — 会复制 Engine 的 schema、事务和文件锁，违反架构边界，因此没有采用。
- **把完整快照文件路径交给 Engine 自己解析** — 会把 host-api 的 header/footer、账号快照格式和 Engine 记录格式耦合在一起，移动宿主也无法复用，因此没有采用回调记录协议。
- **在同一 ABI 中完成激活交换** — 激活还包含学习合并、粤语行保留、Windows 打开句柄和多根目录回滚，暂存先独立落地便于验证。

## Consequences

- Engine C ABI 升到 1.5，Go binding 支持动态和静态装载，cbindgen 头文件和 C 示例通过 macOS 构建机检查。
- 桌面设置进程直接调用 Engine 暂存。Go 选取当前版本的内置资源清单，或会话路径对应的当前、上一或历史更新清单。按实际发货子集验证文件，以完整清单计算 `content_id`。临时目录由 Go 创建和清理，回执先写到暂存用户根。
- Go 核对进入 Engine 的流和队列完整文件摘要。页眉、页尾和校验用的 `entry` 不交给 Engine。未知词库的合法外来记录占快照记录数，跳过这类记录后仍须核对条数，再向 Engine 报 EOF。
- 新桌面路径不分配旧 Host API 准备句柄。激活时把暂存根交给 `msime_client_snapshot_publish_staged`，由同一维护租约复核源版本并携带学习数据。Go 回调执行目录换入。下一步把这段激活所需的 Engine 原语移出 Host API，见[目录换入](../../proposed/architecture/2026-11-30-go-snapshot-activation.md)。
