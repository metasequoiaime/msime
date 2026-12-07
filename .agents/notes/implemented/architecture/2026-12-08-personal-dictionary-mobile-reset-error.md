# Agent Note: 移动个人词库 reset 固定错误走 Go

Status: implemented

## Problem

移动端 `personal_dictionary_request` 的 `reset` 不支持清除 Engine 学习数据，Rust 只返回固定错误。请求仍被完整个人词库 ABI 接收，Go 路由没有直接表达这个边界。

## Decision

带绝对 `preferences_directory` 且存在移动完整请求 Engine 时，Go 直接返回 `learned-data reset is unavailable on mobile`。桌面请求和不完整请求继续使用现有 Engine 或原生边界。

## Alternatives considered

继续把固定拒绝交给 Rust 会保留不必要的完整 ABI 调用。把移动 reset 改成真正清除 Engine 会改变跨进程词库语义，因此只迁移固定错误。

## Consequences

移动 reset 不再触碰 Rust 请求 ABI，也不会读写词库。桌面 reset 行为保持不变。

## Verification

- `go test ./core/svc -count=1`
- `go vet ./core/svc`
- `git diff --check`
