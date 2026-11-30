# Agent Note: 账号流式对话入口迁到 Go

Status: implemented

## Problem

桌面聊天页通过 `account_chat_stream` 运行长时间的账号对话任务，需要按已保存登录或匿名会话选择凭据、把增量发布为 `job.delta`，并在 job context 取消时中止网络读取。此前 Go 只有非流式账号客户端和 SSE 解码器。

## Decision

`account_chat_stream` 在 macOS 和 Windows 默认由 Go 处理。Go 使用目录会话存储、共享账号令牌选择、匿名账号首次准备和 `BackendClient.ChatStreamDetailed`，每段增量通过 Go job 的 `Delta` 事件发布。目录请求带 `legacy_directory` 时先按 Rust 的无覆盖规则接管旧会话文件，再使用 Go 的目录会话。`account_chat_cancel` 使用共享 request registry 取消 Go 流，没有 Go 流时回退到 Rust。带 `session_store` 的请求继续直接回 Rust，Linux、Android 和 iOS 保留 Rust 路由。

## Alternatives considered

把会话令牌复制到服务层自行读取会绕开 `core/account` 的刷新锁、登录代次和匿名账号布局。复用 `SharedAccessTokenIn` 保持现有会话所有权，暂时把移动 HostSession 变体交给 Rust，避免在桌面切片里重新实现宿主安全存储。

## Consequences

桌面聊天流现在具备 Go 的请求、SSE、增量事件、取消和旧目录会话接管路径，旧后端不支持流式时可回退非流式回复。移动端宿主存储仍由 Rust owner 处理。

## Verification

- `go generate ./core/router`
- `go test ./core/account ./core/svc ./core/router`
- `go test -race ./core/account ./core/svc ./core/router`
- `go vet ./core/account ./core/svc ./core/router`
- Windows `CGO_ENABLED=0` 路由测试编译
- `pnpm run verify-notes`
- `git diff --check`
