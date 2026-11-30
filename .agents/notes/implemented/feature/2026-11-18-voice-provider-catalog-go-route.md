# Agent Note: 语音服务商目录迁到 Go

Status: implemented

## Problem

`voice_provider_catalog` 仍由 Rust 返回 ASR、润色和豆包流式端点三张公开目录。目录不访问设备、凭据、文件或网络，但设置进程仍依赖 Rust provider 代码。

## Decision

在 `core/providers/voice/catalog.go` 复刻 ASR 10 项、润色 11 项、豆包流式 2 项的顺序、标题、端点、模型建议和文档地址。`core/svc/voice_catalog.go` 返回三张独立副本，macOS、Linux、Windows 默认路由到 Go，逐方法 Rust 回退继续有效。豆包 ASR 默认端点直接取双向流式端点的同一公开值。

## Alternatives considered

- **继续从 Rust 导出目录给 Go 页面**：无需复制数据，但设置进程的 provider 目录仍依赖 Rust 业务 dispatcher。
- **只迁移 provider ID 列表**：会丢失设置页所需的端点、模型、标题和文档字段，不能满足完整目录契约。

## Verification

- provider 测试覆盖三张表的数量、顺序、豆包端点绑定和副本隔离。
- svc 测试覆盖三张表的 envelope。
- Router 入口测试覆盖默认 Go 路由、ASR 数量和 Rust 回退。
- Go 1.27.3 下 provider、svc、router race、vet、Windows 交叉编译和 `git diff --check` 通过。

## Consequences

桌面设置进程可由 Go 提供语音服务商目录。语音请求、凭据、设备状态和本地模型操作仍待后续迁移，当前 Rust 运行时路径保持不变。

## Existing notes audit

检索 `voice_provider_catalog`、`ASR_PROVIDERS`、`POLISH_PROVIDERS` 和 `DOUBAO_STREAM_ENDPOINTS` 相关笔记，没有发现需要覆盖的旧决定或冲突提案。
