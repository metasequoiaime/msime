# Agent Note: 个人词典失败请求操作迁到 Go

Status: implemented

## Problem

个人词典的持久队列、请求状态和锁已经由 Go 维护，但设置页对失败请求执行 `retry` 或 `dismiss_failure` 时仍调用 Rust。失败请求的恢复和删除因此绕过了 Go 队列事务。

## Decision

在 `core/dictionary/personal` 复用同一 `sync.json` 锁和原子写入事务，新增失败请求重试与删除操作。服务入口在请求带有绝对 `preferences_directory` 时直接调用这两个 Go 操作，返回现有 `pending_count` 和冲突、忙碌错误码。

## Alternatives considered

继续把失败请求操作交给 Rust 会保留同一队列的双 owner。把完整个人词典导入和 Engine 应用一起迁移会扩大到移动端解析与维护租约，因此本片只接管不依赖 Engine 的状态事务。

## Consequences

失败请求可以在 Go 中恢复为 pending 或从队列移除，待处理队列应用、移动端导入和其他未迁移操作继续保留原有边界。

## Verification

- `go test ./core/dictionary/personal ./core/svc -run 'PersonalDictionary|personalDictionary' -count=1`
- `go vet ./core/dictionary/personal ./core/svc`
- `pnpm run verify-notes`
- `git diff --check`
