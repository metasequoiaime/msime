# Agent Note: 云词库文本快照恢复提交迁到 Go

Status: implemented

## Problem

`cloud_dictionary` 的 `session_store` 文本 `snapshot_restore` 仍在请求提交时回退 Rust。Go 账号层已经能够对暂存快照做摘要校验并上传到云端，继续回退会让同一套会话在预览和提交阶段使用不同的 owner。

## Decision

`session_store` 的 `snapshot_restore` 由 Go 严格校验文本、摘要和 revision，写入私有暂存文件后复用账号层的恢复上传流程。上传完成或失败后删除暂存文件，并返回原有 `revision` 与 `reset` 字段。文件恢复、原生文件选择和本机快照队列继续沿用各自现有路径。

## Alternatives considered

继续回退 Rust 可以保持现有请求分发，但会让预览已迁移的会话在确认提交时重新跨回 Rust。把文件恢复和原生选择一起改动会扩大路径权限与平台宿主范围，因此本片只迁移文本提交。

## Consequences

移动宿主通过 `session_store` 提交文本快照时，摘要和 revision 校验、上传和错误映射都由 Go 账号层负责，Rust `cloud_dictionary` 不再被调用。快照内容只在私有暂存文件和一次上传请求中存在，完成后清理。文件恢复和原生宿主路径仍待后续切片。

## Verification

新增 Go 定向测试覆盖 session store 会话、预览 revision、摘要、上传正文、返回版本、暂存清理和 Rust 未调用。提交前运行定向 Go 测试、race、`go vet ./core/svc ./core/account`、笔记门禁和差异检查。

本片承接[云词库文本快照恢复预览迁到 Go](2026-12-03-cloud-dictionary-snapshot-restore-preview-go.md)，完成文本恢复链路的 Go owner 收口。
