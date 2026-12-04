# Agent Note: 学习记录计数由 Go 编排

Status: implemented

## Problem

`dictionary` 的 `learning_count` 仍把 HostOptions 校验、维护租约和响应封装整体交给 Rust。这样设置宿主无法统一处理 Engine 缺失、输入习惯日志不可读和旧 ABI 的能力探测，也让词库迁移边界继续停在 Rust Host API。

## Decision

ABI 1.22 追加 `msime_engine_dictionary_learning_count`。Engine 只取得词库维护读取会话，扫描既有状态记录并计数，再读取输入习惯表；输入习惯读取失败以 `-1` 表示，学习状态读取失败返回失败状态。Go binding 通过独立的 `dictionary_learning_count` 函数组要求 ABI 1.22，旧库返回 `StatusUnsupported`。

Go 在 `core/svc/dictionary_learning_count.go` 校验完整 HostOptions、绝对路径和 API 版本，调用窄 Engine 接口，把 `-1` 转为 JSON 的 `habits:null`，统一封闭读取错误。`dictionary` 和个人词库路由不再把 `learning_count` 标记为 Rust 操作；daemon、bridge 与 NSGo 设置宿主注入同一进程 Engine。

## Alternatives considered

- 继续调用 Host API 的完整 `learning_count` 可以少加一个 ABI 函数，但会保留 Rust 的业务编排和错误封装，不能完成词库冷路径迁移。
- 让 Go 直接打开 SQLite 统计行数可以避免 ABI 变更，但会复制日志格式、破坏维护租约和读事务边界，因此不采用。
- 复用状态修订号原语并在 Go 解析数据库文件不具备可接受的计数语义，且无法正确处理输入习惯表，未采用。

## Consequences

学习记录计数的 HostOptions、响应 envelope 和错误策略归 Go；Engine 继续独占文件格式、租约和只读扫描，避免 Go 复制数据库协议。ABI 次版本从 1.21 增至 1.22，旧库明确拒绝新函数。`habits` 的不可读状态保留为 `null`，调用方可以按“不确定”处理。完整快照导出、待合并学习记录和同步网络动作仍未迁移。

## Verification

- `go test ./core/svc`、`go test ./apps/settings-nsgo/internal/rust ./cmd/msime-core-bridge ./cmd/msime-core` 通过。
- `cargo check -p msime-engine-capi` 通过；cbindgen 重新生成的 `include/msime_engine.h` 与提交内容一致。
- 真实动态库对照、冻结 ABI 1.20 拒绝、静态 archive、Android/Windows 设备验收和完整 quick 门禁未运行；本机可用磁盘低于仓库规定的新构建门槛。
