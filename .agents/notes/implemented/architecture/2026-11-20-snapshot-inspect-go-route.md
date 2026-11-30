# Agent Note: 快照检查入口迁到 Go

Status: implemented

## Problem

`snapshot_inspect` 只读取宿主选择的 NDJSON 词库快照，校验头尾、正文摘要、记录配对和计数后返回元数据。它不需要 Engine，却仍固定经过 Rust。

## Decision

Go 在 macOS、Linux、Windows 和 Android 接管 `snapshot_inspect`。实现保留 512 MiB 文件上限、64 KiB 单行上限、50 万条记录上限、100000 条 entry 上限、严格一层 JSON 对象、SHA-256、四类记录顺序、entry/overlay 配对、位置槽位唯一性、选择计数和 ISO 时间戳校验。文件路径沿用符号链接拒绝和私有普通文件读取规则。未知或复杂的快照准备、队列和恢复入口继续由 Rust 处理，`MSIME_CORE_ROUTE=snapshot_inspect=rust` 可逐方法回退。

## Alternatives considered

- 只读取 footer 并返回摘要。无法发现正文篡改、记录重复、类别顺序错误和 entry/overlay 不配对。
- 用通用 JSON 解码器接收任意数组和嵌套对象。会放宽 Rust 快照格式的严格对象边界，后续 Engine 读取可能看到未验证数据。
- 把完整快照恢复和 Engine staging 一起迁移。会把文件格式校验与 Engine 维护租约、资源锁和激活事务混在一项改动中，验证范围过大。

## Consequences

快照元数据查询进入 Go，减少只读查询的 Rust 调用并保持损坏文件的错误边界。完整快照恢复仍依赖 Rust Engine 能力，Go 与 Rust 需要继续共享快照格式和记录校验规则。

## Verification

- `GOTOOLCHAIN=go1.27.4 go test ./core/dictionary/snapshot ./core/svc ./core/router/...`
- `GOTOOLCHAIN=go1.27.4 go test -race ./core/dictionary/snapshot ./core/svc ./core/router/...`
- `GOTOOLCHAIN=go1.27.4 go vet ./core/dictionary/snapshot ./core/svc ./core/router/...`
- Windows 与 Android arm64 `GOOS=... go test -c ./core/svc`
- `go generate ./core/router`
- `pnpm run verify-notes`
- `git diff --check`
