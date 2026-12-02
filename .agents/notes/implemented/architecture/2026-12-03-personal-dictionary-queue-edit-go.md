# Agent Note: 个人词典排队编辑迁到 Go

Status: implemented

## Problem

移动端个人词典的 `queue_edit` 只把规范词条写入已有个人词典队列，但请求仍整体回退 Rust。Go 已经持有该队列的锁、容量、冲突和状态文件事务。

## Decision

对带绝对 `preferences_directory` 且词条已经符合队列契约的 `queue_edit` 请求，Go 直接调用 `Store.Enqueue`，返回 `queued` 与 `pending_count`。需要 Engine 规范化或不满足队列契约的请求继续回退 Rust。

## Alternatives considered

在 Go 中复制 Engine 的拼音和词条规范化规则会改变云端下载词的身份，因此没有把非规范输入强行接管。完整队列应用仍依赖 Engine 维护租约，超出本片范围。

## Consequences

规范排队编辑由 Go 负责，失败请求处理、导出和 JSON 导入沿用同一 Go 队列 owner，复杂同步仍保留原边界。

## Verification

- `go test ./core/dictionary/personal ./core/svc -run 'PersonalDictionary|personalDictionary' -count=1`
- `go vet ./core/dictionary/personal ./core/svc`
- `pnpm run verify-notes`
- `git diff --check`
