# Agent Note: 个人词条待发送入队迁到 Go

Status: implemented

## Problem

`dictionary_collections` 的 `queue_words` 只需要校验集合目录并更新 `outbox.json`，但原路由仍把它和需要个人词库队列及 Engine 的刷新操作一起交给 Rust。Android 备份恢复因此无法使用已经迁到 Go 的集合文件边界。

## Decision

Go 集合存储新增 `QueueWords`，按 Rust 的 `UNOWNED_WORDS` 来源标识写入兼容的 `outbox.json`。操作在 `index.json.lock` 保护下重新校验索引、全部集合文件和已有 outbox，单次最多接受 20000 条词条。编码或正文不合规的词跳过，同一词已有加入操作时替换载荷，已有删除操作时抵消，首次新增才计入返回的 `queued`。写入完成后重新加载整份视图，确保返回的待发送计数与其他集合操作一致。

`dictionary_collections` 路由只对 `queue_words` 使用这条 Go 路径，`flush` 以及集合启用词条的 Engine 同步仍保留 Rust 回退。这样 Go 只接管文件状态机已经完整覆盖的子操作，不伪造个人词库应用结果。

## Alternatives considered

- 继续把 `queue_words` 与 `flush` 一起留在 Rust：可以避免拆分路由，但会让不需要 Engine 的备份入队继续依赖 Rust，也无法验证 Go outbox 写入与 Rust 读取的兼容性。
- 先迁移 `flush`：需要同时引入个人词库队列容量、已存在回执、失败重试和维护租约，范围超过一个可独立验证的文件操作切片。已有的[稳定待发身份提案](../../proposed/bug-fix/2026-10-19-durable-collection-delivery.md)继续记录完整交付边界。
- 只追加 outbox 而不重新校验集合文件：代码更短，但会在损坏集合目录上继续写入，绕过既有 Rust 和 Go `load` 的 corruption 保护。因此入队前复用同样的完整状态校验。

## Consequences

备份词条入队不再调用 Rust，返回的 outbox 文件可以由现有 Rust `flush` 继续消费，且重复入队、抵消和非法词条的计数保持兼容。Go 路由仍不能独立完成 Engine 刷新，调用方必须继续触发原有同步入口；集合导入、社区安装和其他需要 Engine 的动作也没有扩大迁移范围。

## Verification

- `go test ./core/dictionary/collections` 通过，覆盖有效词条入队、非法词条跳过、重复词载荷替换和待删除词抵消。
- Go 服务入口测试覆盖 `queue_words` 不调用 Rust，并检查 `queued` 和 `outbox_pending`。
- `gofmt` 和 `git diff --check` 通过。
- `go test ./core/svc` 受本机 Go 1.27.4 自带 `golang.org/x/text/unicode/norm` 缺少生成文件阻断，未将该包测试记为通过。
- 现有[命名词库只读加载迁到 Go](2026-11-20-dictionary-collections-load-go-route.md)继续适用，新增路径只扩展其文件状态校验边界。
