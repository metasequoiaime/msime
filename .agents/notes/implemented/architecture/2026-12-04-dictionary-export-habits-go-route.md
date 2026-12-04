# Agent Note: 输入习惯导出由 Go 编排

Status: implemented

## Problem

`export_habits` 仍由 Rust Host API 负责日志扫描、备份文件格式和文件替换。这样输入习惯备份继续绕过 Go 的快照格式实现，且 `dictionary` 与 `personal_dictionary` 两个入口不能共享同一套文件错误和响应封装。

## Decision

ABI 1.23 追加 `msime_engine_dictionary_learning_habits`。Engine 只取得共享词库访问权，读取六张输入习惯表，按备份格式交付 JSON 行，并报告不适合写入备份的跳过行数。Go binding 用独立函数组要求 ABI 1.23，旧库返回 `StatusUnsupported`。

Go 在 `core/dictionary/snapshot/habits.go` 复用现有的严格记录校验、NDJSON header/footer、SHA-256 和私有原子替换。`core/svc/dictionary_learning_habits.go` 校验 HostOptions 和目标路径，统一返回 `{path,habits,skipped}`。`dictionary` 和个人词库入口都使用同一处理器，Engine 适配器由 daemon、bridge 和 NSGo 宿主注入。

## Alternatives considered

- 继续让 Rust 直接写文件可以避免回调 ABI，但会保留 Rust 的路径、序列化和文件替换编排，不能完成这条词库冷路径迁移。
- Go 直接读取 SQLite 会复制六张日志表的格式和排序规则，也会绕过 Engine 的访问租约，因此不采用。
- 复用状态记录流无法表示输入习惯的六种记录和独立跳过计数，不能保持备份格式契约。

## Consequences

输入习惯备份的 wire 格式、校验和与文件副作用归 Go 持有，Engine 继续持有 SQLite 表结构和只读事务。ABI 次版本从 1.22 增至 1.23，旧库明确拒绝新函数。快照导出、待合并学习记录和同步网络动作仍待迁移。

## Verification

- `go test ./core/svc ./core/dictionary/snapshot ./core/engine ./cmd/msime-core ./cmd/msime-core-bridge ./apps/settings-nsgo/internal/rust` 通过。
- `cargo test -p msime-engine-capi --lib --no-default-features` 的 48 项测试通过。
- `cargo check -p msime-engine-capi`、cbindgen 头文件生成和 `git diff --check` 通过。
- 真实动态库对照、冻结 ABI 1.22 拒绝、静态 archive、Android/Windows 设备验收和完整 quick 门禁未运行。
