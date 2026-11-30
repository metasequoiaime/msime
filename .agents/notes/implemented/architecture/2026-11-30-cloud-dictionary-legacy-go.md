# Agent Note: 旧目录云词库账号操作接到 Go

Status: implemented

## Problem

Go 已经处理目录会话的云词库列表、目录、变更、增删改、导入导出、候选和固定排位操作，但请求带 `legacy_directory` 时仍整条路径回退 Rust。旧账号目录会话接管规则因此没有覆盖云词库设置页。

## Decision

`cloud_dictionary` 请求同时带绝对 `directory` 和 `legacy_directory`、不带 `session_store`、`options` 或 `snapshot_directory` 时，先校验两个目录和 action，再调用 `account.AdoptLegacyAccountSession` 无覆盖接管旧会话，随后复用现有 Go `account.Session.CloudDictionary`。目标目录已有会话时不覆盖，旧文件不存在或移动失败时继续按未登录状态执行。

完整快照、宿主注入会话、额外 options 和 snapshot 目录继续回 Rust。移动端安全存储和 Engine 维护边界保持原 owner。

## Alternatives considered

- 继续让带 `legacy_directory` 的云词库请求走 Rust。改动最小，但会让已迁移的账号网络操作继续依赖 Rust，并产生不同的旧目录会话语义。
- 把完整快照和旧目录会话一起迁移。快照应用需要 Engine、宿主目录和维护租约，超过当前 Go 云词库账号请求边界，因此只接入普通账号操作。

## Consequences

旧目录云词库普通账号操作现在会先把会话安全接管到新目录，再由 Go 发送账号请求。新目录已有登录时旧会话不会覆盖。快照和移动宿主路径仍由 Rust 负责。

## Verification

- `go test ./core/svc -run '^TestCloudDictionaryLegacyDirectoryUsesGoAfterAdoption$'`
- `go test -race ./core/svc -run '^TestCloudDictionaryLegacyDirectoryUsesGoAfterAdoption$'`
- `go vet ./core/svc`
- `pnpm run verify-notes`
- `git diff --check`
