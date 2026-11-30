# Agent Note: 语音 WebSocket 地址规范化迁到 Go

Status: implemented

## Problem

`voice_websocket_endpoint` 仍由 Rust provider 解析并生成原生传输描述。Go 已有相同 WHATWG URL 封装和移动语音地址形状校验，但设置进程仍依赖 Rust。

## Decision

在 `core/providers/credentials` 实现 `VoiceWebSocketEndpointDescriptor`，保留 wss 形状、控制字符、端口、IDN、IPv6、百分号编码、显式空查询和 request target 规则。`core/svc/voice_endpoint.go` 注册 wire 方法并保留 65,536 字节边界。`voice_websocket_endpoint` 在 macOS、Linux、Windows 默认路由到 Go，逐方法 Rust 回退继续有效。

## Alternatives considered

- **继续由 Rust provider 解释地址**：会保留原生传输前的业务逻辑在 Rust，Go 宿主无法独立完成校验。
- **只返回原始 URL 给宿主**：会让各原生传输层重新解析，破坏单一规范化结果和 IPv6/IDN 一致性。

## Verification

- credentials 测试覆盖 IDN、非默认端口、IPv6 默认端口、显式空查询和非法端口。
- svc 测试覆盖规范化 descriptor envelope。
- Router 入口测试覆盖默认 Go 路由和 Rust 回退。
- Go 1.27.3 下 credentials、svc、router race、vet、Windows 交叉编译和 `git diff --check` 通过。

## Consequences

桌面设置进程可由 Go 生成原生语音 WebSocket 传输描述。实际语音连接、凭据和设备生命周期仍待后续迁移。

## Existing notes audit

检索 `voice_websocket_endpoint`、`websocket_endpoint_descriptor` 和移动语音 endpoint 规则相关笔记，没有发现需要覆盖的旧决定或冲突提案。
