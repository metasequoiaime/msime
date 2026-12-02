# Agent Note: 云词库文本快照导出迁到 Go

Status: implemented

## Problem

`cloud_dictionary` 的 `session_store` 文本 `snapshot_export` 仍在收到请求后回退 Rust。Go 账号层已经能够把完整快照下载到受保护的暂存文件并完成格式校验，继续保留这一条回退会让宿主注入会话和目录模式拥有两套网络 owner。

## Decision

`session_store` 的 `snapshot_export` 由 Go 打开宿主会话，复用账号层的流式下载和快照校验，读取已校验的私有暂存文件后返回页面需要的文本、文件名和公开快照元数据。读取完成后立即删除暂存文件。文件导出、文本恢复、原生文件选择和本机快照队列继续沿用各自现有路径。

## Alternatives considered

继续让该动作回退 Rust 可以避免新增 Go 的暂存读取，但会保留重复的网络 owner，也无法让 `session_store` 路径完整脱离 Rust。把文件导出和恢复同时改动会扩大本片的文件权限与并发验证范围，因此本片只迁移文本导出。

## Consequences

移动宿主通过 `session_store` 导出完整云词库时不再调用 `cloud_dictionary` Rust 回退，返回字段和快照校验结果与原有实现保持一致。导出内容只在私有暂存文件和当前响应中存在，读取完成后暂存文件被清理。恢复和文件路径动作仍需要后续独立切片。

## Verification

新增 Go 定向测试覆盖 session store 会话、授权请求、返回文本、公开摘要和暂存清理，并断言没有调用 Rust `cloud_dictionary`。提交前运行定向 Go 测试、race、`go vet ./core/svc ./core/account`、笔记门禁和差异检查。

本片承接[云词库会话存储请求迁到 Go](2026-12-01-cloud-dictionary-store-go.md)的边界，逐步收窄其仍由 Rust 处理的快照范围。
