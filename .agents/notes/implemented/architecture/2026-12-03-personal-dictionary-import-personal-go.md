# Agent Note: 个人词典 JSON 导入排队迁到 Go

Status: implemented

## Problem

`personal_dictionary_request` 的 `import_personal` 会把标准个人词典 JSON 排进已有 `sync.json` 队列，但入口仍整体回退 Rust。Go 已持有队列锁、容量和词条校验事务，设置页因此在同一个队列上切换 owner。

## Decision

对结构完整、词条已经符合 Go 队列规范的 `msime-personal-dictionary` JSON，Go 直接调用 `EnqueueImport` 并返回 `queued` 与 `pending_count`。格式、规范化或队列冲突需要旧 Engine 语义的请求继续回退 Rust，存储失败由 Go 返回访问错误。

## Alternatives considered

把任意拼音和权重都在 Go 中自行规范化会复制 Engine 的词条规则，容易改变移动端导入结果。完整迁移解析和 Engine 规范化需要独立的 Engine 接口切片，因此本片只接管已符合队列契约的导入。

## Consequences

规范的个人词典 JSON 导入现在由 Go 事务排队，非规范导入、文本格式导入和队列应用仍保留原有 Rust/Engine 边界。

## Verification

- `go test ./core/dictionary/personal ./core/svc -run 'PersonalDictionary|personalDictionary' -count=1`
- `go vet ./core/dictionary/personal ./core/svc`
- `pnpm run verify-notes`
- `git diff --check`
