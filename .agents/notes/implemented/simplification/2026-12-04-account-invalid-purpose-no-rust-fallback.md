# Agent Note: 账号非法 purpose 移除 Rust 回退

Status: implemented

## Problem

账号入口已经在 Go 解析操作名和 `purpose`，但已知操作携带非 `login` 或 `link` 的 `purpose` 时仍把请求交给 Rust。这个请求形状没有可执行的账号语义，回退只会绕过 Go 的校验边界。

## Decision

非法 `purpose` 直接由 Go 返回 `account_invalid`。合法用途、移动 `session_store`、旧目录接管和 `session_adopt` 的实际 Rust owner 不变。

## Alternatives considered

- **继续回退 Rust。** 可以保留旧实现对非法用途的解析差异，但会让同一无效请求随 owner 改变错误语义，因此没有采用。
- **扩大用途白名单。** 这会增加未定义账号操作能力，超出纯边界收口范围，因此没有采用。

## Consequences

非法 `purpose` 不再调用 Rust，固定返回 `account_invalid`。合法账号请求的网络和会话行为不变。

## Verification

新增测试覆盖已知操作携带非法 `purpose`，断言返回 `account_invalid` 且 Rust 未调用。提交前运行定向 Go 测试、`go vet ./core/svc`、`pnpm run verify-notes` 和 `git diff --check`。
