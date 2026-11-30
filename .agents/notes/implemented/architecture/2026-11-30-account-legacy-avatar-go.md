# Agent Note: 旧目录头像读取接到 Go

Status: implemented

## Problem

账号请求在同时携带 `directory` 和 `legacy_directory` 时仍统一交给 Rust。Go 已经具备 `avatar` 的本地会话读取、远端头像获取和页面数据 URL 投影，旧目录会话接管也已有不覆盖新会话的实现。继续让这一条路径走 Rust 会保留一个不必要的迁移边界。

## Decision

当请求使用目录会话、携带 `legacy_directory`、没有 `session_store`，且操作为 `avatar` 时，服务层先按 Go action 结构校验操作名和字段集合，再调用 `account.AdoptLegacyAccountSession` 无覆盖接管旧目录的 `account-session.json`。接管完成后使用新目录创建 Go `account.Session`，调用现有 `Avatar`，成功结果继续返回数据 URL 或空值。

认证 action 校验和旧会话接管发生在网络请求之前。目标目录已经有会话时不覆盖，旧目录文件不存在或移动失败时继续按未登录状态执行。带 `purpose` 的绑定扩展、移动宿主 `session_store`、其他旧目录操作和无网络请求仍由 Rust 处理。

## Alternatives considered

- 继续让所有带 `legacy_directory` 的账号请求走 Rust。实现改动最小，但会使已经具备 Go 头像读取实现的桌面路径继续依赖 Rust。
- 把头像读取与头像上传合并为一次迁移。读取只涉及会话和受控网络访问，上传还涉及本地文件读取和远端写入，失败边界不同，因此保持独立切片。

## Consequences

桌面旧目录的头像读取会在 Go 中完成本地会话投影和必要的远端图片获取，旧会话文件按不覆盖规则归属于新目录。Rust 仍是其他旧目录账号操作和移动宿主会话的 owner。

## Verification

- `go test ./core/svc -run '^TestAccountLegacyAvatarUsesGoAfterAdoption$'`
- `go test -race ./core/svc -run '^TestAccountLegacyAvatarUsesGoAfterAdoption$'`
- `go vet ./core/svc`
- `pnpm run verify-notes`
- `git diff --check`
