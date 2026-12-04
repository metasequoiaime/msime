# Agent Note: 本地词库快照导出由 Go 编排

Status: implemented

## Problem

`export_snapshot` 仍由 Rust Host API 负责分页扫词、拼接 NDJSON、转写学习状态、校验 SHA-256 和替换目标文件。Go 已经拥有同一快照格式的校验器与 ABI 1.20 全库读取页，继续保留 Rust 编排会让词库备份路径无法完成迁移。

## Decision

ABI 1.24 追加 `msime_engine_dictionary_state_stream`。Engine 只读取学习状态并通过 JSON 行回调交付，Go 复用 `DictionaryExportRead` 分页读取词条，在 `core/dictionary/snapshot/export.go` 负责快照记录排序、用户词条与学习记录的组合、SHA-256、自校验和私有原子替换。`dictionary` 入口校验 HostOptions、路径和 `include_learning`，响应保持原有元数据字段。

## Alternatives considered

- 继续调用 Rust 完整快照导出可以避免状态反向回调，但会保留业务编排和文件副作用在 Rust。
- Go 直接读取 SQLite 会复制 Engine 的日志格式、排序和访问租约，因此不采用。
- 只迁移用户词条、把学习记录留在 Rust 会让本地备份丢失学习状态，不能保持 `include_learning` 语义。

## Consequences

快照文件格式、记录排序、摘要和目标文件替换由 Go 持有，Engine 只提供词条读取页和状态流。ABI 次版本从 1.23 增至 1.24，旧库明确拒绝新状态流函数。`merge_pending_learning`、`updates` 和同步网络动作仍待迁移。

## Verification

- Go 快照、服务、Engine、daemon、bridge 和 NSGo 测试通过。
- `cargo check -p msime-engine-capi` 与 48 项 C API Rust 单测通过。
- cbindgen 头文件重新生成并与提交头文件一致。
- 真实动态库对照、冻结 ABI 1.23 拒绝、静态 archive、Android/Windows 设备验收和完整 quick 门禁未运行。
