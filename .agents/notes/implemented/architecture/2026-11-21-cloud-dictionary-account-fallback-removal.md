# Agent Note: 云词库账号操作移除网络 Rust 回退

Status: implemented

## Problem

目录会话的 `cloud_dictionary` 列表、变更、词条和候选操作已经由 Go 复用账号客户端完成，但 `Network` 未注入时仍会把有效请求隐式转给 Rust。这个路径让 Go 网络服务的接线缺失被旧账号实现掩盖。

## Decision

目录会话且请求不含 `session_store`、`legacy_directory`、`options` 或 `snapshot_directory` 时，`cloud_dictionary` 在 `Network` 未注入时直接返回 `account_unavailable`，不读取 `Deps.Rust`。完整快照、宿主注入会话和显式 `MSIME_CORE_ROUTE=cloud_dictionary=rust` 继续保留 Rust 路径。

## Alternatives considered

- **继续把网络未接线请求交给 Rust** — 可以兼容旧设置进程，但会让已经迁移的账号操作长期依赖旧 host-api，并隐藏 Go 网络依赖的接线错误，因此没有采用。
- **在 Go 侧创建隐式网络服务** — 会绕过启动方的代理和生命周期所有权，使不同入口各自持有网络策略，因此没有采用。

## Consequences

目录会话的云词库账号操作在 Go 中拥有明确的网络依赖，缺失接线会稳定返回账号不可用。移动安全存储、完整快照和其他 Rust 专属来源不受影响。

## Verification

- `gofmt -w core/svc/cloud_dictionary.go core/svc/cloud_dictionary_test.go`
- `GOCACHE="$HOME/Library/Caches/msime-go-cloud-e2e" go test -count=1 ./core/svc ./core/router/... -run 'CloudDictionary|CloudClipboardWebDAVProbe|CloudClipboardE2E|AccountCloudClipboard'`
- `GOCACHE="$HOME/Library/Caches/msime-go-cloud-e2e" go vet ./core/svc ./core/router/...`
- `pnpm run verify-notes`
- `git diff --check`
