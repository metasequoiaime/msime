# Agent Note: 旧目录 Google ID token 登录接到 Go

Status: implemented

## Problem

账号请求在同时携带 `directory` 和 `legacy_directory` 时仍统一交给 Rust。Go 已经具备 `google_token_login` 的 JWT 形状校验、后端交换、会话写入和页面状态投影，旧目录会话接管也已有不覆盖新会话的实现。继续让这一条路径走 Rust 会保留一个不必要的迁移边界。

## Decision

当请求使用目录会话、携带 `legacy_directory`、没有 `session_store`，且操作为 `google_token_login` 时，服务层先按 Go action 结构校验操作名和字段集合，再调用 `account.AdoptLegacyAccountSession` 无覆盖接管旧目录的 `account-session.json`。接管完成后使用新目录创建 Go `account.Session`，调用现有 `SignInGoogleIDToken`，成功结果继续返回页面状态投影。

认证 action 校验和旧会话接管发生在网络请求之前。目标目录已经有会话时不覆盖，旧目录文件不存在或移动失败时继续按未登录状态执行。`purpose` 扩展、移动宿主 `session_store`、其他旧目录操作和无网络请求仍由 Rust 处理。

## Alternatives considered

- 继续让所有带 `legacy_directory` 的账号请求走 Rust。实现改动最小，但会使已经具备 Go 登录实现的桌面路径继续依赖 Rust。
- 把旧目录的授权码和 ID token 登录合并为一次迁移。两种 action 的凭据字段和校验规则不同，合并会扩大单次回滚范围，因此保持独立切片。

## Consequences

桌面旧目录的 Google ID token 登录会在 Go 中完成会话接管和令牌交换，登录成功后会话文件归属于新目录。新目录已有会话时，旧目录不会覆盖它。Rust 仍是其他旧目录账号操作和移动宿主会话的 owner。

## Verification

- `go test ./core/svc -run '^TestAccountLegacyGoogleTokenLoginUsesGoAfterAdoption$'`
- `go test -race ./core/svc -run '^TestAccountLegacyGoogleTokenLoginUsesGoAfterAdoption$'`
- `go vet ./core/svc`
- `pnpm run verify-notes`
- `git diff --check`
