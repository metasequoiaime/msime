# Agent Note: 快照队列入口迁到 Go 边界层

Status: implemented

## Problem

`snapshot_queue` 是桌面和 Android 用来查询、排队、取消和处理词库快照的统一入口。队列状态文件与 Engine 准备、资源锁和激活事务仍由 Rust 管理，但请求入口没有 Go 层边界。

## Decision

Go 在 macOS、Linux、Windows 和 Android 接管 `snapshot_queue` 的顶层请求校验，保留 2 MiB 请求上限和必需的 `action` 对象，同时兼容 Android 现有的顶层 `operation` 请求。`snapshot_version` 也已接入 Go，桌面有适配器时直接读取 Go `SnapshotProcessor`，没有适配器时回退 Rust。`cancel`、旧版 Android `state.bin` 的解码与锁内转换、`import_android_v1`、空闲只读的 `state`、本机版本发布、不依赖 Engine 的 `enqueue`、worker 状态机和可注入 Engine 的 `process` 编排都由 Go 复用共享的私有目录、`state.lock`、`worker.lock` 和原子 JSON 写入完成。桌面 `libmsime_host_api` 适配器已把快照版本、准备、丢弃和激活导出接入 `SnapshotProcessor`，Go 回调逐行提供 NDJSON。没有适配器时，`process` 仍回退 Rust。Android、iOS、HarmonyOS 继续使用现有 Rust/host 通道路由，`MSIME_CORE_ROUTE=snapshot_queue=rust` 可逐方法回退。

Go worker 以队列入列时记录的整文件 SHA-256 为准。认领后检查文件格式并比对该摘要，流式回调重新读取时对同样的原始字节计算摘要。两次读取之间即使换入另一份格式有效的快照，回调也返回失败，不会报告使 Engine 提交暂存的 EOF。整文件大小和单行大小沿用快照检查上限。

`msime_client_snapshot_prepare` 的回调只接收 `overlay`、`position` 和 `selection`。Go 对全部文件字节计算摘要，同时过滤文件头、尾和只供文件校验使用的 `entry`。未识别的词库类型仍作为 overlay 交给旧 ABI，由它按同一方式跳过并计数。此前回调直接传出文件头，Rust 的行解码会在第一条拒绝整份快照。

## Alternatives considered

- 立即复制完整队列状态、资源下载和 Engine staging。会同时改动持久化队列、网络下载、维护租约和激活事务，无法在一个入口切片内完成可靠验证。
- 只切换路由而不检查请求。会让 Go 与 Rust 对空请求、过大请求和缺少 action 的错误边界分叉。
- 继续所有平台固定走 Rust。后续 Go action 迁移没有统一的请求入口和回退测试。
- 仅在打开流之前复核摘要：第二次打开可能已读到不同字节，Engine 收到 EOF 时无法判断哪份文件通过了检查。

## Consequences

桌面和 Android 的快照队列调用先经过 Go，错误边界和逐方法 Rust 回退可独立验证。Go 继续读写 Rust 既有的 `state.json` 和 `<id>.ndjson`，终态确认、账号匹配、旧 `state.bin` modified UTF-8 解码、原子转换、本地状态确认、源快照限量复制、哈希校验和版本 CAS 保持 Rust 契约。队列文件格式、Engine 访问和网络行为保持 Rust 实现，迁移期间维护两层入口。

## Verification

- `GOTOOLCHAIN=go1.27.4 go test ./core/svc ./core/router/...`
- `GOTOOLCHAIN=go1.27.4 go test ./core/dictionary/snapshot ./core/svc`
- `GOTOOLCHAIN=go1.27.4 go test -race ./core/svc ./core/router/...`
- `GOTOOLCHAIN=go1.27.4 go test -race ./core/dictionary/snapshot ./core/svc ./core/router/...`
- `GOTOOLCHAIN=go1.27.4 go vet ./core/svc ./core/router/...`
- `GOTOOLCHAIN=go1.27.4 go vet ./core/dictionary/snapshot ./core/svc ./core/router/...`
- `GOTOOLCHAIN=go1.27.4 GOOS=windows GOARCH=amd64 go test -c ./core/svc`
- `GOTOOLCHAIN=go1.27.4 GOOS=android GOARCH=arm64 go test -c ./core/svc`
- `GOTOOLCHAIN=go1.27.4 go test ./apps/settings-nsgo/internal/rust`
- `GOTOOLCHAIN=go1.27.4 go vet ./apps/settings-nsgo/internal/rust`
- `GOTOOLCHAIN=go1.27.4 GOOS=windows GOARCH=amd64 go test -c ./apps/settings-nsgo/internal/rust`
- `GOTOOLCHAIN=go1.27.4 GOOS=linux GOARCH=amd64 go test -c ./apps/settings-nsgo/internal/rust`
- Windows 与 Android arm64 `GOOS=... go test -c ./core/svc`
- `go generate ./core/router`
- `pnpm run verify-notes`
- `git diff --check`
