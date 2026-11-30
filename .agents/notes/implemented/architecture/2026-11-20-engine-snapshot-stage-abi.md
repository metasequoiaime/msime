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
- 目前 Go snapshot processor 尚未调用 `SnapshotStage`，下一切片需要把 host 快照记录转换为 Engine 记录协议并接入该方法。
- settings-nsgo 已新增 `snapshotContentID`，复用 Go `ResourceSet.Generation` 和按平台缺失按需资源组规则，待 staging 接线时直接提供与 Rust 相同的 `content_id`。
- Go 已增加 host snapshot 到 Engine record 的纯转换层和 `core/engine.Engine.SnapshotStage` 包装，转换会跳过 header/footer，只向 Engine 交付三类状态记录。实际 staging 调用等待激活 ABI 一起接入。
- Go 的资源选择支持按运行中会话的目录匹配当前、上一或带代次清单的历史安装。每份清单须与内置版本的基线一致，代次同名但目录不匹配时不选用。这样后台发布新资源不会改写旧会话暂存时应使用的清单。
