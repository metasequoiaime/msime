# Agent Note: 云词库账号操作迁到 Go 路由

Status: implemented

## Problem

`cloud_dictionary` 已经接入 Go 路由，但云词库列表、目录、变更、增删改、导入导出、候选操作和固定排位仍由 Rust 账号客户端实际处理。这样 Go 账号会话的令牌刷新、网络策略和错误映射没有覆盖这组请求，Go 路由也无法验证请求体与账号端点的对应关系。此前只接入入口的边界记录见[剩余 Rust dispatcher 入口接入 Go 路由边界](2026-11-21-final-rust-route-go-boundaries.md)。

## Decision

目录会话且请求没有 `session_store`、`legacy_directory`、`options` 或 `snapshot_directory` 时，Go 处理以下账号操作：列表、目录、变更、增删改、导入导出、候选查询、候选调频、候选删除和固定排位。服务层验证操作字段、词库种类、编码规则、候选查询、修订号、排位范围和导入文本后，账号层按 Rust 客户端的端点、HTTP 方法、查询参数和嵌套请求体发起请求。

Go 复用 `core/account.Session` 的目录会话、令牌刷新、登录代次检查和 `account.Failure` 错误映射。导出沿用纯文本响应和 384 MiB 上限。Go 不直接读取 Engine、SQLite 或宿主持有的会话注入存储。

完整快照操作、注入式 `session_store`、`legacy_directory`、`options` 和 `snapshot_directory` 继续调用 Rust fallback。网络服务未注入时由 Go 返回 `account_unavailable`，移动端安全存储和依赖 Engine 或宿主文件协调的行为仍由原 owner 提供。旧的未注入网络 Rust 过渡由[云词库账号操作移除网络 Rust 回退](2026-11-21-cloud-dictionary-account-fallback-removal.md)取代。

## Alternatives considered

- **一次迁移完整快照。** 快照下载、恢复、应用和文件导出依赖 Engine、宿主目录和本地维护租约，直接复制到 Go 会越过现有宿主边界，因此暂时保留 Rust。
- **继续让所有云词库账号操作走 Rust。** 这能避免新的请求体映射，但 Go 账号会话和网络策略仍无法复用，也无法验证 Go 路由下的账号契约，因此没有采用。
- **在 Go 中读取 `session_store` 或复制 SQLite。** 这会把移动端安全存储和 Engine 持久化所有权带入共享账号层，破坏现有注入边界，因此没有采用。

## Consequences

目录会话的云词库账号操作现在由 Go 负责，Rust fallback 仍可覆盖暂未迁移的快照和宿主注入模式。Go 与 Rust 的请求体和路径契约由账号定向测试锁定，候选与词条校验也在服务入口完成。现有设置套件中的长时间超时和完整 quick 门禁未在本次改动中消除，真实账号、设备和快照路径仍需后续验收。

## Verification

- `GOTOOLCHAIN=go1.27.4 go test ./core/account ./core/svc ./core/router`
- `GOTOOLCHAIN=go1.27.4 go test -race ./core/account -run '^TestCloudDictionary'`
- `GOTOOLCHAIN=go1.27.4 go test -race ./core/svc -run 'CloudDictionary|RemainingRustRoutes'`
- `GOTOOLCHAIN=go1.27.4 go vet ./core/...`
- `pnpm run verify-notes`
- `git diff --check`
