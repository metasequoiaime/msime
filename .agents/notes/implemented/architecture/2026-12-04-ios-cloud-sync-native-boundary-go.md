# Agent Note: iOS 云同步运行边界经 Go 接通

Status: implemented

## Problem

iOS 的 `cloud_sync` 已由 Go 路由承接本地状态、旧状态导入和参数校验，但 `run` 与 `commit` 仍通过通用 Rust dispatcher 回退。这样 Go 路由在 iOS 上仍需要依赖通用分发入口，和词库、社区等已接通的宿主原生边界不一致。

## Decision

Go 服务新增 `CloudSyncEngine` 窄接口。`run` 与 `commit` 在注入该接口时把完整请求原样交给宿主的 `msime_client_cloud_sync` ABI，返回原生 envelope。iOS transport 提供该适配器，其他平台没有适配器时继续使用通用 Rust fallback。Go 仍负责请求长度、JSON 结构和操作名的入口校验，`MSIME_CORE_ROUTE=cloud_sync=rust` 仍可回退整个方法。

## Alternatives considered

继续让 iOS 的 `run` 和 `commit` 直接调用 Go 服务的 `Rust` caller 可以保持改动最小，但会让 iOS 继续依赖通用 dispatcher，不能复用已经存在的专用宿主 ABI。把云同步状态机复制到 Go 会重复 Rust 的网络编排、宿主写回、快照队列和提交租约，因此没有采用。

## Consequences

iOS Go 路由和原生宿主之间的边界统一为窄 ABI，完整请求字节和 Rust envelope 语义保持不变。云同步的状态机、网络和快照实现仍由 Rust 提供，后续可继续收窄 ABI 而不改 Go 的路由契约。原有云词库快照状态操作在已注入原生边界时也优先调用该边界，避免被本地无处理器分支截断。没有注入 `CloudSyncEngine` 的测试 transport 仍验证 Rust fallback。

## Verification

新增 Go 服务测试确认 `run` 与 `commit` 使用窄接口并返回其 envelope。提交前运行定向 Go 测试、`go test ./core/svc ./core/router ./apps/settings-nsgo/internal/rust`、`npm run verify-notes`、`git diff --check` 和 quick 本地门禁。未运行 iOS 真机或静态库链接验证。
